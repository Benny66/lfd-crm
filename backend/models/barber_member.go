package models

import "time"

// 理发店业务模型：成员偏好与同意留痕（成员层）。
//
// 偏好 MUST 落在成员层，同账户成员互不影响（spec 明确要求）。

// BarberMemberPreference 成员理发偏好：结构化标签 + 自由文本双轨。
//
// 多选标签统一以 JSON 数组字符串存储（如 `["短发","刘海"]`），
// 由 service 层负责序列化与校验，避免为每个标签集建关联表（单店场景过重）。
type BarberMemberPreference struct {
	BaseModel
	// MemberID 所属成员 id，一对一
	MemberID uint `gorm:"uniqueIndex;not null" json:"member_id"`
	// HairstyleTags 发型偏好（多选 JSON 数组）
	HairstyleTags string `gorm:"size:500" json:"hairstyle_tags"`
	// LengthPref 长度偏好（单选，取值见 LengthPref* 常量）
	LengthPref int `gorm:"default:0" json:"length_pref"`
	// ColorTags 颜色偏好（多选 JSON 数组）
	ColorTags string `gorm:"size:500" json:"color_tags"`
	// ColorNote 染膏备注
	ColorNote string `gorm:"size:300" json:"color_note"`
	// TabooTags 禁忌（多选 JSON 数组）；含健康类标签时需先取得敏感信息单独同意
	TabooTags string `gorm:"size:500" json:"taboo_tags"`
	// PreferredStaffID 偏好发型师（员工 id）
	PreferredStaffID uint `gorm:"default:0" json:"preferred_staff_id"`
	// TimePrefs 偏好时段（多选 JSON 数组）
	TimePrefs string `gorm:"size:300" json:"time_prefs"`
	// ServicePrefs 服务偏好（多选 JSON 数组）
	ServicePrefs string `gorm:"size:300" json:"service_prefs"`
	// Note 偏好备注（≤300 字）
	Note string `gorm:"size:300" json:"note"`
}

// 长度偏好
const (
	LengthPrefUnspecified = 0 // 未填
	LengthPrefVeryShort   = 1 // 极短
	LengthPrefShort       = 2 // 短
	LengthPrefMedium      = 3 // 中
	LengthPrefLong        = 4 // 长
	LengthPrefKeep        = 5 // 保持现有
)

// BarberConsentLog 告知与同意留痕。
//
// 首次登记 MUST 写入 info 类留痕；保存健康类禁忌 MUST 先有 sensitive 类留痕；
// 充值 MUST 有 share 类留痕（储值与积分由账户下全部成员共享）。
type BarberConsentLog struct {
	BaseModel
	// MemberID 同意涉及的成员 id
	MemberID uint `gorm:"index;not null" json:"member_id"`
	// AccountID 同意涉及的账户 id
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// ConsentType 同意类型，取值见 ConsentType* 常量
	ConsentType int `gorm:"not null" json:"consent_type"`
	// ConsentVersion 告知版本号
	ConsentVersion string `gorm:"size:20;not null" json:"consent_version"`
	// Method 确认方式，如「口头确认」「书面确认」
	Method string `gorm:"size:20;not null" json:"method"`
	// ConfirmedBy 确认店员（员工 id）
	ConfirmedBy uint `gorm:"not null" json:"confirmed_by"`
	// ConfirmedAt 确认时间
	ConfirmedAt time.Time `json:"confirmed_at"`
}

// 同意类型
const (
	ConsentTypeInfo      = 1 // 基本信息收集
	ConsentTypeSensitive = 2 // 敏感信息（健康类禁忌）
	ConsentTypeShare     = 3 // 家庭共享储值与积分
	ConsentTypePhoto     = 4 // 照片使用（预留，本次 MUST NOT 产生）
)

// 告知版本号常量：告知文案变更时递增，历史留痕保留旧版本号。
const ConsentVersionCurrent = "v1.0"
