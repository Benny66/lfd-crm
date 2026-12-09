// 理发店储值（充值、余额流水、手工调整）与次卡业务逻辑。
//
// 分层铁律：本文件 MUST NOT import gin，只通过 GORM 访问 DB。
//
// 核心不变式（design 第三节）：账户本金余额 MUST 恒等于该账户全部本金流水之和；
// 赠送金余额同理。余额字段 MUST 只能由本文件的流水写入方法伴随流水一起更新。
//
// 次卡口径（用户已拍板）：次卡购买 MUST 写一条「次卡购买」流水以保证资金可追溯，
// 但 MUST NOT 计入储值本金或赠送金余额。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ==================== 充值 ====================

// CreateRechargeInput 充值入参。
type CreateRechargeInput struct {
	AccountID         uint
	MemberID          uint   // 经办成员（现场办理人）
	PrincipalCents    int64  // 充值本金（客户实付）
	GiftCents         int64  // 赠送金额
	PayMethod         int    // 取值见 models.RechargePayMethod*
	ActivityName      string // 关联活动名称
	PrepaidContractNo string // 预付式消费合同编号
	PurchaserName     string // 购卡人姓名（企业法人主体必填）
	PurchaserIDType   string
	PurchaserIDNo     string
	PurchaserPhone    string
	ShareNotified     bool // 是否已告知「储值与积分由账户下全部成员共享」
	OperatorID        uint
	RechargedAt       *time.Time // 可空，默认当前时间
}

// CreateRecharge 充值：分账写入本金与赠送金、写余额流水、置会员标识并按累计本金升级。
//
// 全部动作在单事务内完成：任一步失败 MUST 不产生任何余额变动。
func CreateRecharge(in CreateRechargeInput) (*models.BarberRecharge, error) {
	if in.PrincipalCents < 0 || in.GiftCents < 0 {
		return nil, errors.New("充值金额必须为非负整数（单位：分）")
	}
	if in.PrincipalCents == 0 && in.GiftCents == 0 {
		return nil, errors.New("充值金额必须为非负整数（单位：分）")
	}
	if in.PrincipalCents == 0 {
		// 纯赠送无对应实付资金，属异常操作；spec 只要求赠送可为 0，未允许本金为 0。
		return nil, errors.New("充值本金必须大于 0（单位：分）")
	}
	if !in.ShareNotified {
		return nil, errors.New("必须告知客户储值与积分由账户下全部成员共享")
	}
	if in.PayMethod != models.RechargePayMethodCash &&
		in.PayMethod != models.RechargePayMethodWechat &&
		in.PayMethod != models.RechargePayMethodAlipay {
		return nil, errors.New("充值支付方式取值非法")
	}

	config, err := GetStoreConfig()
	if err != nil {
		return nil, err
	}
	if config.SubjectType == models.SubjectTypeEnterprise {
		if strings.TrimSpace(in.PurchaserName) == "" ||
			strings.TrimSpace(in.PurchaserIDType) == "" ||
			strings.TrimSpace(in.PurchaserIDNo) == "" ||
			strings.TrimSpace(in.PurchaserPhone) == "" {
			return nil, errors.New("企业法人主体必须登记购卡人信息")
		}
	}

	var member models.BarberMember
	if err := database.DB.First(&member, in.MemberID).Error; err != nil {
		return nil, errors.New("经办成员不存在")
	}
	if member.AccountID != in.AccountID {
		return nil, errors.New("经办成员不属于该账户")
	}

	rechargedAt := time.Now()
	if in.RechargedAt != nil {
		rechargedAt = *in.RechargedAt
	}

	var recharge models.BarberRecharge
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var account models.BarberAccount
		if err := tx.First(&account, in.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}

		rechargeNo, err := nextSerialNo(tx, "barber_recharges", "recharge_no", utils.SerialPrefixRecharge, rechargedAt)
		if err != nil {
			return err
		}

		principalAfter := account.PrincipalBalanceCents + in.PrincipalCents
		giftAfter := account.GiftBalanceCents + in.GiftCents
		totalRecharged := account.TotalRechargedCents + in.PrincipalCents
		// 等级只依据累计充值本金，只升不降。
		level := account.Level
		if calc := calcMemberLevel(totalRecharged, config); calc > level {
			level = calc
		}

		recharge = models.BarberRecharge{
			RechargeNo:          rechargeNo,
			AccountID:           in.AccountID,
			MemberID:            in.MemberID,
			PrincipalCents:      in.PrincipalCents,
			GiftCents:           in.GiftCents,
			PrincipalAfterCents: principalAfter,
			GiftAfterCents:      giftAfter,
			PayMethod:           in.PayMethod,
			ActivityName:        strings.TrimSpace(in.ActivityName),
			PrepaidContractNo:   strings.TrimSpace(in.PrepaidContractNo),
			PurchaserName:       strings.TrimSpace(in.PurchaserName),
			PurchaserIDType:     strings.TrimSpace(in.PurchaserIDType),
			PurchaserIDNo:       strings.TrimSpace(in.PurchaserIDNo),
			PurchaserPhone:      strings.TrimSpace(in.PurchaserPhone),
			ShareNotified:       in.ShareNotified,
			OperatorID:          in.OperatorID,
			RechargedAt:         rechargedAt,
		}
		if err := tx.Create(&recharge).Error; err != nil {
			return err
		}

		// 余额流水与账户余额 MUST 同事务写入。
		if _, err := appendBalanceLedger(tx, &account, in.MemberID, models.BalanceChangeRecharge,
			in.PrincipalCents, in.GiftCents,
			models.LedgerRefTypeRecharge, rechargeNo, in.OperatorID, "充值", rechargedAt, in.ShareNotified); err != nil {
			return err
		}

		return tx.Model(&models.BarberAccount{}).Where("id = ?", account.ID).Updates(map[string]interface{}{
			"is_member":             true,
			"level":                 level,
			"total_recharged_cents": totalRecharged,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &recharge, nil
}

// RefundRecharge 充值退款（单事务）。
//
// 口径（openspec/changes/barber-gap-order-refund，用户 2026-12-07 拍板）：
//   - 只退本金：赠送金保留在账户，不随退款扣回
//   - 一笔充值只允许退款一次；金额 > 0 且不超过该笔充值本金
//   - 账户本金余额不足时拒绝（不允许退成负余额）
//   - 会员状态按退款后余额重算；会员等级不因退款下调（累计充值本金不回退）
func RefundRecharge(rechargeID uint, amountCents int64, reason string, operatorID uint) (*models.BarberRecharge, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("退款必须填写原因")
	}
	if len([]rune(reason)) > 200 {
		return nil, errors.New("退款原因不能超过 200 字")
	}

	var recharge models.BarberRecharge
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&recharge, rechargeID).Error; err != nil {
			return errors.New("充值记录不存在")
		}
		if recharge.RefundedAt != nil || recharge.RefundedCents > 0 {
			return errors.New("该笔充值已退款，不可重复退款")
		}
		if amountCents <= 0 || amountCents > recharge.PrincipalCents {
			return errors.New("退款金额必须大于 0 且不超过充值本金")
		}

		var account models.BarberAccount
		if err := tx.First(&account, recharge.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}
		if account.PrincipalBalanceCents < amountCents {
			return errors.New("账户本金余额不足，无法退款")
		}

		now := time.Now()
		if _, err := appendBalanceLedger(tx, &account, recharge.MemberID, models.BalanceChangeRefund,
			-amountCents, 0, models.LedgerRefTypeRecharge, recharge.RechargeNo, operatorID,
			"充值退款（只退本金）", now); err != nil {
			return err
		}

		if err := tx.Model(&models.BarberRecharge{}).Where("id = ?", recharge.ID).Updates(map[string]interface{}{
			"refunded_cents": amountCents,
			"refund_reason":  reason,
			"refunded_at":    now,
		}).Error; err != nil {
			return err
		}

		// 会员状态按退款后余额重算：本金与赠送金均为 0 且无有效次卡时不再是会员。
		// 等级与累计充值本金不因退款回退（只升不降）。
		var activeCards int64
		if err := tx.Model(&models.BarberCard{}).
			Where("account_id = ? AND status = ? AND remaining_times > 0",
				account.ID, models.CardStatusActive).
			Count(&activeCards).Error; err != nil {
			return err
		}
		isMember := account.PrincipalBalanceCents > 0 || account.GiftBalanceCents > 0 || activeCards > 0
		if err := tx.Model(&models.BarberAccount{}).Where("id = ?", account.ID).
			Update("is_member", isMember).Error; err != nil {
			return err
		}

		recharge.RefundedCents = amountCents
		recharge.RefundReason = reason
		recharge.RefundedAt = &now
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionRefund,
		TargetType: models.BarberAuditTargetRecharge,
		TargetID:   recharge.ID,
		TargetNo:   recharge.RechargeNo,
		AfterValue: mustJSON(map[string]interface{}{
			"refund_cents": amountCents,
		}),
		Reason:     reason,
		OperatorID: operatorID,
	})

	return &recharge, nil
}

// RechargeListFilter 充值记录筛选。
type RechargeListFilter struct {
	AccountID uint
	MemberID  uint
	Start     *time.Time
	End       *time.Time
}

// RechargeListItem 充值记录行：附带账户称呼与脱敏手机号。
type RechargeListItem struct {
	models.BarberRecharge
	AccountTitle       string `json:"account_title"`
	AccountPhoneMasked string `json:"account_phone_masked"`
}

// GetRechargeList 充值记录列表（倒序分页）。
//
// scope 由路由上的 middleware.DataScope("recharges") 解析后透传；
// Owner 列为 barber_recharges.operator_id（design 第四节）。
func GetRechargeList(page, pageSize int, filter RechargeListFilter, scope *models.DataScope) ([]RechargeListItem, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberRecharge{}), scope, ScopeColumns{Owner: "operator_id"})
	if filter.AccountID > 0 {
		query = query.Where("account_id = ?", filter.AccountID)
	}
	if filter.MemberID > 0 {
		query = query.Where("member_id = ?", filter.MemberID)
	}
	if filter.Start != nil {
		query = query.Where("recharged_at >= ?", *filter.Start)
	}
	if filter.End != nil {
		query = query.Where("recharged_at <= ?", *filter.End)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.BarberRecharge
	if err := query.Order("recharged_at DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	accountIDs := make([]uint, 0, len(list))
	for _, r := range list {
		accountIDs = append(accountIDs, r.AccountID)
	}
	display := accountCards(accountIDs)
	items := make([]RechargeListItem, 0, len(list))
	for _, r := range list {
		d := display[r.AccountID]
		items = append(items, RechargeListItem{
			BarberRecharge:     r,
			AccountTitle:       d.Title,
			AccountPhoneMasked: d.PhoneMasked,
		})
	}
	return items, total, nil
}

// ==================== 余额流水 ====================

// BalanceLedgerFilter 余额流水筛选。
type BalanceLedgerFilter struct {
	AccountID  uint
	MemberID   uint
	ChangeType int
	Start      *time.Time
	End        *time.Time
}

// BalanceLedgerListItem 余额流水行：附带账户称呼与脱敏手机号。
type BalanceLedgerListItem struct {
	models.BarberBalanceLedger
	AccountTitle       string `json:"account_title"`
	AccountPhoneMasked string `json:"account_phone_masked"`
}

// GetBalanceLedgerList 余额流水查询（按账户、成员、时间区间，时间倒序）。
//
// scope 由路由上的 middleware.DataScope("balance_ledgers") 解析后透传；
// Owner 列为 barber_balance_ledgers.operator_id。
func GetBalanceLedgerList(page, pageSize int, filter BalanceLedgerFilter, scope *models.DataScope) ([]BalanceLedgerListItem, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberBalanceLedger{}), scope, ScopeColumns{Owner: "operator_id"})
	if filter.AccountID > 0 {
		query = query.Where("account_id = ?", filter.AccountID)
	}
	if filter.MemberID > 0 {
		query = query.Where("member_id = ?", filter.MemberID)
	}
	if filter.ChangeType > 0 {
		query = query.Where("change_type = ?", filter.ChangeType)
	}
	if filter.Start != nil {
		query = query.Where("created_at >= ?", *filter.Start)
	}
	if filter.End != nil {
		query = query.Where("created_at <= ?", *filter.End)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.BarberBalanceLedger
	if err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	accountIDs := make([]uint, 0, len(list))
	for _, l := range list {
		accountIDs = append(accountIDs, l.AccountID)
	}
	display := accountCards(accountIDs)
	items := make([]BalanceLedgerListItem, 0, len(list))
	for _, l := range list {
		d := display[l.AccountID]
		items = append(items, BalanceLedgerListItem{
			BarberBalanceLedger: l,
			AccountTitle:        d.Title,
			AccountPhoneMasked:  d.PhoneMasked,
		})
	}
	return items, total, nil
}

// AdjustBalanceInput 余额手工调整入参。
type AdjustBalanceInput struct {
	AccountID            uint
	PrincipalChangeCents int64 // 本金变动（正增负减）
	GiftChangeCents      int64 // 赠送金变动（正增负减）
	Reason               string
	OperatorID           uint
}

// AdjustBalance 余额手工调整（仅店主，权限由路由 recharges:adjust 控制）。
//
// MUST 填写原因；调整后本金与赠送金余额 MUST NOT 为负；
// MUST 写余额流水（手工调整）与审计日志（操作人、账户、调整前后值、原因）。
// MUST NOT 改动累计充值本金——等级依据是充值本金，手工调整不是充值。
func AdjustBalance(in AdjustBalanceInput) (*models.BarberBalanceLedger, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, errors.New("手工调整必须填写原因")
	}
	if len([]rune(reason)) > 200 {
		return nil, errors.New("调整原因不能超过 200 字")
	}
	if in.PrincipalChangeCents == 0 && in.GiftChangeCents == 0 {
		return nil, errors.New("调整金额不能为 0")
	}

	var ledger models.BarberBalanceLedger
	var before, after map[string]interface{}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var account models.BarberAccount
		if err := tx.First(&account, in.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}

		if account.PrincipalBalanceCents+in.PrincipalChangeCents < 0 ||
			account.GiftBalanceCents+in.GiftChangeCents < 0 {
			return errors.New("调整后余额不能为负")
		}

		before = map[string]interface{}{
			"principal_balance_cents": account.PrincipalBalanceCents,
			"gift_balance_cents":      account.GiftBalanceCents,
		}

		created, err := appendBalanceLedger(tx, &account, 0, models.BalanceChangeManual,
			in.PrincipalChangeCents, in.GiftChangeCents,
			models.LedgerRefTypeNone, "", in.OperatorID, reason, time.Now())
		if err != nil {
			return err
		}
		ledger = *created

		after = map[string]interface{}{
			"principal_balance_cents": account.PrincipalBalanceCents,
			"gift_balance_cents":      account.GiftBalanceCents,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:      models.BarberAuditActionBalanceAdjust,
		TargetType:  models.BarberAuditTargetAccount,
		TargetID:    in.AccountID,
		TargetNo:    ledger.LedgerNo,
		BeforeValue: mustJSON(before),
		AfterValue:  mustJSON(after),
		Reason:      reason,
		OperatorID:  in.OperatorID,
	})

	return &ledger, nil
}

// MarkLedgerNotified 补登记「已当面告知客户」。
//
// 登记 MUST NOT 改变任何余额；MUST 记录登记人与登记时间，并写审计日志。
func MarkLedgerNotified(ledgerID, operatorID uint) error {
	var ledger models.BarberBalanceLedger
	if err := database.DB.First(&ledger, ledgerID).Error; err != nil {
		return errors.New("余额流水不存在")
	}
	if ledger.NotifiedCustomer {
		return nil // 幂等：已登记过不再重复写审计
	}

	now := time.Now()
	if err := database.DB.Model(&ledger).Updates(map[string]interface{}{
		"notified_customer": true,
		"notified_at":       now,
		"notified_by":       operatorID,
	}).Error; err != nil {
		return err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionNotifyCustomer,
		TargetType: models.BarberAuditTargetLedger,
		TargetID:   ledgerID,
		TargetNo:   ledger.LedgerNo,
		Reason:     "余额变动当面告知客户",
		OperatorID: operatorID,
	})
	return nil
}

// ==================== 次卡 ====================

// CreateCardInput 次卡购买入参。
type CreateCardInput struct {
	AccountID  uint
	MemberID   uint // 经办成员（可 0）
	ItemID     uint
	TotalTimes int
	PriceCents int64
	OperatorID uint
}

// CreateCard 购买次卡：绑定一个上架中的服务项目，按次计。
//
// MUST 写一条「次卡购买」余额流水（本金与赠送金变动均为 0），保证资金可追溯；
// MUST NOT 计入储值本金或赠送金余额。
func CreateCard(in CreateCardInput) (*models.BarberCard, error) {
	if in.TotalTimes <= 0 || in.PriceCents < 0 {
		return nil, errors.New("次卡总次数须为正整数且售价不能为负")
	}

	config, err := GetStoreConfig()
	if err != nil {
		return nil, err
	}
	if !config.CardEnabled {
		return nil, errors.New("次卡功能已停用")
	}

	var item models.BarberServiceItem
	if err := database.DB.First(&item, in.ItemID).Error; err != nil {
		return nil, errors.New("服务项目不存在")
	}
	if item.Status != models.ServiceItemStatusOn {
		return nil, errors.New("次卡只能绑定上架中的服务项目")
	}

	var card models.BarberCard
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var account models.BarberAccount
		if err := tx.First(&account, in.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}

		now := time.Now()
		cardNo, err := nextSerialNo(tx, "barber_cards", "card_no", utils.SerialPrefixCard, now)
		if err != nil {
			return err
		}

		card = models.BarberCard{
			CardNo:         cardNo,
			AccountID:      in.AccountID,
			ItemID:         in.ItemID,
			ItemName:       item.Name, // 项目名快照：后续改价改名不影响已有次卡展示
			TotalTimes:     in.TotalTimes,
			RemainingTimes: in.TotalTimes,
			PriceCents:     in.PriceCents,
			Status:         models.CardStatusActive,
			OperatorID:     in.OperatorID,
			PurchasedAt:    now,
		}
		if err := tx.Create(&card).Error; err != nil {
			return err
		}

		// 资金可追溯：写流水但余额变动为 0。
		remark := fmt.Sprintf("次卡购买：%s × %d 次", item.Name, in.TotalTimes)
		_, err = appendBalanceLedger(tx, &account, in.MemberID, models.BalanceChangeCardPurchase,
			0, 0, models.LedgerRefTypeCard, cardNo, in.OperatorID, remark, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &card, nil
}

// CardListFilter 次卡列表筛选。
type CardListFilter struct {
	AccountID uint
	Status    int
}

// CardListItem 次卡列表行：附带账户称呼与脱敏手机号，列表直接展示不必再查账户。
type CardListItem struct {
	models.BarberCard
	AccountTitle       string `json:"account_title"`
	AccountPhoneMasked string `json:"account_phone_masked"`
}

// GetCardList 次卡列表（按账户），展示项目名称、总次数、剩余次数与状态。
//
// scope 由路由上的 middleware.DataScope("cards") 解析后透传；
// Owner 列为 barber_cards.operator_id。
func GetCardList(page, pageSize int, filter CardListFilter, scope *models.DataScope) ([]CardListItem, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberCard{}), scope, ScopeColumns{Owner: "operator_id"})
	if filter.AccountID > 0 {
		query = query.Where("account_id = ?", filter.AccountID)
	}
	if filter.Status > 0 {
		query = query.Where("status = ?", filter.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.BarberCard
	if err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	accountIDs := make([]uint, 0, len(list))
	for _, c := range list {
		accountIDs = append(accountIDs, c.AccountID)
	}
	display := accountCards(accountIDs)
	items := make([]CardListItem, 0, len(list))
	for _, c := range list {
		d := display[c.AccountID]
		items = append(items, CardListItem{
			BarberCard:         c,
			AccountTitle:       d.Title,
			AccountPhoneMasked: d.PhoneMasked,
		})
	}
	return items, total, nil
}

// ==================== 导出 ====================

// VerifyOperatorPassword 二次验证：重新校验当前登录用户的登录密码。
//
// design 第十三节：导出类接口的二次验证 MUST 在同一请求内完成，
// MUST NOT 签发长期有效的验证票据，故本方法每次调用都实打实校验。
func VerifyOperatorPassword(operatorID uint, password string) bool {
	if operatorID == 0 || password == "" {
		return false
	}
	var user models.User
	if err := database.DB.Select("id", "password").First(&user, operatorID).Error; err != nil {
		return false
	}
	return utils.CheckPassword(password, user.Password)
}

// ExportAccountBalance 导出账户储值概览与余额流水明细（CSV）。
//
// MUST 写审计日志（操作人、账户、导出时间、导出范围）。
func ExportAccountBalance(accountID, operatorID uint) ([]byte, string, error) {
	var account models.BarberAccount
	if err := database.DB.First(&account, accountID).Error; err != nil {
		return nil, "", errors.New("账户不存在")
	}

	var ledgers []models.BarberBalanceLedger
	if err := database.DB.Where("account_id = ?", accountID).
		Order("id ASC").Find(&ledgers).Error; err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	// UTF-8 BOM：让 Excel 直接打开不乱码。
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(&buf)

	_ = writer.Write([]string{"账户储值概览"})
	_ = writer.Write([]string{"手机号", "账户称呼", "本金余额(元)", "赠送金余额(元)", "积分余额", "会员等级"})
	_ = writer.Write([]string{
		utils.MaskPhone(account.Phone),
		account.Title,
		utils.CentsToYuanString(account.PrincipalBalanceCents),
		utils.CentsToYuanString(account.GiftBalanceCents),
		strconv.Itoa(account.PointsBalance),
		strconv.Itoa(account.Level),
	})
	_ = writer.Write([]string{})
	_ = writer.Write([]string{"余额流水明细"})
	_ = writer.Write([]string{"流水号", "时间", "变动类型", "本金变动(元)", "赠送金变动(元)", "变动后本金(元)", "变动后赠送金(元)", "关联单号", "备注", "已告知客户"})

	for _, l := range ledgers {
		_ = writer.Write([]string{
			l.LedgerNo,
			l.CreatedAt.Format("2006-01-02 15:04:05"),
			strconv.Itoa(l.ChangeType),
			utils.CentsToYuanString(l.PrincipalChangeCents),
			utils.CentsToYuanString(l.GiftChangeCents),
			utils.CentsToYuanString(l.PrincipalAfterCents),
			utils.CentsToYuanString(l.GiftAfterCents),
			l.RefNo,
			l.Remark,
			boolText(l.NotifiedCustomer),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionExport,
		TargetType: models.BarberAuditTargetAccount,
		TargetID:   accountID,
		AfterValue: mustJSON(map[string]interface{}{
			"scope":       "账户储值概览 + 余额流水明细",
			"ledger_rows": len(ledgers),
		}),
		Reason:     "储值余额与流水导出",
		OperatorID: operatorID,
	})

	filename := fmt.Sprintf("储值余额_%s_%s.csv", utils.MaskPhone(account.Phone), time.Now().Format("20060102150405"))
	return buf.Bytes(), filename, nil
}

// ==================== 内部工具 ====================

// appendBalanceLedger 写一条余额流水并同步更新账户余额（必须在事务内调用）。
//
// 这是余额字段的唯一写入口：保证「余额 = 流水合计」的不变式不被绕过。
func appendBalanceLedger(
	tx *gorm.DB,
	account *models.BarberAccount,
	memberID uint,
	changeType int,
	principalChange, giftChange int64,
	refType int,
	refNo string,
	operatorID uint,
	remark string,
	at time.Time,
	// notified 可选：仅充值场景会把「已当面告知客户」一并留痕到流水，
	// 其余场景（消费/退款/手工/导入）默认 false，由店员事后补登记。
	notified ...bool,
) (*models.BarberBalanceLedger, error) {
	principalAfter := account.PrincipalBalanceCents + principalChange
	giftAfter := account.GiftBalanceCents + giftChange

	ledgerNo, err := nextSerialNo(tx, "barber_balance_ledgers", "ledger_no", utils.SerialPrefixLedger, at)
	if err != nil {
		return nil, err
	}

	isNotified := len(notified) > 0 && notified[0]
	ledger := models.BarberBalanceLedger{
		NotifiedCustomer:     isNotified,
		LedgerNo:             ledgerNo,
		AccountID:            account.ID,
		MemberID:             memberID,
		ChangeType:           changeType,
		PrincipalChangeCents: principalChange,
		GiftChangeCents:      giftChange,
		PrincipalAfterCents:  principalAfter,
		GiftAfterCents:       giftAfter,
		RefType:              refType,
		RefNo:                refNo,
		OperatorID:           operatorID,
		Remark:               remark,
	}
	if err := tx.Create(&ledger).Error; err != nil {
		return nil, err
	}

	if err := tx.Model(&models.BarberAccount{}).Where("id = ?", account.ID).Updates(map[string]interface{}{
		"principal_balance_cents": principalAfter,
		"gift_balance_cents":      giftAfter,
	}).Error; err != nil {
		return nil, err
	}

	// 同步内存态，便于同一事务内后续步骤读取最新余额。
	account.PrincipalBalanceCents = principalAfter
	account.GiftBalanceCents = giftAfter
	return &ledger, nil
}

// nextSerialNo 生成当日递增单据号（事务内调用）。
//
// 取当日该前缀的最大单号并把尾部 6 位序号 +1；唯一索引兜底并发冲突。
func nextSerialNo(tx *gorm.DB, table, column, prefix string, at time.Time) (string, error) {
	pattern := prefix + at.Format("20060102") + "%"

	var maxNo *string
	if err := tx.Table(table).
		Select("MAX("+column+")").
		Where(column+" LIKE ?", pattern).
		Scan(&maxNo).Error; err != nil {
		return "", err
	}

	seq := int64(1)
	if maxNo != nil && len(*maxNo) > len(prefix)+8 {
		if n, err := strconv.ParseInt((*maxNo)[len(prefix)+8:], 10, 64); err == nil {
			seq = n + 1
		}
	}
	return utils.BuildSerialNo(prefix, at, seq), nil
}

// calcMemberLevel 按累计充值本金计算会员等级。
//
// 阈值为 0 表示该等级未启用（避免「阈值 0 = 人人都是黑卡」）。
func calcMemberLevel(totalRechargedCents int64, config *models.BarberStoreConfig) int {
	switch {
	case config.LevelBlackCents > 0 && totalRechargedCents >= config.LevelBlackCents:
		return models.MemberLevelBlack
	case config.LevelGoldCents > 0 && totalRechargedCents >= config.LevelGoldCents:
		return models.MemberLevelGold
	case config.LevelSilverCents > 0 && totalRechargedCents >= config.LevelSilverCents:
		return models.MemberLevelSilver
	default:
		return models.MemberLevelNormal
	}
}

func boolText(b bool) string {
	if b {
		return "是"
	}
	return "否"
}
