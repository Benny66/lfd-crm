package models

import "time"

// 理发店业务模型：储值、次卡与流水（全部落账户层）。
//
// 核心不变式：账户余额 MUST 恒等于该账户全部流水变动之和。
// 余额字段 MUST 只能由 service 层伴随流水更新。

// BarberRecharge 充值记录（账户层）。
//
// OperatorID 是数据范围中间件的归属人列。
type BarberRecharge struct {
	BaseModel
	// RechargeNo 充值单号，全局唯一
	RechargeNo string `gorm:"uniqueIndex;size:32;not null" json:"recharge_no"`
	// AccountID 充值账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// MemberID 经办成员 id（现场办理的成员，用于记录与统计）
	MemberID uint `gorm:"index;not null" json:"member_id"`
	// PrincipalCents 充值本金（客户实际支付金额）
	PrincipalCents int64 `gorm:"not null;default:0" json:"principal_cents"`
	// GiftCents 赠送金额
	GiftCents int64 `gorm:"not null;default:0" json:"gift_cents"`
	// PrincipalAfterCents 充值后本金余额快照
	PrincipalAfterCents int64 `gorm:"not null;default:0" json:"principal_after_cents"`
	// GiftAfterCents 充值后赠送金余额快照
	GiftAfterCents int64 `gorm:"not null;default:0" json:"gift_after_cents"`
	// PayMethod 支付方式，取值见 RechargePayMethod* 常量
	PayMethod int `gorm:"not null" json:"pay_method"`
	// ActivityName 关联充值活动名称
	ActivityName string `gorm:"size:100" json:"activity_name"`
	// PrepaidContractNo 预付式消费合同编号
	PrepaidContractNo string `gorm:"size:64" json:"prepaid_contract_no"`
	// PurchaserName 购卡人姓名（企业法人主体必填）
	PurchaserName string `gorm:"size:50" json:"purchaser_name"`
	// PurchaserIDType 购卡人证件类型
	PurchaserIDType string `gorm:"size:20" json:"purchaser_id_type"`
	// PurchaserIDNo 购卡人证件号码
	PurchaserIDNo string `gorm:"size:40" json:"purchaser_id_no"`
	// PurchaserPhone 购卡人联系方式
	PurchaserPhone string `gorm:"size:20" json:"purchaser_phone"`
	// ShareNotified 是否已告知「储值与积分由账户下全部成员共享」
	ShareNotified bool `gorm:"not null;default:false" json:"share_notified"`
	// OperatorID 操作员（员工 id）；数据范围 Owner 列
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// RechargedAt 充值时间
	RechargedAt time.Time `json:"recharged_at"`
	// RefundedCents 退款金额
	RefundedCents int64 `gorm:"not null;default:0" json:"refunded_cents"`
	// RefundReason 退款原因
	RefundReason string `gorm:"size:200" json:"refund_reason"`
	// RefundedAt 退款时间
	RefundedAt *time.Time `json:"refunded_at"`
}

// 充值支付方式（手工登记，不接支付通道；储值不可用于充值）
const (
	RechargePayMethodCash   = 1 // 现金
	RechargePayMethodWechat = 2 // 微信
	RechargePayMethodAlipay = 3 // 支付宝
)

// BarberBalanceLedger 账户余额变动流水。
//
// 每一笔余额变动 MUST 有对应流水：充值、储值消费、退款、手工调整、期初余额、次卡购买。
type BarberBalanceLedger struct {
	BaseModel
	// LedgerNo 流水号，全局唯一
	LedgerNo string `gorm:"uniqueIndex;size:32;not null" json:"ledger_no"`
	// AccountID 账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// MemberID 关联成员 id（期初余额、手工调整等可为空）
	MemberID uint `gorm:"index;not null;default:0" json:"member_id"`
	// ChangeType 变动类型，取值见 BalanceChange* 常量
	ChangeType int `gorm:"not null;index" json:"change_type"`
	// PrincipalChangeCents 本金变动（分，正为增加）
	PrincipalChangeCents int64 `gorm:"not null;default:0" json:"principal_change_cents"`
	// GiftChangeCents 赠送金变动（分，正为增加）
	GiftChangeCents int64 `gorm:"not null;default:0" json:"gift_change_cents"`
	// PrincipalAfterCents 变动后本金余额快照
	PrincipalAfterCents int64 `gorm:"not null;default:0" json:"principal_after_cents"`
	// GiftAfterCents 变动后赠送金余额快照
	GiftAfterCents int64 `gorm:"not null;default:0" json:"gift_after_cents"`
	// RefType 关联单据类型，取值见 LedgerRefType* 常量
	RefType int `gorm:"not null;default:0" json:"ref_type"`
	// RefNo 关联单据号（订单号、充值单号、导入批次号）
	RefNo string `gorm:"size:32;index" json:"ref_no"`
	// OperatorID 操作员（员工 id）；数据范围 Owner 列
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// NotifiedCustomer 是否已当面告知客户（合规留痕）
	NotifiedCustomer bool `gorm:"not null;default:false" json:"notified_customer"`
	// NotifiedAt 告知登记时间
	NotifiedAt *time.Time `json:"notified_at"`
	// NotifiedBy 告知登记人（员工 id）
	NotifiedBy uint `gorm:"default:0" json:"notified_by"`
	// Remark 备注（手工调整必填原因）
	Remark string `gorm:"size:200" json:"remark"`
}

// 余额变动类型
const (
	BalanceChangeRecharge     = 1 // 充值
	BalanceChangeConsume      = 2 // 储值消费
	BalanceChangeRefund       = 3 // 退款
	BalanceChangeManual       = 4 // 手工调整
	BalanceChangeOpening      = 5 // 期初余额（导入）
	BalanceChangeCardPurchase = 6 // 次卡购买
	BalanceChangeRollback     = 7 // 导入回滚
)

// 流水关联单据类型
const (
	LedgerRefTypeNone     = 0 // 无
	LedgerRefTypeOrder    = 1 // 订单
	LedgerRefTypeRecharge = 2 // 充值
	LedgerRefTypeImport   = 3 // 导入批次
	LedgerRefTypeCard     = 4 // 次卡
)

// BarberPointsLedger 账户积分流水。
//
// IdempotencyKey 是「来源类型 + 来源单号 + 规则键 + 触发成员」的拼接，
// 以唯一索引保证积分发放幂等（见 design 第七节）。
// 手工调整类流水 IdempotencyKey 为 NULL：default:null 使 Go 零值空串落库为 NULL，
// 而 SQLite 与 MySQL 的唯一索引都允许多个 NULL，语义正好是「可空的唯一值」。
type BarberPointsLedger struct {
	BaseModel
	// LedgerNo 流水号，全局唯一
	LedgerNo string `gorm:"uniqueIndex;size:32;not null" json:"ledger_no"`
	// AccountID 账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// MemberID 触发成员 id（手工调整、导入等可为空）
	MemberID uint `gorm:"index;not null;default:0" json:"member_id"`
	// ChangeType 变动类型，取值见 PointsChange* 常量
	ChangeType int `gorm:"not null;index" json:"change_type"`
	// Amount 变动数量（正为获取，负为消耗）
	Amount int `gorm:"not null;default:0" json:"amount"`
	// BalanceAfter 变动后余额快照
	BalanceAfter int `gorm:"not null;default:0" json:"balance_after"`
	// Source 来源，取值见 PointsSource* 常量
	Source int `gorm:"not null;index" json:"source"`
	// RuleKey 触发规则键（消费获取、首单等）
	RuleKey string `gorm:"size:20" json:"rule_key"`
	// RefNo 关联单据号（订单号、导入批次号）
	RefNo string `gorm:"size:32;index" json:"ref_no"`
	// IdempotencyKey 幂等键，唯一索引；手工调整为 NULL
	IdempotencyKey string `gorm:"uniqueIndex;size:191;default:null" json:"idempotency_key"`
	// ExpireAt 过期时间（仅获取类有值）；本次不执行过期处理
	ExpireAt *time.Time `json:"expire_at"`
	// OperatorID 操作员（员工 id）；数据范围 Owner 列
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// Remark 备注（手工调整必填原因）
	Remark string `gorm:"size:200" json:"remark"`
}

// 积分变动类型
const (
	PointsChangeEarn     = 1 // 获取
	PointsChangeConsume  = 2 // 消耗
	PointsChangeExpire   = 3 // 过期（预留，本次 MUST NOT 产生）
	PointsChangeManual   = 4 // 手工调整
	PointsChangeRollback = 5 // 回滚
)

// 积分来源
const (
	PointsSourceConsume        = 1  // 消费
	PointsSourceFirstVisit     = 2  // 首单
	PointsSourceBirthday       = 3  // 生日（预留）
	PointsSourceInvite         = 4  // 邀请（预留）
	PointsSourceActivity       = 5  // 活动（预留）
	PointsSourceRedeem         = 6  // 兑换（预留）
	PointsSourceDeduct         = 7  // 抵扣（预留）
	PointsSourceExpire         = 8  // 过期（预留）
	PointsSourceManual         = 9  // 手工
	PointsSourceImport         = 10 // 导入
	PointsSourceRefundRollback = 11 // 退款回滚
)

// BarberCard 次卡：归属账户层，绑定一个服务项目，按次计。
//
// 次卡购买 MUST 写一条 BalanceChangeCardPurchase 流水以保证资金可追溯，
// 但 MUST NOT 计入储值本金或赠送金余额（用户已拍板的口径）。
type BarberCard struct {
	BaseModel
	// CardNo 次卡号，全局唯一
	CardNo string `gorm:"uniqueIndex;size:32;not null" json:"card_no"`
	// AccountID 所属账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// ItemID 绑定的服务项目 id
	ItemID uint `gorm:"index;not null" json:"item_id"`
	// ItemName 项目名称快照
	ItemName string `gorm:"size:50;not null" json:"item_name"`
	// TotalTimes 总次数
	TotalTimes int `gorm:"not null;default:0" json:"total_times"`
	// RemainingTimes 剩余次数
	RemainingTimes int `gorm:"not null;default:0" json:"remaining_times"`
	// PriceCents 售价（分）
	PriceCents int64 `gorm:"not null;default:0" json:"price_cents"`
	// Status 次卡状态，取值见 CardStatus* 常量
	Status int `gorm:"not null;default:1;index" json:"status"`
	// OperatorID 操作员（员工 id）；数据范围 Owner 列
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// PurchasedAt 购买时间
	PurchasedAt time.Time `json:"purchased_at"`
}

// 次卡状态。本次只有前两个会产生；Refunded 为预留常量。
const (
	CardStatusActive   = 1 // 有效
	CardStatusUsedUp   = 2 // 已用尽
	CardStatusRefunded = 3 // 已退（预留，本次 MUST NOT 产生）
)

// BarberCardUsage 次卡使用记录。
type BarberCardUsage struct {
	BaseModel
	// CardID 次卡 id
	CardID uint `gorm:"index;not null" json:"card_id"`
	// OrderID 关联订单 id
	OrderID uint `gorm:"index;not null" json:"order_id"`
	// MemberID 使用成员 id
	MemberID uint `gorm:"index;not null" json:"member_id"`
	// UsedTimes 本次扣减次数（退款时为负数，表示退回）
	UsedTimes int `gorm:"not null;default:0" json:"used_times"`
	// OperatorID 操作员（员工 id）
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// UsedAt 使用时间
	UsedAt time.Time `json:"used_at"`
}
