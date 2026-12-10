package services

import (
	"base-backend/database"
	"base-backend/models"
	"testing"
	"time"
)

// mustPaidAt 建一笔已支付订单并把 paid_at 挪到指定时刻。
func mustPaidAt(t *testing.T, memberID, stylistID uint, itemID uint, cents int64, at time.Time) *models.BarberOrder {
	t.Helper()
	order, err := CreateOrderAndPay(
		orderInput(memberID, stylistID, OrderItemInput{ItemID: itemID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: cents}},
	)
	if err != nil {
		t.Fatalf("建已支付订单失败: %v", err)
	}
	if err := database.DB.Model(&models.BarberOrder{}).Where("id = ?", order.ID).
		Update("paid_at", at).Error; err != nil {
		t.Fatalf("改 paid_at 失败: %v", err)
	}
	order.PaidAt = &at
	return order
}

func TestGetDashboardOverview_BucketsAndConsistency(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000201", "甲")
	_, mem2 := mustCreateAccount(t, "13900000202", "乙")
	item := mustItem(t, "剪发", 12800)

	now := time.Now()
	noon := func(daysAgo int) time.Time {
		base := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
		return base.AddDate(0, 0, -daysAgo)
	}

	// 今天两笔；1 天前、6 天前各一笔；7 天前（窗口外）一笔
	mustPaidAt(t, mem.ID, 1, item.ID, 12800, noon(0))
	mustPaidAt(t, mem2.ID, 1, item.ID, 12800, noon(0))
	mustPaidAt(t, mem.ID, 1, item.ID, 12800, noon(1))
	mustPaidAt(t, mem.ID, 1, item.ID, 12800, noon(6))
	mustPaidAt(t, mem.ID, 1, item.ID, 12800, noon(7))

	// 今天一笔待支付（只进 today.pending_count，不进趋势）
	if _, err := CreateOrder(orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1})); err != nil {
		t.Fatalf("建待支付订单失败: %v", err)
	}

	got, err := GetDashboardOverview(&models.DataScope{All: true})
	if err != nil {
		t.Fatalf("取概览失败: %v", err)
	}

	if len(got.Trend) != 7 {
		t.Fatalf("趋势应为 7 个点，实际 %d", len(got.Trend))
	}

	// 日期必须连续且升序，末点是今天
	todayKey := now.Format("2006-01-02")
	for i := 1; i < 7; i++ {
		prev, err := time.ParseInLocation("2006-01-02", got.Trend[i-1].Date, now.Location())
		if err != nil {
			t.Fatalf("日期格式错误 %s: %v", got.Trend[i-1].Date, err)
		}
		cur, err := time.ParseInLocation("2006-01-02", got.Trend[i].Date, now.Location())
		if err != nil {
			t.Fatalf("日期格式错误 %s: %v", got.Trend[i].Date, err)
		}
		if cur.Sub(prev) != 24*time.Hour {
			t.Fatalf("趋势日期不连续: %s → %s", got.Trend[i-1].Date, got.Trend[i].Date)
		}
	}
	if got.Trend[6].Date != todayKey {
		t.Fatalf("趋势末点应为今天 %s，实际 %s", todayKey, got.Trend[6].Date)
	}

	// 分桶断言：末点 2 单 19200，倒数第 2 天 1 单，首日（6 天前）1 单，其余 0
	want := map[int]struct {
		count int64
		cents int64
	}{
		6: {2, 25600},
		5: {1, 12800},
		0: {1, 12800},
	}
	for i, p := range got.Trend {
		exp := want[i]
		if p.OrderCount != exp.count || p.PaidCents != exp.cents {
			t.Fatalf("第 %d 天(%s) 期望 %d 单/%d 分，实际 %d 单/%d 分",
				i, p.Date, exp.count, exp.cents, p.OrderCount, p.PaidCents)
		}
	}

	// 口径一致性：今日卡必须等于趋势末点，今日卡 2 单 25600、待支付 1
	if got.Today.OrderCount != got.Trend[6].OrderCount ||
		got.Today.PaidCents != got.Trend[6].PaidCents {
		t.Fatalf("今日卡(%d 单/%d 分)与趋势末点(%d 单/%d 分)不一致",
			got.Today.OrderCount, got.Today.PaidCents,
			got.Trend[6].OrderCount, got.Trend[6].PaidCents)
	}
	if got.Today.OrderCount != 2 || got.Today.PaidCents != 25600 || got.Today.PendingCount != 1 {
		t.Fatalf("今日卡期望 2 单/25600 分/1 待支付，实际 %d 单/%d 分/%d 待支付",
			got.Today.OrderCount, got.Today.PaidCents, got.Today.PendingCount)
	}
}

func TestGetDashboardOverview_ScopeAndRefund(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000211", "丙")
	item := mustItem(t, "剪发", 12800)

	// 第二个发型师，用于验证 self 范围只算自己
	if err := database.DB.Create(&models.User{
		BaseModel: models.BaseModel{ID: 2}, Username: "stylist2", Password: "x", RealName: "Kevin", Status: 1,
	}).Error; err != nil {
		t.Fatalf("建第二个发型师失败: %v", err)
	}

	now := time.Now()
	todayNoon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	orderA := mustPaidAt(t, mem.ID, 1, item.ID, 12800, todayNoon)
	mustPaidAt(t, mem.ID, 2, item.ID, 12800, todayNoon)
	mustPaidAt(t, mem.ID, 1, item.ID, 12800, todayNoon.AddDate(0, 0, -3))

	// 部分退款后口径仍是「实收不减退款」，与今日卡同源
	if err := database.DB.Model(&models.BarberOrder{}).Where("id = ?", orderA.ID).
		Updates(map[string]any{"status": models.OrderStatusPartialRefund, "refunded_cents": 3800}).Error; err != nil {
		t.Fatalf("改部分退款失败: %v", err)
	}

	self := &models.DataScope{SelfID: 1}
	got, err := GetDashboardOverview(self)
	if err != nil {
		t.Fatalf("取概览失败: %v", err)
	}
	// 发型师 1 今天 1 单 12800（含部分退款不减免）；3 天前 1 单
	if got.Today.OrderCount != 1 || got.Today.PaidCents != 12800 {
		t.Fatalf("self 今日期望 1 单/12800 分，实际 %d 单/%d 分", got.Today.OrderCount, got.Today.PaidCents)
	}
	if got.Trend[6].PaidCents != 12800 || got.Trend[3].PaidCents != 12800 {
		t.Fatalf("self 趋势期望今日 12800、3 天前 12800，实际 %d / %d",
			got.Trend[6].PaidCents, got.Trend[3].PaidCents)
	}

	// 空范围（无任何数据范围声明）应统计出 0，而不是全店
	empty, err := GetDashboardOverview(&models.DataScope{})
	if err != nil {
		t.Fatalf("空范围取概览失败: %v", err)
	}
	if empty.Today.OrderCount != 0 || empty.Today.PaidCents != 0 {
		t.Fatalf("空范围应统计为 0，实际 %d 单/%d 分", empty.Today.OrderCount, empty.Today.PaidCents)
	}
	for i, p := range empty.Trend {
		if p.PaidCents != 0 || p.OrderCount != 0 {
			t.Fatalf("空范围第 %d 天应为 0，实际 %d 单/%d 分", i, p.OrderCount, p.PaidCents)
		}
	}
}
