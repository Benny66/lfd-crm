// 理发店储值（充值、余额流水、手工调整、导出）与次卡的 HTTP 层。
package controllers

import (
	"base-backend/middleware"
	"base-backend/services"
	"base-backend/utils"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
)

// ==================== 充值 ====================

// GetBarberRechargeList 充值记录列表（GET /recharges）。
func GetBarberRechargeList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	accountID, _ := strconv.Atoi(c.Query("account_id"))
	memberID, _ := strconv.Atoi(c.Query("member_id"))
	start, err := parseDatePtr(c.Query("start"))
	if err != nil {
		utils.Fail(c, 400, "开始日期格式错误，应为 yyyy-MM-dd")
		return
	}
	end, err := parseDatePtr(c.Query("end"))
	if err != nil {
		utils.Fail(c, 400, "结束日期格式错误，应为 yyyy-MM-dd")
		return
	}

	list, total, err := services.GetRechargeList(page, pageSize, services.RechargeListFilter{
		AccountID: uint(accountID),
		MemberID:  uint(memberID),
		Start:     start,
		End:       end,
	}, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// CreateBarberRecharge 充值（POST /recharges）。
func CreateBarberRecharge(c *gin.Context) {
	var req struct {
		AccountID         uint   `json:"account_id" binding:"required"`
		MemberID          uint   `json:"member_id" binding:"required"`
		PrincipalCents    int64  `json:"principal_cents"`
		GiftCents         int64  `json:"gift_cents"`
		PayMethod         int    `json:"pay_method" binding:"required"`
		ActivityName      string `json:"activity_name"`
		PrepaidContractNo string `json:"prepaid_contract_no"`
		PurchaserName     string `json:"purchaser_name"`
		PurchaserIDType   string `json:"purchaser_id_type"`
		PurchaserIDNo     string `json:"purchaser_id_no"`
		PurchaserPhone    string `json:"purchaser_phone"`
		ShareNotified     bool   `json:"share_notified"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	recharge, err := services.CreateRecharge(services.CreateRechargeInput{
		AccountID:         req.AccountID,
		MemberID:          req.MemberID,
		PrincipalCents:    req.PrincipalCents,
		GiftCents:         req.GiftCents,
		PayMethod:         req.PayMethod,
		ActivityName:      req.ActivityName,
		PrepaidContractNo: req.PrepaidContractNo,
		PurchaserName:     req.PurchaserName,
		PurchaserIDType:   req.PurchaserIDType,
		PurchaserIDNo:     req.PurchaserIDNo,
		PurchaserPhone:    req.PurchaserPhone,
		ShareNotified:     req.ShareNotified,
		OperatorID:        currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, recharge)
}

// ==================== 余额流水 ====================

// GetBarberBalanceLedgerList 余额流水查询（GET /balance_ledgers）。
func GetBarberBalanceLedgerList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	accountID, _ := strconv.Atoi(c.Query("account_id"))
	memberID, _ := strconv.Atoi(c.Query("member_id"))
	changeType, _ := strconv.Atoi(c.Query("change_type"))
	start, err := parseDatePtr(c.Query("start"))
	if err != nil {
		utils.Fail(c, 400, "开始日期格式错误，应为 yyyy-MM-dd")
		return
	}
	end, err := parseDatePtr(c.Query("end"))
	if err != nil {
		utils.Fail(c, 400, "结束日期格式错误，应为 yyyy-MM-dd")
		return
	}

	list, total, err := services.GetBalanceLedgerList(page, pageSize, services.BalanceLedgerFilter{
		AccountID:  uint(accountID),
		MemberID:   uint(memberID),
		ChangeType: changeType,
		Start:      start,
		End:        end,
	}, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// AdjustBarberBalance 余额手工调整（POST /balance_ledgers/adjust）。
//
// 「仅店主」由路由权限码 recharges:adjust 保证。
func AdjustBarberBalance(c *gin.Context) {
	var req struct {
		AccountID            uint   `json:"account_id" binding:"required"`
		PrincipalChangeCents int64  `json:"principal_change_cents"`
		GiftChangeCents      int64  `json:"gift_change_cents"`
		Reason               string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	ledger, err := services.AdjustBalance(services.AdjustBalanceInput{
		AccountID:            req.AccountID,
		PrincipalChangeCents: req.PrincipalChangeCents,
		GiftChangeCents:      req.GiftChangeCents,
		Reason:               req.Reason,
		OperatorID:           currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, ledger)
}

// MarkBarberLedgerNotified 补登记「已当面告知客户」（PUT /balance_ledgers/:id/notify）。
func MarkBarberLedgerNotified(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的流水ID")
		return
	}

	if err := services.MarkLedgerNotified(uint(id), currentOperatorID(c)); err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, nil)
}

// RefundBarberRecharge 充值退款（POST /recharges/:id/refund）。
//
// 只退本金、赠送金保留；一笔充值只允许退一次；等级不因退款下调。
func RefundBarberRecharge(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		utils.Fail(c, 400, "无效的充值记录ID")
		return
	}

	var req struct {
		AmountCents int64  `json:"amount_cents"`
		Reason      string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	recharge, err := services.RefundRecharge(uint(id), req.AmountCents, req.Reason, currentOperatorID(c))
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, recharge)
}

// ExportBarberBalance 导出账户储值与流水（GET /balance_ledgers/export）。
//
// 二次验证：重新校验当前登录用户的登录密码（design 第十三节）。
// 密码 MUST 走请求头 X-Confirm-Password，不进 query（会落 access log）
// 也不进 body（基座 OperationLogger 会记 req_body）。
func ExportBarberBalance(c *gin.Context) {
	accountID, err := strconv.Atoi(c.Query("account_id"))
	if err != nil || accountID <= 0 {
		utils.Fail(c, 400, "必须指定要导出的账户")
		return
	}

	operatorID := currentOperatorID(c)
	if !services.VerifyOperatorPassword(operatorID, c.GetHeader("X-Confirm-Password")) {
		utils.FailWithStatus(c, 403, 403, "二次验证失败：请提供正确的登录密码")
		return
	}

	content, filename, err := services.ExportAccountBalance(uint(accountID), operatorID)
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}

	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(filename))
	c.Data(200, "text/csv; charset=utf-8", content)
}

// ==================== 次卡 ====================

// GetBarberCardList 次卡列表（GET /cards）。
func GetBarberCardList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	accountID, _ := strconv.Atoi(c.Query("account_id"))
	status, _ := strconv.Atoi(c.Query("status"))

	list, total, err := services.GetCardList(page, pageSize, services.CardListFilter{
		AccountID: uint(accountID),
		Status:    status,
	}, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// CreateBarberCard 购买次卡（POST /cards）。
func CreateBarberCard(c *gin.Context) {
	var req struct {
		AccountID  uint  `json:"account_id" binding:"required"`
		MemberID   uint  `json:"member_id"`
		ItemID     uint  `json:"item_id" binding:"required"`
		TotalTimes int   `json:"total_times"`
		PriceCents int64 `json:"price_cents"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	card, err := services.CreateCard(services.CreateCardInput{
		AccountID:  req.AccountID,
		MemberID:   req.MemberID,
		ItemID:     req.ItemID,
		TotalTimes: req.TotalTimes,
		PriceCents: req.PriceCents,
		OperatorID: currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, card)
}
