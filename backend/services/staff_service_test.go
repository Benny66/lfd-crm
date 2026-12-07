package services

import (
	"base-backend/database"
	"base-backend/models"
	"strings"
	"testing"
)

// Test_StaffService_ListIncludesAllAndUsernames 列表含停用员工，并带关联账号 username。
func Test_StaffService_ListIncludesAllAndUsernames(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	user := mustCreateUser(t, "staff-list-user", 0)
	uid := user.ID
	mustBarberStaff(t, 1, "L-1", "在岗阿伦", &uid, models.StaffTypeBarber, models.StaffStatusOn)
	mustBarberStaff(t, 2, "L-2", "停用米娅", nil, models.StaffTypeManager, models.StaffStatusOff)

	list, err := ListStaff()
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("列表应含全部员工（含停用），实际 %d 行", len(list))
	}
	byNo := make(map[string]StaffItem, len(list))
	for _, it := range list {
		byNo[it.StaffNo] = it
	}
	if byNo["L-1"].Username != "staff-list-user" {
		t.Errorf("关联账号 username = %q，期望 staff-list-user", byNo["L-1"].Username)
	}
	if byNo["L-2"].Status != models.StaffStatusOff || byNo["L-2"].Username != "" {
		t.Errorf("停用/未关联员工 = %+v", byNo["L-2"])
	}
}

// Test_StaffService_CreateUnlinkedTechnician 可建未关联账号的技师；
// 工号唯一、姓名非空 ≤50、岗位白名单均生效。
func Test_StaffService_CreateUnlinkedTechnician(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	staff, err := CreateStaff(CreateStaffInput{
		StaffNo: "S-TECH", Name: "小工", Phone: "13900000001",
		StaffType: models.StaffTypeTechnician,
	})
	if err != nil {
		t.Fatalf("新增技师失败: %v", err)
	}
	if staff.ID == 0 || staff.UserID != nil || staff.Status != models.StaffStatusOn ||
		staff.StaffType != models.StaffTypeTechnician {
		t.Fatalf("新增结果不符（应未关联、启用、技师）: %+v", staff)
	}

	if _, err := CreateStaff(CreateStaffInput{StaffNo: "S-TECH", Name: "重号", StaffType: models.StaffTypeBarber});
		err == nil || !strings.Contains(err.Error(), "工号已存在") {
		t.Errorf("重复工号应被拒，实际 err=%v", err)
	}
	if _, err := CreateStaff(CreateStaffInput{StaffNo: "S-EMPTY", Name: "  ", StaffType: models.StaffTypeBarber});
		err == nil || !strings.Contains(err.Error(), "姓名不能为空") {
		t.Errorf("空姓名应被拒，实际 err=%v", err)
	}
	if _, err := CreateStaff(CreateStaffInput{StaffNo: "S-BAD", Name: "小李", StaffType: "bogus"});
		err == nil || !strings.Contains(err.Error(), "无效的岗位类型") {
		t.Errorf("非法岗位应被拒，实际 err=%v", err)
	}
}

// Test_StaffService_UpdateTypeAndStatus 编辑只改岗位与状态；非法岗位与不存在的员工被拒。
func Test_StaffService_UpdateTypeAndStatus(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	staff := mustBarberStaff(t, 1, "U-1", "阿伦", nil, models.StaffTypeBarber, models.StaffStatusOn)
	newType := models.StaffTypeReceptionist
	newStatus := models.StaffStatusOff
	if err := UpdateStaff(staff.ID, UpdateStaffInput{StaffType: &newType, Status: &newStatus}); err != nil {
		t.Fatalf("编辑失败: %v", err)
	}
	var got models.BarberStaff
	if err := database.DB.First(&got, staff.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.StaffType != newType || got.Status != newStatus || got.Name != "阿伦" {
		t.Errorf("编辑结果不符（姓名不应被改）: %+v", got)
	}

	bad := "bogus"
	if err := UpdateStaff(staff.ID, UpdateStaffInput{StaffType: &bad}); err == nil ||
		!strings.Contains(err.Error(), "无效的岗位类型") {
		t.Errorf("非法岗位应被拒，实际 err=%v", err)
	}
	if err := UpdateStaff(9999, UpdateStaffInput{Status: &newStatus}); err == nil ||
		!strings.Contains(err.Error(), "员工不存在") {
		t.Errorf("不存在的员工应被拒，实际 err=%v", err)
	}
}

// Test_StaffService_LinkUserRejectsDuplicate 关联账号：用户不存在或已被其他员工关联时拒绝。
func Test_StaffService_LinkUserRejectsDuplicate(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	u1 := mustCreateUser(t, "link-one", 0)
	u2 := mustCreateUser(t, "link-two", 0)
	s1 := mustBarberStaff(t, 1, "LK-1", "阿伦", nil, models.StaffTypeBarber, models.StaffStatusOn)
	s2 := mustBarberStaff(t, 2, "LK-2", "米娅", nil, models.StaffTypeBarber, models.StaffStatusOn)

	if err := LinkUser(s1.ID, u1.ID); err != nil {
		t.Fatalf("首次关联失败: %v", err)
	}
	if err := LinkUser(s2.ID, u1.ID); err == nil ||
		!strings.Contains(err.Error(), "用户不存在或已被其他员工关联") {
		t.Errorf("重复关联应被拒，实际 err=%v", err)
	}
	if err := LinkUser(s2.ID, u2.ID); err != nil {
		t.Fatalf("关联另一账号应成功: %v", err)
	}
	if err := LinkUser(s2.ID, 9999); err == nil ||
		!strings.Contains(err.Error(), "用户不存在或已被其他员工关联") {
		t.Errorf("不存在的用户应被拒，实际 err=%v", err)
	}
	// 同一账号重复关联同一员工幂等。
	if err := LinkUser(s1.ID, u1.ID); err != nil {
		t.Fatalf("幂等关联失败: %v", err)
	}
	var got models.BarberStaff
	database.DB.First(&got, s1.ID)
	if got.UserID == nil || *got.UserID != u1.ID {
		t.Errorf("关联未落库: %+v", got)
	}
}

// Test_StaffService_UnlinkKeepsOrders 解绑只置 user_id=NULL：用户还在、订单归属与金额不变。
func Test_StaffService_UnlinkKeepsOrders(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)
	if err := database.DB.AutoMigrate(&models.BarberOrder{}); err != nil {
		t.Fatal(err)
	}

	user := mustCreateUser(t, "unlink-user", 0)
	uid := user.ID
	staff := mustBarberStaff(t, 1, "UL-1", "阿伦", &uid, models.StaffTypeBarber, models.StaffStatusOn)
	order := models.BarberOrder{
		OrderNo: "UL-ORDER-1", MemberID: 1, AccountID: 1, StylistID: staff.ID,
		ReceivableCents: 1000, PaidCents: 1000, Status: models.OrderStatusPaid, OperatorID: 1,
	}
	if err := database.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}

	if err := UnlinkUser(staff.ID); err != nil {
		t.Fatalf("解绑失败: %v", err)
	}
	var gotStaff models.BarberStaff
	database.DB.First(&gotStaff, staff.ID)
	if gotStaff.UserID != nil {
		t.Errorf("解绑后 user_id 应为 NULL，实际 %v", *gotStaff.UserID)
	}
	var gotUser models.User
	if err := database.DB.First(&gotUser, user.ID).Error; err != nil || gotUser.ID != user.ID {
		t.Errorf("解绑不得删除用户: err=%v user=%+v", err, gotUser)
	}
	var gotOrder models.BarberOrder
	database.DB.First(&gotOrder, order.ID)
	if gotOrder.StylistID != staff.ID || gotOrder.PaidCents != 1000 {
		t.Errorf("解绑不得改动订单归属/金额: %+v", gotOrder)
	}
}
