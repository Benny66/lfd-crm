package database

import (
	"base-backend/config"
	"base-backend/models"
	"base-backend/utils"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupDemoDB 用一个只含 users / roles / user_roles 的临时 SQLite 替换全局 DB。
// ensureDemoAdmin 直接操作包级 DB，故须替换；与 setupSeedDB 同一建库范式。
func setupDemoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "demo.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开临时 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Role{}, &models.UserRole{}); err != nil {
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

func withDemoConfig(t *testing.T, enabled bool, password string) {
	t.Helper()
	original := config.GlobalConfig.Demo
	config.GlobalConfig.Demo = config.DemoConfig{Enabled: enabled, AdminPassword: password}
	t.Cleanup(func() { config.GlobalConfig.Demo = original })
}

func seedAdminRole(t *testing.T) models.Role {
	t.Helper()
	role := models.Role{Name: "超级管理员", Code: "admin"}
	if err := DB.Create(&role).Error; err != nil {
		t.Fatalf("建 admin 角色失败: %v", err)
	}
	return role
}

// 场景一：admin 被删除（或从未创建）→ 启动重建并绑定超管角色
func TestEnsureDemoAdminRecreatesMissingAdmin(t *testing.T) {
	setupDemoDB(t)
	role := seedAdminRole(t)
	withDemoConfig(t, true, "demo123")

	ensureDemoAdmin()

	var admin models.User
	if err := DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatalf("admin 应被重建，实际查不到: %v", err)
	}
	if !admin.IsAdmin || admin.Status != 1 {
		t.Fatalf("重建的 admin 必须是超管且启用，实际 is_admin=%v status=%d", admin.IsAdmin, admin.Status)
	}
	if !utils.CheckPassword("demo123", admin.Password) {
		t.Fatalf("重建的 admin 密码必须等于配置值")
	}

	var link models.UserRole
	if err := DB.Where("user_id = ? AND role_id = ?", admin.ID, role.ID).First(&link).Error; err != nil {
		t.Fatalf("重建的 admin 必须绑定超管角色: %v", err)
	}
}

// 场景二：密码被改、被禁用、被降权 → 启动全部刷回
func TestEnsureDemoAdminRestoresModifiedAdmin(t *testing.T) {
	setupDemoDB(t)
	seedAdminRole(t)
	oldHash, _ := utils.HashPassword("who-changed-me")
	broken := models.User{Username: "admin", Password: oldHash, RealName: "管理员", Status: 0, IsAdmin: false}
	if err := DB.Create(&broken).Error; err != nil {
		t.Fatalf("建被改坏的 admin 失败: %v", err)
	}
	withDemoConfig(t, true, "demo123")

	ensureDemoAdmin()

	var admin models.User
	DB.Where("username = ?", "admin").First(&admin)
	if !utils.CheckPassword("demo123", admin.Password) {
		t.Fatalf("密码必须刷回配置值")
	}
	if admin.Status != 1 {
		t.Fatalf("状态必须恢复启用，实际 %d", admin.Status)
	}
	if !admin.IsAdmin {
		t.Fatalf("超管标志必须恢复")
	}

	// 必须仍然是同一行（重建会丢角色绑定和数据归属）
	var count int64
	DB.Model(&models.User{}).Where("username = ?", "admin").Count(&count)
	if count != 1 {
		t.Fatalf("自愈应原地更新，不应新建一行，实际 %d 行", count)
	}
}

// 场景三：没配 admin_password → 只开限制，不动密码
func TestEnsureDemoAdminSkipsWhenPasswordEmpty(t *testing.T) {
	setupDemoDB(t)
	seedAdminRole(t)
	hash, _ := utils.HashPassword("keep-me")
	DB.Create(&models.User{Username: "admin", Password: hash, Status: 1, IsAdmin: true})
	withDemoConfig(t, true, "")

	ensureDemoAdmin()

	var admin models.User
	DB.Where("username = ?", "admin").First(&admin)
	if !utils.CheckPassword("keep-me", admin.Password) {
		t.Fatalf("未配置 admin_password 时不该改动密码")
	}
}

// 场景四：演示模式关闭 → 完全不动
func TestEnsureDemoAdminNoopWhenDisabled(t *testing.T) {
	setupDemoDB(t)
	seedAdminRole(t)
	withDemoConfig(t, false, "demo123")

	ensureDemoAdmin()

	var count int64
	DB.Model(&models.User{}).Where("username = ?", "admin").Count(&count)
	if count != 0 {
		t.Fatalf("非演示环境不该创建 admin，实际 %d 行", count)
	}
}
