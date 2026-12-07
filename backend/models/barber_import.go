package models

import "time"

// 理发店业务模型：存量储值余额导入。
//
// 幂等设计（见 design 第七节）：
//   - 文件级：FileHash 唯一索引，相同文件重复上传被识别
//   - 行级：(BatchNo, Phone) 唯一索引，重复导入同一批次不重复加余额
//
// 预览阶段 MUST NOT 触碰账户与余额，只写 Batch 与 Row。

// BarberImportBatch 导入批次。
type BarberImportBatch struct {
	BaseModel
	// BatchNo 批次号，全局唯一
	BatchNo string `gorm:"uniqueIndex;size:32;not null" json:"batch_no"`
	// FileName 上传文件名
	FileName string `gorm:"size:200;not null" json:"file_name"`
	// FileHash 文件内容哈希（SHA-256），唯一索引
	FileHash string `gorm:"uniqueIndex;size:64;not null" json:"file_hash"`
	// TotalRows 总行数
	TotalRows int `gorm:"not null;default:0" json:"total_rows"`
	// SuccessRows 可导入/成功行数
	SuccessRows int `gorm:"not null;default:0" json:"success_rows"`
	// FailedRows 失败行数
	FailedRows int `gorm:"not null;default:0" json:"failed_rows"`
	// SkippedRows 跳过行数
	SkippedRows int `gorm:"not null;default:0" json:"skipped_rows"`
	// Status 批次状态，取值见 ImportStatus* 常量
	Status int `gorm:"not null;default:1;index" json:"status"`
	// OverwriteMode 手机号已存在时的处理方式，取值见 ImportOverwrite* 常量
	OverwriteMode int `gorm:"not null;default:1" json:"overwrite_mode"`
	// OperatorID 操作员（员工 id）；数据范围 Owner 列
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// ConfirmedAt 确认导入时间
	ConfirmedAt *time.Time `json:"confirmed_at"`
	// RolledBackAt 回滚时间
	RolledBackAt *time.Time `json:"rolled_back_at"`
	// Remark 备注
	Remark string `gorm:"size:200" json:"remark"`
}

// 导入批次状态
const (
	ImportStatusPreview    = 1 // 预览（已校验未写入）
	ImportStatusConfirmed  = 2 // 已确认导入
	ImportStatusRolledBack = 3 // 已回滚
)

// 手机号已存在时的处理方式
const (
	ImportOverwriteOverwrite = 1 // 覆盖
	ImportOverwriteSkip      = 2 // 跳过
)

// BarberImportRow 导入逐行结果。
//
// 唯一索引为（批次号 + 手机号 + 行号）而非（批次号 + 手机号）：
// 同一文件内手机号重复时，被跳过的早期行也 MUST 落库留痕（spec 要求逐行结果可查），
// 若按（批次号 + 手机号）唯一，这些行就写不进去。
// 幂等改由批次状态机保证：批次「已确认」后 MUST NOT 再次确认（见 ConfirmImport），
// 故同一批次的同一手机号不会被写两次期初流水。
type BarberImportRow struct {
	BaseModel
	// BatchID 所属批次 id
	BatchID uint `gorm:"index;not null" json:"batch_id"`
	// BatchNo 批次号（与 Phone、RowNo 组成唯一索引）
	BatchNo string `gorm:"size:32;not null;uniqueIndex:idx_import_row_batch_phone,priority:1" json:"batch_no"`
	// Phone 账户手机号
	Phone string `gorm:"size:20;not null;uniqueIndex:idx_import_row_batch_phone,priority:2" json:"phone"`
	// RowNo 文件内行号（从 1 开始，不含表头）
	RowNo int `gorm:"not null;uniqueIndex:idx_import_row_batch_phone,priority:3" json:"row_no"`
	// Title 账户称呼
	Title string `gorm:"size:20" json:"title"`
	// PrincipalCents 储值本金余额（分）
	PrincipalCents int64 `gorm:"not null;default:0" json:"principal_cents"`
	// GiftCents 储值赠送金余额（分）
	GiftCents int64 `gorm:"not null;default:0" json:"gift_cents"`
	// Points 积分余额
	Points int `gorm:"not null;default:0" json:"points"`
	// Remark 备注
	Remark string `gorm:"size:200" json:"remark"`
	// Result 行处理结果，取值见 ImportRowResult* 常量
	Result int `gorm:"not null;default:0" json:"result"`
	// ErrorMsg 错误原因（失败时必填）
	ErrorMsg string `gorm:"size:200" json:"error_msg"`
	// AccountID 导入后关联的账户 id（预览阶段为 0）
	AccountID uint `gorm:"index;not null;default:0" json:"account_id"`
}

// 导入行处理结果
const (
	ImportRowResultPending = 0 // 待处理（预览通过）
	ImportRowResultSuccess = 1 // 成功
	ImportRowResultFailed  = 2 // 失败
	ImportRowResultSkipped = 3 // 跳过
)

// ImportMaxRows 单次导入最大行数（spec 明确要求 1000 行上限）。
const ImportMaxRows = 1000
