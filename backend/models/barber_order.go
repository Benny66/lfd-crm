package models

import "time"

// 理发店业务模型：订单与结算。
//
// 订单归属成员（行为），储值扣减与积分发放落账户层（资产）。
// 支付方式由店员手工登记，系统 MUST NOT 对接任何支付通道（PRD 2.4）。

// BarberOrder 订单。
//
// StylistID 是数据范围中间件的归属人列：发型师配 self 档后只能看到自己的订单
// （见 design 第四节）。
type BarberOrder struct {
	BaseModel
	// OrderNo 订单号，全局唯一（格式见 utils.BuildSerialNo）
	OrderNo string `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	// MemberID 消费成员 id（实际到店的人）
	MemberID uint `gorm:"index;not null" json:"member_id"`
	// AccountID 结算账户 id（储值与积分在此扣减与发放）
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// StylistID 发型师（员工 id），业绩归属；数据范围 Owner 列
	StylistID uint `gorm:"index;not null" json:"stylist_id"`
	// OrderSource 订单来源，取值见 OrderSource* 常量
	OrderSource int `gorm:"default:1" json:"order_source"`
	// ReceivableCents 应收金额（明细小计合计）
	ReceivableCents int64 `gorm:"not null;default:0" json:"receivable_cents"`
	// PointsDeductCents 积分抵扣金额；本次恒为 0（不实现抵扣）
	PointsDeductCents int64 `gorm:"not null;default:0" json:"points_deduct_cents"`
	// DiscountCents 折扣金额
	DiscountCents int64 `gorm:"not null;default:0" json:"discount_cents"`
	// PaidCents 实收金额
	PaidCents int64 `gorm:"not null;default:0" json:"paid_cents"`
	// PointsEarned 本单获得积分
	PointsEarned int `gorm:"not null;default:0" json:"points_earned"`
	// Status 订单状态，取值见 OrderStatus* 常量
	Status int `gorm:"not null;default:1;index" json:"status"`
	// OperatorID 操作员（员工 id）
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// PaidAt 支付时间
	PaidAt *time.Time `json:"paid_at"`
	// Remark 备注（已支付订单仅允许改此字段）
	Remark string `gorm:"size:500" json:"remark"`
	// RefundReason 退款原因
	RefundReason string `gorm:"size:200" json:"refund_reason"`
	// RefundedAt 退款时间
	RefundedAt *time.Time `json:"refunded_at"`
	// RefundOperatorID 退款操作员
	RefundOperatorID uint `gorm:"default:0" json:"refund_operator_id"`
	// RefundedCents 累计退款金额（分）；整单退款时等于实收金额
	RefundedCents int64 `gorm:"not null;default:0" json:"refunded_cents"`
}

// BarberOrderRefund 订单退款记录。
//
// 一张订单只允许一次部分退款（openspec/changes/barber-gap-order-refund 口径），
// 整单退款也写一条记录，保证「谁在什么时候退了多少钱、为什么」可追溯到行级。
type BarberOrderRefund struct {
	BaseModel
	// RefundNo 退款单号，全局唯一（格式见 utils.BuildSerialNo）
	RefundNo string `gorm:"uniqueIndex;size:32;not null" json:"refund_no"`
	// OrderID 所属订单 id
	OrderID uint `gorm:"index;not null" json:"order_id"`
	// AmountCents 退款金额（分）
	AmountCents int64 `gorm:"not null;default:0" json:"amount_cents"`
	// Reason 退款原因
	Reason string `gorm:"size:200;not null" json:"reason"`
	// RefundMode 退款方式，取值见 RefundMode* 常量
	RefundMode int `gorm:"not null;default:2" json:"refund_mode"`
	// ItemsJSON 按明细行退款时，所选明细行的快照（JSON 数组字符串）
	ItemsJSON string `gorm:"type:text" json:"items_json"`
	// PointsRolled 本次扣回的积分
	PointsRolled int `gorm:"not null;default:0" json:"points_rolled"`
	// OperatorID 退款操作员（员工 id）
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// RefundedAt 退款时间
	RefundedAt time.Time `json:"refunded_at"`
}

// 退款方式
const (
	RefundModeItems  = 1 // 按明细行勾选（金额由所选行小计合计得出）
	RefundModeAmount = 2 // 按输入金额
	RefundModeFull   = 3 // 整单退款
)

// 订单状态。
const (
	OrderStatusPending       = 1 // 待支付
	OrderStatusPaid          = 2 // 已支付
	OrderStatusRefunded      = 3 // 已退款
	OrderStatusCancelled     = 4 // 已取消
	OrderStatusPartialRefund = 5 // 部分退款
)

// 订单来源
const (
	OrderSourceWalkIn      = 1 // 到店散客
	OrderSourceAppointment = 2 // 预约到店
	OrderSourceStaffProxy  = 3 // 店员代登记
)

// BarberOrderItem 订单明细。
//
// 冗余 ItemName 与 UnitPriceCents：项目后续改价或下架 MUST NOT 影响历史订单。
type BarberOrderItem struct {
	BaseModel
	// OrderID 所属订单 id
	OrderID uint `gorm:"index;not null" json:"order_id"`
	// ItemID 服务项目 id
	ItemID uint `gorm:"index;not null" json:"item_id"`
	// ItemName 项目名称快照
	ItemName string `gorm:"size:50;not null" json:"item_name"`
	// Qty 数量
	Qty int `gorm:"not null;default:1" json:"qty"`
	// UnitPriceCents 单价快照（分）
	UnitPriceCents int64 `gorm:"not null;default:0" json:"unit_price_cents"`
	// DiscountCents 该行折扣（分）
	DiscountCents int64 `gorm:"not null;default:0" json:"discount_cents"`
	// SubtotalCents 小计（分）= 单价 × 数量 − 折扣
	SubtotalCents int64 `gorm:"not null;default:0" json:"subtotal_cents"`
}

// BarberOrderPayment 订单支付方式拆分。
//
// 组合支付 MUST 记录各方式金额，合计 MUST 等于实收金额（spec 明确要求）。
type BarberOrderPayment struct {
	BaseModel
	// OrderID 所属订单 id
	OrderID uint `gorm:"index;not null" json:"order_id"`
	// Method 支付方式，取值见 PayMethod* 常量
	Method int `gorm:"not null" json:"method"`
	// AmountCents 该方式金额（分）
	AmountCents int64 `gorm:"not null;default:0" json:"amount_cents"`
	// CardID 次卡支付时关联的次卡 id；非次卡支付为 0
	CardID uint `gorm:"default:0" json:"card_id"`
	// CardTimes 次卡支付时扣减的次数；非次卡支付为 0
	CardTimes int `gorm:"default:0" json:"card_times"`
}

// 支付方式。全部由店员手工登记，系统不产生资金流。
const (
	PayMethodCash      = 1 // 现金
	PayMethodWechat    = 2 // 微信
	PayMethodAlipay    = 3 // 支付宝
	PayMethodPrincipal = 4 // 储值本金
	PayMethodGift      = 5 // 储值赠送金
	PayMethodCard      = 6 // 次卡
)
