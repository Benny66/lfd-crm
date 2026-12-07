// 理发店服务项目、门店配置与积分规则的 HTTP 层。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetBarberServiceItemList 服务项目列表（GET /service_items）。
func GetBarberServiceItemList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	status, _ := strconv.Atoi(c.Query("status"))

	list, total, err := services.GetServiceItemList(page, pageSize, services.ServiceItemFilter{
		Keyword:  c.Query("keyword"),
		Category: c.Query("category"),
		Status:   status,
	})
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberServiceItem 服务项目详情（GET /service_items/:id）。
func GetBarberServiceItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的服务项目ID")
		return
	}

	item, err := services.GetServiceItem(uint(id))
	if err != nil {
		utils.Fail(c, 404, err.Error())
		return
	}
	utils.Success(c, item)
}

// CreateBarberServiceItem 创建服务项目（POST /service_items）。
func CreateBarberServiceItem(c *gin.Context) {
	var req struct {
		Name            string `json:"name" binding:"required"`
		Category        string `json:"category"`
		PriceCents      int64  `json:"price_cents"`
		DurationMinutes int    `json:"duration_minutes"`
		Sort            int    `json:"sort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	item, err := services.CreateServiceItem(services.CreateServiceItemInput{
		Name:            req.Name,
		Category:        req.Category,
		PriceCents:      req.PriceCents,
		DurationMinutes: req.DurationMinutes,
		Sort:            req.Sort,
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, item)
}

// UpdateBarberServiceItem 更新服务项目（PUT /service_items/:id）。
func UpdateBarberServiceItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的服务项目ID")
		return
	}

	var req struct {
		Name            *string `json:"name"`
		Category        *string `json:"category"`
		PriceCents      *int64  `json:"price_cents"`
		DurationMinutes *int    `json:"duration_minutes"`
		Status          *int    `json:"status"`
		Sort            *int    `json:"sort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	if err := services.UpdateServiceItem(uint(id), services.UpdateServiceItemInput{
		Name:            req.Name,
		Category:        req.Category,
		PriceCents:      req.PriceCents,
		DurationMinutes: req.DurationMinutes,
		Status:          req.Status,
		Sort:            req.Sort,
	}); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// DeleteBarberServiceItem 删除服务项目（DELETE /service_items/:id）。
func DeleteBarberServiceItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的服务项目ID")
		return
	}

	if err := services.DeleteServiceItem(uint(id)); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// GetBarberStoreConfig 门店配置（GET /store_config）。
func GetBarberStoreConfig(c *gin.Context) {
	config, err := services.GetStoreConfig()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, config)
}

// UpdateBarberStoreConfig 更新门店配置（PUT /store_config）。
//
// 权限由路由上的 store_config:edit 控制（店主），service 层写审计日志。
func UpdateBarberStoreConfig(c *gin.Context) {
	var req struct {
		SubjectType            *int   `json:"subject_type"`
		DeductionOrder         *int   `json:"deduction_order"`
		PointsPerYuan          *int   `json:"points_per_yuan"`
		PointsRedeemRate       *int   `json:"points_redeem_rate"`
		PointsDeductCapPercent *int   `json:"points_deduct_cap_percent"`
		PointsBalanceCap       *int   `json:"points_balance_cap"`
		MaxMembersPerAccount   *int   `json:"max_members_per_account"`
		LevelSilverCents       *int64 `json:"level_silver_cents"`
		LevelGoldCents         *int64 `json:"level_gold_cents"`
		LevelBlackCents        *int64 `json:"level_black_cents"`
		CardEnabled            *bool  `json:"card_enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	config, err := services.UpdateStoreConfig(services.UpdateStoreConfigInput{
		SubjectType:            req.SubjectType,
		DeductionOrder:         req.DeductionOrder,
		PointsPerYuan:          req.PointsPerYuan,
		PointsRedeemRate:       req.PointsRedeemRate,
		PointsDeductCapPercent: req.PointsDeductCapPercent,
		PointsBalanceCap:       req.PointsBalanceCap,
		MaxMembersPerAccount:   req.MaxMembersPerAccount,
		LevelSilverCents:       req.LevelSilverCents,
		LevelGoldCents:         req.LevelGoldCents,
		LevelBlackCents:        req.LevelBlackCents,
		CardEnabled:            req.CardEnabled,
	}, currentOperatorID(c))
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, config)
}

// GetBarberPointsRuleList 积分规则列表（GET /points_rules）。
func GetBarberPointsRuleList(c *gin.Context) {
	list, err := services.GetPointsRuleList()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, list)
}

// UpdateBarberPointsRule 更新积分规则（PUT /points_rules/:id）。
func UpdateBarberPointsRule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的积分规则ID")
		return
	}

	var req struct {
		PointsValue *int  `json:"points_value"`
		Enabled     *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	if err := services.UpdatePointsRule(uint(id), services.UpdatePointsRuleInput{
		PointsValue: req.PointsValue,
		Enabled:     req.Enabled,
	}); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}
