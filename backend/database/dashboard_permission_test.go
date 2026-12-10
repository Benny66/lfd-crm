package database

import (
	"base-backend/models"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupDashboardPermDB 临时库，只迁权限相关四表。
func setupDashboardPermDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "dashboard_perm.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(&models.Role{}, &models.Permission{}, &models.RolePermission{}); err != nil {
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

// seedDashboardRolesAndPerm 建三个默认角色 + dashboard:view 权限。
func seedDashboardRolesAndPerm(t *testing.T) (manager, receptionist, stylist models.Role, perm models.Permission) {
	t.Helper()
	must := func(r *models.Role) {
		if err := DB.Create(r).Error; err != nil {
			t.Fatalf("建角色 %s 失败: %v", r.Code, err)
		}
	}
	manager = models.Role{Name: "店长", Code: "manager", Status: 1}
	receptionist = models.Role{Name: "前台", Code: "receptionist", Status: 1}
	stylist = models.Role{Name: "发型师", Code: "stylist", Status: 1}
	must(&manager)
	must(&receptionist)
	must(&stylist)

	perm = models.Permission{Name: "查看仪表盘", Code: "dashboard:view", Type: "api", Status: 1}
	if err := DB.Create(&perm).Error; err != nil {
		t.Fatalf("建权限失败: %v", err)
	}
	return
}

func roleHasPermission(t *testing.T, roleID, permID uint) bool {
	t.Helper()
	var n int64
	DB.Model(&models.RolePermission{}).Where("role_id = ? AND permission_id = ?", roleID, permID).Count(&n)
	return n > 0
}

func TestBackfillDashboardPermission_FirstRunGrantsManagerAndReceptionist(t *testing.T) {
	setupDashboardPermDB(t)
	manager, receptionist, stylist, perm := seedDashboardRolesAndPerm(t)

	backfillDashboardPermission(0)

	if !roleHasPermission(t, manager.ID, perm.ID) {
		t.Fatal("店长应获得 dashboard:view")
	}
	if !roleHasPermission(t, receptionist.ID, perm.ID) {
		t.Fatal("前台应获得 dashboard:view")
	}
	if roleHasPermission(t, stylist.ID, perm.ID) {
		t.Fatal("发型师不应获得 dashboard:view")
	}

	// 幂等：再跑一次不重复插行，也不报错
	backfillDashboardPermission(0)
	var n int64
	DB.Model(&models.RolePermission{}).Where("permission_id = ?", perm.ID).Count(&n)
	if n != 2 {
		t.Fatalf("重复执行后 role_permissions 应为 2 行，实际 %d", n)
	}
}

func TestBackfillDashboardPermission_ExistingPermissionNotRegranted(t *testing.T) {
	setupDashboardPermDB(t)
	manager, receptionist, _, perm := seedDashboardRolesAndPerm(t)

	// 权限早已存在（existed>0）：视为店主手工调整过，不给任何角色补
	backfillDashboardPermission(1)

	if roleHasPermission(t, manager.ID, perm.ID) || roleHasPermission(t, receptionist.ID, perm.ID) {
		t.Fatal("权限码已存在时不应补授")
	}
}

// TestDefaultStaffRolesDashboardPermission 默认角色清单口径：
// 店长与前台有 dashboard:view，发型师没有。
//
// 权限码是否注册进 initBaseData 不在这里断言——路由用了 dashboard:view，
// guard 的「权限码必须注册」检查会直接报红，那才是唯一真源。
func TestDefaultStaffRolesDashboardPermission(t *testing.T) {
	has := func(code string) bool {
		for _, def := range DefaultStaffRoles {
			if def.Code != code {
				continue
			}
			for _, c := range def.Permissions {
				if c == "dashboard:view" {
					return true
				}
			}
		}
		return false
	}
	if !has("manager") {
		t.Fatal("店长默认应有 dashboard:view")
	}
	if !has("receptionist") {
		t.Fatal("前台默认应有 dashboard:view")
	}
	if has("stylist") {
		t.Fatal("发型师默认不应有 dashboard:view")
	}
}
