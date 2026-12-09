// 统计报表控制器（PRD 3.8，五张表）。
//
// 报表只读聚合：仅店主/店长可见（permission reports:view），不做行级数据范围收窄。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"github.com/gin-gonic/gin"
	"strconv"
)

// parseReportFilter 解析报表筛选参数。
func parseReportFilter(c *gin.Context) services.ReportFilter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	return services.ReportFilter{
		Range:    c.DefaultQuery("range", "month"),
		From:     c.Query("from"),
		To:       c.Query("to"),
		Compare:  c.DefaultQuery("compare", "prev"),
		Refresh:  refresh,
		Page:     page,
		PageSize: pageSize,
		// only_unfollowed=1 只留从未主动联系过的行（名单当待办用）
		OnlyUnfollowed: c.Query("only_unfollowed") == "1" || c.Query("only_unfollowed") == "true",
	}
}

// respondReport 统一响应与错误处理。
func respondReport(c *gin.Context, env *services.ReportEnvelope, err error) {
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, env)
}

// GetBarberCustomerReport 客户统计报表。
func GetBarberCustomerReport(c *gin.Context) {
	env, err := services.CustomerReport(parseReportFilter(c))
	respondReport(c, env, err)
}

// GetBarberStoreReport 店铺统计报表。
func GetBarberStoreReport(c *gin.Context) {
	env, err := services.StoreReport(parseReportFilter(c))
	respondReport(c, env, err)
}

// GetBarberNewCustomerReport 新用户统计报表。
func GetBarberNewCustomerReport(c *gin.Context) {
	env, err := services.NewCustomerReport(parseReportFilter(c))
	respondReport(c, env, err)
}

// GetBarberChurnReport 客户流失统计报表。
func GetBarberChurnReport(c *gin.Context) {
	env, err := services.ChurnReport(parseReportFilter(c))
	respondReport(c, env, err)
}

// GetBarberPredictionReport 预测下次到店报表。
func GetBarberPredictionReport(c *gin.Context) {
	env, err := services.PredictionReport(parseReportFilter(c))
	respondReport(c, env, err)
}
