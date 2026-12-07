package database

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"base-backend/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupMigrationDB 用临时 SQLite 替换全局 DB；withStaffTable=false 用于模拟
// 升级前「员工表尚不存在」的状态（与 Init 的 HasTable 闸门对应）。
func setupMigrationDB(t *testing.T, withStaffTable bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "staff_migration.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	toMigrate := []interface{}{
		&models.User{}, &models.BarberOrder{}, &models.BarberOrderItem{}, &models.BarberHaircutRecord{},
	}
	if withStaffTable {
		toMigrate = append(toMigrate, &models.BarberStaff{})
	}
	if err := db.AutoMigrate(toMigrate...); err != nil {
		t.Fatalf("迁移临时库失败: %v", err)
	}
	original := DB
	DB = db
	t.Cleanup(func() {
		DB = original
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func mustCreateMigrationUser(t *testing.T, db *gorm.DB, id uint, name string) {
	t.Helper()
	u := models.User{
		BaseModel: models.BaseModel{ID: id},
		Username:  fmt.Sprintf("mig_user_%d", id),
		RealName:  name,
		Status:    1,
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("创建用户 id=%d 失败: %v", id, err)
	}
}

func mustCreateMigrationOrder(t *testing.T, db *gorm.DB, no string, stylistID uint, paid int64) models.BarberOrder {
	t.Helper()
	o := models.BarberOrder{
		OrderNo: no, MemberID: 1, AccountID: 1, StylistID: stylistID,
		OrderSource: models.OrderSourceWalkIn, ReceivableCents: paid, PaidCents: paid,
		Status: models.OrderStatusPaid, OperatorID: 1,
	}
	if err := db.Create(&o).Error; err != nil {
		t.Fatalf("创建订单 %s 失败: %v", no, err)
	}
	return o
}

func mustCreateMigrationRecord(t *testing.T, db *gorm.DB, stylistID uint, orderID uint) models.BarberHaircutRecord {
	t.Helper()
	r := models.BarberHaircutRecord{
		MemberID: 1, AccountID: 1, OrderID: orderID,
		ServiceDate: time.Now(), StylistID: stylistID, OperatorID: 1,
	}
	if err := db.Create(&r).Error; err != nil {
		t.Fatalf("创建理发记录失败: %v", err)
	}
	return r
}

// Test_StaffMigration_MapsBothTables 首次升级：两表 stylist_id 都换成 staff.id，
// 且即使 staff.id 与旧 user.id 不同也能正确改写；0 保留。
func Test_StaffMigration_MapsBothTables(t *testing.T) {
	db := setupMigrationDB(t, true)
	for _, u := range []struct {
		id   uint
		name string
	}{{1, "阿伦"}, {2, "米娅"}, {3, "凯文"}} {
		mustCreateMigrationUser(t, db, u.id, u.name)
	}
	// 预置一条不关联账号的员工占据 id=1，让 staff.id 与旧 user.id 错开，
	// 避免「新旧 id 恰好相同」的假通过。
	existing := models.BarberStaff{
		StaffNo: "EXIST-1", Name: "店长", StaffType: models.StaffTypeManager, Status: models.StaffStatusOn,
	}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatalf("预置员工失败: %v", err)
	}

	oldIDs := []uint{1, 2, 3, 0}
	for i, sid := range oldIDs {
		mustCreateMigrationOrder(t, db, fmt.Sprintf("MAP-O-%d", i), sid, int64(1000+i))
		mustCreateMigrationRecord(t, db, sid, 0)
	}

	if err := migrateStylistIDsToStaff(); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	var staffs []models.BarberStaff
	if err := db.Order("id ASC").Find(&staffs).Error; err != nil {
		t.Fatal(err)
	}
	if len(staffs) != 4 {
		t.Fatalf("员工数 = %d，期望 4（含预置 1 条）", len(staffs))
	}
	staffByUser := make(map[uint]models.BarberStaff)
	for _, s := range staffs {
		if s.UserID == nil {
			continue
		}
		staffByUser[*s.UserID] = s
		if s.StaffNo != fmt.Sprintf("MIG-%d", *s.UserID) {
			t.Errorf("旧 id %d 的员工工号 = %s，期望 MIG-%d", *s.UserID, s.StaffNo, *s.UserID)
		}
		if s.StaffType != models.StaffTypeBarber || s.Status != models.StaffStatusOn {
			t.Errorf("旧 id %d 的员工岗位/状态 = %s/%d，期望 barber/1", *s.UserID, s.StaffType, s.Status)
		}
	}
	if len(staffByUser) != 3 {
		t.Fatalf("按 user_id 建的员工数 = %d，期望 3", len(staffByUser))
	}

	wantNames := map[uint]string{1: "阿伦", 2: "米娅", 3: "凯文"}
	want := make([]uint, 0, len(oldIDs))
	for _, sid := range oldIDs {
		if sid == 0 {
			want = append(want, 0)
			continue
		}
		s, ok := staffByUser[sid]
		if !ok {
			t.Fatalf("旧 id %d 未生成员工", sid)
		}
		if s.ID == sid {
			t.Errorf("旧 id %d 与 staff.id 相同，本场景无法证明映射生效", sid)
		}
		if s.Name != wantNames[sid] {
			t.Errorf("旧 id %d 的员工姓名 = %s，期望 %s", sid, s.Name, wantNames[sid])
		}
		want = append(want, s.ID)
	}

	var orders []models.BarberOrder
	db.Order("id ASC").Find(&orders)
	if len(orders) != len(want) {
		t.Fatalf("订单数 = %d，期望 %d", len(orders), len(want))
	}
	for i, o := range orders {
		if o.StylistID != want[i] {
			t.Errorf("订单 %d stylist_id = %d，期望 %d", o.ID, o.StylistID, want[i])
		}
	}
	var recs []models.BarberHaircutRecord
	db.Order("id ASC").Find(&recs)
	if len(recs) != len(want) {
		t.Fatalf("理发记录数 = %d，期望 %d", len(recs), len(want))
	}
	for i, r := range recs {
		if r.StylistID != want[i] {
			t.Errorf("理发记录 %d stylist_id = %d，期望 %d", r.ID, r.StylistID, want[i])
		}
	}
}

// Test_StaffMigration_SkipsZeroID stylist_id=0（未指定）不建员工、不被改写。
func Test_StaffMigration_SkipsZeroID(t *testing.T) {
	db := setupMigrationDB(t, true)
	mustCreateMigrationUser(t, db, 2, "米娅")
	mustCreateMigrationOrder(t, db, "ZERO-O-0", 0, 100)
	mustCreateMigrationOrder(t, db, "ZERO-O-2", 2, 200)
	mustCreateMigrationRecord(t, db, 0, 0)
	mustCreateMigrationRecord(t, db, 2, 0)

	if err := migrateStylistIDsToStaff(); err != nil {
		t.Fatal(err)
	}

	var staffs []models.BarberStaff
	db.Find(&staffs)
	if len(staffs) != 1 {
		t.Fatalf("员工数 = %d，期望 1（只为非 0 id 建）", len(staffs))
	}
	var orders []models.BarberOrder
	db.Order("id ASC").Find(&orders)
	if orders[0].StylistID != 0 {
		t.Errorf("订单 0 的 stylist_id = %d，期望保留 0", orders[0].StylistID)
	}
	if orders[1].StylistID != staffs[0].ID {
		t.Errorf("订单 2 的 stylist_id = %d，期望 %d", orders[1].StylistID, staffs[0].ID)
	}
	var recs []models.BarberHaircutRecord
	db.Order("id ASC").Find(&recs)
	if recs[0].StylistID != 0 {
		t.Errorf("理发记录 0 的 stylist_id = %d，期望保留 0", recs[0].StylistID)
	}
	if recs[1].StylistID != staffs[0].ID {
		t.Errorf("理发记录 2 的 stylist_id = %d，期望 %d", recs[1].StylistID, staffs[0].ID)
	}
}

type migrationSnapshot struct {
	staffNos []string
	orderIDs []uint
	recIDs   []uint
}

func takeMigrationSnapshot(t *testing.T, db *gorm.DB) migrationSnapshot {
	t.Helper()
	var staffs []models.BarberStaff
	db.Order("id ASC").Find(&staffs)
	var orders []models.BarberOrder
	db.Order("id ASC").Find(&orders)
	var recs []models.BarberHaircutRecord
	db.Order("id ASC").Find(&recs)
	snap := migrationSnapshot{}
	for _, s := range staffs {
		snap.staffNos = append(snap.staffNos, s.StaffNo)
	}
	for _, o := range orders {
		snap.orderIDs = append(snap.orderIDs, o.StylistID)
	}
	for _, r := range recs {
		snap.recIDs = append(snap.recIDs, r.StylistID)
	}
	return snap
}

// Test_StaffMigration_IdempotentOnRestart 连续两次启动：第二次 HasTable 为真，
// 闸门关闭，员工与两表 stylist_id 快照完全一致。
func Test_StaffMigration_IdempotentOnRestart(t *testing.T) {
	db := setupMigrationDB(t, false) // 升级前：员工表尚不存在
	mustCreateMigrationUser(t, db, 1, "阿伦")
	mustCreateMigrationUser(t, db, 2, "米娅")
	mustCreateMigrationOrder(t, db, "IDEM-O-1", 1, 100)
	mustCreateMigrationOrder(t, db, "IDEM-O-2", 2, 200)
	mustCreateMigrationRecord(t, db, 1, 0)
	mustCreateMigrationRecord(t, db, 2, 0)

	startup := func() {
		t.Helper()
		if !DB.Migrator().HasTable(&models.BarberStaff{}) {
			if err := DB.AutoMigrate(&models.BarberStaff{}); err != nil {
				t.Fatal(err)
			}
			if err := migrateStylistIDsToStaff(); err != nil {
				t.Fatal(err)
			}
		}
	}
	startup()
	before := takeMigrationSnapshot(t, db)
	startup() // 重启：表已存在，跳过迁移
	after := takeMigrationSnapshot(t, db)

	if !reflect.DeepEqual(before, after) {
		t.Errorf("重复启动后数据发生变化：before=%+v after=%+v", before, after)
	}
}

// Test_StaffMigration_ReusesExistingStaffForUser 已有同 user_id 员工时直接复用，
// 不新建、不覆盖店长手工维护的工号 / 姓名 / 岗位 / 排序。
func Test_StaffMigration_ReusesExistingStaffForUser(t *testing.T) {
	db := setupMigrationDB(t, true)
	mustCreateMigrationUser(t, db, 7, "账号姓名")
	uid := uint(7)
	manual := models.BarberStaff{
		StaffNo: "MANUAL-7", Name: "手工建的技师", Phone: "13900000007",
		StaffType: models.StaffTypeTechnician, UserID: &uid, Status: models.StaffStatusOn, Sort: 9,
	}
	if err := db.Create(&manual).Error; err != nil {
		t.Fatal(err)
	}
	mustCreateMigrationOrder(t, db, "REUSE-O-1", 7, 300)
	mustCreateMigrationRecord(t, db, 7, 0)

	if err := migrateStylistIDsToStaff(); err != nil {
		t.Fatal(err)
	}

	var staffs []models.BarberStaff
	db.Find(&staffs)
	if len(staffs) != 1 {
		t.Fatalf("员工数 = %d，期望复用已有的 1 条", len(staffs))
	}
	got := staffs[0]
	if got.ID != manual.ID || got.StaffNo != "MANUAL-7" || got.Name != manual.Name ||
		got.Phone != manual.Phone || got.StaffType != models.StaffTypeTechnician || got.Sort != 9 {
		t.Errorf("已有员工被迁移覆盖：%+v", got)
	}
	var orders []models.BarberOrder
	db.Find(&orders)
	if orders[0].StylistID != manual.ID {
		t.Errorf("订单 stylist_id = %d，期望复用员工 %d", orders[0].StylistID, manual.ID)
	}
	var recs []models.BarberHaircutRecord
	db.Find(&recs)
	if recs[0].StylistID != manual.ID {
		t.Errorf("理发记录 stylist_id = %d，期望复用员工 %d", recs[0].StylistID, manual.ID)
	}
}

// Test_StaffMigration_LeavesAmountsAndSnapshotsUntouched 迁移只改 stylist_id，
// 订单金额 / 项目快照 / 理发记录快照一律不动。
func Test_StaffMigration_LeavesAmountsAndSnapshotsUntouched(t *testing.T) {
	db := setupMigrationDB(t, true)
	mustCreateMigrationUser(t, db, 4, "阿伦")
	order := mustCreateMigrationOrder(t, db, "KEEP-O-1", 4, 8888)
	if err := db.Model(&models.BarberOrder{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
		"receivable_cents": 9999, "discount_cents": 111,
		"points_earned": 88, "refunded_cents": 22, "remark": "原始备注",
	}).Error; err != nil {
		t.Fatal(err)
	}
	item := models.BarberOrderItem{
		OrderID: order.ID, ItemID: 1, ItemName: "剪发（快照）", Qty: 2,
		UnitPriceCents: 4444, DiscountCents: 111, SubtotalCents: 8777,
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	rec := models.BarberHaircutRecord{
		MemberID: 1, AccountID: 1, OrderID: order.ID, ServiceDate: time.Now(),
		StylistID: 4, ServiceItemIDs: "[1,2]", StyleTags: "[\"日常修剪\"]",
		Formula: "7/0 + 6/1", Satisfaction: 5, Feedback: "满意", Remark: "原记录备注", OperatorID: 1,
	}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatal(err)
	}

	if err := migrateStylistIDsToStaff(); err != nil {
		t.Fatal(err)
	}

	var gotOrder models.BarberOrder
	db.First(&gotOrder, order.ID)
	if gotOrder.PaidCents != 8888 || gotOrder.ReceivableCents != 9999 || gotOrder.DiscountCents != 111 ||
		gotOrder.PointsEarned != 88 || gotOrder.RefundedCents != 22 || gotOrder.Remark != "原始备注" {
		t.Errorf("订单金额 / 备注被改动：%+v", gotOrder)
	}
	var gotItem models.BarberOrderItem
	db.First(&gotItem, item.ID)
	if gotItem.ItemName != "剪发（快照）" || gotItem.Qty != 2 || gotItem.UnitPriceCents != 4444 ||
		gotItem.DiscountCents != 111 || gotItem.SubtotalCents != 8777 {
		t.Errorf("订单项目快照被改动：%+v", gotItem)
	}
	var gotRec models.BarberHaircutRecord
	db.First(&gotRec, rec.ID)
	if gotRec.ServiceItemIDs != "[1,2]" || gotRec.StyleTags != "[\"日常修剪\"]" ||
		gotRec.Formula != "7/0 + 6/1" || gotRec.Satisfaction != 5 ||
		gotRec.Feedback != "满意" || gotRec.Remark != "原记录备注" {
		t.Errorf("理发记录快照被改动：%+v", gotRec)
	}
}
