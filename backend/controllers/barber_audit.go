// 理发店业务审计日志的 HTTP 层。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetBarberAuditLogList 业务审计日志列表（GET /barber_audit_logs）。
//
// 可见性由 logs:view 权限码控制（与基座操作日志一致），不做行级数据范围隔离：
// 审计场景反而要求可核查全量。
func GetBarberAuditLogList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	targetID, _ := strconv.Atoi(c.Query("target_id"))

	list, total, err := services.GetBarberAuditLogList(page, pageSize, services.BarberAuditFilter{
		Action:     c.Query("action"),
		TargetType: c.Query("target_type"),
		TargetID:   uint(targetID),
		TargetNo:   c.Query("target_no"),
	})
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}
