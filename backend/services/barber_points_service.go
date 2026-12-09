// 理发店积分流水原语：发放、扣回与订单相关的自动发放。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 核心不变式：账户积分余额 MUST 恒等于该账户全部积分流水之和；
// 积分余额字段 MUST 只能由本文件的 appendPointsLedger 伴随流水更新。
//
// 幂等（design 第七节）：获取类流水 MUST 带 IdempotencyKey，
// 由数据库唯一索引保证同一来源只发一次；手工调整类流水 IdempotencyKey 为空（落 NULL）。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// PointsLedgerInput 积分流水写入入参。
type PointsLedgerInput struct {
	AccountID      uint
	MemberID       uint
	ChangeType     int // 取值见 models.PointsChange*
	Amount         int // 正为获取，负为消耗/扣回
	Source         int // 取值见 models.PointsSource*
	RuleKey        string
	RefNo          string
	IdempotencyKey string // 获取类必填；手工调整留空
	OperatorID     uint
	Remark         string
}

// appendPointsLedger 写一条积分流水并同步更新账户积分余额（必须在事务内调用）。
//
// 这是积分余额字段的唯一写入口。获取类流水在达到积分余额上限时按上限截断
// （多出的部分不发放，MUST NOT 丢弃已发生的消费事实——流水金额记实际发放值）。
func appendPointsLedger(tx *gorm.DB, in PointsLedgerInput) (*models.BarberPointsLedger, error) {
	if in.Amount == 0 {
		return nil, nil
	}

	var account models.BarberAccount
	if err := tx.First(&account, in.AccountID).Error; err != nil {
		return nil, errors.New("账户不存在")
	}

	// 幂等：同一幂等键已有流水则直接返回，不重复发放。
	if in.IdempotencyKey != "" {
		var existing models.BarberPointsLedger
		err := tx.Where("idempotency_key = ?", in.IdempotencyKey).First(&existing).Error
		if err == nil {
			return &existing, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	amount := in.Amount
	if amount > 0 {
		config, err := GetStoreConfig()
		if err != nil {
			return nil, err
		}
		// spec 明确：发放后余额将超过上限时 MUST 拒绝该笔发放（不是截断）。
		if account.PointsBalance+amount > config.PointsBalanceCap {
			return nil, fmt.Errorf("账户积分余额将超过上限 %d", config.PointsBalanceCap)
		}
	}

	balanceAfter := account.PointsBalance + amount

	ledgerNo, err := nextSerialNo(tx, "barber_points_ledgers", "ledger_no", utils.SerialPrefixPointsFlow, time.Now())
	if err != nil {
		return nil, err
	}

	ledger := models.BarberPointsLedger{
		LedgerNo:       ledgerNo,
		AccountID:      in.AccountID,
		MemberID:       in.MemberID,
		ChangeType:     in.ChangeType,
		Amount:         amount,
		BalanceAfter:   balanceAfter,
		Source:         in.Source,
		RuleKey:        in.RuleKey,
		RefNo:          in.RefNo,
		IdempotencyKey: in.IdempotencyKey,
		OperatorID:     in.OperatorID,
		Remark:         in.Remark,
	}
	if err := tx.Create(&ledger).Error; err != nil {
		return nil, err
	}

	if err := tx.Model(&models.BarberAccount{}).Where("id = ?", account.ID).
		Update("points_balance", balanceAfter).Error; err != nil {
		return nil, err
	}
	return &ledger, nil
}

// buildPointsIdempotencyKey 生成获取类积分的幂等键（design 第七节）。
//
// 组成：来源类型 + 来源单号 + 规则键 + 触发成员。同一订单的同一规则对同一成员
// 只发一次，重试支付或重复调用都不会重复发积分。
func buildPointsIdempotencyKey(source int, refNo, ruleKey string, memberID uint) string {
	return fmt.Sprintf("%d|%s|%s|%d", source, refNo, ruleKey, memberID)
}

// awardOrderPoints 订单支付成功后按规则发放积分（事务内调用）。
//
// 规则：consume（消费获取，按实收金额与每元积分值计算）与 first_visit（首次到店奖励）。
// birthday / invite / activity 规则本次 MUST NOT 自动触发（无调度支撑）。
// 返回本单实际发放的积分总数，写入订单的 PointsEarned。
func awardOrderPoints(tx *gorm.DB, order *models.BarberOrder, memberVisitCount int, operatorID uint) (int, error) {
	// 已退款回滚过的订单 MUST NOT 再发放（spec：退款后重新支付不重复发放）。
	var rollbackCount int64
	if err := tx.Model(&models.BarberPointsLedger{}).
		Where("ref_no = ? AND source = ?", order.OrderNo, models.PointsSourceRefundRollback).
		Count(&rollbackCount).Error; err != nil {
		return 0, err
	}
	if rollbackCount > 0 {
		return 0, errors.New("该订单积分已发放过")
	}

	total := 0

	// 消费获取：每 1 元获得 PointsValue 积分，向下取整。
	consumeRule, err := GetPointsRule(models.PointsRuleKeyConsume)
	if err != nil {
		return 0, err
	}
	if consumeRule != nil && consumeRule.Enabled && consumeRule.PointsValue > 0 {
		points := int(order.PaidCents/100) * consumeRule.PointsValue
		if points > 0 {
			ledger, err := appendPointsLedger(tx, PointsLedgerInput{
				AccountID:      order.AccountID,
				MemberID:       order.MemberID,
				ChangeType:     models.PointsChangeEarn,
				Amount:         points,
				Source:         models.PointsSourceConsume,
				RuleKey:        models.PointsRuleKeyConsume,
				RefNo:          order.OrderNo,
				IdempotencyKey: buildPointsIdempotencyKey(models.PointsSourceConsume, order.OrderNo, models.PointsRuleKeyConsume, order.MemberID),
				OperatorID:     operatorID,
				Remark:         "消费获取",
			})
			if err != nil {
				return 0, err
			}
			if ledger != nil {
				total += ledger.Amount
			}
		}
	}

	// 首次到店奖励：仅当成员此前到店次数为 0 时发放。
	firstRule, err := GetPointsRule(models.PointsRuleKeyFirstVisit)
	if err != nil {
		return 0, err
	}
	if firstRule != nil && firstRule.Enabled && firstRule.PointsValue > 0 && memberVisitCount == 0 {
		ledger, err := appendPointsLedger(tx, PointsLedgerInput{
			AccountID:      order.AccountID,
			MemberID:       order.MemberID,
			ChangeType:     models.PointsChangeEarn,
			Amount:         firstRule.PointsValue,
			Source:         models.PointsSourceFirstVisit,
			RuleKey:        models.PointsRuleKeyFirstVisit,
			RefNo:          order.OrderNo,
			IdempotencyKey: buildPointsIdempotencyKey(models.PointsSourceFirstVisit, order.OrderNo, models.PointsRuleKeyFirstVisit, order.MemberID),
			OperatorID:     operatorID,
			Remark:         "首次到店奖励",
		})
		if err != nil {
			return 0, err
		}
		if ledger != nil {
			total += ledger.Amount
		}
	}

	return total, nil
}

// revokeOrderPoints 整单退款时按该订单发放的积分全额扣回（事务内调用）。
//
// 全额扣回是用户已拍板的口径：不做按比例、不看积分是否已被消耗，
// 余额允许为负（退款是客户权利，MUST NOT 因积分已花掉而拒绝退款）。
func revokeOrderPoints(tx *gorm.DB, order *models.BarberOrder, operatorID uint) error {
	if order.PointsEarned <= 0 {
		return nil
	}

	// 幂等：同一订单只回滚一次。
	key := buildPointsIdempotencyKey(models.PointsSourceRefundRollback, order.OrderNo, "refund", order.MemberID)
	var existing models.BarberPointsLedger
	err := tx.Where("idempotency_key = ?", key).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	_, err = appendPointsLedger(tx, PointsLedgerInput{
		AccountID:      order.AccountID,
		MemberID:       order.MemberID,
		ChangeType:     models.PointsChangeRollback,
		Amount:         -order.PointsEarned,
		Source:         models.PointsSourceRefundRollback,
		RuleKey:        "refund",
		RefNo:          order.OrderNo,
		IdempotencyKey: key,
		OperatorID:     operatorID,
		Remark:         "整单退款扣回积分",
	})
	return err
}

// revokeOrderPointsPartial 部分退款按比例扣回积分（事务内调用）。
//
// 幂等键与整单退款区分（ruleKey = partial-refund）：一张订单只允许一次部分退款，
// 故同一订单重复调用不会重复扣回。amount 由调用方按「退款金额 ÷ 实收」比例算好。
func revokeOrderPointsPartial(tx *gorm.DB, order *models.BarberOrder, amount int, operatorID uint) error {
	if amount <= 0 {
		return nil
	}

	key := buildPointsIdempotencyKey(models.PointsSourceRefundRollback, order.OrderNo, "partial-refund", order.MemberID)
	var existing models.BarberPointsLedger
	err := tx.Where("idempotency_key = ?", key).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	_, err = appendPointsLedger(tx, PointsLedgerInput{
		AccountID:      order.AccountID,
		MemberID:       order.MemberID,
		ChangeType:     models.PointsChangeRollback,
		Amount:         -amount,
		Source:         models.PointsSourceRefundRollback,
		RuleKey:        "partial-refund",
		RefNo:          order.OrderNo,
		IdempotencyKey: key,
		OperatorID:     operatorID,
		Remark:         "部分退款按比例扣回积分",
	})
	return err
}

// ==================== 查询 ====================

// PointsLedgerFilter 积分流水筛选。
type PointsLedgerFilter struct {
	AccountID  uint
	MemberID   uint
	ChangeType int
	Source     int
	Start      *time.Time
	End        *time.Time
}

// PointsLedgerListItem 积分流水行：附带账户称呼与脱敏手机号。
type PointsLedgerListItem struct {
	models.BarberPointsLedger
	AccountTitle       string `json:"account_title"`
	AccountPhoneMasked string `json:"account_phone_masked"`
	// MemberName 消费成员姓名：积分流水也可能按人查，不该让店员对着成员 id 猜是谁
	MemberName string `json:"member_name"`
}

// GetPointsLedgerList 积分流水查询（按账户、成员、时间区间，时间倒序）。
//
// scope 由路由上的 middleware.DataScope("points_ledgers") 解析后透传；
// Owner 列为 barber_points_ledgers.operator_id。
func GetPointsLedgerList(page, pageSize int, filter PointsLedgerFilter, scope *models.DataScope) ([]PointsLedgerListItem, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberPointsLedger{}), scope, ScopeColumns{Owner: "operator_id"})

	if filter.AccountID > 0 {
		query = query.Where("account_id = ?", filter.AccountID)
	}
	if filter.MemberID > 0 {
		query = query.Where("member_id = ?", filter.MemberID)
	}
	if filter.ChangeType > 0 {
		query = query.Where("change_type = ?", filter.ChangeType)
	}
	if filter.Source > 0 {
		query = query.Where("source = ?", filter.Source)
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
	var list []models.BarberPointsLedger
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
	memberIDs := make([]uint, 0, len(list))
	for _, l := range list {
		memberIDs = append(memberIDs, l.MemberID)
	}
	memberNames := lookupMemberNames(memberIDs)
	items := make([]PointsLedgerListItem, 0, len(list))
	for _, l := range list {
		d := display[l.AccountID]
		items = append(items, PointsLedgerListItem{
			BarberPointsLedger: l,
			AccountTitle:       d.Title,
			AccountPhoneMasked: d.PhoneMasked,
			MemberName:         memberNames[l.MemberID],
		})
	}
	return items, total, nil
}

// ErrPointsLedgerNotFound 积分流水不存在（controller 转业务码 404）。
var ErrPointsLedgerNotFound = errors.New("积分流水不存在")

// GetPointsLedger 按 id 查询单条积分流水。
func GetPointsLedger(id uint) (*models.BarberPointsLedger, error) {
	var ledger models.BarberPointsLedger
	if err := database.DB.First(&ledger, id).Error; err != nil {
		return nil, ErrPointsLedgerNotFound
	}
	return &ledger, nil
}

// ==================== 手工调整 ====================

// AdjustPointsInput 积分手工调整入参。
type AdjustPointsInput struct {
	AccountID  uint
	Amount     int // 正增负减
	Reason     string
	OperatorID uint
}

// AdjustPoints 积分手工调整（仅店主，权限由路由 points_ledgers:adjust 控制）。
//
// MUST 填写原因；调整后余额 MUST NOT 为负；MUST 写积分流水（手工调整/手工）与审计日志。
// IdempotencyKey 留空（落 NULL），故可对同一账户多次手工调整。
func AdjustPoints(in AdjustPointsInput) (*models.BarberPointsLedger, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, errors.New("手工调整必须填写原因")
	}
	if len([]rune(reason)) > 200 {
		return nil, errors.New("调整原因不能超过 200 字")
	}
	if in.Amount == 0 {
		return nil, errors.New("调整数量不能为 0")
	}

	var account models.BarberAccount
	if err := database.DB.First(&account, in.AccountID).Error; err != nil {
		return nil, errors.New("账户不存在")
	}
	if account.PointsBalance+in.Amount < 0 {
		return nil, errors.New("调整后积分余额不能为负")
	}

	before := map[string]interface{}{"points_balance": account.PointsBalance}

	var ledger *models.BarberPointsLedger
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		created, err := appendPointsLedger(tx, PointsLedgerInput{
			AccountID:  in.AccountID,
			ChangeType: models.PointsChangeManual,
			Amount:     in.Amount,
			Source:     models.PointsSourceManual,
			OperatorID: in.OperatorID,
			Remark:     reason,
		})
		if err != nil {
			return err
		}
		ledger = created
		return nil
	})
	if err != nil {
		return nil, err
	}

	var after models.BarberAccount
	database.DB.First(&after, in.AccountID)

	WriteBarberAuditLog(BarberAuditInput{
		Action:      models.BarberAuditActionPointsAdjust,
		TargetType:  models.BarberAuditTargetAccount,
		TargetID:    in.AccountID,
		TargetNo:    ledger.LedgerNo,
		BeforeValue: mustJSON(before),
		AfterValue:  mustJSON(map[string]interface{}{"points_balance": after.PointsBalance}),
		Reason:      reason,
		OperatorID:  in.OperatorID,
	})

	return ledger, nil
}

// ==================== 一致性校验 ====================

// PointsMismatch 积分不一致项。
type PointsMismatch struct {
	AccountID uint `json:"account_id"`
	Balance   int  `json:"balance"`    // 账户当前积分余额
	LedgerSum int  `json:"ledger_sum"` // 全部积分流水合计
}

// PointsVerifyResult 积分一致性校验结果。
type PointsVerifyResult struct {
	CheckedAccounts int              `json:"checked_accounts"`
	Mismatched      []PointsMismatch `json:"mismatched"`
}

// VerifyPointsConsistency 校验全部账户的积分余额是否等于流水合计。
//
// 由店主手动触发（权限码 points_ledgers:verify）；定时调度本次不实现。
func VerifyPointsConsistency() (*PointsVerifyResult, error) {
	var accounts []models.BarberAccount
	if err := database.DB.Order("id ASC").Find(&accounts).Error; err != nil {
		return nil, err
	}

	result := &PointsVerifyResult{CheckedAccounts: len(accounts), Mismatched: []PointsMismatch{}}
	for _, acc := range accounts {
		var sum int
		if err := database.DB.Model(&models.BarberPointsLedger{}).
			Where("account_id = ?", acc.ID).
			Select("COALESCE(SUM(amount), 0)").
			Scan(&sum).Error; err != nil {
			return nil, err
		}
		if sum != acc.PointsBalance {
			result.Mismatched = append(result.Mismatched, PointsMismatch{
				AccountID: acc.ID,
				Balance:   acc.PointsBalance,
				LedgerSum: sum,
			})
		}
	}
	return result, nil
}

// ==================== 编译期引用 ====================

// 编译期断言：database 包在本文件被引用（避免误删 import）。
var _ = database.DB
