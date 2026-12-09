// 一次消费（PC 统一录入）的组合 service。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 事务边界：CreateConsume 在单个 database.DB.Transaction 内复用
// createOrderTx → payOrderTx（含余额流水/次卡/积分/成员统计），并在同一 tx 内
// 写理发记录并关联订单；任一步返回错误即整体回滚，三类数据均无新增。
// 积分与余额只由服务端既有原语生成，入参不接受任何积分/余额字段。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ConsumeInput 一次消费统一录入入参。
//
// 铁律：MUST NOT 包含积分数量/积分余额/账户余额字段；积分与余额只由
// payOrderTx → awardOrderPoints 按 barber-points / barber-account 既有规则生成。
type ConsumeInput struct {
	MemberID      uint
	StylistID     uint
	OrderSource   int
	Items         []OrderItemInput
	DiscountCents int64
	Payments      []PaymentInput
	Remark        string
	// OperatorID 操作员（员工 id），由 controller 从登录态注入。
	OperatorID uint

	// 理发档案可编辑字段（字段口径沿用 HaircutRecordInput）。
	ServiceDate     string // 2006-01-02 15:04:05 或 2006-01-02
	StyleTags       []string
	Formula         string
	DurationMinutes int
	Satisfaction    int
	Feedback        string
}

// ConsumeResult 一次消费结果：订单 + 本次生成的理发记录 id。
type ConsumeResult struct {
	Order     *models.BarberOrder `json:"order"`
	HaircutID uint                `json:"haircut_id"`
}

// CreateConsume 一次消费：单事务生成订单（含支付/积分）与关联理发记录。
//
// 三表写入顺序固定：createOrderTx → payOrderTx → 事务内理发记录写入。
// 不调用基于全局 database.DB 的 validateOrderBinding：新订单在同一事务内
// 尚未提交，全局连接看不到，会误判「订单不存在」（design 决策 7）。
// 成员归属校验改为在 tx 内用等价逻辑自查，不丢失该约束。
func CreateConsume(in ConsumeInput) (*ConsumeResult, error) {
	result := &ConsumeResult{}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		created, err := createOrderTx(tx, CreateOrderInput{
			MemberID:      in.MemberID,
			StylistID:     in.StylistID,
			OrderSource:   in.OrderSource,
			Items:         in.Items,
			DiscountCents: in.DiscountCents,
			Remark:        in.Remark,
			OperatorID:    in.OperatorID,
		})
		if err != nil {
			return err
		}

		paid := *created
		if err := payOrderTx(tx, created.ID, in.Payments, in.OperatorID, &paid); err != nil {
			return err
		}

		// 等价的成员归属校验：订单 member_id 必须与理发记录 member_id 一致。
		if err := validateConsumeOrderBinding(tx, created.ID, in.MemberID); err != nil {
			return err
		}

		haircutID, err := createConsumeHaircutTx(tx, in, &paid)
		if err != nil {
			return err
		}
		result.Order = &paid
		result.HaircutID = haircutID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// validateConsumeOrderBinding 在给定事务内校验订单归属同一成员。
//
// 与 validateOrderBinding 等价（同样的查询与 ErrHaircutOrderBind 语义），
// 区别只是查询走 tx 而非全局 database.DB，因此能看到本事务刚创建的订单。
func validateConsumeOrderBinding(tx *gorm.DB, orderID, memberID uint) error {
	var order models.BarberOrder
	if err := tx.First(&order, orderID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrderNotFound
		}
		return err
	}
	if order.MemberID != memberID {
		return ErrHaircutOrderBind
	}
	return nil
}

// createConsumeHaircutTx 在给定事务内写理发记录并关联订单。
func createConsumeHaircutTx(tx *gorm.DB, in ConsumeInput, order *models.BarberOrder) (uint, error) {
	serviceDate, err := parseServiceDate(in.ServiceDate)
	if err != nil {
		return 0, err
	}
	if serviceDate.IsZero() {
		serviceDate = time.Now()
	}
	if err := validateConsumeHaircutProfile(in); err != nil {
		return 0, err
	}

	// 服务项目取自已由 createOrderTx 校验过的订单明细，保证理发档案与订单项目口径一致。
	itemIDs := make([]uint, 0, len(in.Items))
	for _, it := range in.Items {
		itemIDs = append(itemIDs, it.ItemID)
	}

	record := models.BarberHaircutRecord{
		MemberID:        in.MemberID,
		AccountID:       order.AccountID,
		OrderID:         order.ID,
		ServiceDate:     serviceDate,
		StylistID:       in.StylistID,
		ServiceItemIDs:  normalizeIDs(itemIDs),
		StyleTags:       normalizeTags(in.StyleTags),
		Formula:         strings.TrimSpace(in.Formula),
		DurationMinutes: in.DurationMinutes,
		Satisfaction:    in.Satisfaction,
		Feedback:        strings.TrimSpace(in.Feedback),
		Remark:          strings.TrimSpace(in.Remark),
		OperatorID:      in.OperatorID,
	}
	if err := tx.Create(&record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

// validateConsumeHaircutProfile 校验理发档案的可编辑字段。
func validateConsumeHaircutProfile(in ConsumeInput) error {
	if !models.ValidateSatisfaction(in.Satisfaction) {
		return errors.New("客户满意度只能为 0（未评）或 1-5 星")
	}
	if !models.ValidateHaircutDuration(in.DurationMinutes) {
		return errors.New("服务耗时只能为 0（未填）或 1-600 分钟")
	}
	return nil
}

// UpdateConsumeByOrder 按订单 id 就地编辑一次消费。
//
// 已支付订单按既有 UpdateOrder 规则处理：仅允许改备注；携带 Items/DiscountCents
// 试图改金额/项目时复用同一拒绝分支返回错误。
// 并按 order_id 更新对应理发记录的可编辑档案字段。
// 本路径不调用 createOrderTx / payOrderTx / awardOrderPoints，因此不新建订单、
// 不新建理发记录、不发积分、不触发支付；订单号与积分幂等键保持原值。
func UpdateConsumeByOrder(orderID uint, in ConsumeInput, operatorID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var order models.BarberOrder
		if err := tx.First(&order, orderID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrOrderNotFound
			}
			return err
		}

		// 成员、发型师与支付方式在订单落库后不可换：换人换支付都要回滚资金与积分，
		// 属于「取消后重开」而不是「编辑」。前端编辑态不提交这些字段，这里再兜一层。
		if in.MemberID != 0 && in.MemberID != order.MemberID {
			return errors.New("消费成员不可修改，如需换人请取消订单后重新开单")
		}
		if in.StylistID != 0 && in.StylistID != order.StylistID {
			return errors.New("发型师不可修改，如需换人请取消订单后重新开单")
		}
		if len(in.Payments) > 0 {
			return errors.New("支付方式在订单保存后不可修改，如需更换请取消订单后重新开单")
		}

		remark := strings.TrimSpace(in.Remark)
		// 透传金额/项目输入，由共用的 applyOrderUpdateTx 判定：待支付可改项目与折扣
		// （重算应收），已支付一律锁死只留备注。DiscountCents 是值类型，仅在非零时
		// 取指针，否则 &in.DiscountCents 永远非 nil 会让「仅改备注」也被误拒。
		var discount *int64
		if in.DiscountCents != 0 {
			d := in.DiscountCents
			discount = &d
		}
		if err := updateConsumeOrderTx(tx, order, UpdateOrderInput{
			Remark:        &remark,
			Items:         in.Items,
			DiscountCents: discount,
		}); err != nil {
			return err
		}

		var record models.BarberHaircutRecord
		if err := tx.Where("order_id = ?", orderID).First(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrHaircutNotFound
			}
			return err
		}
		if err := validateConsumeHaircutProfile(in); err != nil {
			return err
		}
		serviceDate, err := parseServiceDate(in.ServiceDate)
		if err != nil {
			return err
		}
		updates := map[string]interface{}{
			"style_tags":       normalizeTags(in.StyleTags),
			"formula":          strings.TrimSpace(in.Formula),
			"duration_minutes": in.DurationMinutes,
			"satisfaction":     in.Satisfaction,
			"feedback":         strings.TrimSpace(in.Feedback),
			"remark":           remark,
		}
		if !serviceDate.IsZero() {
			updates["service_date"] = serviceDate
		}
		return tx.Model(&models.BarberHaircutRecord{}).Where("id = ?", record.ID).Updates(updates).Error
	})
}

// updateConsumeOrderTx 在给定 tx 内更新订单（一次消费保存的订单部分）。
//
// 不直接调用 UpdateOrder：它自身开启新事务，在组合事务内调用会脱离当前事务
// （SQLite 下还会与外层写锁互等）。故复用 applyOrderUpdateTx 的同一实现与口径：
// 待支付可改项目/数量/折扣并重算应收，已支付只留备注。
func updateConsumeOrderTx(tx *gorm.DB, order models.BarberOrder, in UpdateOrderInput) error {
	return applyOrderUpdateTx(tx, order, in)
}
