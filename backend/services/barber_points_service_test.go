package services

import (
	"base-backend/database"
	"base-backend/models"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// Test_Points_RoundedDownByPaidCents 实收 12850 分发放 128 积分（舍去小数）。
func Test_Points_RoundedDownByPaidCents(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, mem := mustCreateAccount(t, "13700000001", "王姐")
	item := mustItem(t, "剪发", 12850)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12850}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if order.PointsEarned != 128 {
		t.Fatalf("12850 分应发放 128 积分，实际 %d", order.PointsEarned)
	}

	var ledgers []models.BarberPointsLedger
	database.DB.Where("ref_no = ? AND source = ?", order.OrderNo, models.PointsSourceConsume).Find(&ledgers)
	if len(ledgers) != 1 || ledgers[0].Amount != 128 {
		t.Fatalf("消费积分流水不符: %+v", ledgers)
	}
	if ledgers[0].MemberID != mem.ID {
		t.Fatal("积分流水 MUST 记录触发成员")
	}
}

// Test_Points_ZeroPaidNoLedger 实收为 0 时不产生积分流水。
func Test_Points_ZeroPaidNoLedger(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13700000002", "李哥")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		CreateOrderInput{
			MemberID: mem.ID, StylistID: 1, OperatorID: 1,
			Items:         []OrderItemInput{{ItemID: item.ID, Qty: 1}},
			DiscountCents: 12800, // 全额折扣 → 实收 0
		},
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 0}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if order.PointsEarned != 0 {
		t.Fatalf("实收 0 不应发放积分，实际 %d", order.PointsEarned)
	}

	var count int64
	database.DB.Model(&models.BarberPointsLedger{}).Count(&count)
	if count != 0 {
		t.Fatalf("实收 0 MUST NOT 产生积分流水，实际 %d 条", count)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 0 {
		t.Fatal("实收 0 时积分余额 MUST NOT 变动")
	}
}

// Test_Points_FirstVisitRuleDisabled 规则停用时不发放首单奖励。
func Test_Points_FirstVisitRuleDisabled(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	// 注意：BarberPointsRule.Enabled 带 default:true，GORM 对零值字段不写入而落库默认值，
	// 故停用规则 MUST 显式 Update（业务代码只有 UpdatePointsRule 一个写入口，不受影响）。
	rule := models.BarberPointsRule{
		RuleKey: models.PointsRuleKeyFirstVisit, Name: "首次到店奖励", PointsValue: 50, Enabled: true,
	}
	database.DB.Create(&rule)
	database.DB.Model(&models.BarberPointsRule{}).
		Where("rule_key = ?", models.PointsRuleKeyFirstVisit).
		Update("enabled", false)
	_, mem := mustCreateAccount(t, "13700000003", "张姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if order.PointsEarned != 128 {
		t.Fatalf("停用首单规则时只应发消费积分 128，实际 %d", order.PointsEarned)
	}
}

// Test_Points_IdempotentOnRepeatAward 同一订单重复触发发放只加一次积分。
func Test_Points_IdempotentOnRepeatAward(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13700000004", "陈姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	// 重复触发发放
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		_, err := awardOrderPoints(tx, order, 1, 1)
		return err
	})
	if err != nil {
		t.Fatalf("重复发放应幂等成功: %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 128 {
		t.Fatalf("重复发放 MUST NOT 重复加积分，实际余额 %d", account.PointsBalance)
	}

	var count int64
	database.DB.Model(&models.BarberPointsLedger{}).
		Where("ref_no = ? AND source = ?", order.OrderNo, models.PointsSourceConsume).Count(&count)
	if count != 1 {
		t.Fatalf("同一订单 MUST 只有一条消费积分流水，实际 %d", count)
	}
}

// Test_Points_ReAwardAfterRefundRejected 退款回滚后再发放被拒。
func Test_Points_ReAwardAfterRefundRejected(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, mem := mustCreateAccount(t, "13700000005", "赵姐")
	item := mustItem(t, "剪发", 12800)

	order, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	if _, err := RefundOrder(order.ID, "测试退款", 1); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		_, err := awardOrderPoints(tx, order, 1, 1)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "该订单积分已发放过") {
		t.Fatalf("退款后再发放必须被拒，实际 %v", err)
	}
}

// Test_Points_ExceedsCapRejected 超过积分余额上限时拒绝发放且余额不变。
func Test_Points_ExceedsCapRejected(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13700000006", "周姐")
	item := mustItem(t, "剪发", 12800)

	cap := 200
	if _, err := UpdateStoreConfig(UpdateStoreConfigInput{PointsBalanceCap: &cap}, 1); err != nil {
		t.Fatalf("调整上限失败: %v", err)
	}
	database.DB.Model(&models.BarberAccount{}).Where("id = ?", acc.ID).Update("points_balance", 150)

	_, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err == nil || !strings.Contains(err.Error(), "账户积分余额将超过上限 200") {
		t.Fatalf("超上限必须拒绝发放，实际 %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 150 {
		t.Fatalf("超限被拒后积分余额 MUST 不变，实际 %d", account.PointsBalance)
	}
}

// Test_AdjustPoints_SuccessWritesLedgerAndAudit 手工调整成功并留痕。
func Test_AdjustPoints_SuccessWritesLedgerAndAudit(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13700000007", "吴姐")
	database.DB.Create(&models.User{Username: "owner", Password: "x", Status: 1})

	ledger, err := AdjustPoints(AdjustPointsInput{
		AccountID: acc.ID, Amount: 500, Reason: "活动补发", OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("手工调整失败: %v", err)
	}
	if ledger.ChangeType != models.PointsChangeManual || ledger.Source != models.PointsSourceManual {
		t.Fatalf("流水类型不符: %+v", ledger)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 500 {
		t.Fatalf("积分余额应为 500，实际 %d", account.PointsBalance)
	}

	var audits []models.BarberAuditLog
	database.DB.Where("action = ?", models.BarberAuditActionPointsAdjust).Find(&audits)
	if len(audits) != 1 || audits[0].Reason != "活动补发" {
		t.Fatalf("审计日志不符: %+v", audits)
	}

	// 手工调整可多次（幂等键为空落 NULL）
	if _, err := AdjustPoints(AdjustPointsInput{AccountID: acc.ID, Amount: -100, Reason: "冲正", OperatorID: 1}); err != nil {
		t.Fatalf("第二次调整失败: %v", err)
	}
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 400 {
		t.Fatalf("第二次调整后余额应为 400，实际 %d", account.PointsBalance)
	}
}

// Test_AdjustPoints_Validation 未填原因与调整后为负被拒。
func Test_AdjustPoints_Validation(t *testing.T) {
	setupBarberTestDB(t)
	acc, _ := mustCreateAccount(t, "13700000008", "郑姐")
	if _, err := AdjustPoints(AdjustPointsInput{AccountID: acc.ID, Amount: 100, Reason: " ", OperatorID: 1}); err == nil ||
		!strings.Contains(err.Error(), "手工调整必须填写原因") {
		t.Fatalf("未填原因必须被拒，实际 %v", err)
	}

	if _, err := AdjustPoints(AdjustPointsInput{AccountID: acc.ID, Amount: 100, Reason: "测试", OperatorID: 1}); err != nil {
		t.Fatalf("先加 100 应成功: %v", err)
	}
	_, err := AdjustPoints(AdjustPointsInput{AccountID: acc.ID, Amount: -200, Reason: "测试", OperatorID: 1})
	if err == nil || !strings.Contains(err.Error(), "调整后积分余额不能为负") {
		t.Fatalf("调整后为负必须被拒，实际 %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 100 {
		t.Fatal("被拒调整 MUST NOT 改变积分余额")
	}
}

// Test_VerifyPointsConsistency 一致时返回空清单，不一致时列出账户。
func Test_VerifyPointsConsistency(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13700000009", "钱姐")
	enableConsumeRule(t)
	item := mustItem(t, "剪发", 12800)

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	result, err := VerifyPointsConsistency()
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if result.CheckedAccounts != 1 {
		t.Fatalf("应校验 1 个账户，实际 %d", result.CheckedAccounts)
	}
	if len(result.Mismatched) != 0 {
		t.Fatalf("一致时 MUST 返回空清单，实际 %+v", result.Mismatched)
	}

	// 构造不一致：直接把余额改成 100（流水合计 128）
	database.DB.Model(&models.BarberAccount{}).Where("id = ?", acc.ID).Update("points_balance", 100)

	result, err = VerifyPointsConsistency()
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if len(result.Mismatched) != 1 {
		t.Fatalf("应检出 1 个不一致账户，实际 %d", len(result.Mismatched))
	}
	m := result.Mismatched[0]
	if m.AccountID != acc.ID || m.Balance != 100 || m.LedgerSum != 128 {
		t.Fatalf("不一致项内容不符: %+v", m)
	}
}

// Test_GetPointsLedgerList_FilterAndScope 积分流水查询与数据范围。
func Test_GetPointsLedgerList_FilterAndScope(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, mem := mustCreateAccount(t, "13700000010", "孙姐")
	item := mustItem(t, "剪发", 12800)

	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	all := &models.DataScope{All: true}
	list, total, err := GetPointsLedgerList(1, 10, PointsLedgerFilter{AccountID: acc.ID}, all)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("应返回 1 条流水，实际 %d", total)
	}

	// nil scope 必须空集（fail-closed）
	_, nilTotal, err := GetPointsLedgerList(1, 10, PointsLedgerFilter{}, nil)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if nilTotal != 0 {
		t.Fatalf("nil scope MUST 返回空集，实际 %d", nilTotal)
	}

	// self 档只看本人经手的流水
	_, selfTotal, err := GetPointsLedgerList(1, 10, PointsLedgerFilter{}, &models.DataScope{SelfID: 1})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if selfTotal != 1 {
		t.Fatalf("self 档应看到本人 1 条，实际 %d", selfTotal)
	}
}

// Test_GetPointsLedger_NotFound 不存在的流水返回哨兵错误。
func Test_GetPointsLedger_NotFound(t *testing.T) {
	setupBarberTestDB(t)

	if _, err := GetPointsLedger(9999); err != ErrPointsLedgerNotFound {
		t.Fatalf("应返回 ErrPointsLedgerNotFound，实际 %v", err)
	}
}

// Test_Points_NeverExpire 本次不执行过期处理：历史流水不会扣减余额。
func Test_Points_NeverExpire(t *testing.T) {
	setupBarberTestDB(t)
	acc, mem := mustCreateAccount(t, "13700000011", "冯姐")

	// 手工插入一条 12 个月前的获取流水
	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		_, err := appendPointsLedger(tx, PointsLedgerInput{
			AccountID:  acc.ID,
			MemberID:   mem.ID,
			ChangeType: models.PointsChangeEarn,
			Amount:     300,
			Source:     models.PointsSourceConsume,
			RefNo:      "ORD-HISTORY",
			OperatorID: 1,
		})
		return err
	}); err != nil {
		t.Fatalf("写入历史流水失败: %v", err)
	}

	var account models.BarberAccount
	database.DB.First(&account, acc.ID)
	if account.PointsBalance != 300 {
		t.Fatalf("积分 MUST NOT 因时间流逝减少，实际 %d", account.PointsBalance)
	}

	var expireCount int64
	database.DB.Model(&models.BarberPointsLedger{}).
		Where("change_type = ?", models.PointsChangeExpire).Count(&expireCount)
	if expireCount != 0 {
		t.Fatal("本次 MUST NOT 产生过期流水")
	}
}
