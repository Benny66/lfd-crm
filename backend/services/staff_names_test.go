package services

import (
	"base-backend/database"
	"base-backend/models"
	"strconv"
	"testing"
)

// ensureStaffTable 给共用 setupBarberTestDB / setupTestDB 的用例补建 barber_staff
// （这两个 setup 的迁移清单早于第 1 批新增的员工表）。
func ensureStaffTable(t *testing.T) {
	t.Helper()
	if err := database.DB.AutoMigrate(&models.BarberStaff{}); err != nil {
		t.Fatalf("迁移 barber_staff 失败: %v", err)
	}
}

// mustBarberStaff 建员工；status=0 用显式 Update 写（GORM Create 会跳过零值落 default:1）。
func mustBarberStaff(t *testing.T, id uint, no, name string, userID *uint, staffType string, status int) models.BarberStaff {
	t.Helper()
	staff := models.BarberStaff{
		BaseModel: models.BaseModel{ID: id},
		StaffNo:   no, Name: name, StaffType: staffType, UserID: userID,
		Status: status, Sort: int(id),
	}
	if err := database.DB.Create(&staff).Error; err != nil {
		t.Fatalf("建员工 %s 失败: %v", no, err)
	}
	if status != models.StaffStatusOn {
		if err := database.DB.Model(&models.BarberStaff{}).Where("id = ?", staff.ID).
			Update("status", status).Error; err != nil {
			t.Fatalf("设置员工 %s 状态失败: %v", no, err)
		}
		staff.Status = status
	}
	return staff
}

// ensureDefaultBarberStaff 给沿用 stylist_id = 1 的既有用例补默认员工 Tony。
func ensureDefaultBarberStaff(t *testing.T) {
	t.Helper()
	ensureStaffTable(t)
	uid := uint(1)
	mustBarberStaff(t, 1, "SEED-1", "Tony", &uid, models.StaffTypeBarber, models.StaffStatusOn)
}

// Test_GetStaffDisplayNames_PrefersStaffName 员工姓名优先于关联账号 real_name。
func Test_GetStaffDisplayNames_PrefersStaffName(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	user := mustCreateUser(t, "names-prefer", 0)
	if err := database.DB.Model(&models.User{}).Where("id = ?", user.ID).
		Update("real_name", "账号阿伦").Error; err != nil {
		t.Fatal(err)
	}
	uid := user.ID
	staff := mustBarberStaff(t, 11, "NM-PREFER", "  员工阿伦  ", &uid, models.StaffTypeBarber, models.StaffStatusOn)

	got := GetStaffDisplayNames([]uint{staff.ID})
	if got[staff.ID] != "员工阿伦" {
		t.Fatalf("应取员工姓名（trim 后），实际 %q", got[staff.ID])
	}
}

// Test_GetStaffDisplayNames_FallsBackToUserThenID 员工名为空时依次回退账号
// real_name → username → staff.id；关联账号不存在时也落到 staff.id。
func Test_GetStaffDisplayNames_FallsBackToUserThenID(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	userReal := mustCreateUser(t, "names-real", 0)
	if err := database.DB.Model(&models.User{}).Where("id = ?", userReal.ID).
		Update("real_name", "账号实名").Error; err != nil {
		t.Fatal(err)
	}
	idReal := userReal.ID
	sReal := mustBarberStaff(t, 21, "NM-REAL", "  ", &idReal, models.StaffTypeBarber, models.StaffStatusOn)

	userOnly := mustCreateUser(t, "names-username", 0) // RealName 保持空
	idOnly := userOnly.ID
	sUser := mustBarberStaff(t, 22, "NM-USER", "", &idOnly, models.StaffTypeBarber, models.StaffStatusOn)

	missing := uint(9999)
	sMissing := mustBarberStaff(t, 23, "NM-MISSING", "", &missing, models.StaffTypeBarber, models.StaffStatusOn)

	got := GetStaffDisplayNames([]uint{sReal.ID, sUser.ID, sMissing.ID})
	if got[sReal.ID] != "账号实名" {
		t.Errorf("员工名为空应回退 real_name，实际 %q", got[sReal.ID])
	}
	if got[sUser.ID] != "names-username" {
		t.Errorf("real_name 为空应回退 username，实际 %q", got[sUser.ID])
	}
	if got[sMissing.ID] != strconv.FormatUint(uint64(sMissing.ID), 10) {
		t.Errorf("关联账号不存在应回退 staff.id，实际 %q", got[sMissing.ID])
	}
}

// Test_GetStaffDisplayNames_UnlinkedStaff 未关联账号的员工用姓名；姓名也空时用
// staff.id；0 与查不到的 id 不进 map。GetStaffContacts 对未关联员工返回空串。
func Test_GetStaffDisplayNames_UnlinkedStaff(t *testing.T) {
	setupTestDB(t)
	ensureStaffTable(t)

	blank := mustBarberStaff(t, 31, "NM-UNLINKED", "   ", nil, models.StaffTypeBarber, models.StaffStatusOn)
	named := mustBarberStaff(t, 32, "NM-NAMED", "有姓名", nil, models.StaffTypeBarber, models.StaffStatusOn)

	got := GetStaffDisplayNames([]uint{blank.ID, named.ID, 0, 9999})
	if got[blank.ID] != strconv.FormatUint(uint64(blank.ID), 10) {
		t.Errorf("未关联且无姓名应回退 staff.id，实际 %q", got[blank.ID])
	}
	if got[named.ID] != "有姓名" {
		t.Errorf("未关联但有姓名应取员工姓名，实际 %q", got[named.ID])
	}
	if _, ok := got[0]; ok {
		t.Error("id=0 不应进入映射")
	}
	if _, ok := got[9999]; ok {
		t.Error("查不到的 id 不应进入映射")
	}

	contacts := GetStaffContacts([]uint{blank.ID, named.ID})
	if contacts[blank.ID] != "" || contacts[named.ID] != "" {
		t.Errorf("未关联员工的 username 应为空串，实际 %+v", contacts)
	}
}
