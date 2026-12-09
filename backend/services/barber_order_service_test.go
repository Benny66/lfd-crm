package services

import (
	"base-backend/database"
	"base-backend/models"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// enableConsumeRule 只启用消费获取规则（对齐 spec 中「实收 12800 分发放 128 积分」的场景）。
func enableConsumeRule(t *testing.T) {
	t.Helper()
	database.DB.Create(&models.BarberPointsRule{
		RuleKey: models.PointsRuleKeyConsume, Name: "消费获取", PointsValue: 1, Enabled: true,
	})
}

// enablePointsRules 建消费获取与首单奖励两条规则。
func enablePointsRules(t *testing.T) {
	t.Helper()
	database.DB.Create(&models.BarberPointsRule{
		RuleKey: models.PointsRuleKeyConsume, Name: "消费获取", PointsValue: 1, Enabled: true,
	})
	database.DB.Create(&models.BarberPointsRule{
		RuleKey: models.PointsRuleKeyFirstVisit, Name: "首次到店奖励", PointsValue: 50, Enabled: true,
	})
}

// mustItem 建一个上架服务项目。
func mustItem(t *testing.T, name string, priceCents int64) *models.BarberServiceItem {
	t.Helper()
	item, err := CreateServiceItem(CreateServiceItemInput{Name: name, PriceCents: priceCents})
	if err != nil {
		t.Fatalf("建项目 %s 失败: %v", name, err)
	}
	return item
}

// orderInput 常用开单入参。
func orderInput(memberID, stylistID uint, items ...OrderItemInput) CreateOrderInput {
	return CreateOrderInput{
		MemberID:   memberID,
		StylistID:  stylistID,
		Items:      items,
		OperatorID: 1,
	}
}

// Test_CreateOrder_EmptyItemsRejected 空明细被拒。
func Test_CreateOrder_EmptyItemsRejected(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000001", "王姐")

	_, err := CreateOrder(orderInput(mem.ID, 1))
	if err == nil || !strings.Contains(err.Error(), "订单至少需要一个服务项目") {
		t.Fatalf("空明细必须被拒，实际 %v", err)
	}
}

// Test_CreateOrder_MemberNotFound 成员不存在返回哨兵错误（controller 转 404）。
func Test_CreateOrder_MemberNotFound(t *testing.T) {
	setupBarberTestDB(t)
	item := mustItem(t, "剪发", 12800)

	_, err := CreateOrder(orderInput(9999, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != ErrMemberNotFound {
		t.Fatalf("成员不存在应返回 ErrMemberNotFound，实际 %v", err)
	}
}

// Test_CreateOrder_OrderNoUnique 连续两笔订单单号不同且含日期序列。
func Test_CreateOrder_OrderNoUnique(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000002", "李哥")
	item := mustItem(t, "剪发", 12800)

	first, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}
	second, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}

	if first.OrderNo == second.OrderNo {
		t.Fatal("两笔订单号 MUST 不同")
	}
	if !strings.HasPrefix(first.OrderNo, "ORD") || len(first.OrderNo) < 17 {
		t.Fatalf("订单号应含前缀、日期与序列，实际 %q", first.OrderNo)
	}
}

// Test_PayOrder_CashOnly 纯现金支付：状态、成员统计、积分。
func Test_PayOrder_CashOnly(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, mem := mustCreateAccount(t, "13900000003", "张姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if order.Status != models.OrderStatusPaid {
		t.Fatalf("订单状态应为已支付，实际 %d", order.Status)
	}
	if order.PointsEarned != 128 {
		t.Fatalf("实收 12800 分应得 128 积分，实际 %d", order.PointsEarned)
	}

	var got models.BarberMember
	database.DB.First(&got, mem.ID)
	if got.TotalSpentCents != 12800 {
		t.Fatalf("累计消费应为 12800，实际 %d", got.TotalSpentCents)
	}
	if got.VisitCount != 1 {
		t.Fatalf("到店次数应为 1，实际 %d", got.VisitCount)
	}
	if got.LastVisitAt == nil {
		t.Fatal("最近到店时间 MUST 更新")
	}
}

// Test_PayOrder_SplitMismatchRejected 拆分合计不等被拒，且不产生订单与余额变动。
func Test_PayOrder_SplitMismatchRejected(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000004", "陈姐")
	item := mustItem(t, "剪发", 12800)

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{
			{Method: models.PayMethodCash, AmountCents: 10000},
			{Method: models.PayMethodWechat, AmountCents: 2000},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "支付金额合计 120.00 元与应收 128.00 元不一致") {
		t.Fatalf("拆分合计不等必须被拒并给出准确信息，实际 %v", err)
	}

	var orderCount int64
	database.DB.Model(&models.BarberOrder{}).Count(&orderCount)
	if orderCount != 0 {
		t.Fatalf("支付校验失败 MUST NOT 产生订单，实际 %d 笔", orderCount)
	}
}

// Test_PayOrder_UnsupportedMethod 非法支付方式被拒。
func Test_PayOrder_UnsupportedMethod(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000005", "赵姐")
	item := mustItem(t, "剪发", 12800)

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: 99, AmountCents: 12800}},
	)
	if err == nil || !strings.Contains(err.Error(), "不支持的支付方式") {
		t.Fatalf("非法支付方式必须被拒，实际 %v", err)
	}
}

// Test_PayOrder_StoredValueDeductsInConfiguredOrder 储值按「先扣赠送金」扣减并写两条流水。
func Test_PayOrder_StoredValueDeductsInConfiguredOrder(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000006", "周姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 10000) // 本金 50000、赠送 10000
	item := mustItem(t, "剪发", 15000)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 15000}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.GiftBalanceCents != 0 {
		t.Fatalf("赠送金余额应变为 0，实际 %d", account.GiftBalanceCents)
	}
	if account.PrincipalBalanceCents != 45000 {
		t.Fatalf("本金余额应变为 45000，实际 %d", account.PrincipalBalanceCents)
	}

	var ledgers []models.BarberBalanceLedger
	database.DB.Where("ref_no = ? AND change_type = ?", order.OrderNo, models.BalanceChangeConsume).
		Order("id ASC").Find(&ledgers)
	if len(ledgers) != 2 {
		t.Fatalf("应写入 2 条消费流水，实际 %d", len(ledgers))
	}
	if ledgers[0].GiftChangeCents != -10000 || ledgers[0].PrincipalChangeCents != 0 {
		t.Fatalf("第一条应为赠送金 -10000，实际 %+v", ledgers[0])
	}
	if ledgers[1].PrincipalChangeCents != -5000 || ledgers[1].GiftChangeCents != 0 {
		t.Fatalf("第二条应为本金 -5000，实际 %+v", ledgers[1])
	}
	for _, l := range ledgers {
		if l.MemberID != mem.ID {
			t.Fatal("储值消费流水 MUST 关联消费成员")
		}
	}
}

// Test_PayOrder_StoredValueInsufficient 储值余额不足被拒且余额不变。
func Test_PayOrder_StoredValueInsufficient(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000007", "吴姐")
	mustRecharge(t, acc.ID, mem.ID, 10000, 0)
	item := mustItem(t, "剪发", 15000)

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 15000}},
	)
	if err == nil || !strings.Contains(err.Error(), "储值余额不足，差额 50.00 元") {
		t.Fatalf("余额不足必须被拒并给出差额，实际 %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 10000 {
		t.Fatal("被拒支付 MUST NOT 改变余额")
	}
}

// Test_PayOrder_CardDeductsTimes 次卡支付扣次并写使用记录。
func Test_PayOrder_CardDeductsTimes(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000008", "郑姐")
	item := mustItem(t, "剪发", 12800)
	card, err := CreateCard(CreateCardInput{
		AccountID: acc.ID, MemberID: mem.ID, ItemID: item.ID,
		TotalTimes: 5, PriceCents: 50000, OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("购卡失败: %v", err)
	}

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 1}},
	)
	if err != nil {
		t.Fatalf("次卡支付失败: %v", err)
	}

	var got models.BarberCard
	database.DB.First(&got, card.ID)
	if got.RemainingTimes != 4 {
		t.Fatalf("剩余次数应为 4，实际 %d", got.RemainingTimes)
	}

	var usages []models.BarberCardUsage
	database.DB.Where("card_id = ?", card.ID).Find(&usages)
	if len(usages) != 1 || usages[0].OrderID != order.ID || usages[0].MemberID != mem.ID {
		t.Fatalf("次卡使用记录不符: %+v", usages)
	}
}

// Test_PayOrder_CardTimesInsufficient 次卡次数不足被拒且次数不变。
func Test_PayOrder_CardTimesInsufficient(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000009", "钱姐")
	item := mustItem(t, "剪发", 12800)
	card, _ := CreateCard(CreateCardInput{
		AccountID: acc.ID, ItemID: item.ID, TotalTimes: 1, PriceCents: 10000, OperatorID: 1,
	})

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 2}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 2}},
	)
	if err == nil || !strings.Contains(err.Error(), "次卡剩余次数不足") {
		t.Fatalf("次数不足必须被拒，实际 %v", err)
	}

	var got models.BarberCard
	database.DB.First(&got, card.ID)
	if got.RemainingTimes != 1 {
		t.Fatal("被拒支付 MUST NOT 改变次卡次数")
	}
}

// Test_PayOrder_CardItemMismatch 次卡与订单项目不匹配被拒。
func Test_PayOrder_CardItemMismatch(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000010", "孙姐")
	itemA := mustItem(t, "剪发", 12800)
	itemB := mustItem(t, "烫发", 39800)
	card, _ := CreateCard(CreateCardInput{
		AccountID: acc.ID, ItemID: itemA.ID, TotalTimes: 5, PriceCents: 50000, OperatorID: 1,
	})

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: itemB.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 1}},
	)
	if err == nil || !strings.Contains(err.Error(), "次卡与订单项目不匹配") {
		t.Fatalf("项目不匹配必须被拒，实际 %v", err)
	}
}

// Test_PayOrder_CardUsedUpStatus 次数用尽后状态变为已用尽。
func Test_PayOrder_CardUsedUpStatus(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000011", "冯姐")
	item := mustItem(t, "剪发", 12800)
	card, _ := CreateCard(CreateCardInput{
		AccountID: acc.ID, ItemID: item.ID, TotalTimes: 1, PriceCents: 10000, OperatorID: 1,
	})

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 1}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	var got models.BarberCard
	database.DB.First(&got, card.ID)
	if got.RemainingTimes != 0 || got.Status != models.CardStatusUsedUp {
		t.Fatalf("用尽后状态应为已用尽，实际 %d/%d", got.RemainingTimes, got.Status)
	}

	// 已用尽的次卡 MUST NOT 出现在可用列表
	_, total, err := GetCardList(1, 10, CardListFilter{AccountID: acc.ID, Status: models.CardStatusActive}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 0 {
		t.Fatalf("已用尽次卡 MUST NOT 出现在可用列表，实际 %d", total)
	}
}

// Test_UpdateOrder_PaidRejectsAmountChange 已支付订单改金额被拒、改备注成功。
func Test_UpdateOrder_PaidRejectsAmountChange(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	_, mem := mustCreateAccount(t, "13900000012", "褚姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	discount := int64(1000)
	err = UpdateOrder(order.ID, UpdateOrderInput{DiscountCents: &discount})
	if err == nil || !strings.Contains(err.Error(), "已支付订单不允许修改金额与项目") {
		t.Fatalf("改金额必须被拒，实际 %v", err)
	}

	var got models.BarberOrder
	database.DB.First(&got, order.ID)
	if got.PaidCents != 12800 {
		t.Fatal("被拒修改 MUST NOT 改变订单数据")
	}

	remark := "客户要求下次提前预约"
	if err := UpdateOrder(order.ID, UpdateOrderInput{Remark: &remark}); err != nil {
		t.Fatalf("改备注应成功: %v", err)
	}
	database.DB.First(&got, order.ID)
	if got.Remark != remark || got.PaidCents != 12800 {
		t.Fatalf("备注应更新且金额不变，实际 %q / %d", got.Remark, got.PaidCents)
	}
}

// Test_RefundOrder_CashRollsBackPointsAndStats 现金订单整单退款回滚积分与统计。
func Test_RefundOrder_CashRollsBackPointsAndStats(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000013", "卫姐")
	item := mustItem(t, "剪发", 12800)
	database.DB.Create(&models.User{Username: "admin", Password: "x", Status: 1})

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	refunded, err := RefundOrder(order.ID, "客户投诉", 1)
	if err != nil {
		t.Fatalf("退款失败: %v", err)
	}
	if refunded.Status != models.OrderStatusRefunded {
		t.Fatalf("订单状态应为已退款，实际 %d", refunded.Status)
	}

	var member models.BarberMember
	database.DB.First(&member, mem.ID)
	if member.TotalSpentCents != 0 || member.VisitCount != 0 {
		t.Fatalf("成员统计应回滚，实际 %d / %d", member.TotalSpentCents, member.VisitCount)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 0 {
		t.Fatalf("积分应扣回至 0，实际 %d", account.PointsBalance)
	}

	var rollbackLedgers []models.BarberPointsLedger
	database.DB.Where("ref_no = ? AND source = ?", order.OrderNo, models.PointsSourceRefundRollback).
		Find(&rollbackLedgers)
	if len(rollbackLedgers) != 1 {
		t.Fatalf("应写入 1 条积分回滚流水，实际 %d", len(rollbackLedgers))
	}

	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionRefund).Find(&audits)
	if len(audits) != 1 || audits[0].TargetNo != order.OrderNo {
		t.Fatalf("退款 MUST 写审计日志并关联订单号，实际 %+v", audits)
	}
}

// Test_RefundOrder_StoredValueReturnsBalance 储值订单退款退回余额。
func Test_RefundOrder_StoredValueReturnsBalance(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000014", "蒋姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)
	item := mustItem(t, "剪发", 15000)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 15000}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	if _, err := RefundOrder(order.ID, "服务未完成", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 50000 {
		t.Fatalf("本金余额应退回 50000，实际 %d", account.PrincipalBalanceCents)
	}

	var refundLedgers []models.BarberBalanceLedger
	database.DB.Where("ref_no = ? AND change_type = ?", order.OrderNo, models.BalanceChangeRefund).
		Find(&refundLedgers)
	if len(refundLedgers) != 1 || refundLedgers[0].PrincipalChangeCents != 15000 {
		t.Fatalf("退款流水不符: %+v", refundLedgers)
	}
}

// Test_RefundOrder_CardReturnsTimes 次卡订单退款退回次数并恢复状态。
func Test_RefundOrder_CardReturnsTimes(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000015", "沈姐")
	item := mustItem(t, "剪发", 12800)
	card, _ := CreateCard(CreateCardInput{
		AccountID: acc.ID, ItemID: item.ID, TotalTimes: 1, PriceCents: 10000, OperatorID: 1,
	})

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 1}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	if _, err := RefundOrder(order.ID, "客户改期", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	var got models.BarberCard
	database.DB.First(&got, card.ID)
	if got.RemainingTimes != 1 || got.Status != models.CardStatusActive {
		t.Fatalf("次卡次数应退回且状态恢复有效，实际 %d / %d", got.RemainingTimes, got.Status)
	}
}

// Test_RefundOrder_RejectsDuplicateAndEmptyReason 重复退款与未填原因被拒。
func Test_RefundOrder_RejectsDuplicateAndEmptyReason(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000016", "韩姐")
	item := mustItem(t, "剪发", 12800)

	order, _ := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)

	if _, err := RefundOrder(order.ID, "  ", 1); err == nil ||
		!strings.Contains(err.Error(), "退款必须填写原因") {
		t.Fatalf("未填原因必须被拒，实际 %v", err)
	}

	if _, err := RefundOrder(order.ID, "首次退款", 1); err != nil {
		t.Fatalf("首次退款应成功: %v", err)
	}

	_, err := RefundOrder(order.ID, "重复退款", 1)
	if err == nil || !strings.Contains(err.Error(), "该订单已退款") {
		t.Fatalf("重复退款必须被拒，实际 %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 0 {
		t.Fatal("重复退款 MUST NOT 产生积分变动")
	}
}

// Test_PayOrder_RollbackOnMidwayFailure 支付中途失败时余额、积分、次卡、统计全部回滚。
func Test_PayOrder_RollbackOnMidwayFailure(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000017", "杨姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)
	itemA := mustItem(t, "剪发", 10000)
	itemB := mustItem(t, "烫发", 20000)
	card, _ := CreateCard(CreateCardInput{
		AccountID: acc.ID, ItemID: itemB.ID, TotalTimes: 1, PriceCents: 20000, OperatorID: 1,
	})

	// 组合支付：储值 10000（会先扣成功）+ 次卡扣 2 次（余额只有 1 次 → 中途失败）
	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1,
			OrderItemInput{ItemID: itemA.ID, Qty: 1},
			OrderItemInput{ItemID: itemB.ID, Qty: 2},
		),
		[]PaymentInput{
			{Method: models.PayMethodPrincipal, AmountCents: 10000},
			{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 2},
		},
	)
	if err == nil {
		t.Fatal("次卡次数不足应导致整笔支付失败")
	}

	// 订单、明细、支付行 MUST 全部不存在
	var orderCount, itemCount, paymentCount, ledgerCount int64
	database.DB.Model(&models.BarberOrder{}).Count(&orderCount)
	database.DB.Model(&models.BarberOrderItem{}).Count(&itemCount)
	database.DB.Model(&models.BarberOrderPayment{}).Count(&paymentCount)
	database.DB.Model(&models.BarberBalanceLedger{}).
		Where("change_type = ?", models.BalanceChangeConsume).Count(&ledgerCount)
	if orderCount != 0 || itemCount != 0 || paymentCount != 0 || ledgerCount != 0 {
		t.Fatalf("回滚不彻底：订单 %d / 明细 %d / 支付 %d / 消费流水 %d",
			orderCount, itemCount, paymentCount, ledgerCount)
	}

	// 余额、积分、次卡、成员统计 MUST 回到原值
	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PrincipalBalanceCents != 50000 || account.PointsBalance != 0 {
		t.Fatalf("余额或积分未回滚：%d / %d", account.PrincipalBalanceCents, account.PointsBalance)
	}

	var gotCard models.BarberCard
	database.DB.First(&gotCard, card.ID)
	if gotCard.RemainingTimes != 1 || gotCard.Status != models.CardStatusActive {
		t.Fatalf("次卡未回滚：%d / %d", gotCard.RemainingTimes, gotCard.Status)
	}

	var member models.BarberMember
	database.DB.First(&member, mem.ID)
	if member.TotalSpentCents != 0 || member.VisitCount != 0 || member.LastVisitAt != nil {
		t.Fatalf("成员统计未回滚：%d / %d / %v", member.TotalSpentCents, member.VisitCount, member.LastVisitAt)
	}
}

// Test_GetOrderList_FilterAndScope 订单列表筛选与数据范围。
func Test_GetOrderList_FilterAndScope(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	_, mem := mustCreateAccount(t, "13900000018", "朱姐")
	item := mustItem(t, "剪发", 12800)
	// 开单自 barber-gap-order-refund 起强制校验发型师：建两个启用员工（id 7 / 8）
	mustStylist(t, 7, "发型师七")
	mustStylist(t, 8, "发型师八")

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 7, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 8, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodWechat, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	// self 档只看自己的订单
	_, total, err := GetOrderList(1, 10, OrderListFilter{}, &models.DataScope{SelfID: 7})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("self 档应只看到本人 1 笔订单，实际 %d", total)
	}

	// nil scope 必须空集（fail-closed）
	_, nilTotal, err := GetOrderList(1, 10, OrderListFilter{}, nil)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if nilTotal != 0 {
		t.Fatalf("nil scope MUST 返回空集，实际 %d", nilTotal)
	}

	// 按支付方式筛选：组合支付订单不应被 JOIN 放大成多行
	_, wechatTotal, err := GetOrderList(1, 10, OrderListFilter{PayMethod: models.PayMethodWechat}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if wechatTotal != 1 {
		t.Fatalf("微信支付应只有 1 笔，实际 %d", wechatTotal)
	}
}

// Test_GetOrderDetail_ContainsSplitAndLedgers 订单详情含支付拆分与流水。
func Test_GetOrderDetail_ContainsSplitAndLedgers(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, mem := mustCreateAccount(t, "13900000019", "秦姐")
	mustRecharge(t, acc.ID, mem.ID, 50000, 0)
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{
			{Method: models.PayMethodCash, AmountCents: 2800},
			{Method: models.PayMethodPrincipal, AmountCents: 10000},
		},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	detail, err := GetOrderDetail(order.ID)
	if err != nil {
		t.Fatalf("查询详情失败: %v", err)
	}
	if len(detail.Items) != 1 {
		t.Fatalf("应含 1 条明细，实际 %d", len(detail.Items))
	}
	if len(detail.Payments) != 2 {
		t.Fatalf("组合支付应含 2 条拆分，实际 %d", len(detail.Payments))
	}
	if len(detail.BalanceLedgers) == 0 {
		t.Fatal("应含储值消费流水")
	}
	if len(detail.PointsLedgers) == 0 {
		t.Fatal("应含积分流水")
	}

	if _, err := GetOrderDetail(9999); err != ErrOrderNotFound {
		t.Fatalf("不存在的订单应返回 ErrOrderNotFound，实际 %v", err)
	}
}

// Test_PayOrder_FirstVisitBonusOnlyOnce 首单奖励只发一次。
func Test_PayOrder_FirstVisitBonusOnlyOnce(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t) // 消费 1 分/元 + 首单 50 分
	acc, mem := mustCreateAccount(t, "13900000020", "许姐")
	item := mustItem(t, "剪发", 12800)

	first, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("首单支付失败: %v", err)
	}
	if first.PointsEarned != 178 { // 128 消费 + 50 首单
		t.Fatalf("首单应得 178 积分，实际 %d", first.PointsEarned)
	}

	second, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("第二单支付失败: %v", err)
	}
	if second.PointsEarned != 128 {
		t.Fatalf("第二单不应再发首单奖励，应得 128 积分，实际 %d", second.PointsEarned)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 306 {
		t.Fatalf("积分余额应为 306，实际 %d", account.PointsBalance)
	}
}

// Test_RefundOrder_StoreValueReturnedOriginalWay 储值退款原路退回：
// 消费时按「先扣赠送金」拆成赠送金 + 本金，退款 MUST 按同一拆分退回，
// 否则客户用赠送金消费后会把赠送金「换成」本金（资产凭空增值）。
func Test_RefundOrder_StoreValueReturnedOriginalWay(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900000088", "原路退回")
	mustRecharge(t, acc.ID, mem.ID, 100000, 10000) // 本金 1000 元 + 赠送 100 元
	item := mustItem(t, "剪发", 12800)

	// 储值付 128 元：先扣赠送金 100 元，再扣本金 28 元
	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}

	var before models.BarberAccount
	database.DB.First(&before, acc.ID)
	if before.GiftBalanceCents != 0 || before.PrincipalBalanceCents != 97200 {
		t.Fatalf("消费后余额应为 本金 97200 / 赠送 0，实际 %d / %d",
			before.PrincipalBalanceCents, before.GiftBalanceCents)
	}

	if _, err := RefundOrder(order.ID, "测试原路退回", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if after.PrincipalBalanceCents != 100000 || after.GiftBalanceCents != 10000 {
		t.Fatalf("退款后余额应恢复为 本金 100000 / 赠送 10000，实际 %d / %d",
			after.PrincipalBalanceCents, after.GiftBalanceCents)
	}
}

// Test_CreateOrder_RequiresStylist 未选发型师被拒（barber-gap-order-refund 2.1）。
func Test_CreateOrder_RequiresStylist(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900001001", "王姐")
	item := mustItem(t, "剪发", 12800)

	_, err := CreateOrder(orderInput(mem.ID, 0, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err == nil || !strings.Contains(err.Error(), "必须选择发型师") {
		t.Fatalf("未选发型师必须被拒，实际 %v", err)
	}

	var count int64
	database.DB.Model(&models.BarberOrder{}).Count(&count)
	if count != 0 {
		t.Fatalf("被拒后 MUST NOT 产生订单，实际 %d 笔", count)
	}
}

// Test_CreateOrder_StylistNotFoundOrDisabled 发型师不存在或已停用被拒。
func Test_CreateOrder_StylistNotFoundOrDisabled(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900001002", "李哥")
	item := mustItem(t, "剪发", 12800)

	// 不存在
	_, err := CreateOrder(orderInput(mem.ID, 9999, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err == nil || !strings.Contains(err.Error(), "发型师不存在或已停用") {
		t.Fatalf("不存在的发型师必须被拒，实际 %v", err)
	}

	// 已停用
	mustStylistDisabled(t, 2, "离职Tony")
	_, err = CreateOrder(orderInput(mem.ID, 2, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err == nil || !strings.Contains(err.Error(), "发型师不存在或已停用") {
		t.Fatalf("停用发型师必须被拒，实际 %v", err)
	}
}

// Test_GetStylistList_OnlyEnabled 候选列表只返回启用员工。
func Test_GetStylistList_OnlyEnabled(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t) // 候选与取名已改从员工表取，旧用例补默认员工
	mustStylistDisabled(t, 2, "离职Tony")

	list, err := GetStylistList()
	if err != nil {
		t.Fatalf("查候选列表失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 || list[0].RealName != "Tony" {
		t.Fatalf("候选列表应只含启用员工 Tony，实际 %+v", list)
	}
}

// Test_GetOrderList_StylistNameFallback 历史订单 stylist_id = 0 展示为「未指定」。
func Test_GetOrderList_StylistNameFallback(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t) // stylist_id=1 现在是员工 id
	_, mem := mustCreateAccount(t, "13900001003", "张姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}

	list, total, err := GetOrderList(1, 10, OrderListFilter{}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("应返回 1 笔订单，实际 total=%d len=%d", total, len(list))
	}
	if list[0].StylistName != "Tony" || list[0].MemberName != "张姐" {
		t.Fatalf("展示名不符，实际 stylist=%q member=%q", list[0].StylistName, list[0].MemberName)
	}

	// 把历史数据改成 stylist_id = 0（模拟 barber-core 时期的订单）
	database.DB.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Update("stylist_id", 0)

	list, _, err = GetOrderList(1, 10, OrderListFilter{}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if list[0].StylistName != StylistUnassigned {
		t.Fatalf("历史订单应展示「未指定」，实际 %q", list[0].StylistName)
	}

	detail, err := GetOrderDetail(order.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if detail.StylistName != StylistUnassigned {
		t.Fatalf("详情应展示「未指定」，实际 %q", detail.StylistName)
	}
}

// mustCandidateUser 建指定状态的账号（status=0 用显式 Update 写）。
func mustCandidateUser(t *testing.T, username string, status int) models.User {
	t.Helper()
	u := models.User{
		Username: username, Password: "x", RealName: username + "-real",
		Status: status, OpenID: "cand-" + username,
	}
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatalf("建用户 %s 失败: %v", username, err)
	}
	if status != 1 {
		if err := database.DB.Model(&models.User{}).Where("id = ?", u.ID).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		u.Status = status
	}
	return u
}

// Test_GetStylistList_OnlyActiveBarbersWithEnabledAccounts 候选只含在岗发型师；
// 关联账号启用时才入选，未关联账号的发型师仍可入选。
func Test_GetStylistList_OnlyActiveBarbersWithEnabledAccounts(t *testing.T) {
	setupBarberTestDB(t)
	ensureStaffTable(t)

	// user_id 唯一：每名关联员工都需要独立账号。
	enabled := mustCandidateUser(t, "cand-on", 1)
	enabledOff := mustCandidateUser(t, "cand-on-off", 1)
	enabledMgr := mustCandidateUser(t, "cand-on-mgr", 1)
	disabled := mustCandidateUser(t, "cand-off", 0)
	enabledID, offID, mgrID, disabledID := enabled.ID, enabledOff.ID, enabledMgr.ID, disabled.ID

	active := mustBarberStaff(t, 11, "CAND-1", "在岗阿伦", &enabledID, models.StaffTypeBarber, models.StaffStatusOn)
	mustBarberStaff(t, 12, "CAND-2", "离职米娅", &offID, models.StaffTypeBarber, models.StaffStatusOff)
	mustBarberStaff(t, 13, "CAND-3", "店长", &mgrID, models.StaffTypeManager, models.StaffStatusOn)
	mustBarberStaff(t, 14, "CAND-4", "账号停用", &disabledID, models.StaffTypeBarber, models.StaffStatusOn)
	unlinked := mustBarberStaff(t, 15, "CAND-5", "未关联凯文", nil, models.StaffTypeBarber, models.StaffStatusOn)

	list, err := GetStylistList()
	if err != nil {
		t.Fatalf("查候选列表失败: %v", err)
	}
	got := make([]uint, 0, len(list))
	for _, s := range list {
		got = append(got, s.ID)
	}
	want := []uint{active.ID, unlinked.ID}
	if len(got) != len(want) {
		t.Fatalf("候选应只含在岗发型师 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("候选应按 staff.id 升序，期望 %v，实际 %v", want, got)
		}
	}
}

// Test_GetStylistList_IncludesUsername 候选项补 username，且 JSON 契约保持
// id / real_name / username 三个 key。
func Test_GetStylistList_IncludesUsername(t *testing.T) {
	setupBarberTestDB(t)
	ensureStaffTable(t)
	// setupBarberTestDB 已建 user.id=1 / username=stylist1。
	uid := uint(1)
	staff := mustBarberStaff(t, 21, "CAND-USER", "Tony", &uid, models.StaffTypeBarber, models.StaffStatusOn)

	list, err := GetStylistList()
	if err != nil {
		t.Fatalf("查候选列表失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != staff.ID || list[0].RealName != "Tony" || list[0].Username != "stylist1" {
		t.Fatalf("候选应带员工姓名与关联账号 username，实际 %+v", list)
	}
	raw, err := json.Marshal(list[0])
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "real_name", "username"} {
		if _, ok := obj[key]; !ok {
			t.Errorf("候选 JSON 缺少 key %q：%s", key, raw)
		}
	}
}

// Test_OrderStylistName_UsesStaffFirst 订单列表与详情取名优先取员工姓名，
// 而不是关联账号的 real_name；直接写库绕开写入校验（本批只改取名源）。
func Test_OrderStylistName_UsesStaffFirst(t *testing.T) {
	setupBarberTestDB(t)
	ensureStaffTable(t)
	acc, mem := mustCreateAccount(t, "13900002001", "王姐")
	mustItem(t, "剪发", 12800)

	user := mustCandidateUser(t, "order-name-user", 1)
	uid := user.ID
	staff := mustBarberStaff(t, 31, "ORD-NAME", "员工阿伦", &uid, models.StaffTypeBarber, models.StaffStatusOn)

	order := models.BarberOrder{
		OrderNo: "ORD-NAME-1", MemberID: mem.ID, AccountID: acc.ID, StylistID: staff.ID,
		OrderSource: models.OrderSourceWalkIn, ReceivableCents: 12800, PaidCents: 12800,
		Status: models.OrderStatusPaid, OperatorID: 1,
	}
	if err := database.DB.Create(&order).Error; err != nil {
		t.Fatalf("建订单失败: %v", err)
	}

	list, total, err := GetOrderList(1, 10, OrderListFilter{}, &models.DataScope{All: true})
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("查列表失败: err=%v total=%d len=%d", err, total, len(list))
	}
	if list[0].StylistName != "员工阿伦" {
		t.Errorf("列表应取员工姓名，实际 %q", list[0].StylistName)
	}
	detail, err := GetOrderDetail(order.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if detail.StylistName != "员工阿伦" {
		t.Errorf("详情应取员工姓名，实际 %q", detail.StylistName)
	}
}

// Test_OrderStylistName_UnassignedStillShown 历史订单 stylist_id=0 仍显示「未指定」。
func Test_OrderStylistName_UnassignedStillShown(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13900002002", "李姐")

	order := models.BarberOrder{
		OrderNo: "ORD-UNASSIGNED-1", MemberID: mem.ID, AccountID: acc.ID, StylistID: 0,
		OrderSource: models.OrderSourceWalkIn, ReceivableCents: 5000, PaidCents: 5000,
		Status: models.OrderStatusPaid, OperatorID: 1,
	}
	if err := database.DB.Create(&order).Error; err != nil {
		t.Fatalf("建订单失败: %v", err)
	}

	list, _, err := GetOrderList(1, 10, OrderListFilter{}, &models.DataScope{All: true})
	if err != nil || len(list) != 1 {
		t.Fatalf("查列表失败: err=%v len=%d", err, len(list))
	}
	if list[0].StylistName != StylistUnassigned {
		t.Errorf("未指定订单应显示 %q，实际 %q", StylistUnassigned, list[0].StylistName)
	}
	detail, err := GetOrderDetail(order.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if detail.StylistName != StylistUnassigned {
		t.Errorf("未指定订单详情应显示 %q，实际 %q", StylistUnassigned, detail.StylistName)
	}
}

// ==================== 部分退款（barber-gap-order-refund 第 3 组） ====================

// mustPaidOrder 建一笔已支付订单：储值支付（先扣赠送金），返回订单。
func mustPaidStoreOrder(t *testing.T, phone string, principal, gift, payCents int64) (*models.BarberAccount, *models.BarberMember, *models.BarberOrder) {
	t.Helper()
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, phone, "部分退款客户")
	mustRecharge(t, acc.ID, mem.ID, principal, gift)
	item := mustItem(t, "剪发", payCents)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: payCents}},
	)
	if err != nil {
		t.Fatalf("开单支付失败: %v", err)
	}
	return acc, mem, order
}

// Test_PartialRefund_ProportionalRollback 按比例回滚储值、积分与成员统计。
func Test_PartialRefund_ProportionalRollback(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem, order := mustPaidStoreOrder(t, "13900002001", 100000, 20000, 12800)

	// 消费 12800 全部走赠送金（门店默认先扣赠送金）
	var before models.BarberAccount
	database.DB.First(&before, acc.ID)
	if before.GiftBalanceCents != 7200 || before.PrincipalBalanceCents != 100000 {
		t.Fatalf("消费后余额应为 本金 100000 / 赠送 7200，实际 %d / %d",
			before.PrincipalBalanceCents, before.GiftBalanceCents)
	}

	got, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 6400,
		Reason:      "客户只做了一半项目",
		RefundMode:  models.RefundModeAmount,
	}, 1)
	if err != nil {
		t.Fatalf("部分退款失败: %v", err)
	}
	if got.Status != models.OrderStatusPartialRefund || got.RefundedCents != 6400 {
		t.Fatalf("订单状态/累计退款金额不符：status=%d refunded=%d", got.Status, got.RefundedCents)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if after.GiftBalanceCents != 13600 || after.PrincipalBalanceCents != 100000 {
		t.Fatalf("储值应按比例原路退回赠送金 6400，实际 本金 %d / 赠送 %d",
			after.PrincipalBalanceCents, after.GiftBalanceCents)
	}
	if after.PointsBalance != before.PointsBalance-64 {
		t.Fatalf("积分应按比例扣回 64，实际 %d → %d", before.PointsBalance, after.PointsBalance)
	}

	var member models.BarberMember
	database.DB.First(&member, mem.ID)
	if member.TotalSpentCents != 6400 || member.VisitCount != 0 {
		t.Fatalf("成员统计应回滚为 累计消费 6400 / 到店 0，实际 %d / %d",
			member.TotalSpentCents, member.VisitCount)
	}

	// 退款记录 + 余额流水 + 积分流水
	var refunds []models.BarberOrderRefund
	database.DB.Where("order_id = ?", order.ID).Find(&refunds)
	if len(refunds) != 1 || refunds[0].AmountCents != 6400 || refunds[0].RefundMode != models.RefundModeAmount {
		t.Fatalf("应写 1 条退款记录，实际 %+v", refunds)
	}
	var refundLedgers int64
	database.DB.Model(&models.BarberBalanceLedger{}).
		Where("ref_no = ? AND change_type = ?", order.OrderNo, models.BalanceChangeRefund).
		Count(&refundLedgers)
	if refundLedgers != 1 {
		t.Fatalf("应写 1 条退款余额流水，实际 %d", refundLedgers)
	}
	var rollbackLedgers int64
	database.DB.Model(&models.BarberPointsLedger{}).
		Where("ref_no = ? AND source = ?", order.OrderNo, models.PointsSourceRefundRollback).
		Count(&rollbackLedgers)
	if rollbackLedgers != 1 {
		t.Fatalf("应写 1 条积分回滚流水，实际 %d", rollbackLedgers)
	}
}

// Test_PartialRefund_OnlyOnce 一张订单只允许一次部分退款，且不可再整单退款。
func Test_PartialRefund_OnlyOnce(t *testing.T) {
	setupBarberTestDB(t)
	_, _, order := mustPaidStoreOrder(t, "13900002002", 100000, 20000, 12800)

	if _, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 3000, Reason: "第一次", RefundMode: models.RefundModeAmount,
	}, 1); err != nil {
		t.Fatalf("首次部分退款失败: %v", err)
	}

	_, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 1000, Reason: "第二次", RefundMode: models.RefundModeAmount,
	}, 1)
	if err == nil || !strings.Contains(err.Error(), "不可再次部分退款") {
		t.Fatalf("第二次部分退款必须被拒，实际 %v", err)
	}

	_, err = RefundOrder(order.ID, "改整单退", 1)
	if err == nil || !strings.Contains(err.Error(), "不可整单退款") {
		t.Fatalf("已部分退款的订单整单退款必须被拒，实际 %v", err)
	}
}

// Test_PartialRefund_RejectsCardOrder 含次卡支付的订单不可部分退款。
func Test_PartialRefund_RejectsCardOrder(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13900002003", "次卡客户")
	item := mustItem(t, "剪发", 12800)
	card, err := CreateCard(CreateCardInput{
		AccountID: acc.ID, MemberID: mem.ID, ItemID: item.ID, TotalTimes: 5,
		PriceCents: 50000, OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("购卡失败: %v", err)
	}

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCard, CardID: card.ID, CardTimes: 1}},
	)
	if err != nil {
		t.Fatalf("次卡支付失败: %v", err)
	}

	_, err = PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 6400, Reason: "想退一半", RefundMode: models.RefundModeAmount,
	}, 1)
	if err == nil || !strings.Contains(err.Error(), "不支持部分退款") {
		t.Fatalf("含次卡订单部分退款必须被拒，实际 %v", err)
	}
}

// Test_PartialRefund_InvalidAmountAndReason 金额非法与原因缺失被拒，且零副作用。
func Test_PartialRefund_InvalidAmountAndReason(t *testing.T) {
	setupBarberTestDB(t)
	acc, _, order := mustPaidStoreOrder(t, "13900002004", 100000, 20000, 12800)

	var before models.BarberAccount
	database.DB.First(&before, acc.ID)

	for _, amount := range []int64{0, -100, 12801} {
		if _, err := PartialRefundOrder(order.ID, PartialRefundInput{
			AmountCents: amount, Reason: "金额非法", RefundMode: models.RefundModeAmount,
		}, 1); err == nil || !strings.Contains(err.Error(), "退款金额必须大于 0 且不超过实收金额") {
			t.Fatalf("金额 %d 必须被拒，实际 %v", amount, err)
		}
	}

	if _, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 1000, Reason: "   ", RefundMode: models.RefundModeAmount,
	}, 1); err == nil || !strings.Contains(err.Error(), "退款必须填写原因") {
		t.Fatalf("空原因必须被拒，实际 %v", err)
	}

	var after models.BarberAccount
	database.DB.First(&after, acc.ID)
	if after.GiftBalanceCents != before.GiftBalanceCents ||
		after.PrincipalBalanceCents != before.PrincipalBalanceCents ||
		after.PointsBalance != before.PointsBalance {
		t.Fatalf("被拒的退款 MUST NOT 产生任何余额/积分变动")
	}
	var order2 models.BarberOrder
	database.DB.First(&order2, order.ID)
	if order2.Status != models.OrderStatusPaid {
		t.Fatalf("被拒后订单状态 MUST 保持已支付，实际 %d", order2.Status)
	}
}

// Test_PartialRefund_ByItems 按明细行退款：金额必须等于所选行小计合计。
func Test_PartialRefund_ByItems(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13900002005", "明细行客户")
	mustRecharge(t, acc.ID, mem.ID, 100000, 20000)
	cut := mustItem(t, "剪发", 12800)
	wash := mustItem(t, "洗吹", 3200)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1,
			OrderItemInput{ItemID: cut.ID, Qty: 1},
			OrderItemInput{ItemID: wash.ID, Qty: 1},
		),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 16000}},
	)
	if err != nil {
		t.Fatalf("开单支付失败: %v", err)
	}

	var items []models.BarberOrderItem
	database.DB.Where("order_id = ?", order.ID).Order("id ASC").Find(&items)
	if len(items) != 2 {
		t.Fatalf("应有 2 条明细，实际 %d", len(items))
	}

	// 金额与所选行小计不一致 → 拒
	if _, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 1000, Reason: "金额对不上", RefundMode: models.RefundModeItems,
		ItemIDs: []uint{items[1].ID},
	}, 1); err == nil || !strings.Contains(err.Error(), "小计合计与退款金额不一致") {
		t.Fatalf("金额不一致必须被拒，实际 %v", err)
	}

	// 不属于该订单的行 → 拒
	if _, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 3200, Reason: "别人的行", RefundMode: models.RefundModeItems,
		ItemIDs: []uint{99999},
	}, 1); err == nil || !strings.Contains(err.Error(), "不属于该订单") {
		t.Fatalf("跨订单明细行必须被拒，实际 %v", err)
	}

	// 正常按行退
	got, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 3200, Reason: "只退洗吹", RefundMode: models.RefundModeItems,
		ItemIDs: []uint{items[1].ID},
	}, 1)
	if err != nil {
		t.Fatalf("按明细行退款失败: %v", err)
	}
	if got.RefundedCents != 3200 || got.Status != models.OrderStatusPartialRefund {
		t.Fatalf("退款结果不符：%d / %d", got.RefundedCents, got.Status)
	}

	var refunds []models.BarberOrderRefund
	database.DB.Where("order_id = ?", order.ID).Find(&refunds)
	if len(refunds) != 1 || refunds[0].RefundMode != models.RefundModeItems ||
		!strings.Contains(refunds[0].ItemsJSON, "洗吹") {
		t.Fatalf("退款记录应记录所选明细行快照，实际 %+v", refunds)
	}

	detail, err := GetOrderDetail(order.ID)
	if err != nil {
		t.Fatalf("查详情失败: %v", err)
	}
	if len(detail.Refunds) != 1 {
		t.Fatalf("详情应返回退款记录，实际 %d 条", len(detail.Refunds))
	}
}

// Test_PartialRefund_RejectsRefundedOrder 已整单退款的订单不可部分退款。
func Test_PartialRefund_RejectsRefundedOrder(t *testing.T) {
	setupBarberTestDB(t)
	_, _, order := mustPaidStoreOrder(t, "13900002006", 100000, 20000, 12800)

	if _, err := RefundOrder(order.ID, "整单退", 1); err != nil {
		t.Fatalf("整单退款失败: %v", err)
	}
	_, err := PartialRefundOrder(order.ID, PartialRefundInput{
		AmountCents: 1000, Reason: "再退一点", RefundMode: models.RefundModeAmount,
	}, 1)
	if err == nil || !strings.Contains(err.Error(), "该订单已退款") {
		t.Fatalf("已退款订单部分退款必须被拒，实际 %v", err)
	}

	// 整单退款也留一条退款记录
	var refunds []models.BarberOrderRefund
	database.DB.Where("order_id = ?", order.ID).Find(&refunds)
	if len(refunds) != 1 || refunds[0].RefundMode != models.RefundModeFull ||
		refunds[0].AmountCents != 12800 {
		t.Fatalf("整单退款应写 1 条全额退款记录，实际 %+v", refunds)
	}
}

// ==================== 金额区间筛选与导出（barber-gap-order-refund 第 4 组） ====================

// Test_GetOrderList_AmountRange 按实收金额区间（闭区间）筛选订单。
func Test_GetOrderList_AmountRange(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, mem := mustCreateAccount(t, "13900003001", "区间客户")
	cheap := mustItem(t, "洗吹", 3200)
	pricey := mustItem(t, "烫染", 68000)

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: cheap.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 3200}},
	); err != nil {
		t.Fatalf("低价单支付失败: %v", err)
	}
	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: pricey.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 68000}},
	); err != nil {
		t.Fatalf("高价单支付失败: %v", err)
	}

	scope := &models.DataScope{All: true}
	_, all, err := GetOrderList(1, 10, OrderListFilter{}, scope)
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if all != 2 {
		t.Fatalf("无筛选应返回 2 笔，实际 %d", all)
	}

	list, total, err := GetOrderList(1, 10, OrderListFilter{MinPaidCents: 3000, MaxPaidCents: 4000}, scope)
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].PaidCents != 3200 {
		t.Fatalf("区间 [3000,4000] 应只含 3200 那笔，实际 total=%d list=%+v", total, list)
	}

	_, onlyMin, err := GetOrderList(1, 10, OrderListFilter{MinPaidCents: 50000}, scope)
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if onlyMin != 1 {
		t.Fatalf("下限 50000 应只含高价单，实际 %d", onlyMin)
	}

	// 边界为闭区间：恰好等于下限/上限的订单必须命中
	_, boundary, err := GetOrderList(1, 10, OrderListFilter{MinPaidCents: 3200, MaxPaidCents: 68000}, scope)
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if boundary != 2 {
		t.Fatalf("闭区间应命中 2 笔，实际 %d", boundary)
	}
}

// Test_ExportOrders_ByFilter 导出按筛选条件返回订单明细并写审计日志。
func Test_ExportOrders_ByFilter(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	// 员工模型上线后 stylist_id 指向 barber_staff.id，导出按员工表取姓名；
	// setup 里的兜底员工只建了 user，这里补一条员工档案。
	ensureStaffTable(t)
	uid := uint(1)
	mustBarberStaff(t, 1, "S001", "Tony", &uid, models.StaffTypeBarber, models.StaffStatusOn)
	acc, mem := mustCreateAccount(t, "13900003002", "导出客户")
	mustRecharge(t, acc.ID, mem.ID, 100000, 20000)
	cheap := mustItem(t, "洗吹", 3200)
	pricey := mustItem(t, "烫染", 68000)

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: cheap.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 3200}},
	); err != nil {
		t.Fatalf("低价单支付失败: %v", err)
	}
	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: pricey.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 68000}},
	); err != nil {
		t.Fatalf("高价单支付失败: %v", err)
	}

	content, filename, err := ExportOrders(OrderListFilter{MinPaidCents: 50000},
		&models.DataScope{All: true}, 1)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if !strings.HasSuffix(filename, ".xlsx") {
		t.Fatalf("文件名应为 xlsx，实际 %q", filename)
	}

	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("导出内容不是合法 xlsx: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetList()[0])
	if err != nil {
		t.Fatalf("读 sheet 失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应含表头 + 1 行数据，实际 %d 行", len(rows))
	}
	if rows[0][0] != "订单号" || rows[0][3] != "发型师" {
		t.Fatalf("表头不符：%v", rows[0])
	}
	if rows[1][1] != "导出客户" || rows[1][3] != "Tony" {
		t.Fatalf("数据行成员/发型师不符：%v", rows[1])
	}
	if rows[1][5] != "680.00" {
		t.Fatalf("实收金额应导出为 680.00，实际 %q", rows[1][5])
	}
	// 手机号必须脱敏
	if !strings.Contains(rows[1][2], "*") {
		t.Fatalf("手机号必须脱敏，实际 %q", rows[1][2])
	}

	var logs []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionExport).Find(&logs)
	if len(logs) != 1 {
		t.Fatalf("导出应写 1 条审计日志，实际 %d", len(logs))
	}
}

// Test_GetOrderList_Keyword 按人检索：成员姓名 / 账户称呼 / 账户手机号三路都能命中，
// 且必须与其它筛选条件取交集（OR 不能越出筛选范围）。
func Test_GetOrderList_Keyword(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t)
	accTang, memTang := mustCreateAccount(t, "13900002001", "唐糖")
	_, memWang := mustCreateAccount(t, "13900002002", "王小明")
	// 给唐家的账户起称呼，验证称呼这一路也能命中
	database.DB.Model(&models.BarberAccount{}).Where("id = ?", accTang.ID).Update("title", "唐家（新客）")

	item := mustItem(t, "剪发", 12800)
	if _, err := CreateOrder(orderInput(memTang.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1})); err != nil {
		t.Fatalf("开单失败: %v", err)
	}
	if _, err := CreateOrder(orderInput(memWang.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1})); err != nil {
		t.Fatalf("开单失败: %v", err)
	}
	scope := &models.DataScope{All: true}

	cases := []struct {
		name    string
		keyword string
		want    int64
	}{
		{"命中成员姓名", "唐糖", 1},
		{"命中账户称呼", "唐家", 1},
		{"命中账户手机号中段", "2001", 1},
		{"多个关键字取并集", "唐", 1},
		{"无匹配", "不存在的人", 0},
	}
	for _, c := range cases {
		_, total, err := GetOrderList(1, 10, OrderListFilter{Keyword: c.keyword}, scope)
		if err != nil {
			t.Fatalf("%s 查询失败: %v", c.name, err)
		}
		if total != c.want {
			t.Fatalf("%s（keyword=%q）应命中 %d 笔，实际 %d", c.name, c.keyword, c.want, total)
		}
	}

	// 关键字与状态筛选必须取交集：待支付关键字命中，但筛「已完成」时应为 0
	_, total, err := GetOrderList(1, 10,
		OrderListFilter{Keyword: "唐糖", Status: models.OrderStatusPaid}, scope)
	if err != nil {
		t.Fatalf("组合筛选失败: %v", err)
	}
	if total != 0 {
		t.Fatalf("关键字与状态应取交集，实际 %d 笔", total)
	}
}

// Test_GetOrderList_PendingUsesCreatedAt 待支付单没有 paid_at，日期筛选必须按 created_at 落位。
//
// 否则「今天的待支付单」在订单页凭空消失，而首页待支付数按 created_at 统计又显示 1，
// 店员会以为系统丢单。
func Test_GetOrderList_PendingUsesCreatedAt(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t)
	_, mem := mustCreateAccount(t, "13900004001", "待付客户")
	item := mustItem(t, "剪发", 12800)

	if _, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1})); err != nil {
		t.Fatalf("开单失败: %v", err)
	}

	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 0, 1)

	list, total, err := GetOrderList(1, 10,
		OrderListFilter{Start: &start, End: &end, Status: models.OrderStatusPending},
		&models.DataScope{All: true})
	if err != nil {
		t.Fatalf("查列表失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].PaidAt != nil {
		t.Fatalf("今日待支付单应被日期筛选命中，实际 total=%d len=%d", total, len(list))
	}
}
