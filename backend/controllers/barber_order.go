// 理发店订单与结算的 HTTP 层。
package controllers

import (
	"base-backend/middleware"
	"base-backend/models"
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
)

// failOrderErr 把 service 错误转成业务码：订单/成员不存在返回 404，其余返回 400。
func failOrderErr(c *gin.Context, err error) {
	if errors.Is(err, services.ErrOrderNotFound) || errors.Is(err, services.ErrMemberNotFound) {
		utils.Fail(c, 404, err.Error())
		return
	}
	utils.Fail(c, 400, err.Error())
}

// GetBarberStylistList 发型师候选列表（GET /stylists）。
//
// 只返回启用状态的员工，供双端开单选择器与订单列表筛选使用。
func GetBarberStylistList(c *gin.Context) {
	list, err := services.GetStylistList()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": list})
}

// CreateBarberOrder 开单（POST /orders）。
func CreateBarberOrder(c *gin.Context) {
	var req struct {
		MemberID      uint   `json:"member_id" binding:"required"`
		StylistID     uint   `json:"stylist_id"`
		OrderSource   int    `json:"order_source"`
		DiscountCents int64  `json:"discount_cents"`
		Remark        string `json:"remark"`
		Items         []struct {
			ItemID        uint  `json:"item_id" binding:"required"`
			Qty           int   `json:"qty"`
			DiscountCents int64 `json:"discount_cents"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	items := make([]services.OrderItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, services.OrderItemInput{
			ItemID:        it.ItemID,
			Qty:           it.Qty,
			DiscountCents: it.DiscountCents,
		})
	}

	order, err := services.CreateOrder(services.CreateOrderInput{
		MemberID:      req.MemberID,
		StylistID:     req.StylistID,
		OrderSource:   req.OrderSource,
		Items:         items,
		DiscountCents: req.DiscountCents,
		Remark:        req.Remark,
		OperatorID:    currentOperatorID(c),
	})
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, order)
}

// CreateBarberOrderAndPay 开单并立即结算（POST /orders/checkout）。
//
// 单事务：支付校验失败时 MUST NOT 产生订单与任何余额变动。
func CreateBarberOrderAndPay(c *gin.Context) {
	var req struct {
		MemberID      uint   `json:"member_id" binding:"required"`
		StylistID     uint   `json:"stylist_id"`
		OrderSource   int    `json:"order_source"`
		DiscountCents int64  `json:"discount_cents"`
		Remark        string `json:"remark"`
		Items         []struct {
			ItemID        uint  `json:"item_id" binding:"required"`
			Qty           int   `json:"qty"`
			DiscountCents int64 `json:"discount_cents"`
		} `json:"items"`
		Payments []struct {
			Method      int   `json:"method"`
			AmountCents int64 `json:"amount_cents"`
			CardID      uint  `json:"card_id"`
			CardTimes   int   `json:"card_times"`
		} `json:"payments"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	items := make([]services.OrderItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, services.OrderItemInput{
			ItemID:        it.ItemID,
			Qty:           it.Qty,
			DiscountCents: it.DiscountCents,
		})
	}
	payments := make([]services.PaymentInput, 0, len(req.Payments))
	for _, p := range req.Payments {
		payments = append(payments, services.PaymentInput{
			Method:      p.Method,
			AmountCents: p.AmountCents,
			CardID:      p.CardID,
			CardTimes:   p.CardTimes,
		})
	}

	order, err := services.CreateOrderAndPay(services.CreateOrderInput{
		MemberID:      req.MemberID,
		StylistID:     req.StylistID,
		OrderSource:   req.OrderSource,
		Items:         items,
		DiscountCents: req.DiscountCents,
		Remark:        req.Remark,
		OperatorID:    currentOperatorID(c),
	}, payments)
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, order)
}

// GetBarberOrderList 订单列表（GET /orders）。
func GetBarberOrderList(c *gin.Context) {
	filter, err := parseOrderListFilter(c)
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))

	list, total, err := services.GetOrderList(page, pageSize, filter, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberTodaySummary 今日概览（GET /orders/today-summary），供 H5 店员端首页使用。
func GetBarberTodaySummary(c *gin.Context) {
	summary, err := services.GetTodaySummary(middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, summary)
}

// parseOrderListFilter 解析订单列表/导出的筛选参数（列表与导出共用，保证两者口径一致）。
func parseOrderListFilter(c *gin.Context) (services.OrderListFilter, error) {
	memberID, _ := strconv.Atoi(c.Query("member_id"))
	stylistID, _ := strconv.Atoi(c.Query("stylist_id"))
	payMethod, _ := strconv.Atoi(c.Query("pay_method"))
	status, _ := strconv.Atoi(c.Query("status"))
	minPaid, _ := strconv.ParseInt(c.Query("min_paid_cents"), 10, 64)
	maxPaid, _ := strconv.ParseInt(c.Query("max_paid_cents"), 10, 64)

	start, err := parseDatePtr(c.Query("start"))
	if err != nil {
		return services.OrderListFilter{}, errors.New("开始日期格式错误，应为 yyyy-MM-dd")
	}
	end, err := parseDatePtr(c.Query("end"))
	if err != nil {
		return services.OrderListFilter{}, errors.New("结束日期格式错误，应为 yyyy-MM-dd")
	}

	return services.OrderListFilter{
		MemberID:      uint(memberID),
		PhoneLastFour: c.Query("phone_last_four"),
		Keyword:       c.Query("keyword"),
		StylistID:     uint(stylistID),
		PayMethod:     payMethod,
		Status:        status,
		Start:         start,
		End:           end,
		MinPaidCents:  minPaid,
		MaxPaidCents:  maxPaid,
	}, nil
}

// ExportBarberOrders 导出订单明细（GET /orders/export）。
//
// 二次验证：重新校验当前登录用户的登录密码，密码走请求头 X-Confirm-Password
// （不进 query，会落 access log；也不进 body，基座 OperationLogger 会记 req_body）。
func ExportBarberOrders(c *gin.Context) {
	filter, err := parseOrderListFilter(c)
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}

	operatorID := currentOperatorID(c)
	if !services.VerifyOperatorPassword(operatorID, c.GetHeader("X-Confirm-Password")) {
		utils.FailWithStatus(c, 403, 403, "二次验证失败：请提供正确的登录密码")
		return
	}

	content, filename, err := services.ExportOrders(filter, middleware.GetDataScope(c), operatorID)
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", content)
}

// GetBarberOrder 订单详情（GET /orders/:id）。
func GetBarberOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的订单ID")
		return
	}

	detail, err := services.GetOrderDetail(uint(id))
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, detail)
}

// PayBarberOrder 支付订单（POST /orders/:id/pay）。
func PayBarberOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的订单ID")
		return
	}

	var req struct {
		Payments []struct {
			Method      int   `json:"method"`
			AmountCents int64 `json:"amount_cents"`
			CardID      uint  `json:"card_id"`
			CardTimes   int   `json:"card_times"`
		} `json:"payments"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	payments := make([]services.PaymentInput, 0, len(req.Payments))
	for _, p := range req.Payments {
		payments = append(payments, services.PaymentInput{
			Method:      p.Method,
			AmountCents: p.AmountCents,
			CardID:      p.CardID,
			CardTimes:   p.CardTimes,
		})
	}

	order, err := services.PayOrder(uint(id), payments, currentOperatorID(c))
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, order)
}

// UpdateBarberOrder 修改订单（PUT /orders/:id）。
//
// 已支付订单只允许改备注；试图改金额或明细由 service 拒绝。
func UpdateBarberOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的订单ID")
		return
	}

	var req struct {
		Remark        *string `json:"remark"`
		DiscountCents *int64  `json:"discount_cents"`
		Items         []struct {
			ItemID        uint  `json:"item_id"`
			Qty           int   `json:"qty"`
			DiscountCents int64 `json:"discount_cents"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	in := services.UpdateOrderInput{Remark: req.Remark, DiscountCents: req.DiscountCents}
	for _, it := range req.Items {
		in.Items = append(in.Items, services.OrderItemInput{
			ItemID:        it.ItemID,
			Qty:           it.Qty,
			DiscountCents: it.DiscountCents,
		})
	}

	if err := services.UpdateOrder(uint(id), in); err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, nil)
}

// RefundBarberOrder 整单退款（POST /orders/:id/refund）。
func RefundBarberOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的订单ID")
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	order, err := services.RefundOrder(uint(id), req.Reason, currentOperatorID(c))
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, order)
}

// PartialRefundBarberOrder 订单部分退款（POST /orders/:id/partial-refund）。
//
// 支持两种入口：按明细行勾选（refund_mode = 1，金额由前端按所选行小计合计传入，后端复核）
// 与直接输入金额（refund_mode = 2）。
func PartialRefundBarberOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的订单ID")
		return
	}

	var req struct {
		AmountCents int64  `json:"amount_cents"`
		Reason      string `json:"reason"`
		RefundMode  int    `json:"refund_mode"`
		ItemIDs     []uint `json:"item_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if req.RefundMode != models.RefundModeItems && req.RefundMode != models.RefundModeAmount {
		utils.Fail(c, 400, "退款方式取值非法")
		return
	}

	order, err := services.PartialRefundOrder(uint(id), services.PartialRefundInput{
		AmountCents: req.AmountCents,
		Reason:      req.Reason,
		RefundMode:  req.RefundMode,
		ItemIDs:     req.ItemIDs,
	}, currentOperatorID(c))
	if err != nil {
		failOrderErr(c, err)
		return
	}
	utils.Success(c, order)
}
