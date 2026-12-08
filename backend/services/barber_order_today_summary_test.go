package services

import (
	"base-backend/database"
	"base-backend/models"
	"testing"
	"time"
)

// TestGetTodaySummary 今日概览：单数、实收、待支付与跨天边界（openspec/changes/mobile-staff-workbench）。
func TestGetTodaySummary(t *testing.T) {
	setupBarberTestDB(t)
	_, memA := mustCreateAccount(t, "13900000101", "甲")
	_, memB := mustCreateAccount(t, "13900000102", "乙")
	_, memC := mustCreateAccount(t, "13900000103", "丙")
	item := mustItem(t, "剪发", 12800)

	// 订单的 stylist_id 指向 users.id（见 createOrderTx 的校验），测试库默认只有 id=1，
	// 再补一个启用的发型师账号用于区分数据范围。
	if err := database.DB.Create(&models.User{
		BaseModel: models.BaseModel{ID: 2}, Username: "stylist2", Password: "x", RealName: "Kevin", Status: 1,
	}).Error; err != nil {
		t.Fatalf("建第二个发型师失败: %v", err)
	}

	// 今日两笔已支付，分别归属发型师 1 / 2
	paidA, err := CreateOrderAndPay(
		orderInput(memA.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("今日第一笔支付失败: %v", err)
	}
	paidB, err := CreateOrderAndPay(
		orderInput(memB.ID, 2, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("今日第二笔支付失败: %v", err)
	}
	_ = paidA
	_ = paidB

	// 今日一笔待支付
	pending, err := CreateOrder(orderInput(memC.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}))
	if err != nil {
		t.Fatalf("待支付订单创建失败: %v", err)
	}
	if pending.Status != models.OrderStatusPending {
		t.Fatalf("订单应为待支付，实际 %d", pending.Status)
	}

	// 昨日一笔已支付：建好后把 paid_at 挪到昨天，验证不被计入
	yesterday, err := CreateOrderAndPay(
		orderInput(memA.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	)
	if err != nil {
		t.Fatalf("昨日单创建失败: %v", err)
	}
	now := time.Now()
	lastDay := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location()).AddDate(0, 0, -1)
	if err := database.DB.Model(&models.BarberOrder{}).Where("id = ?", yesterday.ID).
		Update("paid_at", lastDay).Error; err != nil {
		t.Fatalf("改 paid_at 失败: %v", err)
	}

	sum, err := GetTodaySummary(&models.DataScope{All: true})
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if sum.OrderCount != 2 {
		t.Errorf("今日单数 = %d，期望 2（昨日单不计入）", sum.OrderCount)
	}
	if sum.PaidCents != 25600 {
		t.Errorf("今日实收 = %d，期望 25600", sum.PaidCents)
	}
	if sum.PendingCount != 1 {
		t.Errorf("今日待支付 = %d，期望 1", sum.PendingCount)
	}

	// 数据范围限定为发型师 1：只剩自己那一笔
	self, err := GetTodaySummary(&models.DataScope{SelfID: paidA.StylistID})
	if err != nil {
		t.Fatalf("按本人统计失败: %v", err)
	}
	if self.OrderCount != 1 || self.PaidCents != 12800 {
		t.Errorf("本人统计 = %d 单 / %d 分，期望 1 单 / 12800 分", self.OrderCount, self.PaidCents)
	}
	if self.PendingCount != 1 {
		t.Errorf("本人待支付 = %d，期望 1", self.PendingCount)
	}
}

// TestGetTodaySummary_EmptyScopeDenies 空数据范围 fail-closed：不返回任何行。
func TestGetTodaySummary_EmptyScopeDenies(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13900000111", "丁")
	item := mustItem(t, "剪发", 12800)
	if _, err := CreateOrderAndPay(
		orderInput(mem.ID, 1, OrderItemInput{ItemID: item.ID, Qty: 1}),
		[]PaymentInput{{Method: models.PayMethodCash, AmountCents: 12800}},
	); err != nil {
		t.Fatalf("支付失败: %v", err)
	}

	sum, err := GetTodaySummary(nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if sum.OrderCount != 0 || sum.PaidCents != 0 || sum.PendingCount != 0 {
		t.Errorf("空范围应全为 0，实际 %+v", sum)
	}
}
