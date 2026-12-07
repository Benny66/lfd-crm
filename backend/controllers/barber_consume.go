// 一次消费（PC 统一录入）的 HTTP 层。
//
// 分层铁律：本文件不写业务逻辑、不直接操作 GORM，只解析请求、调用 service、组装响应。
package controllers

import (
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
)

// failConsumeErr 把组合 service 错误转成业务码：
// 订单/成员/理发记录/积分流水不存在 → 404，其余 → 400（HTTP 均为 200，沿用统一响应协议）。
func failConsumeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrOrderNotFound),
		errors.Is(err, services.ErrMemberNotFound),
		errors.Is(err, services.ErrHaircutNotFound),
		errors.Is(err, services.ErrPointsLedgerNotFound):
		utils.Fail(c, 404, err.Error())
	default:
		utils.Fail(c, 400, err.Error())
	}
}

// consumeRequest 一次消费保存/编辑的请求体。
//
// 本结构只声明 member/stylist/order_source/items/payments/remark 与理发档案字段，
// 不声明任何积分或余额字段：请求体夹带的 points_earned / points_balance /
// principal_balance / gift_balance 等因无对应字段被 ShouldBindJSON 自然忽略，
// 积分与余额一律由服务端按既有规则生成。
type consumeRequest struct {
	MemberID      uint   `json:"member_id"`
	StylistID     uint   `json:"stylist_id"`
	OrderSource   int    `json:"order_source"`
	DiscountCents int64  `json:"discount_cents"`
	Remark        string `json:"remark"`
	Items         []struct {
		ItemID        uint  `json:"item_id"`
		Qty           int   `json:"qty"`
		DiscountCents int64 `json:"discount_cents"`
	} `json:"items"`
	Payments []struct {
		Method      int   `json:"method"`
		AmountCents int64 `json:"amount_cents"`
		CardID      uint  `json:"card_id"`
		CardTimes   int   `json:"card_times"`
	} `json:"payments"`

	ServiceDate     string   `json:"service_date"`
	StyleTags       []string `json:"style_tags"`
	Formula         string   `json:"formula"`
	DurationMinutes int      `json:"duration_minutes"`
	Satisfaction    int      `json:"satisfaction"`
	Feedback        string   `json:"feedback"`
}

// toInput 转成 service 入参。OperatorID 由 handler 从登录态注入，不接收客户端值。
func (r consumeRequest) toInput() services.ConsumeInput {
	items := make([]services.OrderItemInput, 0, len(r.Items))
	for _, it := range r.Items {
		items = append(items, services.OrderItemInput{
			ItemID:        it.ItemID,
			Qty:           it.Qty,
			DiscountCents: it.DiscountCents,
		})
	}
	payments := make([]services.PaymentInput, 0, len(r.Payments))
	for _, p := range r.Payments {
		payments = append(payments, services.PaymentInput{
			Method:      p.Method,
			AmountCents: p.AmountCents,
			CardID:      p.CardID,
			CardTimes:   p.CardTimes,
		})
	}
	return services.ConsumeInput{
		MemberID:        r.MemberID,
		StylistID:       r.StylistID,
		OrderSource:     r.OrderSource,
		Items:           items,
		DiscountCents:   r.DiscountCents,
		Payments:        payments,
		Remark:          r.Remark,
		ServiceDate:     r.ServiceDate,
		StyleTags:       r.StyleTags,
		Formula:         r.Formula,
		DurationMinutes: r.DurationMinutes,
		Satisfaction:    r.Satisfaction,
		Feedback:        r.Feedback,
	}
}

// CreateBarberConsume 一次消费保存（POST /consume）。
func CreateBarberConsume(c *gin.Context) {
	var req consumeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	in := req.toInput()
	in.OperatorID = currentOperatorID(c)

	result, err := services.CreateConsume(in)
	if err != nil {
		failConsumeErr(c, err)
		return
	}
	utils.Success(c, result)
}

// UpdateBarberConsume 按订单 id 就地编辑一次消费（PUT /consume/:order_id）。
func UpdateBarberConsume(c *gin.Context) {
	orderID, err := strconv.Atoi(c.Param("order_id"))
	if err != nil || orderID <= 0 {
		utils.Fail(c, 400, "订单 id 不合法")
		return
	}
	var req consumeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := services.UpdateConsumeByOrder(uint(orderID), req.toInput(), currentOperatorID(c)); err != nil {
		failConsumeErr(c, err)
		return
	}
	utils.Success(c, gin.H{"order_id": orderID})
}
