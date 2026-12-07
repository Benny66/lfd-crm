package models

import "time"

// 理发店业务审计日志。
//
// 为什么不复用基座的 models.OperationLog：后者是 HTTP 层日志（由 OperationLogger
// 中间件自动记录 module/method/path/req_body），缺少 PRD 3.11 要求的「对象、变更前后值、
// 原因」三个字段。业务审计是「特定高风险动作的显式留痕」，与「所有请求的自动流水」
// 是两种东西，查询与留存要求也不同。
//
// MUST 写入审计的动作（PRD 3.11）：
// 查看完整手机号、数据导出、余额手工调整、积分手工调整、退款、导入确认与回滚、
// 门店配置变更。
type BarberAuditLog struct {
	BaseModel
	// OperatorID 操作人（员工 id）
	OperatorID uint `gorm:"index;not null" json:"operator_id"`
	// OperatorName 操作人用户名快照
	OperatorName string `gorm:"size:50" json:"operator_name"`
	// Action 动作标识，取值见 BarberAuditAction* 常量
	Action string `gorm:"size:50;not null;index" json:"action"`
	// TargetType 对象类型，取值见 BarberAuditTarget* 常量
	TargetType string `gorm:"size:30;not null;index" json:"target_type"`
	// TargetID 对象 id
	TargetID uint `gorm:"index;not null;default:0" json:"target_id"`
	// TargetNo 对象单号（订单号、批次号等），便于按单据检索
	TargetNo string `gorm:"size:32" json:"target_no"`
	// BeforeValue 变更前值（JSON 文本）
	BeforeValue string `gorm:"type:text" json:"before_value"`
	// AfterValue 变更后值（JSON 文本）
	AfterValue string `gorm:"type:text" json:"after_value"`
	// Reason 原因（手工调整、退款等 MUST 填写）
	Reason string `gorm:"size:200" json:"reason"`
	// OperatedAt 操作时间
	OperatedAt time.Time `json:"operated_at"`
}

// 审计动作标识
const (
	BarberAuditActionViewFullPhone   = "view_full_phone"   // 查看完整手机号
	BarberAuditActionExport          = "export"            // 数据导出
	BarberAuditActionBalanceAdjust   = "balance_adjust"    // 余额手工调整
	BarberAuditActionPointsAdjust    = "points_adjust"     // 积分手工调整
	BarberAuditActionRefund          = "refund"            // 订单退款
	BarberAuditActionImportConfirm   = "import_confirm"    // 导入确认
	BarberAuditActionImportRollback  = "import_rollback"   // 导入回滚
	BarberAuditActionStoreConfigEdit = "store_config_edit" // 门店配置变更
	BarberAuditActionNotifyCustomer  = "notify_customer"   // 余额变动告知登记
)

// 审计对象类型
const (
	BarberAuditTargetAccount     = "account"
	BarberAuditTargetMember      = "member"
	BarberAuditTargetOrder       = "order"
	BarberAuditTargetRecharge    = "recharge"
	BarberAuditTargetCard        = "card"
	BarberAuditTargetImportBatch = "import_batch"
	BarberAuditTargetStoreConfig = "store_config"
	BarberAuditTargetLedger      = "ledger"
)
