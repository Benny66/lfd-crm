// 员工管理 HTTP 层（openspec/changes/add-stylist-management）。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// staffErrorCode 业务错误映射：员工不存在为 404，其余为 400；HTTP 一律 200。
func staffErrorCode(err error) int {
	if strings.Contains(err.Error(), "员工不存在") {
		return 404
	}
	return 400
}

// GetStaffList 员工列表（GET /staff）：含停用员工与关联账号 username。
func GetStaffList(c *gin.Context) {
	list, err := services.ListStaff()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, list)
}

// CreateStaff 新增员工（POST /staff）。
func CreateStaff(c *gin.Context) {
	var req struct {
		StaffNo   string `json:"staff_no"`
		Name      string `json:"name"`
		Phone     string `json:"phone"`
		StaffType string `json:"staff_type"`
		UserID    *uint  `json:"user_id"`
		Sort      int    `json:"sort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	staff, err := services.CreateStaff(services.CreateStaffInput{
		StaffNo: req.StaffNo, Name: req.Name, Phone: req.Phone,
		StaffType: req.StaffType, UserID: req.UserID, Sort: req.Sort,
	})
	if err != nil {
		utils.Fail(c, staffErrorCode(err), err.Error())
		return
	}
	utils.Success(c, staff)
}

// UpdateStaff 编辑员工（PUT /staff/:id）：只改岗位与状态。
func UpdateStaff(c *gin.Context) {
	staffID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.Fail(c, 400, "无效的员工ID")
		return
	}
	var req struct {
		StaffType *string `json:"staff_type"`
		Status    *int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := services.UpdateStaff(uint(staffID), services.UpdateStaffInput{
		StaffType: req.StaffType, Status: req.Status,
	}); err != nil {
		utils.Fail(c, staffErrorCode(err), err.Error())
		return
	}
	utils.Success(c, nil)
}

// LinkStaffUser 关联账号（PUT /staff/:id/link-user）。
func LinkStaffUser(c *gin.Context) {
	staffID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.Fail(c, 400, "无效的员工ID")
		return
	}
	var req struct {
		UserID uint `json:"user_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if req.UserID == 0 {
		utils.Fail(c, 400, "user_id 不能为空")
		return
	}
	if err := services.LinkUser(uint(staffID), req.UserID); err != nil {
		utils.Fail(c, staffErrorCode(err), err.Error())
		return
	}
	utils.Success(c, nil)
}

// UnlinkStaffUser 解绑账号（PUT /staff/:id/unlink-user）。
func UnlinkStaffUser(c *gin.Context) {
	staffID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.Fail(c, 400, "无效的员工ID")
		return
	}
	if err := services.UnlinkUser(uint(staffID)); err != nil {
		utils.Fail(c, staffErrorCode(err), err.Error())
		return
	}
	utils.Success(c, nil)
}
