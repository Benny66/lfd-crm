package models

// 理发店业务模型：服务项目、门店配置、积分规则。
//
// 门店配置为单例（系统内仅一条），是本次「单店」口径的落点；
// 多店化时需给业务表加 store_id（见 design 风险表）。

// BarberServiceItem 服务项目。
//
// 下架项目 MUST NOT 出现在开单可选列表，但 MUST NOT 影响历史订单明细展示。
type BarberServiceItem struct {
	BaseModel
	// Name 项目名称
	Name string `gorm:"size:50;not null" json:"name"`
	// Category 项目分类，如「剪发」「烫染」「护理」
	Category string `gorm:"size:20;index" json:"category"`
	// PriceCents 单价（单位：分）
	PriceCents int64 `gorm:"not null;default:0" json:"price_cents"`
	// DurationMinutes 默认耗时（分钟）
	DurationMinutes int `gorm:"default:0" json:"duration_minutes"`
	// Status 上架状态：1 上架 0 下架
	Status int `gorm:"default:1;index" json:"status"`
	// Sort 排序值
	Sort int `gorm:"default:0" json:"sort"`
}

// 服务项目上架状态
const (
	ServiceItemStatusOn  = 1 // 上架
	ServiceItemStatusOff = 0 // 下架
)

// BarberStoreConfig 门店配置（单例，系统内仅一条）。
//
// 主体类型驱动合规必填字段：企业法人时充值 MUST 强制购卡人登记信息。
type BarberStoreConfig struct {
	BaseModel
	// SubjectType 门店主体类型，取值见 SubjectType* 常量
	SubjectType int `gorm:"not null;default:1" json:"subject_type"`
	// DeductionOrder 储值扣减顺序，取值见 DeductionOrder* 常量
	DeductionOrder int `gorm:"not null;default:1" json:"deduction_order"`
	// PointsPerYuan 消费获取：每 1 元获得的积分（默认 1，等价于 100 元 = 100 积分）
	PointsPerYuan int `gorm:"not null;default:1" json:"points_per_yuan"`
	// PointsRedeemRate 抵扣比例：多少积分抵 1 元（默认 100）；本次不实现抵扣，仅保留配置
	PointsRedeemRate int `gorm:"not null;default:100" json:"points_redeem_rate"`
	// PointsDeductCapPercent 单笔抵扣上限占订单金额百分比（默认 20）；本次不实现抵扣
	PointsDeductCapPercent int `gorm:"not null;default:20" json:"points_deduct_cap_percent"`
	// PointsBalanceCap 单账户积分余额上限（默认 100000）
	PointsBalanceCap int `gorm:"not null;default:100000" json:"points_balance_cap"`
	// MaxMembersPerAccount 单账户成员数上限（默认 6，取值 1–20）
	MaxMembersPerAccount int `gorm:"not null;default:6" json:"max_members_per_account"`
	// LevelSilverCents 银卡阈值：累计充值本金（分）
	LevelSilverCents int64 `gorm:"not null;default:0" json:"level_silver_cents"`
	// LevelGoldCents 金卡阈值：累计充值本金（分）
	LevelGoldCents int64 `gorm:"not null;default:0" json:"level_gold_cents"`
	// LevelBlackCents 黑卡阈值：累计充值本金（分）
	LevelBlackCents int64 `gorm:"not null;default:0" json:"level_black_cents"`
	// CardEnabled 是否启用次卡
	CardEnabled bool `gorm:"not null;default:true" json:"card_enabled"`
}

// 门店主体类型
const (
	SubjectTypeIndividual = 1 // 个体工商户（购卡人登记信息可选但推荐）
	SubjectTypeEnterprise = 2 // 企业法人（购卡人登记信息必填）
)

// 储值扣减顺序
const (
	DeductionOrderGiftFirst      = 1 // 先扣赠送金（默认）
	DeductionOrderPrincipalFirst = 2 // 先扣本金
)

// BarberPointsRule 积分规则（可配置）。
//
// 本次只自动触发 consume（消费获取）与 first_visit（首次到店奖励）两类；
// birthday / invite / activity 规则可配置但 MUST NOT 自动触发（无调度）。
type BarberPointsRule struct {
	BaseModel
	// RuleKey 规则键，唯一，取值见 PointsRuleKey* 常量
	RuleKey string `gorm:"uniqueIndex;size:20;not null" json:"rule_key"`
	// Name 规则名称
	Name string `gorm:"size:50;not null" json:"name"`
	// PointsValue 积分值（≥0）
	PointsValue int `gorm:"not null;default:0" json:"points_value"`
	// Enabled 是否启用
	Enabled bool `gorm:"not null;default:true" json:"enabled"`
}

// 积分规则键
const (
	PointsRuleKeyConsume    = "consume"     // 消费获取（按实收金额计算，PointsValue 表示每 1 元获得积分）
	PointsRuleKeyFirstVisit = "first_visit" // 首次到店奖励
	PointsRuleKeyBirthday   = "birthday"    // 生日奖励（本次 MUST NOT 自动触发）
	PointsRuleKeyInvite     = "invite"      // 邀请奖励（本次 MUST NOT 自动触发）
	PointsRuleKeyActivity   = "activity"    // 活动奖励（本次 MUST NOT 自动触发）
)
