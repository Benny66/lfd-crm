package services

import (
	"base-backend/database"
	"base-backend/models"
	"errors"
	"testing"
	"time"
)

// mustServiceItem 建一个上架服务项目。
func mustServiceItem(t *testing.T, name string) *models.BarberServiceItem {
	t.Helper()
	item, err := CreateServiceItem(CreateServiceItemInput{Name: name, Category: "剪发", PriceCents: 12800})
	if err != nil {
		t.Fatalf("创建服务项目失败: %v", err)
	}
	return item
}

// mustHaircutRecord 建一条理发记录。
func mustHaircutRecord(t *testing.T, memberID, stylistID uint, itemID uint, serviceDate string) uint {
	t.Helper()
	id, err := CreateHaircutRecord(HaircutRecordInput{
		MemberID:       memberID,
		ServiceDate:    serviceDate,
		StylistID:      stylistID,
		ServiceItemIDs: []uint{itemID},
		StyleTags:      []string{"短发"},
		Satisfaction:   5,
		DurationMinutes: 60,
	}, 1)
	if err != nil {
		t.Fatalf("创建理发记录失败: %v", err)
	}
	return id
}

// Test_CreateHaircutRecord_RequiresStylist 发型师必填。
func Test_CreateHaircutRecord_RequiresStylist(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000101", "王姐")
	item := mustServiceItem(t, "剪发")

	_, err := CreateHaircutRecord(HaircutRecordInput{
		MemberID:       mem.ID,
		StylistID:      0,
		ServiceItemIDs: []uint{item.ID},
		ServiceDate:    "2026-11-01",
	}, 1)
	if err == nil {
		t.Fatal("缺发型师 MUST 被拒绝")
	}
}

// Test_CreateHaircutRecord_RequiresItems 服务项目必填且必须存在。
func Test_CreateHaircutRecord_RequiresItems(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000102", "王姐")

	if _, err := CreateHaircutRecord(HaircutRecordInput{MemberID: mem.ID, StylistID: 1}, 1); err == nil {
		t.Fatal("缺服务项目 MUST 被拒绝")
	}
	if _, err := CreateHaircutRecord(HaircutRecordInput{
		MemberID: mem.ID, StylistID: 1, ServiceItemIDs: []uint{9999},
	}, 1); err == nil {
		t.Fatal("不存在的服务项目 MUST 被拒绝")
	}
}

// Test_CreateHaircutRecord_RejectsCrossMemberOrder 关联订单必须属于同一成员。
func Test_CreateHaircutRecord_RejectsCrossMemberOrder(t *testing.T) {
	setupBarberTestDB(t)
	_, memA := mustCreateAccount(t, "13800000103", "王姐")
	_, memB := mustCreateAccount(t, "13800000104", "李姐")
	item := mustServiceItem(t, "剪发")

	order, err := CreateOrder(CreateOrderInput{
		MemberID:  memB.ID,
		StylistID: 1,
		Items:     []OrderItemInput{{ItemID: item.ID, Qty: 1}},
		OperatorID: 1,
	})
	if err != nil {
		t.Fatalf("开单失败: %v", err)
	}

	_, err = CreateHaircutRecord(HaircutRecordInput{
		MemberID:       memA.ID,
		OrderID:        order.ID,
		StylistID:      1,
		ServiceItemIDs: []uint{item.ID},
	}, 1)
	if !errors.Is(err, ErrHaircutOrderBind) {
		t.Fatalf("跨成员绑定订单应返回 ErrHaircutOrderBind，实际 %v", err)
	}
}

// Test_ListHaircutRecords_TimelineDesc 时间轴按服务日期倒序，且汇总条数与明细一致。
func Test_ListHaircutRecords_TimelineDesc(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000105", "王姐")
	item := mustServiceItem(t, "剪发")

	mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-10-01")
	mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-20")

	list, total, err := ListHaircutRecords(1, 20, HaircutRecordFilter{MemberID: mem.ID}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("应有 2 条记录，total=%d len=%d", total, len(list))
	}
	if list[0].ServiceDate[:10] != "2026-11-20" {
		t.Fatalf("时间轴应按日期倒序，首条为 %s", list[0].ServiceDate)
	}
	if list[0].MemberName != "王姐" {
		t.Fatalf("列表必须带成员姓名，实际 %q", list[0].MemberName)
	}
}

// Test_DeleteHaircutRecord_HidesAndRestores 删除后默认列表不可见、回收站可见、30 天内可恢复。
func Test_DeleteHaircutRecord_HidesAndRestores(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000106", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-02")

	if err := DeleteHaircutRecord(id, false, 1); err == nil {
		t.Fatal("未二次确认的删除 MUST 被拒绝")
	}
	if err := DeleteHaircutRecord(id, true, 1); err != nil {
		t.Fatalf("删除失败: %v", err)
	}

	_, total, err := ListHaircutRecords(1, 20, HaircutRecordFilter{MemberID: mem.ID}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if total != 0 {
		t.Fatalf("删除后默认列表应为空，实际 %d", total)
	}

	recycle, recycleTotal, err := ListHaircutRecords(1, 20, HaircutRecordFilter{IncludeDel: true}, &models.DataScope{All: true})
	if err != nil {
		t.Fatalf("回收站查询失败: %v", err)
	}
	if recycleTotal != 1 || len(recycle) != 1 || recycle[0].DeletedAt == "" {
		t.Fatalf("回收站应可见该记录，total=%d", recycleTotal)
	}

	if err := RestoreHaircutRecord(id, 1); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	if _, total, _ = ListHaircutRecords(1, 20, HaircutRecordFilter{MemberID: mem.ID}, &models.DataScope{All: true}); total != 1 {
		t.Fatalf("恢复后列表应有 1 条，实际 %d", total)
	}
}

// Test_RestoreHaircutRecord_RejectsExpired 超过 30 天的记录不可恢复。
func Test_RestoreHaircutRecord_RejectsExpired(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000107", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-09-01")

	if err := DeleteHaircutRecord(id, true, 1); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	// 手工把删除时间改到 31 天前
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := database.DB.Unscoped().Model(&models.BarberHaircutRecord{}).
		Where("id = ?", id).Update("deleted_at", old).Error; err != nil {
		t.Fatalf("改删除时间失败: %v", err)
	}
	if err := RestoreHaircutRecord(id, 1); !errors.Is(err, ErrHaircutDeleted) {
		t.Fatalf("超 30 天应返回 ErrHaircutDeleted，实际 %v", err)
	}
}

// Test_VerifyHaircutPhotoCounts_FixesDrift 计数不一致时返回并修正。
func Test_VerifyHaircutPhotoCounts_FixesDrift(t *testing.T) {
	setupBarberTestDB(t)
	_, mem := mustCreateAccount(t, "13800000108", "王姐")
	item := mustServiceItem(t, "剪发")
	id := mustHaircutRecord(t, mem.ID, 1, item.ID, "2026-11-03")

	// 制造漂移：计数写 5，实际 0 张
	if err := database.DB.Model(&models.BarberHaircutRecord{}).
		Where("id = ?", id).Update("photo_count", 5).Error; err != nil {
		t.Fatalf("造漂移失败: %v", err)
	}
	issues, err := VerifyHaircutPhotoCounts()
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("应发现 1 条不一致，实际 %d", len(issues))
	}
	var got models.BarberHaircutRecord
	database.DB.First(&got, id)
	if got.PhotoCount != 0 {
		t.Fatalf("修正后计数应为 0，实际 %d", got.PhotoCount)
	}
}

// Test_HaircutStylistName_UsesStaff 理发记录列表的发型师名取员工表，
// 未关联账号也能正常显示（staff.id 即 stylist_id）。
func Test_HaircutStylistName_UsesStaff(t *testing.T) {
	setupBarberTestDB(t)
	ensureStaffTable(t)
	acc, mem := mustCreateAccount(t, "13800000201", "王姐")
	_ = acc
	mustServiceItem(t, "剪发")

	staff := mustBarberStaff(t, 41, "HAIR-1", "员工米娅", nil, models.StaffTypeBarber, models.StaffStatusOn)
	rec := models.BarberHaircutRecord{
		MemberID: mem.ID, AccountID: acc.ID, ServiceDate: time.Now(),
		StylistID: staff.ID, ServiceItemIDs: "[]", OperatorID: 1,
	}
	if err := database.DB.Create(&rec).Error; err != nil {
		t.Fatalf("建理发记录失败: %v", err)
	}

	list, total, err := ListHaircutRecords(1, 20, HaircutRecordFilter{MemberID: mem.ID}, &models.DataScope{All: true})
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("查列表失败: err=%v total=%d len=%d", err, total, len(list))
	}
	if list[0].StylistName != "员工米娅" {
		t.Errorf("理发记录应取员工姓名，实际 %q", list[0].StylistName)
	}
}
