// 理发店积分流水的 HTTP 层。
package controllers

import (
	"base-backend/middleware"
	"base-backend/services"
	"base-backend/utils"
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetBarberPointsLedgerList 积分流水查询（GET /points_ledgers）。
func GetBarberPointsLedgerList(c *gin.Context) {
	page, pageSize := utils.GetPageParams(c.Query("page"), c.Query("page_size"))
	accountID, _ := strconv.Atoi(c.Query("account_id"))
	memberID, _ := strconv.Atoi(c.Query("member_id"))
	changeType, _ := strconv.Atoi(c.Query("change_type"))
	source, _ := strconv.Atoi(c.Query("source"))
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

	list, total, err := services.GetPointsLedgerList(page, pageSize, services.PointsLedgerFilter{
		AccountID:  uint(accountID),
		MemberID:   uint(memberID),
		ChangeType: changeType,
		Source:     source,
		Start:      start,
		End:        end,
	}, middleware.GetDataScope(c))
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.SuccessPage(c, list, total, page, pageSize)
}

// GetBarberPointsLedger 积分流水详情（GET /points_ledgers/:id）。
func GetBarberPointsLedger(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.Fail(c, 400, "无效的流水ID")
		return
	}

	ledger, err := services.GetPointsLedger(uint(id))
	if err != nil {
		if errors.Is(err, services.ErrPointsLedgerNotFound) {
			utils.Fail(c, 404, err.Error())
			return
		}
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, ledger)
}

// AdjustBarberPoints 积分手工调整（POST /points_ledgers/adjust）。
//
// 「仅店主」由路由权限码 points_ledgers:adjust 保证。
func AdjustBarberPoints(c *gin.Context) {
	var req struct {
		AccountID uint   `json:"account_id" binding:"required"`
		Amount    int    `json:"amount"`
		Reason    string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Fail(c, 400, "参数错误: "+err.Error())
		return
	}

	ledger, err := services.AdjustPoints(services.AdjustPointsInput{
		AccountID:  req.AccountID,
		Amount:     req.Amount,
		Reason:     req.Reason,
		OperatorID: currentOperatorID(c),
	})
	if err != nil {
		utils.Fail(c, 400, err.Error())
		return
	}
	utils.Success(c, ledger)
}

// VerifyBarberPointsConsistency 积分一致性校验（POST /points_ledgers/verify）。
//
// 仅店主可触发（权限码 points_ledgers:verify）。
func VerifyBarberPointsConsistency(c *gin.Context) {
	result, err := services.VerifyPointsConsistency()
	if err != nil {
		utils.Fail(c, 500, err.Error())
		return
	}
	utils.Success(c, result)
}
