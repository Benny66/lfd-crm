// 理发店订单与结算业务逻辑。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束：
//   - 支付方式由店员手工登记，系统 MUST NOT 对接任何支付通道（PRD 2.4）；
//   - 订单归属成员，储值扣减与积分发放落账户层；
//   - 支付与退款 MUST 在单事务内完成，任一步失败全部回滚。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// ErrOrderNotFound 订单不存在（controller 据此转业务码 404）。
var ErrOrderNotFound = errors.New("订单不存在")

// ErrMemberNotFound 成员不存在（controller 据此转业务码 404）。
var ErrMemberNotFound = errors.New("成员不存在")

// ==================== 开单 ====================

// OrderItemInput 订单明细入参。
type OrderItemInput struct {
	ItemID        uint
	Qty           int
	DiscountCents int64 // 该行折扣（分）
}

// CreateOrderInput 开单入参。
type CreateOrderInput struct {
	MemberID      uint
	StylistID     uint
	OrderSource   int
	Items         []OrderItemInput
	DiscountCents int64 // 订单级折扣（分）
	Remark        string
	OperatorID    uint
}

// CreateOrder 开单：校验明细、计算应收、生成订单号，落「待支付」订单。
//
// 支付在 PayOrder 中完成；需要「开单即结算」的原子语义时用 CreateOrderAndPay。
func CreateOrder(in CreateOrderInput) (*models.BarberOrder, error) {
	var order models.BarberOrder
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		created, err := createOrderTx(tx, in)
		if err != nil {
			return err
		}
		order = *created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// CreateOrderAndPay 开单并立即支付，全程单事务。
//
// spec 要求：支付拆分校验失败时 MUST NOT 产生订单与任何余额变动，
// 故开单与支付 MUST 在同一事务内，任一步失败全部回滚。
func CreateOrderAndPay(in CreateOrderInput, payments []PaymentInput) (*models.BarberOrder, error) {
	var order models.BarberOrder
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		created, err := createOrderTx(tx, in)
		if err != nil {
			return err
		}
		paid := *created
		if err := payOrderTx(tx, created.ID, payments, in.OperatorID, &paid); err != nil {
			return err
		}
		order = paid
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// createOrderTx 开单的事务内实现。
func createOrderTx(tx *gorm.DB, in CreateOrderInput) (*models.BarberOrder, error) {
	if len(in.Items) == 0 {
		return nil, errors.New("订单至少需要一个服务项目")
	}

	var member models.BarberMember
	if err := tx.First(&member, in.MemberID).Error; err != nil {
		return nil, ErrMemberNotFound
	}

	// 发型师必填（PRD 3.4.1：业绩归属）：MUST 指向启用状态的员工。
	if in.StylistID == 0 {
		return nil, errors.New("必须选择发型师")
	}
	var stylist models.User
	if err := tx.Select("id", "status").First(&stylist, in.StylistID).Error; err != nil {
		return nil, errors.New("发型师不存在或已停用")
	}
	if stylist.Status != 1 {
		return nil, errors.New("发型师不存在或已停用")
	}

	if in.OrderSource != 0 &&
		in.OrderSource != models.OrderSourceWalkIn &&
		in.OrderSource != models.OrderSourceAppointment &&
		in.OrderSource != models.OrderSourceStaffProxy {
		return nil, errors.New("订单来源取值非法")
	}

	items, receivable, lineDiscount, err := buildOrderItems(tx, in.Items)
	if err != nil {
		return nil, err
	}

	totalDiscount := lineDiscount + in.DiscountCents
	if totalDiscount < 0 {
		return nil, errors.New("折扣金额不能为负")
	}
	if totalDiscount > receivable {
		return nil, errors.New("折扣金额不能大于应收金额")
	}

	now := time.Now()
	orderNo, err := nextSerialNo(tx, "barber_orders", "order_no", utils.SerialPrefixOrder, now)
	if err != nil {
		return nil, err
	}

	source := in.OrderSource
	if source == 0 {
		source = models.OrderSourceWalkIn
	}
	order := models.BarberOrder{
		OrderNo:         orderNo,
		MemberID:        member.ID,
		AccountID:       member.AccountID,
		StylistID:       in.StylistID,
		OrderSource:     source,
		ReceivableCents: receivable,
		DiscountCents:   totalDiscount,
		PaidCents:       receivable - totalDiscount,
		Status:          models.OrderStatusPending,
		OperatorID:      in.OperatorID,
		Remark:          strings.TrimSpace(in.Remark),
	}
	if err := tx.Create(&order).Error; err != nil {
		return nil, err
	}

	for i := range items {
		items[i].OrderID = order.ID
		if err := tx.Create(&items[i]).Error; err != nil {
			return nil, err
		}
	}
	return &order, nil
}

// buildOrderItems 校验明细并计算应收与行折扣合计。
//
// 项目必须存在且上架：下架项目 MUST NOT 出现在新开订单中（历史订单不受影响，
// 因为明细冗余了项目名与单价快照）。
func buildOrderItems(tx *gorm.DB, inputs []OrderItemInput) ([]models.BarberOrderItem, int64, int64, error) {
	items := make([]models.BarberOrderItem, 0, len(inputs))
	var receivable, lineDiscount int64

	for _, in := range inputs {
		if in.Qty <= 0 {
			return nil, 0, 0, errors.New("项目数量必须为正整数")
		}
		if in.DiscountCents < 0 {
			return nil, 0, 0, errors.New("折扣金额不能为负")
		}

		var item models.BarberServiceItem
		if err := tx.First(&item, in.ItemID).Error; err != nil {
			return nil, 0, 0, errors.New("服务项目不存在")
		}
		if item.Status != models.ServiceItemStatusOn {
			return nil, 0, 0, errors.New("服务项目已下架，不能开单")
		}

		gross := item.PriceCents * int64(in.Qty)
		if in.DiscountCents > gross {
			return nil, 0, 0, errors.New("折扣金额不能大于该行金额")
		}
		subtotal := gross - in.DiscountCents

		items = append(items, models.BarberOrderItem{
			ItemID:         item.ID,
			ItemName:       item.Name, // 快照：后续改名改价不影响历史订单
			Qty:            in.Qty,
			UnitPriceCents: item.PriceCents,
			DiscountCents:  in.DiscountCents,
			SubtotalCents:  subtotal,
		})
		receivable += gross
		lineDiscount += in.DiscountCents
	}
	return items, receivable, lineDiscount, nil
}

// ==================== 支付 ====================

// PaymentInput 支付方式拆分入参。
type PaymentInput struct {
	Method      int   // 取值见 models.PayMethod*
	AmountCents int64 // 该方式金额；次卡支付由系统按明细计算，此处忽略
	CardID      uint  // 次卡支付时必填
	CardTimes   int   // 次卡支付时必填（须等于所匹配明细的数量）
}

// PayOrder 支付订单：组合支付拆分校验、储值按配置顺序扣减、次卡扣次、
// 积分发放、成员统计更新，全部在单事务内完成。
func PayOrder(orderID uint, payments []PaymentInput, operatorID uint) (*models.BarberOrder, error) {
	var order models.BarberOrder
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		return payOrderTx(tx, orderID, payments, operatorID, &order)
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// payOrderTx 支付的事务内实现；成功时把最新订单状态写入 out。
func payOrderTx(tx *gorm.DB, orderID uint, payments []PaymentInput, operatorID uint, out *models.BarberOrder) error {
	if len(payments) == 0 {
		return errors.New("请至少登记一种支付方式")
	}

	config, err := GetStoreConfig()
	if err != nil {
		return err
	}

	var order models.BarberOrder
	if err := tx.First(&order, orderID).Error; err != nil {
		return ErrOrderNotFound
	}
	{
		if order.Status == models.OrderStatusPaid {
			return errors.New("该订单已支付")
		}
		if order.Status != models.OrderStatusPending {
			return errors.New("该订单状态不允许支付")
		}

		var member models.BarberMember
		if err := tx.First(&member, order.MemberID).Error; err != nil {
			return ErrMemberNotFound
		}

		var items []models.BarberOrderItem
		if err := tx.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
			return err
		}

		// ---------- 校验拆分 ----------
		var storedValueCents int64 // 储值支付总额（本金 + 赠送金，由系统按顺序拆）
		var otherCents int64       // 现金/微信/支付宝合计
		var cardPayments []PaymentInput
		for _, p := range payments {
			switch p.Method {
			case models.PayMethodCash, models.PayMethodWechat, models.PayMethodAlipay:
				if p.AmountCents < 0 {
					return errors.New("支付金额不能为负")
				}
				otherCents += p.AmountCents
			case models.PayMethodPrincipal:
				if p.AmountCents < 0 {
					return errors.New("支付金额不能为负")
				}
				storedValueCents += p.AmountCents
			case models.PayMethodGift:
				// 赠送金扣减顺序由门店配置决定，MUST NOT 由客户端指定，否则配置形同虚设。
				return errors.New("储值支付请只登记一笔，由系统按门店配置顺序拆分")
			case models.PayMethodCard:
				if p.CardID == 0 || p.CardTimes <= 0 {
					return errors.New("次卡支付必须指定次卡与扣减次数")
				}
				cardPayments = append(cardPayments, p)
			default:
				return errors.New("不支持的支付方式")
			}
		}

		// ---------- 次卡：项目匹配、次数校验、金额按明细计算 ----------
		cardAmountTotal, cardRows, err := validateCardPayments(tx, order, items, cardPayments, operatorID)
		if err != nil {
			return err
		}

		// ---------- 拆分合计校验 ----------
		total := otherCents + storedValueCents + cardAmountTotal
		if total != order.PaidCents {
			return errors.New("支付金额合计 " + utils.CentsToYuanString(total) +
				" 元与应收 " + utils.CentsToYuanString(order.PaidCents) + " 元不一致")
		}

		// ---------- 储值扣减（按配置顺序） ----------
		var account models.BarberAccount
		if err := tx.First(&account, order.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}
		if storedValueCents > 0 {
			available := account.PrincipalBalanceCents + account.GiftBalanceCents
			if storedValueCents > available {
				return errors.New("储值余额不足，差额 " + utils.CentsToYuanString(storedValueCents-available) + " 元")
			}
		}

		paymentRows := make([]models.BarberOrderPayment, 0, len(payments)+1)
		// 储值支付（method=4）在这里只登记「储值类总额」，具体拆成本金/赠送金两行
		// 由下方按门店扣减顺序写入；若此处也落一行 method=4，会与拆分后的赠送金行
		// 重复计入，导致「各支付方式金额合计」大于实收（统计报表与对账都会失真）。
		for _, p := range payments {
			if p.Method == models.PayMethodCash || p.Method == models.PayMethodWechat ||
				p.Method == models.PayMethodAlipay {
				paymentRows = append(paymentRows, models.BarberOrderPayment{
					OrderID: order.ID, Method: p.Method, AmountCents: p.AmountCents,
				})
			}
		}
		for _, row := range cardRows {
			paymentRows = append(paymentRows, row)
		}

		if storedValueCents > 0 {
			var giftPart, principalPart int64
			if config.DeductionOrder == models.DeductionOrderPrincipalFirst {
				principalPart = minInt64(storedValueCents, account.PrincipalBalanceCents)
				giftPart = storedValueCents - principalPart
			} else {
				giftPart = minInt64(storedValueCents, account.GiftBalanceCents)
				principalPart = storedValueCents - giftPart
			}

			if giftPart > 0 {
				if _, err := appendBalanceLedger(tx, &account, order.MemberID, models.BalanceChangeConsume,
					0, -giftPart, models.LedgerRefTypeOrder, order.OrderNo, operatorID,
					"储值消费（赠送金）", time.Now()); err != nil {
					return err
				}
				paymentRows = append(paymentRows, models.BarberOrderPayment{
					OrderID: order.ID, Method: models.PayMethodGift, AmountCents: giftPart,
				})
			}
			if principalPart > 0 {
				if _, err := appendBalanceLedger(tx, &account, order.MemberID, models.BalanceChangeConsume,
					-principalPart, 0, models.LedgerRefTypeOrder, order.OrderNo, operatorID,
					"储值消费（本金）", time.Now()); err != nil {
					return err
				}
				paymentRows = append(paymentRows, models.BarberOrderPayment{
					OrderID: order.ID, Method: models.PayMethodPrincipal, AmountCents: principalPart,
				})
			}
		}

		for i := range paymentRows {
			if err := tx.Create(&paymentRows[i]).Error; err != nil {
				return err
			}
		}

		// ---------- 积分发放 ----------
		pointsEarned, err := awardOrderPoints(tx, &order, member.VisitCount, operatorID)
		if err != nil {
			return err
		}

		// ---------- 成员统计 ----------
		now := time.Now()
		if err := tx.Model(&models.BarberMember{}).Where("id = ?", member.ID).Updates(map[string]interface{}{
			"total_spent_cents": member.TotalSpentCents + order.PaidCents,
			"visit_count":       member.VisitCount + 1,
			"last_visit_at":     now,
		}).Error; err != nil {
			return err
		}

		// ---------- 订单状态 ----------
		if err := tx.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"status":        models.OrderStatusPaid,
			"paid_at":       now,
			"points_earned": pointsEarned,
		}).Error; err != nil {
			return err
		}
		order.Status = models.OrderStatusPaid
		order.PaidAt = &now
		order.PointsEarned = pointsEarned
		*out = order
		return nil
	}
}

// validateCardPayments 校验次卡支付并扣次，返回次卡抵扣金额与待写入的支付行。
//
// 校验顺序（对齐 spec 场景）：次卡归属 → 绑定项目是否在明细中 → 剩余次数是否足够
// → 扣减次数是否等于所匹配明细的数量（整行核销，避免按比例拆分的金额误差）。
func validateCardPayments(
	tx *gorm.DB,
	order models.BarberOrder,
	items []models.BarberOrderItem,
	cardPayments []PaymentInput,
	operatorID uint,
) (int64, []models.BarberOrderPayment, error) {
	var total int64
	rows := make([]models.BarberOrderPayment, 0, len(cardPayments))
	coveredItemIDs := make(map[uint]bool)

	for _, p := range cardPayments {
		var card models.BarberCard
		if err := tx.First(&card, p.CardID).Error; err != nil {
			return 0, nil, errors.New("次卡不存在")
		}
		if card.AccountID != order.AccountID {
			return 0, nil, errors.New("次卡不属于该账户")
		}
		if card.Status != models.CardStatusActive {
			return 0, nil, errors.New("次卡剩余次数不足")
		}

		var matched *models.BarberOrderItem
		for i := range items {
			if items[i].ItemID == card.ItemID {
				matched = &items[i]
				break
			}
		}
		if matched == nil {
			return 0, nil, errors.New("次卡与订单项目不匹配")
		}
		if coveredItemIDs[card.ItemID] {
			return 0, nil, errors.New("次卡与订单项目不匹配")
		}
		if card.RemainingTimes < p.CardTimes {
			return 0, nil, errors.New("次卡剩余次数不足")
		}
		if matched.Qty != p.CardTimes {
			// 整行核销：避免「部分次数用卡」带来的金额拆分误差。
			return 0, nil, errors.New("次卡与订单项目不匹配")
		}
		coveredItemIDs[card.ItemID] = true

		remaining := card.RemainingTimes - p.CardTimes
		status := models.CardStatusActive
		if remaining == 0 {
			status = models.CardStatusUsedUp
		}
		if err := tx.Model(&models.BarberCard{}).Where("id = ?", card.ID).Updates(map[string]interface{}{
			"remaining_times": remaining,
			"status":          status,
		}).Error; err != nil {
			return 0, nil, err
		}
		if err := tx.Create(&models.BarberCardUsage{
			CardID:     card.ID,
			OrderID:    order.ID,
			MemberID:   order.MemberID,
			UsedTimes:  p.CardTimes,
			OperatorID: operatorID,
			UsedAt:     time.Now(),
		}).Error; err != nil {
			return 0, nil, err
		}

		total += matched.SubtotalCents
		rows = append(rows, models.BarberOrderPayment{
			OrderID:     order.ID,
			Method:      models.PayMethodCard,
			AmountCents: matched.SubtotalCents,
			CardID:      card.ID,
			CardTimes:   p.CardTimes,
		})
	}
	return total, rows, nil
}

// ==================== 修改 ====================

// UpdateOrderInput 订单修改入参。指针表示「未传则不改」。
type UpdateOrderInput struct {
	Remark        *string
	Items         []OrderItemInput // 非空表示试图修改明细
	DiscountCents *int64
}

// UpdateOrder 修改订单。
//
// 待支付订单可改明细与折扣（重算应收），已支付订单 MUST 只允许改备注。
func UpdateOrder(id uint, in UpdateOrderInput) error {
	var order models.BarberOrder
	if err := database.DB.First(&order, id).Error; err != nil {
		return ErrOrderNotFound
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		return applyOrderUpdateTx(tx, order, in)
	})
}

// applyOrderUpdateTx 订单修改的事务内实现，供「订单修改接口」与「一次消费保存」共用。
//
// 共用是刻意的：两处入口若各写一份，迟早出现「PC 能改、H5 不让改」的口径漂移。
// 规则只有一条分界——待支付可改项目/数量/折扣并重算应收，已支付一律锁死，只留备注。
func applyOrderUpdateTx(tx *gorm.DB, order models.BarberOrder, in UpdateOrderInput) error {
	wantsAmountChange := len(in.Items) > 0 || in.DiscountCents != nil
	if order.Status != models.OrderStatusPending && wantsAmountChange {
		return errors.New("已支付订单不允许修改金额与项目")
	}

	updates := make(map[string]interface{}, 4)
	if wantsAmountChange {
		items, receivable, lineDiscount, err := buildOrderItems(tx, in.Items)
		if err != nil {
			return err
		}
		totalDiscount := lineDiscount
		if in.DiscountCents != nil {
			totalDiscount += *in.DiscountCents
		}
		if totalDiscount < 0 || totalDiscount > receivable {
			return errors.New("折扣金额不能大于应收金额")
		}
		if err := tx.Where("order_id = ?", order.ID).Delete(&models.BarberOrderItem{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].OrderID = order.ID
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		updates["receivable_cents"] = receivable
		updates["discount_cents"] = totalDiscount
		updates["paid_cents"] = receivable - totalDiscount
	}

	if in.Remark != nil {
		if len([]rune(*in.Remark)) > 500 {
			return errors.New("备注不能超过 500 字")
		}
		updates["remark"] = strings.TrimSpace(*in.Remark)
	}

	if len(updates) == 0 {
		return nil
	}
	return tx.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Updates(updates).Error
}

// ==================== 退款 ====================

// RefundOrder 整单退款：回滚储值、次卡次数、积分与成员统计，单事务，必填原因，写审计。
//
// 部分退款 MUST NOT 在本次实现。
func RefundOrder(orderID uint, reason string, operatorID uint) (*models.BarberOrder, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("退款必须填写原因")
	}
	if len([]rune(reason)) > 200 {
		return nil, errors.New("退款原因不能超过 200 字")
	}

	var order models.BarberOrder
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&order, orderID).Error; err != nil {
			return ErrOrderNotFound
		}
		if order.Status == models.OrderStatusRefunded {
			return errors.New("该订单已退款")
		}
		if order.Status == models.OrderStatusPartialRefund {
			return errors.New("该订单已部分退款，不可整单退款")
		}
		if order.Status != models.OrderStatusPaid {
			return errors.New("只有已支付订单可以退款")
		}

		var member models.BarberMember
		if err := tx.First(&member, order.MemberID).Error; err != nil {
			return ErrMemberNotFound
		}

		var payments []models.BarberOrderPayment
		if err := tx.Where("order_id = ?", order.ID).Find(&payments).Error; err != nil {
			return err
		}

		var account models.BarberAccount
		if err := tx.First(&account, order.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}

		// 储值退款 MUST 原路退回：消费时系统按门店配置把一笔储值支付拆成「赠送金 + 本金」
		// 各写一条流水（design 第十八节），而支付行只登记一笔 method=4。
		// 若退款按支付行全额退本金，客户用赠送金消费后会把赠送金「换成」本金，资产凭空增值。
		// 因此退回金额从该订单的消费流水还原。
		var consumeLedgers []models.BarberBalanceLedger
		if err := tx.Where("ref_type = ? AND ref_no = ? AND change_type = ?",
			models.LedgerRefTypeOrder, order.OrderNo, models.BalanceChangeConsume).
			Find(&consumeLedgers).Error; err != nil {
			return err
		}
		var consumedPrincipal, consumedGift int64
		for _, l := range consumeLedgers {
			consumedPrincipal -= l.PrincipalChangeCents // 消费流水金额为负
			consumedGift -= l.GiftChangeCents
		}

		// 按原支付方式拆分退回。
		//
		// 储值支付在落库时已拆成本金行（method=4）与赠送金行（method=5）两行，
		// 故这里 MUST 先按订单汇总全部储值行金额，再与消费流水对齐；只取第一条
		// 会把「赠送金 100 + 本金 28」误判为金额不符，进而全额退成本金。
		var storedPaid int64
		for _, p := range payments {
			if p.Method == models.PayMethodPrincipal || p.Method == models.PayMethodGift {
				storedPaid += p.AmountCents
			}
		}
		if storedPaid > 0 {
			principalBack, giftBack := consumedPrincipal, consumedGift
			if principalBack+giftBack != storedPaid {
				// 消费流水缺失或金额对不上（历史数据）：回退为全额退本金。
				principalBack, giftBack = storedPaid, 0
			}
			if _, err := appendBalanceLedger(tx, &account, order.MemberID, models.BalanceChangeRefund,
				principalBack, giftBack, models.LedgerRefTypeOrder, order.OrderNo, operatorID,
				"整单退款（储值原路退回）", time.Now()); err != nil {
				return err
			}
		}

		for _, p := range payments {
			switch p.Method {
			case models.PayMethodPrincipal, models.PayMethodGift:
				continue
			case models.PayMethodCard:
				var card models.BarberCard
				if err := tx.First(&card, p.CardID).Error; err != nil {
					return errors.New("次卡不存在")
				}
				if err := tx.Model(&models.BarberCard{}).Where("id = ?", card.ID).Updates(map[string]interface{}{
					"remaining_times": card.RemainingTimes + p.CardTimes,
					"status":          models.CardStatusActive, // 已用尽 MUST 恢复为有效
				}).Error; err != nil {
					return err
				}
				if err := tx.Create(&models.BarberCardUsage{
					CardID:     card.ID,
					OrderID:    order.ID,
					MemberID:   order.MemberID,
					UsedTimes:  -p.CardTimes, // 负数表示退回
					OperatorID: operatorID,
					UsedAt:     time.Now(),
				}).Error; err != nil {
					return err
				}
			}
		}

		// 积分按该订单发放额全额扣回。
		if err := revokeOrderPoints(tx, &order, operatorID); err != nil {
			return err
		}

		// 成员统计回滚（最近到店时间保留：退款不抹掉客户来过的事实）。
		visitCount := member.VisitCount - 1
		if visitCount < 0 {
			visitCount = 0
		}
		totalSpent := member.TotalSpentCents - order.PaidCents
		if totalSpent < 0 {
			totalSpent = 0
		}
		if err := tx.Model(&models.BarberMember{}).Where("id = ?", member.ID).Updates(map[string]interface{}{
			"total_spent_cents": totalSpent,
			"visit_count":       visitCount,
		}).Error; err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"status":             models.OrderStatusRefunded,
			"refund_reason":      reason,
			"refunded_at":        now,
			"refund_operator_id": operatorID,
			"refunded_cents":     order.PaidCents,
		}).Error; err != nil {
			return err
		}
		// 退款记录：整单退款也留一条，保证「谁在什么时候退了多少钱、为什么」可追溯到行级。
		if _, err := appendOrderRefund(tx, &order, order.PaidCents, reason, models.RefundModeFull,
			"", order.PointsEarned, operatorID, now); err != nil {
			return err
		}
		order.Status = models.OrderStatusRefunded
		order.RefundReason = reason
		order.RefundedAt = &now
		order.RefundOperatorID = operatorID
		order.RefundedCents = order.PaidCents
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionRefund,
		TargetType: models.BarberAuditTargetOrder,
		TargetNo:   order.OrderNo,
		TargetID:   order.ID,
		AfterValue: mustJSON(map[string]interface{}{
			"refund_cents":  order.PaidCents,
			"points_rolled": order.PointsEarned,
		}),
		Reason:     reason,
		OperatorID: operatorID,
	})

	return &order, nil
}

// PartialRefundInput 部分退款入参。
type PartialRefundInput struct {
	// AmountCents 退款金额（分）。按明细行模式下由前端按所选行小计合计传入，后端复核。
	AmountCents int64
	// Reason 退款原因
	Reason string
	// RefundMode 退款方式：models.RefundModeItems（按明细行）或 models.RefundModeAmount（按金额）
	RefundMode int
	// ItemIDs 按明细行模式下所选明细行 id
	ItemIDs []uint
}

// PartialRefundOrder 订单部分退款（单事务）。
//
// 口径（openspec/changes/barber-gap-order-refund）：
//   - 一张订单只允许一次部分退款；含次卡支付的订单只能整单退
//   - 按「退款金额 ÷ 实收」比例回滚：储值按比例原路退回、积分按比例扣回、成员统计按退款金额回滚
//   - 状态置为「部分退款」，写退款记录与审计日志
func PartialRefundOrder(orderID uint, in PartialRefundInput, operatorID uint) (*models.BarberOrder, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, errors.New("退款必须填写原因")
	}
	if len([]rune(reason)) > 200 {
		return nil, errors.New("退款原因不能超过 200 字")
	}

	var order models.BarberOrder
	var pointsRolled int
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&order, orderID).Error; err != nil {
			return ErrOrderNotFound
		}
		switch order.Status {
		case models.OrderStatusPaid:
			// 可退
		case models.OrderStatusPartialRefund:
			return errors.New("该订单已部分退款，不可再次部分退款")
		case models.OrderStatusRefunded:
			return errors.New("该订单已退款")
		default:
			return errors.New("只有已支付订单可以退款")
		}

		if in.AmountCents <= 0 || in.AmountCents > order.PaidCents {
			return errors.New("退款金额必须大于 0 且不超过实收金额")
		}

		var payments []models.BarberOrderPayment
		if err := tx.Where("order_id = ?", order.ID).Find(&payments).Error; err != nil {
			return err
		}
		for _, p := range payments {
			if p.Method == models.PayMethodCard {
				return errors.New("含次卡支付的订单不支持部分退款，请整单退款")
			}
		}

		// 按明细行模式：所选行必须属于该订单，且小计合计必须等于退款金额。
		itemsJSON := ""
		if in.RefundMode == models.RefundModeItems {
			if len(in.ItemIDs) == 0 {
				return errors.New("请选择要退的明细行")
			}
			var items []models.BarberOrderItem
			if err := tx.Where("order_id = ? AND id IN ?", order.ID, in.ItemIDs).
				Find(&items).Error; err != nil {
				return err
			}
			if len(items) != len(in.ItemIDs) {
				return errors.New("所选明细行不属于该订单")
			}
			var sum int64
			snapshot := make([]map[string]interface{}, 0, len(items))
			for _, it := range items {
				sum += it.SubtotalCents
				snapshot = append(snapshot, map[string]interface{}{
					"id":             it.ID,
					"item_name":      it.ItemName,
					"qty":            it.Qty,
					"subtotal_cents": it.SubtotalCents,
				})
			}
			if sum != in.AmountCents {
				return errors.New("所选明细行小计合计与退款金额不一致")
			}
			itemsJSON = mustJSON(snapshot)
		}

		var member models.BarberMember
		if err := tx.First(&member, order.MemberID).Error; err != nil {
			return ErrMemberNotFound
		}
		var account models.BarberAccount
		if err := tx.First(&account, order.AccountID).Error; err != nil {
			return errors.New("账户不存在")
		}

		// 储值按比例原路退回：先按「储值实际扣减额 × R / P」算应退储值总额，
		// 再在储值内部按赠送金/本金实际扣减比例拆分（尾差归本金）。
		var consumeLedgers []models.BarberBalanceLedger
		if err := tx.Where("ref_type = ? AND ref_no = ? AND change_type = ?",
			models.LedgerRefTypeOrder, order.OrderNo, models.BalanceChangeConsume).
			Find(&consumeLedgers).Error; err != nil {
			return err
		}
		var consumedPrincipal, consumedGift int64
		for _, l := range consumeLedgers {
			consumedPrincipal -= l.PrincipalChangeCents // 消费流水金额为负
			consumedGift -= l.GiftChangeCents
		}
		storeTotal := consumedPrincipal + consumedGift
		if storeTotal < 0 {
			storeTotal = 0
		}

		storeBack := scaleAmount(storeTotal, in.AmountCents, order.PaidCents)
		if storeBack > storeTotal {
			storeBack = storeTotal
		}
		if storeBack > 0 {
			giftBack := scaleAmount(consumedGift, storeBack, storeTotal)
			if giftBack > consumedGift {
				giftBack = consumedGift
			}
			principalBack := storeBack - giftBack
			if principalBack > consumedPrincipal {
				principalBack = consumedPrincipal
				giftBack = storeBack - principalBack
			}
			if _, err := appendBalanceLedger(tx, &account, order.MemberID, models.BalanceChangeRefund,
				principalBack, giftBack, models.LedgerRefTypeOrder, order.OrderNo, operatorID,
				"部分退款（储值按比例原路退回）", time.Now()); err != nil {
				return err
			}
		}

		// 积分按比例扣回（四舍五入取整，允许扣成负余额）。
		pointsRolled = int(scaleAmount(int64(order.PointsEarned), in.AmountCents, order.PaidCents))
		if pointsRolled > order.PointsEarned {
			pointsRolled = order.PointsEarned
		}
		if err := revokeOrderPointsPartial(tx, &order, pointsRolled, operatorID); err != nil {
			return err
		}

		// 成员统计回滚（最近到店时间保留：退款不抹掉客户来过的事实）。
		visitCount := member.VisitCount - 1
		if visitCount < 0 {
			visitCount = 0
		}
		totalSpent := member.TotalSpentCents - in.AmountCents
		if totalSpent < 0 {
			totalSpent = 0
		}
		if err := tx.Model(&models.BarberMember{}).Where("id = ?", member.ID).Updates(map[string]interface{}{
			"total_spent_cents": totalSpent,
			"visit_count":       visitCount,
		}).Error; err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"status":             models.OrderStatusPartialRefund,
			"refund_reason":      reason,
			"refunded_at":        now,
			"refund_operator_id": operatorID,
			"refunded_cents":     in.AmountCents,
		}).Error; err != nil {
			return err
		}
		if _, err := appendOrderRefund(tx, &order, in.AmountCents, reason, in.RefundMode,
			itemsJSON, pointsRolled, operatorID, now); err != nil {
			return err
		}

		order.Status = models.OrderStatusPartialRefund
		order.RefundReason = reason
		order.RefundedAt = &now
		order.RefundOperatorID = operatorID
		order.RefundedCents = in.AmountCents
		return nil
	})
	if err != nil {
		return nil, err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionRefund,
		TargetType: models.BarberAuditTargetOrder,
		TargetID:   order.ID,
		TargetNo:   order.OrderNo,
		AfterValue: mustJSON(map[string]interface{}{
			"refund_mode":   in.RefundMode,
			"refund_cents":  in.AmountCents,
			"points_rolled": pointsRolled,
		}),
		Reason:     reason,
		OperatorID: operatorID,
	})

	return &order, nil
}

// appendOrderRefund 写一条订单退款记录（事务内调用）。
func appendOrderRefund(tx *gorm.DB, order *models.BarberOrder, amountCents int64, reason string,
	mode int, itemsJSON string, pointsRolled int, operatorID uint, at time.Time) (*models.BarberOrderRefund, error) {
	refundNo, err := nextSerialNo(tx, "barber_order_refunds", "refund_no", utils.SerialPrefixRefund, at)
	if err != nil {
		return nil, err
	}
	record := models.BarberOrderRefund{
		RefundNo:     refundNo,
		OrderID:      order.ID,
		AmountCents:  amountCents,
		Reason:       reason,
		RefundMode:   mode,
		ItemsJSON:    itemsJSON,
		PointsRolled: pointsRolled,
		OperatorID:   operatorID,
		RefundedAt:   at,
	}
	if err := tx.Create(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// scaleAmount 按比例取值（四舍五入）：base × num / den。den 为 0 时返回 0。
func scaleAmount(base, num, den int64) int64 {
	if den <= 0 || base <= 0 || num <= 0 {
		return 0
	}
	return (base*num + den/2) / den
}

// ==================== 导出 ====================

// exportMaxRows 单次导出的订单上限（单店场景远超够用，防止一次性拉爆内存）。
const exportMaxRows = 10000

// orderExportColumns 导出列头（与导入模板无关，导出只读）。
var orderExportColumns = []string{
	"订单号", "消费成员", "账户手机号", "发型师", "应收金额(元)", "实收金额(元)",
	// 该列把每种支付方式与其金额拼在一起（如「储值本金 128.00 + 储值赠送金 100.00」），
	// 列头写明「/金额」避免误读为纯方式名。
	"支付方式/金额", "获得积分", "订单状态", "支付时间",
}

// orderStatusText 订单状态文案。
func orderStatusText(status int) string {
	switch status {
	case models.OrderStatusPending:
		return "待支付"
	case models.OrderStatusPaid:
		return "已支付"
	case models.OrderStatusRefunded:
		return "已退款"
	case models.OrderStatusCancelled:
		return "已取消"
	case models.OrderStatusPartialRefund:
		return "部分退款"
	default:
		return "未知"
	}
}

// payMethodText 支付方式文案。
func payMethodText(method int) string {
	switch method {
	case models.PayMethodCash:
		return "现金"
	case models.PayMethodWechat:
		return "微信"
	case models.PayMethodAlipay:
		return "支付宝"
	case models.PayMethodPrincipal:
		return "储值本金"
	case models.PayMethodGift:
		return "储值赠送金"
	case models.PayMethodCard:
		return "次卡"
	default:
		return "未知"
	}
}

// ExportOrders 按筛选条件导出订单明细（xlsx）。
//
// 密码二次验证在 controller 内完成（沿用余额导出约定：请求头 X-Confirm-Password）；
// 本函数只负责取数、生成文件与写审计日志。手机号按脱敏规则导出。
func ExportOrders(filter OrderListFilter, scope *models.DataScope, operatorID uint) ([]byte, string, error) {
	list, _, err := GetOrderList(1, exportMaxRows, filter, scope)
	if err != nil {
		return nil, "", err
	}

	// 批量补账户手机号与支付方式拆分。
	accountIDs := make([]uint, 0, len(list))
	orderIDs := make([]uint, 0, len(list))
	for _, o := range list {
		accountIDs = append(accountIDs, o.AccountID)
		orderIDs = append(orderIDs, o.ID)
	}
	phones := make(map[uint]string, len(accountIDs))
	if len(accountIDs) > 0 {
		var accounts []models.BarberAccount
		if err := database.DB.Model(&models.BarberAccount{}).Select("id", "phone").
			Where("id IN ?", accountIDs).Find(&accounts).Error; err != nil {
			return nil, "", err
		}
		for _, a := range accounts {
			phones[a.ID] = utils.MaskPhone(a.Phone)
		}
	}
	payText := make(map[uint]string, len(orderIDs))
	if len(orderIDs) > 0 {
		var payments []models.BarberOrderPayment
		if err := database.DB.Where("order_id IN ?", orderIDs).Order("id ASC").
			Find(&payments).Error; err != nil {
			return nil, "", err
		}
		for _, p := range payments {
			seg := fmt.Sprintf("%s %s", payMethodText(p.Method), utils.CentsToYuanString(p.AmountCents))
			if p.Method == models.PayMethodCard {
				seg = fmt.Sprintf("%s %d 次", payMethodText(p.Method), p.CardTimes)
			}
			if payText[p.OrderID] == "" {
				payText[p.OrderID] = seg
			} else {
				payText[p.OrderID] += " + " + seg
			}
		}
	}

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for i, col := range orderExportColumns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, col); err != nil {
			return nil, "", err
		}
	}
	for r, o := range list {
		paidAt := ""
		if o.PaidAt != nil {
			paidAt = o.PaidAt.Format("2006-01-02 15:04:05")
		}
		row := []interface{}{
			o.OrderNo,
			o.MemberName,
			phones[o.AccountID],
			o.StylistName,
			utils.CentsToYuanString(o.ReceivableCents),
			utils.CentsToYuanString(o.PaidCents),
			payText[o.ID],
			o.PointsEarned,
			orderStatusText(o.Status),
			paidAt,
		}
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return nil, "", err
			}
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, "", err
	}

	WriteBarberAuditLog(BarberAuditInput{
		Action:     models.BarberAuditActionExport,
		TargetType: models.BarberAuditTargetOrder,
		AfterValue: mustJSON(map[string]interface{}{
			"scope":      "订单明细导出",
			"order_rows": len(list),
		}),
		Reason:     "订单明细导出",
		OperatorID: operatorID,
	})

	filename := fmt.Sprintf("订单明细_%s.xlsx", time.Now().Format("20060102150405"))
	return buf.Bytes(), filename, nil
}

// ==================== 查询 ====================

// OrderListFilter 订单列表筛选。
type OrderListFilter struct {
	MemberID      uint
	PhoneLastFour string
	// Keyword 按人检索：同时匹配成员姓名、账户称呼与账户手机号。
	// 店员经常只记得「唐糖」或「王家」，不该被要求先背出手机号后四位。
	Keyword   string
	StylistID uint
	PayMethod int
	Status    int
	Start     *time.Time
	End       *time.Time
	// MinPaidCents 实收金额下限（分，闭区间）；0 表示不限
	MinPaidCents int64
	// MaxPaidCents 实收金额上限（分，闭区间）；0 表示不限
	MaxPaidCents int64
}

// OrderListItem 订单列表行：在订单基础上补展示字段。
type OrderListItem struct {
	models.BarberOrder
	// StylistName 发型师姓名；stylist_id = 0 的历史订单为「未指定」
	StylistName string `json:"stylist_name"`
	// MemberName 消费成员姓名
	MemberName string `json:"member_name"`
	// AccountTitle 账户称呼；列表用它代替 account_id 展示
	AccountTitle string `json:"account_title"`
}

// Stylist 发型师候选项（开单选择器与订单列表筛选用）。
type Stylist struct {
	ID       uint   `json:"id"`
	RealName string `json:"real_name"`
	Username string `json:"username"`
}

// StylistUnassigned 历史订单 stylist_id = 0 的展示文案。
const StylistUnassigned = "未指定"

// GetStylistList 发型师候选列表：在岗发型师；关联账号存在时账号也必须启用。
// 未关联账号（或账号已删除）的员工仍可入选，此时 username 为空，由前端 real_name 展示。
// JSON 契约保持 id / real_name / username 三个 key 不变。
func GetStylistList() ([]Stylist, error) {
	var staffs []models.BarberStaff
	if err := database.DB.Model(&models.BarberStaff{}).
		Select("id", "name", "user_id").
		Where("staff_type = ? AND status = ?", models.StaffTypeBarber, models.StaffStatusOn).
		Order("id ASC").
		Find(&staffs).Error; err != nil {
		return nil, err
	}

	userIDs := make([]uint, 0, len(staffs))
	for _, s := range staffs {
		if s.UserID != nil && *s.UserID > 0 {
			userIDs = append(userIDs, *s.UserID)
		}
	}
	var users []models.User
	if len(userIDs) > 0 {
		if err := database.DB.Model(&models.User{}).
			Select("id", "username", "status").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return nil, err
		}
	}
	userByID := make(map[uint]models.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	list := make([]Stylist, 0, len(staffs))
	for _, s := range staffs {
		username := ""
		if s.UserID != nil {
			if u, ok := userByID[*s.UserID]; ok {
				if u.Status != 1 {
					continue // 关联账号停用 → 不进候选
				}
				username = u.Username
			}
		}
		list = append(list, Stylist{ID: s.ID, RealName: s.Name, Username: username})
	}
	return list, nil
}

// GetOrderList 订单列表（分页，倒序）。
//
// scope 由路由上的 middleware.DataScope("orders") 解析后透传；
// Owner 列为 barber_orders.stylist_id（design 第四节）。
func GetOrderList(page, pageSize int, filter OrderListFilter, scope *models.DataScope) ([]OrderListItem, int64, error) {
	query := ApplyDataScope(database.DB.Model(&models.BarberOrder{}), scope, ScopeColumns{Owner: "stylist_id"})

	if filter.MemberID > 0 {
		query = query.Where("barber_orders.member_id = ?", filter.MemberID)
	}
	if filter.StylistID > 0 {
		query = query.Where("barber_orders.stylist_id = ?", filter.StylistID)
	}
	if filter.Status > 0 {
		query = query.Where("barber_orders.status = ?", filter.Status)
	}
	if tail := strings.TrimSpace(filter.PhoneLastFour); tail != "" {
		query = query.Where("barber_orders.account_id IN (?)",
			database.DB.Model(&models.BarberAccount{}).
				Select("id").Where("phone LIKE ?", "%"+tail))
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		// 一条 SQL 三路匹配，外层用括号把 OR 收进单个 Where，
		// 否则 OR 会与前面的数据范围/状态条件平铺，越出筛选条件。
		like := "%" + kw + "%"
		query = query.Where(
			"(EXISTS (SELECT 1 FROM barber_members km WHERE km.id = barber_orders.member_id AND km.name LIKE ?)"+
				" OR EXISTS (SELECT 1 FROM barber_accounts ka WHERE ka.id = barber_orders.account_id"+
				" AND (ka.phone LIKE ? OR ka.title LIKE ?)))",
			like, like, like)
	}
	if filter.PayMethod > 0 {
		// 用 EXISTS 而非 JOIN：JOIN 会在组合支付时把一笔订单放大成多行。
		query = query.Where("EXISTS (?)",
			database.DB.Model(&models.BarberOrderPayment{}).
				Select("1").
				Where("barber_order_payments.order_id = barber_orders.id AND barber_order_payments.method = ?", filter.PayMethod))
	}
	// 日期口径：已支付按 paid_at，待支付还没收钱，只能按 created_at 落到当天，
	// 否则「今天的待支付单」会在订单页凭空消失（首页待支付数是按 created_at 统计的）。
	if filter.Start != nil {
		query = query.Where("COALESCE(barber_orders.paid_at, barber_orders.created_at) >= ?", *filter.Start)
	}
	if filter.End != nil {
		query = query.Where("COALESCE(barber_orders.paid_at, barber_orders.created_at) <= ?", *filter.End)
	}
	if filter.MinPaidCents > 0 {
		query = query.Where("barber_orders.paid_cents >= ?", filter.MinPaidCents)
	}
	if filter.MaxPaidCents > 0 {
		query = query.Where("barber_orders.paid_cents <= ?", filter.MaxPaidCents)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.BarberOrder
	if err := query.Order("barber_orders.id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}

	// 批量补展示名，避免逐行查询。
	stylistIDs := make([]uint, 0, len(list))
	memberIDs := make([]uint, 0, len(list))
	for _, o := range list {
		if o.StylistID > 0 {
			stylistIDs = append(stylistIDs, o.StylistID)
		}
		memberIDs = append(memberIDs, o.MemberID)
	}
	stylistNames := lookupUserNames(stylistIDs)
	memberNames := lookupMemberNames(memberIDs)
	accountIDs := make([]uint, 0, len(list))
	for _, o := range list {
		accountIDs = append(accountIDs, o.AccountID)
	}
	accountDisplay := accountCards(accountIDs)

	items := make([]OrderListItem, 0, len(list))
	for _, o := range list {
		items = append(items, OrderListItem{
			BarberOrder:  o,
			StylistName:  stylistDisplayName(o.StylistID, stylistNames),
			MemberName:   memberNames[o.MemberID],
			AccountTitle: accountDisplay[o.AccountID].Title,
		})
	}
	return items, total, nil
}

// stylistDisplayName 发型师展示名：id 为 0 或查不到时返回「未指定」。
func stylistDisplayName(id uint, names map[uint]string) string {
	if id == 0 {
		return StylistUnassigned
	}
	if name := strings.TrimSpace(names[id]); name != "" {
		return name
	}
	return StylistUnassigned
}

// lookupUserNames 保留旧调用点名称：按 staff.id 批量取展示名（design D5），
// 不再是「按 user.id 取 real_name」。
func lookupUserNames(ids []uint) map[uint]string {
	return GetStaffDisplayNames(ids)
}

func lookupMemberNames(ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	if len(ids) == 0 {
		return result
	}
	var members []models.BarberMember
	if err := database.DB.Model(&models.BarberMember{}).Select("id", "name").
		Where("id IN ?", ids).Find(&members).Error; err != nil {
		return result
	}
	for _, m := range members {
		result[m.ID] = m.Name
	}
	return result
}

// OrderDetail 订单详情聚合。
type OrderDetail struct {
	Order          models.BarberOrder           `json:"order"`
	Items          []models.BarberOrderItem     `json:"items"`
	Payments       []models.BarberOrderPayment  `json:"payments"`
	PointsLedgers  []models.BarberPointsLedger  `json:"points_ledgers"`
	BalanceLedgers []models.BarberBalanceLedger `json:"balance_ledgers"`
	// StylistName 发型师姓名；stylist_id = 0 的历史订单为「未指定」
	StylistName string `json:"stylist_name"`
	// Refunds 退款记录（整单退款与部分退款都留痕）
	Refunds []models.BarberOrderRefund `json:"refunds"`
	// CardBriefs 次卡支付涉及的卡信息（card_id → 卡号与绑定项目）：详情页展示「卡号 · 项目」，
	// 不再把 card_id 裸给店员。
	CardBriefs map[uint]CardBrief `json:"card_briefs"`
}

// GetOrderDetail 订单详情：明细、支付拆分、积分流水与余额流水。
func GetOrderDetail(id uint) (*OrderDetail, error) {
	var order models.BarberOrder
	if err := database.DB.First(&order, id).Error; err != nil {
		return nil, ErrOrderNotFound
	}

	detail := &OrderDetail{Order: order}
	detail.StylistName = stylistDisplayName(order.StylistID, lookupUserNames([]uint{order.StylistID}))
	if err := database.DB.Where("order_id = ?", id).Order("id ASC").
		Find(&detail.Items).Error; err != nil {
		return nil, err
	}
	if err := database.DB.Where("order_id = ?", id).Order("id ASC").
		Find(&detail.Payments).Error; err != nil {
		return nil, err
	}
	if err := database.DB.Where("ref_no = ?", order.OrderNo).Order("id ASC").
		Find(&detail.PointsLedgers).Error; err != nil {
		return nil, err
	}
	if err := database.DB.Where("ref_no = ?", order.OrderNo).Order("id ASC").
		Find(&detail.BalanceLedgers).Error; err != nil {
		return nil, err
	}
	if err := database.DB.Where("order_id = ?", id).Order("id ASC").
		Find(&detail.Refunds).Error; err != nil {
		return nil, err
	}
	detail.CardBriefs = lookupCardBriefs(detail.Payments)
	return detail, nil
}

// CardBrief 次卡展示信息。
type CardBrief struct {
	CardNo   string `json:"card_no"`
	ItemName string `json:"item_name"`
}

// lookupCardBriefs 按支付行里的 card_id 批量取卡号与项目名（一次查询，避免逐行回查）。
func lookupCardBriefs(payments []models.BarberOrderPayment) map[uint]CardBrief {
	out := make(map[uint]CardBrief)
	ids := make([]uint, 0, len(payments))
	for _, p := range payments {
		if p.CardID > 0 {
			ids = append(ids, p.CardID)
		}
	}
	if len(ids) == 0 {
		return out
	}
	var cards []models.BarberCard
	database.DB.Select("id", "card_no", "item_name").Where("id IN ?", ids).Find(&cards)
	for _, c := range cards {
		out[c.ID] = CardBrief{CardNo: c.CardNo, ItemName: c.ItemName}
	}
	return out
}

// TodaySummary 店员端首页的今日概览（openspec/changes/mobile-staff-workbench）。
type TodaySummary struct {
	OrderCount   int64 `json:"order_count"`
	PaidCents    int64 `json:"paid_cents"`
	PendingCount int64 `json:"pending_count"`
}

// GetTodaySummary 统计今日营业数据。
//
// 口径（与订单列表筛选保持同一字段，避免首页数字和列表对不上）：
//   - 单数 / 实收：按 paid_at 落在服务端本地时区的今天，状态为已支付或部分退款
//     （两者都是当天真实收过钱的单；已退金额在退款流水里体现，不在这里扣减）；
//   - 待支付：按 created_at 落在今天且状态为待支付的单。
//
// scope 由路由上的 middleware.DataScope("orders") 解析后透传，Owner 列为
// barber_orders.stylist_id，发型师只能统计自己经手的单。
func GetTodaySummary(scope *models.DataScope) (TodaySummary, error) {
	var summary TodaySummary

	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 0, 1)

	// 每次重新套一次数据范围：gorm 的链式条件会串，复用同一个 *gorm.DB 会把上一段
	// 的 WHERE 带进下一段统计。
	var paidRow struct {
		Count int64
		Total int64
	}
	if err := ApplyDataScope(database.DB.Model(&models.BarberOrder{}), scope, ScopeColumns{Owner: "stylist_id"}).
		Where("barber_orders.paid_at >= ? AND barber_orders.paid_at < ?", start, end).
		Where("barber_orders.status IN ?", []int{models.OrderStatusPaid, models.OrderStatusPartialRefund}).
		Select("COUNT(*) AS count, COALESCE(SUM(paid_cents), 0) AS total").
		Scan(&paidRow).Error; err != nil {
		return summary, err
	}
	summary.OrderCount = paidRow.Count
	summary.PaidCents = paidRow.Total

	if err := ApplyDataScope(database.DB.Model(&models.BarberOrder{}), scope, ScopeColumns{Owner: "stylist_id"}).
		Where("barber_orders.created_at >= ? AND barber_orders.created_at < ?", start, end).
		Where("barber_orders.status = ?", models.OrderStatusPending).
		Count(&summary.PendingCount).Error; err != nil {
		return summary, err
	}

	return summary, nil
}

// ==================== 内部工具 ====================

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
