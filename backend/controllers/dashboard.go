package controllers

import (
	"base-backend/middleware"
	"base-backend/services"
	"base-backend/utils"

	"github.com/gin-gonic/gin"
)

// GetDashboardOverview 仪表盘概览（openspec/changes/dashboard-landing）。
// 一次返回今日汇总与近 7 日趋势，避免前端为趋势拼 7 次报表请求。
// 数据范围由路由上的 middleware.DataScope("orders") 解析后透传。
func GetDashboardOverview(c *gin.Context) {
	overview, err := services.GetDashboardOverview(middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, overview)
}
