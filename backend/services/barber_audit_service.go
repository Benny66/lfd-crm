// 理发店业务审计日志服务。
//
// PRD 3.11 要求：查看完整手机号、数据导出、积分与余额手工调整、退款、导入确认与回滚、
// 门店配置变更等动作 MUST 写入审计日志（操作人、时间、对象、变更前后值、原因）。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"time"
)

// BarberAuditInput 审计日志入参。
type BarberAuditInput struct {
	Action      string // 动作标识，见 models.BarberAuditAction*
	TargetType  string // 对象类型，见 models.BarberAuditTarget*
	TargetID    uint
	TargetNo    string // 单据号
	BeforeValue string // 变更前值（JSON 文本）
	AfterValue  string // 变更后值（JSON 文本）
	Reason      string
	OperatorID  uint
}

// WriteBarberAuditLog 写入一条业务审计日志。
//
// 失败只记录不阻断：审计写入失败不应让业务动作本身失败（否则「审计表写不进去」
// 会导致门店无法开单）。但失败必须留下痕迹——用 log 输出，便于运维发现。
func WriteBarberAuditLog(in BarberAuditInput) {
	operatorName := ""
	if in.OperatorID > 0 {
		var user models.User
		if err := database.DB.Select("username").First(&user, in.OperatorID).Error; err == nil {
			operatorName = user.Username
		}
	}

	entry := models.BarberAuditLog{
		OperatorID:   in.OperatorID,
		OperatorName: operatorName,
		Action:       in.Action,
		TargetType:   in.TargetType,
		TargetID:     in.TargetID,
		TargetNo:     in.TargetNo,
		BeforeValue:  in.BeforeValue,
		AfterValue:   in.AfterValue,
		Reason:       in.Reason,
		OperatedAt:   time.Now(),
	}
	if err := database.DB.Create(&entry).Error; err != nil {
		// 不阻断业务，但必须可见。
		println("[barber-audit] 写入审计日志失败:", err.Error())
	}
}

// BarberAuditFilter 审计日志查询筛选。
type BarberAuditFilter struct {
	Action     string
	TargetType string
	TargetID   uint
	TargetNo   string
}

// GetBarberAuditLogList 分页查询业务审计日志。
func GetBarberAuditLogList(page, pageSize int, filter BarberAuditFilter) ([]models.BarberAuditLog, int64, error) {
	query := database.DB.Model(&models.BarberAuditLog{})

	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.TargetType != "" {
		query = query.Where("target_type = ?", filter.TargetType)
	}
	if filter.TargetID > 0 {
		query = query.Where("target_id = ?", filter.TargetID)
	}
	if filter.TargetNo != "" {
		query = query.Where("target_no = ?", filter.TargetNo)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.BarberAuditLog
	if err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}
