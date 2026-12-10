package database

import (
	"base-backend/config"
	"base-backend/models"
	"path/filepath"
	"sort"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// setupDefaultRolesDB 走真实 database.Init() 建临时库。
// 与 services/dict_service_test.go 的 setupSeededDictDB 同构：不在测试里复制定义写库，
// 验证的是初始化本身落库的结果。
func setupDefaultRolesDB(t *testing.T) *gorm.DB {
	t.Helper()
	originalDB := DB
	originalCfg := config.GlobalConfig

	t.Setenv("BASE_BACKEND_DB_LOG", "silent")
	config.GlobalConfig.Database.Type = "sqlite"
	config.GlobalConfig.Database.SQLite.DSN = filepath.Join(t.TempDir(), "default_roles_test.db")
	Init()

	db := DB
	t.Cleanup(func() {
		config.GlobalConfig = originalCfg
		DB = originalDB
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func rolePermissions(t *testing.T, db *gorm.DB, roleID uint) []string {
	t.Helper()
	var codes []string
	err := db.Table("permissions").
		Select("permissions.code").
		Joins("JOIN role_permissions rp ON rp.permission_id = permissions.id").
		Where("rp.role_id = ?", roleID).
		Pluck("permissions.code", &codes).Error
	if err != nil {
		t.Fatalf("查询角色权限失败 role=%d: %v", roleID, err)
	}
	sort.Strings(codes)
	return codes
}

func mustRole(t *testing.T, db *gorm.DB, code string) models.Role {
	t.Helper()
	var role models.Role
	if err := db.Where("code = ?", code).First(&role).Error; err != nil {
		t.Fatalf("角色 %s 不存在: %v", code, err)
	}
	return role
}

func TestDefaultStaffRoles(t *testing.T) {
	db := setupDefaultRolesDB(t)

	// ① 五个角色齐备，三个新角色的状态与排序
	var roleCount int64
	db.Model(&models.Role{}).Count(&roleCount)
	if roleCount != 5 {
		t.Fatalf("角色数 = %d，期望 5（admin/user/manager/receptionist/stylist）", roleCount)
	}
	for _, want := range []struct {
		code string
		sort int
	}{{"manager", 10}, {"receptionist", 20}, {"stylist", 30}} {
		role := mustRole(t, db, want.code)
		if role.Status != 1 {
			t.Errorf("%s status = %d，期望 1", want.code, role.Status)
		}
		if role.Sort != want.sort {
			t.Errorf("%s sort = %d，期望 %d", want.code, role.Sort, want.sort)
		}
	}

	// ② 权限矩阵：数量与关键边界
	manager := mustRole(t, db, "manager")
	receptionist := mustRole(t, db, "receptionist")
	stylist := mustRole(t, db, "stylist")

	managerPerms := rolePermissions(t, db, manager.ID)
	// 40 = 39 + dashboard:view（openspec/changes/dashboard-landing）
	if len(managerPerms) != 40 {
		t.Errorf("manager 权限数 = %d，期望 40", len(managerPerms))
	}
	if !contains(managerPerms, "dashboard:view") {
		t.Errorf("manager 应含 dashboard:view: %v", managerPerms)
	}
	if contains(managerPerms, "users:view") || contains(managerPerms, "roles:edit") {
		t.Errorf("manager 不应含系统管理权限: %v", managerPerms)
	}
	if !contains(managerPerms, "orders:refund") || !contains(managerPerms, "staff:edit") {
		t.Errorf("manager 缺少退款或员工管理权限: %v", managerPerms)
	}

	receptionistPerms := rolePermissions(t, db, receptionist.ID)
	// 21 = 20 + dashboard:view
	if len(receptionistPerms) != 21 {
		t.Errorf("receptionist 权限数 = %d，期望 21", len(receptionistPerms))
	}
	if !contains(receptionistPerms, "dashboard:view") {
		t.Errorf("receptionist 应含 dashboard:view: %v", receptionistPerms)
	}
	for _, forbidden := range []string{"orders:refund", "recharges:adjust", "recharges:refund", "reports:view", "staff:view", "import_batches:view"} {
		if contains(receptionistPerms, forbidden) {
			t.Errorf("receptionist 不应含 %s", forbidden)
		}
	}

	stylistPerms := rolePermissions(t, db, stylist.ID)
	wantStylist := []string{
		"haircut_records:create", "haircut_records:update", "haircut_records:view",
		"members:view", "orders:view", "service_items:view",
	}
	if len(stylistPerms) != len(wantStylist) {
		t.Fatalf("stylist 权限数 = %d，期望 %d: %v", len(stylistPerms), len(wantStylist), stylistPerms)
	}
	for _, code := range wantStylist {
		if !contains(stylistPerms, code) {
			t.Errorf("stylist 缺少 %s", code)
		}
	}

	// ③ 三个账号：非管理员、密码 123456、各自绑定一个角色
	for _, def := range DefaultStaffAccounts {
		var user models.User
		if err := db.Where("username = ?", def.Username).First(&user).Error; err != nil {
			t.Fatalf("账号 %s 不存在: %v", def.Username, err)
		}
		if user.IsAdmin {
			t.Errorf("%s 不应是管理员", def.Username)
		}
		if user.Status != 1 {
			t.Errorf("%s status = %d，期望 1", def.Username, user.Status)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("123456")); err != nil {
			t.Errorf("%s 密码不是 123456: %v", def.Username, err)
		}
		var roles []models.Role
		db.Table("roles").
			Joins("JOIN user_roles ur ON ur.role_id = roles.id").
			Where("ur.user_id = ?", user.ID).
			Find(&roles)
		if len(roles) != 1 || roles[0].Code != def.RoleCode {
			t.Errorf("%s 角色 = %v，期望仅 %s", def.Username, roleCodes(roles), def.RoleCode)
		}

		// ④ 员工档案：工号、岗位、user_id 关联
		var staff models.BarberStaff
		if err := db.Where("user_id = ?", user.ID).First(&staff).Error; err != nil {
			t.Fatalf("%s 的员工档案不存在: %v", def.Username, err)
		}
		if staff.StaffNo != def.StaffNo || staff.StaffType != def.StaffType {
			t.Errorf("%s 员工档案 = %s/%s，期望 %s/%s", def.Username, staff.StaffNo, staff.StaffType, def.StaffNo, def.StaffType)
		}
	}
}

func TestDefaultStaffRolesIdempotent(t *testing.T) {
	db := setupDefaultRolesDB(t)

	countAll := func() (int64, int64, int64) {
		var roles, users, staff int64
		db.Model(&models.Role{}).Where("code IN ?", []string{"manager", "receptionist", "stylist"}).Count(&roles)
		db.Model(&models.User{}).Where("username IN ?", []string{"manager", "receptionist", "stylist"}).Count(&users)
		db.Model(&models.BarberStaff{}).Where("staff_no IN ?", []string{"S001", "S002", "S003"}).Count(&staff)
		return roles, users, staff
	}

	// ① 重复初始化不翻倍
	Init()
	if r, u, s := countAll(); r != 3 || u != 3 || s != 3 {
		t.Fatalf("二次初始化后计数 = %d/%d/%d，期望 3/3/3", r, u, s)
	}
	manager := mustRole(t, db, "manager")
	// 40 含 dashboard:view；二次启动时该权限码已存在，补授逻辑必须跳过（否则会翻倍或回补被取消的授权）
	if got := len(rolePermissions(t, db, manager.ID)); got != 40 {
		t.Fatalf("二次初始化后 manager 权限数 = %d，期望 40", got)
	}

	// ② 改过密码后重启不还原
	var managerUser models.User
	if err := db.Where("username = ?", "manager").First(&managerUser).Error; err != nil {
		t.Fatal(err)
	}
	newHash, _ := bcrypt.GenerateFromPassword([]byte("NewPass!789"), bcrypt.DefaultCost)
	if err := db.Model(&managerUser).Update("password", string(newHash)).Error; err != nil {
		t.Fatal(err)
	}
	Init()
	if err := db.Where("username = ?", "manager").First(&managerUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(managerUser.Password), []byte("NewPass!789")); err != nil {
		t.Errorf("重启后自定义密码失效: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(managerUser.Password), []byte("123456")); err == nil {
		t.Error("重启后初始密码 123456 仍可用，说明密码被重置")
	}

	// ③ 店主移除的权限不被补回
	manager = mustRole(t, db, "manager")
	var refund models.Permission
	if err := db.Where("code = ?", "orders:refund").First(&refund).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("role_id = ? AND permission_id = ?", manager.ID, refund.ID).Delete(&models.RolePermission{}).Error; err != nil {
		t.Fatal(err)
	}
	Init()
	if contains(rolePermissions(t, db, manager.ID), "orders:refund") {
		t.Error("重启后 orders:refund 被重新补回，覆盖了店主的调整")
	}

	// ④ 已存在的同名普通账号不被改动
	var old models.User
	if err := db.Where("username = ?", "stylist").First(&old).Error; err != nil {
		t.Fatal(err)
	}
	db.Where("user_id = ?", old.ID).Delete(&models.UserRole{})
	db.Where("user_id = ?", old.ID).Delete(&models.BarberStaff{})
	db.Where("id = ?", old.ID).Delete(&models.User{})
	otherHash, _ := bcrypt.GenerateFromPassword([]byte("Other!123"), bcrypt.DefaultCost)
	legacy := models.User{Username: "stylist", Password: string(otherHash), RealName: "老王", Status: 1}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	Init()
	var reloaded models.User
	if err := db.Where("username = ?", "stylist").First(&reloaded).Error; err != nil {
		t.Fatal(err)
	}
	if reloaded.RealName != "老王" {
		t.Errorf("已存在账号被覆盖，姓名 = %s", reloaded.RealName)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(reloaded.Password), []byte("Other!123")); err != nil {
		t.Errorf("已存在账号密码被重置: %v", err)
	}
	var roleCount int64
	db.Model(&models.UserRole{}).Where("user_id = ?", reloaded.ID).Count(&roleCount)
	if roleCount != 0 {
		t.Errorf("已存在账号被强行绑定了 %d 个角色", roleCount)
	}
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func roleCodes(roles []models.Role) []string {
	codes := make([]string, 0, len(roles))
	for _, r := range roles {
		codes = append(codes, r.Code)
	}
	return codes
}
