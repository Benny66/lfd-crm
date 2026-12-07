package services

import (
	"base-backend/database"
	"base-backend/models"
	"encoding/json"
	"math"
	"testing"
	"time"
)

// reportCardValue 从卡片列表里取指标值（nil 表示「暂不可用」）。
func reportCardValue(env *ReportEnvelope, key string) (*float64, bool) {
	for _, c := range env.Summary {
		if c.Key == key {
			return c.Value, true
		}
	}
	return nil, false
}

func mustCard(t *testing.T, env *ReportEnvelope, key string, want float64) {
	t.Helper()
	v, ok := reportCardValue(env, key)
	if !ok || v == nil {
		t.Fatalf("指标 %s 缺失或为 null", key)
	}
	if *v != want {
		t.Fatalf("指标 %s 期望 %v，实际 %v", key, want, *v)
	}
}

// seedReportFixture 造 2 个账户 / 3 名成员 / 5 笔订单（4 笔已支付含 1 笔部分退款、1 笔整单退款）/ 1 笔充值。
//
// 期望口径：
//   - 营业额 = 100 + 200 + 50 + 300×0.75（部分退款 75）= 575 元？见下方按分计算
//   - 订单数 = 4（整单退款不算）
//   - 账户 1 是会员（充值 1000 元），账户 2 不是；会员渗透率（账户）= 50%
func seedReportFixture(t *testing.T) (now time.Time) {
	t.Helper()
	setupBarberTestDB(t)
	now = time.Now()

	accounts := []models.BarberAccount{
		{Phone: "13900000001", Title: "王家", IsMember: true, Level: 3, PrincipalBalanceCents: 100000, Status: models.AccountStatusNormal},
		{Phone: "13900000002", Title: "李家", IsMember: false, Level: 1, Status: models.AccountStatusNormal},
	}
	for i := range accounts {
		if err := database.DB.Create(&accounts[i]).Error; err != nil {
			t.Fatalf("建账户失败: %v", err)
		}
	}
	members := []models.BarberMember{
		{AccountID: accounts[0].ID, Name: "王先生", SourceChannel: 1, Status: models.MemberStatusNormal},
		{AccountID: accounts[0].ID, Name: "王太太", SourceChannel: 2, Status: models.MemberStatusNormal},
		{AccountID: accounts[1].ID, Name: "李女士", SourceChannel: 0, Status: models.MemberStatusNormal},
	}
	for i := range members {
		if err := database.DB.Create(&members[i]).Error; err != nil {
			t.Fatalf("建成员失败: %v", err)
		}
	}
	items := []models.BarberServiceItem{
		{Name: "剪发", Category: "剪发", PriceCents: 10000, Status: models.ServiceItemStatusOn},
		{Name: "烫发", Category: "烫染", PriceCents: 30000, Status: models.ServiceItemStatusOn},
	}
	for i := range items {
		if err := database.DB.Create(&items[i]).Error; err != nil {
			t.Fatalf("建服务项目失败: %v", err)
		}
	}

	paidAt := time.Date(now.Year(), now.Month(), 2, 10, 0, 0, 0, now.Location())
	type orderSeed struct {
		memberID  uint
		accountID uint
		paid      int64
		refunded  int64
		status    int
		itemID    uint
	}
	seeds := []orderSeed{
		{members[0].ID, accounts[0].ID, 10000, 0, models.OrderStatusPaid, items[0].ID},
		{members[0].ID, accounts[0].ID, 20000, 0, models.OrderStatusPaid, items[1].ID},
		{members[1].ID, accounts[0].ID, 5000, 0, models.OrderStatusPaid, items[0].ID},
		{members[2].ID, accounts[1].ID, 30000, 7500, models.OrderStatusPartialRefund, items[1].ID},
		{members[2].ID, accounts[1].ID, 50000, 50000, models.OrderStatusRefunded, items[0].ID},
	}
	for i, s := range seeds {
		o := models.BarberOrder{
			OrderNo:    "RPT" + now.Format("150405") + string(rune('A'+i)),
			MemberID:   s.memberID,
			AccountID:  s.accountID,
			StylistID:  1,
			OperatorID: 1,
			PaidCents:  s.paid,
			RefundedCents: s.refunded,
			Status:     s.status,
			PaidAt:     &paidAt,
		}
		if err := database.DB.Create(&o).Error; err != nil {
			t.Fatalf("建订单失败: %v", err)
		}
		if err := database.DB.Create(&models.BarberOrderItem{
			OrderID: o.ID, ItemID: s.itemID, ItemName: "项目", Qty: 1,
			UnitPriceCents: s.paid, SubtotalCents: s.paid,
		}).Error; err != nil {
			t.Fatalf("建订单明细失败: %v", err)
		}
		if err := database.DB.Create(&models.BarberOrderPayment{
			OrderID: o.ID, Method: models.PayMethodCash, AmountCents: s.paid,
		}).Error; err != nil {
			t.Fatalf("建支付记录失败: %v", err)
		}
	}

	if err := database.DB.Create(&models.BarberRecharge{
		RechargeNo: "RCG" + now.Format("150405"), AccountID: accounts[0].ID,
		MemberID: members[0].ID, PrincipalCents: 100000, GiftCents: 10000,
	}).Error; err != nil {
		t.Fatalf("建充值单失败: %v", err)
	}
	return now
}

func Test_CustomerReport_口径一致(t *testing.T) {
	seedReportFixture(t)
	env, err := CustomerReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("客户统计失败: %v", err)
	}
	mustCard(t, env, "total_members", 3)
	mustCard(t, env, "total_accounts", 2)
	mustCard(t, env, "member_accounts", 1)
	mustCard(t, env, "penetration_account", 50)
	if v, ok := reportCardValue(env, "penetration_member"); !ok || v == nil || math.Abs(*v-200.0/3) > 1e-9 {
		t.Fatalf("会员渗透率（成员）应为 2/3，实际 %v", v)
	}
	mustCard(t, env, "active_members", 3)
	// 营业额 100+200+50+225 = 575 元；订单数 4（整单退款的 1 笔不计）
	mustCard(t, env, "aov", 143.75)
	// 未实现指标必须为 null，而不是 0
	if v, ok := reportCardValue(env, "rfm"); !ok || v != nil {
		t.Fatalf("RFM 应为 null 并带 note")
	}
	// 明细条数 = 正常成员数
	if int64(len(env.List.Items)) != env.List.Total || env.List.Total != 3 {
		t.Fatalf("明细 total 应为 3，实际 %d（items=%d）", env.List.Total, len(env.List.Items))
	}
}

func Test_StoreReport_营业额扣退款(t *testing.T) {
	seedReportFixture(t)
	env, err := StoreReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("店铺统计失败: %v", err)
	}
	mustCard(t, env, "revenue", 575)
	mustCard(t, env, "orders", 4)
	mustCard(t, env, "recharge", 1000)
	// 预约类指标无数据源
	if v, ok := reportCardValue(env, "appointment_rate"); !ok || v != nil {
		t.Fatalf("预约到店率应为 null")
	}
}

func Test_NewCustomerReport_新客统计(t *testing.T) {
	seedReportFixture(t)
	env, err := NewCustomerReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("新用户统计失败: %v", err)
	}
	// 三名成员都是本月建档且首单在本月
	mustCard(t, env, "new_members", 3)
	// 账户 1 建立时间与成员 2 建档同批（顺序差极小），仅成员 3 属家庭新增
	if v, ok := reportCardValue(env, "family_new"); !ok || v == nil {
		t.Fatalf("家庭成员新增指标缺失")
	}
}

func Test_ChurnReport_无流失时为零且不误判(t *testing.T) {
	seedReportFixture(t)
	env, err := ChurnReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("流失统计失败: %v", err)
	}
	mustCard(t, env, "new_lost", 0)
	mustCard(t, env, "churn_rate", 0)
}

func Test_PredictionReport_预测结构与汇总(t *testing.T) {
	seedReportFixture(t)
	env, err := PredictionReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("预测统计失败: %v", err)
	}
	if env.Meta.ModelVersion != PredictionModelV {
		t.Fatalf("模型版本应为 %s，实际 %s", PredictionModelV, env.Meta.ModelVersion)
	}
	// 三名成员都有到店历史，但预测日期可能已过（本月 2 日 + 45 天 = 下月 17 日，未过）
	mustCard(t, env, "covered", 3)
	if env.List.Total != 3 {
		t.Fatalf("预测名单应为 3 条，实际 %d", env.List.Total)
	}
}

// 非法区间与倒序区间必须报错（前端筛选条兜底之外的后端约束）。
func Test_ReportFilter_区间校验(t *testing.T) {
	now := time.Now()
	if _, _, _, _, err := resolveRange(ReportFilter{Range: "bogus"}, now); err == nil {
		t.Fatalf("非法区间应报错")
	}
	if _, _, _, _, err := resolveRange(ReportFilter{Range: "custom", From: "2026-02-10", To: "2026-02-01"}, now); err == nil {
		t.Fatalf("结束早于开始应报错")
	}
	start, end, prevStart, prevEnd, err := resolveRange(ReportFilter{Range: "custom", From: "2026-02-01", To: "2026-02-10"}, now)
	if err != nil {
		t.Fatalf("合法自定义区间不应报错: %v", err)
	}
	if start.Format("2006-01-02") != "2026-02-01" || end.Format("2006-01-02") != "2026-02-10" {
		t.Fatalf("区间边界错误: %s ~ %s", start, end)
	}
	// 上期应等长：10 天 → 1/22 ~ 1/31
	if prevStart.Format("2006-01-02") != "2026-01-22" || prevEnd.Format("2006-01-02") != "2026-01-31" {
		t.Fatalf("上期区间错误: %s ~ %s", prevStart, prevEnd)
	}
}

// reportStylistRow 是报表 Sections["stylists"] 的 JSON 投影（stylistRow 定义在函数内）。
type reportStylistRow struct {
	StylistID   uint   `json:"stylist_id"`
	StylistName string `json:"stylist_name"`
}

func findReportStylistRow(t *testing.T, env *ReportEnvelope, id uint) reportStylistRow {
	t.Helper()
	raw, err := json.Marshal(env.Sections["stylists"])
	if err != nil {
		t.Fatal(err)
	}
	var rows []reportStylistRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.StylistID == id {
			return row
		}
	}
	t.Fatalf("报表中未找到 stylist_id=%d，rows=%+v", id, rows)
	return reportStylistRow{}
}

// Test_ReportStylistName_UsesStaffAndIgnoresRoleChange 报表业绩名字取员工表，
// 账号改名 / 解绑都不影响历史名字；聚合公式未改（金额断言仍由既有用例覆盖）。
func Test_ReportStylistName_UsesStaffAndIgnoresRoleChange(t *testing.T) {
	seedReportFixture(t) // 5 笔订单 stylist_id=1，user.id=1
	ensureStaffTable(t)
	uid := uint(1)
	mustBarberStaff(t, 1, "RPT-1", "员工阿伦", &uid, models.StaffTypeBarber, models.StaffStatusOn)

	env, err := StoreReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("店铺统计失败: %v", err)
	}
	if row := findReportStylistRow(t, env, 1); row.StylistName != "员工阿伦" {
		t.Fatalf("报表应取员工姓名，实际 %q", row.StylistName)
	}

	// 改账号 real_name + 解绑（等价于取消关联 / 改岗），名字仍来自员工表。
	if err := database.DB.Model(&models.User{}).Where("id = ?", 1).
		Update("real_name", "账号改名").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.Exec("UPDATE barber_staff SET user_id = NULL WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	env, err = StoreReport(ReportFilter{Range: "month", Refresh: true})
	if err != nil {
		t.Fatalf("店铺统计失败: %v", err)
	}
	if row := findReportStylistRow(t, env, 1); row.StylistName != "员工阿伦" {
		t.Fatalf("取消关联后仍应取员工姓名，实际 %q", row.StylistName)
	}
}
