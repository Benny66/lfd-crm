package services

import (
	"base-backend/database"
	"base-backend/models"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// consumeFixture 建一次消费的最小可用入参（现金全额支付，实收 = 项目价）。
func consumeFixture(t *testing.T, phone string, priceCents int64) (*models.BarberAccount, *models.BarberMember, *models.BarberServiceItem, ConsumeInput) {
	t.Helper()
	acc, mem := mustCreateAccount(t, phone, "测试成员")
	item := mustItem(t, "剪发", priceCents)
	return acc, mem, item, ConsumeInput{
		MemberID:   mem.ID,
		StylistID:  1,
		Items:      []OrderItemInput{{ItemID: item.ID, Qty: 1}},
		Payments:   []PaymentInput{{Method: models.PayMethodCash, AmountCents: priceCents}},
		OperatorID: 1,
		Remark:     "一次消费",
	}
}

func consumeRowCount(model interface{}) int64 {
	var n int64
	database.DB.Model(model).Count(&n)
	return n
}

// assertConsumeNoData 回滚断言：订单/理发/积分三表均无新增。
func assertConsumeNoData(t *testing.T) {
	t.Helper()
	if n := consumeRowCount(&models.BarberOrder{}); n != 0 {
		t.Fatalf("回滚后订单 MUST 无新增，实际 %d 条", n)
	}
	if n := consumeRowCount(&models.BarberHaircutRecord{}); n != 0 {
		t.Fatalf("回滚后理发记录 MUST 无新增，实际 %d 条", n)
	}
	if n := consumeRowCount(&models.BarberPointsLedger{}); n != 0 {
		t.Fatalf("回滚后积分流水 MUST 无新增，实际 %d 条", n)
	}
}

func assertAccountUnchanged(t *testing.T, acc *models.BarberAccount) {
	t.Helper()
	var got models.BarberAccount
	if err := database.DB.First(&got, acc.ID).Error; err != nil {
		t.Fatalf("读取账户失败: %v", err)
	}
	if got.PrincipalBalanceCents != acc.PrincipalBalanceCents ||
		got.GiftBalanceCents != acc.GiftBalanceCents ||
		got.PointsBalance != acc.PointsBalance {
		t.Fatalf("回滚后账户余额/积分 MUST 不变，原 %+v，现 %+v", acc, got)
	}
}

// ==================== 3.1 成功路径 ====================

// Test_Consume_CreateGeneratesThreeRecords 一次消费三类数据各新增 1 条且关联一致。
func Test_Consume_CreateGeneratesThreeRecords(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t) // 只启用消费规则，使积分流水恰好 1 条
	acc, mem, _, in := consumeFixture(t, "13600000001", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}
	if result.Order == nil || result.Order.ID == 0 || result.HaircutID == 0 {
		t.Fatalf("返回结构不完整: %+v", result)
	}
	if result.Order.Status != models.OrderStatusPaid {
		t.Fatalf("订单应为已支付，实际 %d", result.Order.Status)
	}
	if n := consumeRowCount(&models.BarberOrder{}); n != 1 {
		t.Fatalf("订单应新增 1 条，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberHaircutRecord{}); n != 1 {
		t.Fatalf("理发记录应新增 1 条，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberPointsLedger{}); n != 1 {
		t.Fatalf("积分流水应新增 1 条，实际 %d", n)
	}

	var haircut models.BarberHaircutRecord
	if err := database.DB.First(&haircut, result.HaircutID).Error; err != nil {
		t.Fatalf("读取理发记录失败: %v", err)
	}
	if haircut.OrderID != result.Order.ID {
		t.Fatalf("理发 order_id 应指向订单 %d，实际 %d", result.Order.ID, haircut.OrderID)
	}
	if haircut.MemberID != mem.ID || haircut.AccountID != acc.ID || haircut.StylistID != 1 {
		t.Fatalf("理发记录归属不符: %+v", haircut)
	}

	var ledger models.BarberPointsLedger
	if err := database.DB.First(&ledger).Error; err != nil {
		t.Fatalf("读取积分流水失败: %v", err)
	}
	if ledger.RefNo != result.Order.OrderNo {
		t.Fatalf("积分 ref_no 应等于订单号 %q，实际 %q", result.Order.OrderNo, ledger.RefNo)
	}
	if ledger.Amount != 128 {
		t.Fatalf("实收 12800 分应发 128 积分，实际 %d", ledger.Amount)
	}
}

// Test_Consume_PointsRuleAndFirstVisit 积分 = 实收元数 × 规则值 + 首单奖励。
func Test_Consume_PointsRuleAndFirstVisit(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, _, _, in := consumeFixture(t, "13600000002", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}
	if result.Order.PointsEarned != 178 {
		t.Fatalf("128 积分 + 首单 50 应得 178，实际 %d", result.Order.PointsEarned)
	}

	var ledgers []models.BarberPointsLedger
	database.DB.Where("ref_no = ?", result.Order.OrderNo).Order("id ASC").Find(&ledgers)
	if len(ledgers) != 2 {
		t.Fatalf("应产生消费与首单两条流水，实际 %d 条", len(ledgers))
	}
	if ledgers[0].Source != models.PointsSourceConsume || ledgers[0].Amount != 128 {
		t.Fatalf("消费积分流水不符: %+v", ledgers[0])
	}
	if ledgers[1].Source != models.PointsSourceFirstVisit || ledgers[1].Amount != 50 {
		t.Fatalf("首单奖励流水不符: %+v", ledgers[1])
	}
	for _, l := range ledgers {
		if l.RefNo != result.Order.OrderNo {
			t.Fatalf("积分流水 MUST 关联订单号，实际 %q", l.RefNo)
		}
	}

	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PointsBalance != 178 {
		t.Fatalf("账户积分余额应为 178，实际 %d", got.PointsBalance)
	}
}

// ==================== 3.2 回滚路径 ====================

// Test_Consume_InsufficientBalanceRollsBack 储值不足整体回滚。
func Test_Consume_InsufficientBalanceRollsBack(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, _, _, in := consumeFixture(t, "13600000003", 12800)
	in.Payments = []PaymentInput{{Method: models.PayMethodPrincipal, AmountCents: 12800}}

	_, err := CreateConsume(in)
	if err == nil || !strings.Contains(err.Error(), "储值余额不足") {
		t.Fatalf("储值不足应报错，实际 %v", err)
	}
	assertConsumeNoData(t)
	assertAccountUnchanged(t, acc)
}

// Test_Consume_PointsCapRollsBack 积分超上限整体回滚。
func Test_Consume_PointsCapRollsBack(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	// 把上限压到低于本次发放值，appendPointsLedger 应直接拒绝而非截断。
	// 必须带主键条件：GORM 会拒绝无 WHERE 的全局 Update（ErrMissingWhereClause）。
	var storeConfig models.BarberStoreConfig
	if err := database.DB.First(&storeConfig).Error; err != nil {
		t.Fatalf("读取门店配置失败: %v", err)
	}
	if err := database.DB.Model(&storeConfig).Update("points_balance_cap", 10).Error; err != nil {
		t.Fatalf("调低积分上限失败: %v", err)
	}
	acc, _, _, in := consumeFixture(t, "13600000004", 12800)

	_, err := CreateConsume(in)
	if err == nil || !strings.Contains(err.Error(), "账户积分余额将超过上限") {
		t.Fatalf("积分超上限应报错，实际 %v", err)
	}
	assertConsumeNoData(t)
	assertAccountUnchanged(t, acc)
}

// Test_Consume_HaircutValidationRollsBack 理发档案校验失败（事务最后一步）整体回滚。
func Test_Consume_HaircutValidationRollsBack(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, _, _, in := consumeFixture(t, "13600000005", 12800)
	in.Satisfaction = 9 // 非法满意度：createOrderTx/payOrderTx 已成功，理发写入时失败

	_, err := CreateConsume(in)
	if err == nil || !strings.Contains(err.Error(), "客户满意度") {
		t.Fatalf("理发校验失败应报错，实际 %v", err)
	}
	assertConsumeNoData(t)
	assertAccountUnchanged(t, acc)
}

// Test_Consume_SplitMismatchRollsBack 支付拆分合计不等整体回滚。
func Test_Consume_SplitMismatchRollsBack(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, _, _, in := consumeFixture(t, "13600000006", 12800)
	in.Payments = []PaymentInput{{Method: models.PayMethodCash, AmountCents: 10000}}

	_, err := CreateConsume(in)
	if err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("拆分合计不等应报错，实际 %v", err)
	}
	assertConsumeNoData(t)
	assertAccountUnchanged(t, acc)
}

// ==================== 3.3 编辑与幂等 ====================

// Test_Consume_EditInPlace 就地更新：数量/金额/项目不变，仅备注与理发档案更新。
func Test_Consume_EditInPlace(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, _, item, in := consumeFixture(t, "13600000007", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}
	err = UpdateConsumeByOrder(result.Order.ID, ConsumeInput{
		Remark:          "改备注",
		ServiceDate:     "2026-01-02 10:30:00",
		StyleTags:       []string{"短发"},
		Formula:         "7/0 + 6/1",
		DurationMinutes: 35,
		Satisfaction:    5,
		Feedback:        "满意",
		OperatorID:      1,
	}, 1)
	if err != nil {
		t.Fatalf("编辑失败: %v", err)
	}

	if n := consumeRowCount(&models.BarberOrder{}); n != 1 {
		t.Fatalf("订单数量应不变，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberHaircutRecord{}); n != 1 {
		t.Fatalf("理发记录数量应不变，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberPointsLedger{}); n != 1 {
		t.Fatalf("积分流水数量应不变，实际 %d", n)
	}

	var order models.BarberOrder
	database.DB.First(&order, result.Order.ID)
	if order.PaidCents != 12800 || order.ReceivableCents != 12800 || order.DiscountCents != 0 {
		t.Fatalf("金额 MUST 保持原值，实际 %+v", order)
	}
	if order.Remark != "改备注" {
		t.Fatalf("订单备注应更新，实际 %q", order.Remark)
	}
	var items []models.BarberOrderItem
	database.DB.Where("order_id = ?", order.ID).Find(&items)
	if len(items) != 1 || items[0].ItemID != item.ID {
		t.Fatalf("订单项目 MUST 保持原值，实际 %+v", items)
	}

	var haircut models.BarberHaircutRecord
	database.DB.Where("order_id = ?", order.ID).First(&haircut)
	if haircut.Formula != "7/0 + 6/1" || haircut.DurationMinutes != 35 ||
		haircut.Satisfaction != 5 || haircut.Feedback != "满意" || haircut.Remark != "改备注" {
		t.Fatalf("理发档案字段未正确更新: %+v", haircut)
	}
	if haircut.OrderID != order.ID {
		t.Fatal("编辑 MUST NOT 改动理发 order_id")
	}
}

// Test_Consume_EditPaidRejectsAmountChange 已支付订单改金额/项目被拒（对齐 UpdateOrder 既有规则）。
func Test_Consume_EditPaidRejectsAmountChange(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, _, item, in := consumeFixture(t, "13600000011", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}

	var orderBefore models.BarberOrder
	database.DB.First(&orderBefore, result.Order.ID)
	var itemsBefore []models.BarberOrderItem
	database.DB.Where("order_id = ?", result.Order.ID).Find(&itemsBefore)
	var haircutBefore models.BarberHaircutRecord
	database.DB.Where("order_id = ?", result.Order.ID).First(&haircutBefore)

	cases := []struct {
		name string
		edit ConsumeInput
	}{
		{"改金额", ConsumeInput{DiscountCents: 1000, OperatorID: 1}},
		{"改项目", ConsumeInput{Items: []OrderItemInput{{ItemID: item.ID, Qty: 2}}, OperatorID: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := UpdateConsumeByOrder(result.Order.ID, tc.edit, 1)
			if err == nil || err.Error() != "已支付订单不允许修改金额与项目" {
				t.Fatalf("%s 应被拒且文案一致，实际 %v", tc.name, err)
			}

			var orderAfter models.BarberOrder
			database.DB.First(&orderAfter, result.Order.ID)
			if orderAfter.PaidCents != orderBefore.PaidCents ||
				orderAfter.ReceivableCents != orderBefore.ReceivableCents ||
				orderAfter.DiscountCents != orderBefore.DiscountCents {
				t.Fatalf("被拒修改 MUST NOT 改变订单金额: %+v", orderAfter)
			}
			var itemsAfter []models.BarberOrderItem
			database.DB.Where("order_id = ?", result.Order.ID).Find(&itemsAfter)
			if len(itemsAfter) != len(itemsBefore) || itemsAfter[0].ItemID != itemsBefore[0].ItemID || itemsAfter[0].Qty != itemsBefore[0].Qty {
				t.Fatalf("被拒修改 MUST NOT 改变订单项目: %+v", itemsAfter)
			}
			var haircutAfter models.BarberHaircutRecord
			database.DB.Where("order_id = ?", result.Order.ID).First(&haircutAfter)
			if haircutAfter.Formula != haircutBefore.Formula || haircutAfter.Remark != haircutBefore.Remark {
				t.Fatalf("被拒修改 MUST NOT 改变理发记录: %+v", haircutAfter)
			}
			if n := consumeRowCount(&models.BarberPointsLedger{}); n != 1 {
				t.Fatalf("被拒修改 MUST NOT 新增积分流水，实际 %d 条", n)
			}
		})
	}
}

// Test_Consume_RepeatSaveIdempotent 同一订单连续保存两次不重复生成。
func Test_Consume_RepeatSaveIdempotent(t *testing.T) {
	setupBarberTestDB(t)
	enablePointsRules(t)
	acc, _, _, in := consumeFixture(t, "13600000008", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}
	for _, remark := range []string{"第一次保存", "第二次保存"} {
		if err := UpdateConsumeByOrder(result.Order.ID, ConsumeInput{Remark: remark, OperatorID: 1}, 1); err != nil {
			t.Fatalf("重复保存失败(%s): %v", remark, err)
		}
	}

	if n := consumeRowCount(&models.BarberOrder{}); n != 1 {
		t.Fatalf("重复保存后订单应仅 1 条，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberHaircutRecord{}); n != 1 {
		t.Fatalf("重复保存后理发记录应仅 1 条，实际 %d", n)
	}
	if n := consumeRowCount(&models.BarberPointsLedger{}); n != 2 {
		t.Fatalf("重复保存后积分流水应仍为消费+首单 2 条，实际 %d", n)
	}
	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PointsBalance != 178 {
		t.Fatalf("重复保存 MUST NOT 重复加积分，余额应 178，实际 %d", got.PointsBalance)
	}
}

// Test_Consume_IgnoresClientPointsFields 客户端夹带积分/余额字段被忽略。
func Test_Consume_IgnoresClientPointsFields(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	acc, _, _, in := consumeFixture(t, "13600000009", 12800)

	// 入参结构在类型层面不含积分/余额字段，编译期即无法注入。
	typ := reflect.TypeOf(ConsumeInput{})
	for _, forbidden := range []string{"PointsEarned", "PointsBalance", "PrincipalBalance", "GiftBalance"} {
		if _, ok := typ.FieldByName(forbidden); ok {
			t.Fatalf("ConsumeInput MUST NOT 含 %s 字段", forbidden)
		}
	}
	// 模拟请求体夹带这些字段：无对应成员，反序列化丢弃且不影响后续业务入参。
	var parsed ConsumeInput
	raw := []byte(`{"points_earned":9999,"points_balance":9999,"principal_balance":9999,"gift_balance":9999}`)
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("夹带字段应被忽略而非报错: %v", err)
	}

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}
	if result.Order.PointsEarned != 128 {
		t.Fatalf("积分应只按规则生成 128，实际 %d", result.Order.PointsEarned)
	}
	var got models.BarberAccount
	database.DB.First(&got, acc.ID)
	if got.PointsBalance != 128 || got.PrincipalBalanceCents != acc.PrincipalBalanceCents || got.GiftBalanceCents != acc.GiftBalanceCents {
		t.Fatalf("客户端夹带字段 MUST NOT 影响余额/积分: %+v", got)
	}
}

// ==================== 3.4 三列表口径一致 ====================

// Test_Consume_ThreeListsConsistent 三类列表均可查到本次数据，self 范围口径一致。
func Test_Consume_ThreeListsConsistent(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, _, _, in := consumeFixture(t, "13600000010", 12800)

	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}

	checkLists := func(scope *models.DataScope, label string) {
		t.Helper()
		orders, total, err := GetOrderList(1, 20, OrderListFilter{}, scope)
		if err != nil || total != 1 || len(orders) != 1 {
			t.Fatalf("%s 订单列表应 1 条，实际 total=%d len=%d err=%v", label, total, len(orders), err)
		}
		if orders[0].OrderNo != result.Order.OrderNo {
			t.Fatalf("%s 订单号不一致: %q", label, orders[0].OrderNo)
		}

		records, total, err := ListHaircutRecords(1, 20, HaircutRecordFilter{}, scope)
		if err != nil || total != 1 || len(records) != 1 {
			t.Fatalf("%s 理发列表应 1 条，实际 total=%d len=%d err=%v", label, total, len(records), err)
		}
		if records[0].OrderID != result.Order.ID || records[0].OrderNo != result.Order.OrderNo {
			t.Fatalf("%s 理发关联字段不一致: %+v", label, records[0])
		}

		ledgers, total, err := GetPointsLedgerList(1, 20, PointsLedgerFilter{}, scope)
		if err != nil || total != 1 || len(ledgers) != 1 {
			t.Fatalf("%s 积分列表应 1 条，实际 total=%d len=%d err=%v", label, total, len(ledgers), err)
		}
		if ledgers[0].RefNo != result.Order.OrderNo {
			t.Fatalf("%s 积分 ref_no 不一致: %q", label, ledgers[0].RefNo)
		}
	}

	checkLists(&models.DataScope{All: true}, "全量")
	checkLists(&models.DataScope{SelfID: 1}, "发型师 self")
}

// Test_UpdateConsume_PendingCanChangeItems 待支付订单可改项目/数量/折扣并重算应收。
//
// 这是批 2「编辑消费」的核心口径：已支付锁死，但待支付 MUST 能改，
// 否则「编辑消费」就退化成「只能改备注」。
func Test_UpdateConsume_PendingCanChangeItems(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t)
	_, mem, item, _ := consumeFixture(t, "13600000021", 12800)
	other := mustItem(t, "洗吹", 3800)

	order, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}
	// 待支付订单还没理发记录：补一条，编辑路径要求订单与理发记录成对存在
	database.DB.Create(&models.BarberHaircutRecord{
		MemberID: mem.ID, AccountID: mem.AccountID, OrderID: order.ID,
		ServiceDate: order.CreatedAt, StylistID: 1, OperatorID: 1,
	})

	err = UpdateConsumeByOrder(order.ID, ConsumeInput{
		Items: []OrderItemInput{
			{ItemID: item.ID, Qty: 2, DiscountCents: 1000},
			{ItemID: other.ID, Qty: 1},
		},
		Remark:     "加了一个洗吹",
		OperatorID: 1,
	}, 1)
	if err != nil {
		t.Fatalf("待支付订单改项目应成功，实际 %v", err)
	}

	var updated models.BarberOrder
	database.DB.First(&updated, order.ID)
	// 12800*2 - 1000 + 3800 = 29400
	if updated.ReceivableCents != 29400 || updated.DiscountCents != 1000 || updated.PaidCents != 28400 {
		t.Fatalf("应收/折扣应重算为 29400/1000/28400，实际 %d/%d/%d",
			updated.ReceivableCents, updated.DiscountCents, updated.PaidCents)
	}
	if updated.Status != models.OrderStatusPending {
		t.Fatalf("编辑 MUST NOT 改变订单状态，实际 %d", updated.Status)
	}
	if updated.Remark != "加了一个洗吹" {
		t.Fatalf("备注应更新，实际 %q", updated.Remark)
	}

	var items []models.BarberOrderItem
	database.DB.Where("order_id = ?", order.ID).Order("id ASC").Find(&items)
	if len(items) != 2 || items[0].Qty != 2 || items[0].DiscountCents != 1000 {
		t.Fatalf("明细应按入参重建，实际 %+v", items)
	}
	if n := consumeRowCount(&models.BarberPointsLedger{}); n != 0 {
		t.Fatalf("待支付编辑 MUST NOT 发积分，实际 %d 条", n)
	}
}

// Test_UpdateConsume_PendingRejectsInvalidDiscount 折扣大于应收被拒。
func Test_UpdateConsume_PendingRejectsInvalidDiscount(t *testing.T) {
	setupBarberTestDB(t)
	ensureDefaultBarberStaff(t)
	_, mem, item, _ := consumeFixture(t, "13600000022", 12800)

	order, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}
	database.DB.Create(&models.BarberHaircutRecord{
		MemberID: mem.ID, AccountID: mem.AccountID, OrderID: order.ID,
		ServiceDate: order.CreatedAt, StylistID: 1, OperatorID: 1,
	})

	err = UpdateConsumeByOrder(order.ID, ConsumeInput{
		Items:      []OrderItemInput{{ItemID: item.ID, Qty: 1, DiscountCents: 99999}},
		OperatorID: 1,
	}, 1)
	if err == nil || !strings.Contains(err.Error(), "折扣") {
		t.Fatalf("超额折扣应被拒，实际 %v", err)
	}

	var updated models.BarberOrder
	database.DB.First(&updated, order.ID)
	if updated.ReceivableCents != 12800 || updated.DiscountCents != 0 {
		t.Fatalf("被拒修改 MUST NOT 改金额，实际 %+v", updated)
	}
}

// Test_UpdateConsume_RejectsMemberStylistPaymentChange 成员、发型师、支付方式在订单保存后不可改。
func Test_UpdateConsume_RejectsMemberStylistPaymentChange(t *testing.T) {
	setupBarberTestDB(t)
	enableConsumeRule(t)
	_, _, _, in := consumeFixture(t, "13600000023", 12800)
	result, err := CreateConsume(in)
	if err != nil {
		t.Fatalf("一次消费失败: %v", err)
	}

	cases := []struct {
		name string
		edit ConsumeInput
		want string
	}{
		{"换成员", ConsumeInput{MemberID: 999, OperatorID: 1}, "消费成员不可修改"},
		{"换发型师", ConsumeInput{StylistID: 888, OperatorID: 1}, "发型师不可修改"},
		{"改支付", ConsumeInput{Payments: []PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}}, OperatorID: 1}, "支付方式在订单保存后不可修改"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := UpdateConsumeByOrder(result.Order.ID, tc.edit, 1)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s 应被拒且提示含「%s」，实际 %v", tc.name, tc.want, err)
			}
		})
	}

	// 原值提交（前端编辑态会带当前 member_id）不应被误拒
	if err := UpdateConsumeByOrder(result.Order.ID, ConsumeInput{
		MemberID: in.MemberID, StylistID: in.StylistID, Remark: "原值回传", OperatorID: 1,
	}, 1); err != nil {
		t.Fatalf("原值回传不应被拒，实际 %v", err)
	}
}
