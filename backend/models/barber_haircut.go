package models

import (
	"time"

	"gorm.io/gorm"
)

// 理发记录与照片存档（openspec/changes/barber-haircut-record）。
//
// 记录与照片分两张表：照片有独立生命周期（单张删除、改角度、换封面），
// 塞进记录的 JSON 字段会让这些操作变成整表重写，也无法按 photo_id 生成签名 URL。

// BarberHaircutRecord 一次理发服务的档案。
type BarberHaircutRecord struct {
	BaseModel
	// MemberID 关联成员（实际到店的人）
	MemberID uint `gorm:"index;not null" json:"member_id"`
	// AccountID 所属账户，由成员推导，不接受客户端传入
	AccountID uint `gorm:"index;not null" json:"account_id"`
	// OrderID 关联订单，0 表示尚未开单（可先记录后补单）
	OrderID uint `gorm:"index;default:0" json:"order_id"`
	// ServiceDate 服务日期时间，默认当前时间，可回填
	ServiceDate time.Time `gorm:"index;not null" json:"service_date"`
	// StylistID 发型师（员工 id），数据范围 Owner 列
	StylistID uint `gorm:"index;not null" json:"stylist_id"`
	// ServiceItemIDs 服务项目 id 列表（JSON 数组字符串）
	ServiceItemIDs string `gorm:"size:300" json:"service_item_ids"`
	// StyleTags 本次发型标签（JSON 数组字符串），用于检索
	StyleTags string `gorm:"size:300" json:"style_tags"`
	// Formula 染膏配方/用品，如「7/0 + 6/1 比例 2:1，停留 30 分钟」
	Formula string `gorm:"size:500" json:"formula"`
	// DurationMinutes 服务耗时（分钟），0 表示未填
	DurationMinutes int `gorm:"default:0" json:"duration_minutes"`
	// Satisfaction 客户满意度，0 未评 / 1-5 星
	Satisfaction int `gorm:"default:0" json:"satisfaction"`
	// Feedback 客户反馈
	Feedback string `gorm:"size:300" json:"feedback"`
	// Remark 备注
	Remark string `gorm:"size:300" json:"remark"`
	// CoverPhotoID 封面照片 id，0 表示未指定
	CoverPhotoID uint `gorm:"default:0" json:"cover_photo_id"`
	// PhotoCount 有效照片数（冗余计数，用于列表与上限校验）
	PhotoCount int `gorm:"default:0" json:"photo_count"`
	// OperatorID 操作员（员工 id）
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// DeletedAt 回收站：软删除，30 天内可恢复
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BarberHaircutPhoto 理发记录的照片。
type BarberHaircutPhoto struct {
	BaseModel
	// RecordID 所属理发记录
	RecordID uint `gorm:"index;not null" json:"record_id"`
	// StoragePath 相对存储根目录的路径，如 barber_haircut/12/ab12cd34.jpg
	StoragePath string `gorm:"size:255;not null" json:"-"`
	// MimeType 上传时的内容类型
	MimeType string `gorm:"size:50" json:"mime_type"`
	// SizeBytes 文件大小（字节）
	SizeBytes int64 `gorm:"default:0" json:"size_bytes"`
	// Angle 角度标签，取值见 HaircutPhotoAngle* 常量
	Angle int `gorm:"default:6" json:"angle"`
	// SortNo 排序值，小的在前
	SortNo int `gorm:"default:0" json:"sort_no"`
	// UploaderID 上传人（员工 id）
	UploaderID uint `gorm:"index;default:0" json:"uploader_id"`
	// DeletedAt 随记录进回收站
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// 照片角度标签
const (
	HaircutPhotoAngleFront   = 1 // 正面
	HaircutPhotoAngleLeft    = 2 // 左侧
	HaircutPhotoAngleRight   = 3 // 右侧
	HaircutPhotoAngleBack    = 4 // 背面
	HaircutPhotoAngleDetail  = 5 // 细节
	HaircutPhotoAngleOther   = 6 // 其他
	HaircutPhotoMaxPerRecord = 9 // 单条记录最多照片数
	// HaircutPhotoMaxBytes 单张照片上限 5MB
	HaircutPhotoMaxBytes int64 = 5 * 1024 * 1024
	// HaircutRecycleDays 回收站保留天数
	HaircutRecycleDays = 30
)

// ValidateHaircutPhotoAngle 校验角度标签是否在枚举内。
func ValidateHaircutPhotoAngle(angle int) bool {
	return angle >= HaircutPhotoAngleFront && angle <= HaircutPhotoAngleOther
}

// ValidateSatisfaction 满意度只允许 0（未评）或 1-5 星。
func ValidateSatisfaction(v int) bool {
	return v == 0 || (v >= 1 && v <= 5)
}

// ValidateHaircutDuration 服务耗时只允许 0（未填）或 1-600 分钟。
func ValidateHaircutDuration(v int) bool {
	return v == 0 || (v >= 1 && v <= 600)
}

// 照片 MIME 白名单
const (
	MimeJPEG = "image/jpeg"
	MimePNG  = "image/png"
	MimeWEBP = "image/webp"
)

// IsAllowedHaircutPhotoMime 判断照片类型是否在白名单内。
func IsAllowedHaircutPhotoMime(mime string) bool {
	switch mime {
	case MimeJPEG, MimePNG, MimeWEBP:
		return true
	}
	return false
}
