package models

import "time"

// 理发店业务模型：账户层（手机号唯一，承载储值、积分、会员身份）。
//
// 分层原则（见 openspec/changes/barber-core/design.md 第二节）：
// 储值、积分、次卡、会员身份 MUST 落在账户层，由账户下全部成员共享；
// 到店行为、偏好、订单 MUST 落在成员层。
// 本文件 MUST NOT 出现任何「到店行为」字段。

// 账户状态。本次只有 Normal 会产生；其余为预留常量（见 design 第十四节）。
const (
	AccountStatusNormal    = 1 // 正常
	AccountStatusCancelled = 2 // 已注销（预留，本次 MUST NOT 产生）
	AccountStatusBlacklist = 3 // 黑名单（预留，本次 MUST NOT 产生）
)

// 会员等级。按账户累计充值本金自动升级，只升不降。
const (
	MemberLevelNormal = 1 // 普通
	MemberLevelSilver = 2 // 银卡
	MemberLevelGold   = 3 // 金卡
	MemberLevelBlack  = 4 // 黑卡
)

// BarberAccount 理发店账户：以手机号唯一标识的家庭账户。
//
// 唯一性 MUST 由数据库唯一索引保证（spec 要求不得仅依赖前端校验）。
// 余额与积分字段 MUST 只能由 service 层伴随流水更新，MUST NOT 接受客户端写入。
type BarberAccount struct {
	BaseModel
	// Phone 手机号（本期明文存储，展示时脱敏；加密迁移路径见 design 风险表）
	Phone string `gorm:"uniqueIndex;size:20;not null" json:"phone"`
	// Title 账户称呼，如「王家」「张女士一家」；为空时默认取首位成员姓名
	Title string `gorm:"size:20" json:"title"`
	// IsMember 是否充值会员：发生充值或办卡后置为 true
	IsMember bool `gorm:"default:false" json:"is_member"`
	// Level 会员等级，取值见 MemberLevel* 常量
	Level int `gorm:"default:1" json:"level"`
	// PrincipalBalanceCents 储值本金余额（单位：分）
	PrincipalBalanceCents int64 `gorm:"not null;default:0" json:"principal_balance_cents"`
	// GiftBalanceCents 储值赠送金余额（单位：分）
	GiftBalanceCents int64 `gorm:"not null;default:0" json:"gift_balance_cents"`
	// PointsBalance 积分余额（整数）
	PointsBalance int `gorm:"not null;default:0" json:"points_balance"`
	// TotalRechargedCents 累计充值本金（会员等级判定依据）
	TotalRechargedCents int64 `gorm:"not null;default:0" json:"total_recharged_cents"`
	// PrepaidContractNo 预付式消费合同编号（合规要求）
	PrepaidContractNo string `gorm:"size:64" json:"prepaid_contract_no"`
	// Status 账户状态，取值见 AccountStatus* 常量
	Status int `gorm:"default:1" json:"status"`
}

// BarberMember 理发店成员：实际到店的人，归属唯一账户。
//
// 本表 MUST NOT 出现余额与积分字段（资产在账户层）。
type BarberMember struct {
	BaseModel
	// AccountID 所属账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// Name 姓名（必填，1–20 字，允许昵称或称呼）
	Name string `gorm:"size:20;not null" json:"name"`
	// Relation 与户主关系，取值见 MemberRelation* 常量
	Relation int `gorm:"default:0" json:"relation"`
	// Avatar 头像地址；为空时前端用姓名首字生成占位头像
	Avatar string `gorm:"size:255" json:"avatar"`
	// Wechat 微信号或微信备注名，不做格式强校验、不设唯一约束
	Wechat string `gorm:"size:64" json:"wechat"`
	// Birthday 生日，不得晚于今天
	Birthday *time.Time `json:"birthday"`
	// SourceChannel 来源渠道，取值见 MemberSource* 常量
	SourceChannel int `gorm:"default:0" json:"source_channel"`
	// FirstVisitAt 首次到店时间（成员档案创建时间）
	FirstVisitAt time.Time `json:"first_visit_at"`
	// LastVisitAt 最近到店时间，消费/核销时更新
	LastVisitAt *time.Time `json:"last_visit_at"`
	// VisitCount 到店次数（仅统计已支付订单）
	VisitCount int `gorm:"default:0" json:"visit_count"`
	// TotalSpentCents 累计消费金额（实收口径，不含退款）
	TotalSpentCents int64 `gorm:"not null;default:0" json:"total_spent_cents"`
	// Status 成员状态，取值见 MemberStatus* 常量
	Status int `gorm:"default:1" json:"status"`
	// LastFollowUpAt 最近一次回访/联系时间（店内主动联系客户，非客户到店）。
	// 与 LastVisitAt 分开记：报表「流失预警」要区分「没来」和「没联系过」。
	LastFollowUpAt *time.Time `json:"last_follow_up_at"`
	// Remark 自由备注（≤500 字）
	Remark string `gorm:"size:500" json:"remark"`
}

// 与户主关系
const (
	MemberRelationSelf        = 1 // 本人
	MemberRelationSpouse      = 2 // 配偶
	MemberRelationChild       = 3 // 子女
	MemberRelationParent      = 4 // 父母
	MemberRelationOther       = 5 // 其他
	MemberRelationUnspecified = 0 // 未填
)

// 来源渠道
const (
	MemberSourceWalkIn      = 1 // 自然到店
	MemberSourceReferral    = 2 // 老客推荐
	MemberSourceMeituan     = 3 // 美团
	MemberSourceDianping    = 4 // 大众点评
	MemberSourceDouyin      = 5 // 抖音
	MemberSourceXiaohongshu = 6 // 小红书
	MemberSourceWechat      = 7 // 微信
	MemberSourceOther       = 8 // 其他
	MemberSourceUnspecified = 0 // 未填
)

// 成员状态。本次只有 Normal 会产生；其余为预留常量。
const (
	MemberStatusNormal   = 1 // 正常
	MemberStatusMerged   = 2 // 已合并（预留，本次 MUST NOT 产生）
	MemberStatusDisabled = 3 // 已停用（预留，本次 MUST NOT 产生）
)
