package services

import (
	"base-backend/config"
	"base-backend/database"
	"base-backend/models"
	"base-backend/utils"
	"errors"
	"testing"
)

// withDemoMode 开关演示模式，测试结束恢复，避免污染其他用例。
func withDemoMode(t *testing.T, enabled bool, adminPassword string) {
	t.Helper()
	original := config.GlobalConfig.Demo
	config.GlobalConfig.Demo = config.DemoConfig{Enabled: enabled, AdminPassword: adminPassword}
	t.Cleanup(func() { config.GlobalConfig.Demo = original })
}

// seedDemoUser 建一个用户，isAdmin 决定是否为超管。
func seedDemoUser(t *testing.T, username, password string, isAdmin bool) models.User {
	t.Helper()
	hash, err := utils.HashPassword(password)
	if err != nil {
		t.Fatalf("加密密码失败: %v", err)
	}
	u := models.User{
		Username: username,
		Password: hash,
		RealName: username,
		Status:   1,
		IsAdmin:  isAdmin,
	}
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatalf("建用户 %s 失败: %v", username, err)
	}
	return u
}

func TestAssertUserMutable(t *testing.T) {
	setupTestDB(t)
	admin := models.User{Username: "admin", IsAdmin: true}
	namedAdmin := models.User{Username: "admin", IsAdmin: false} // 被清过超管标志
	otherAdmin := models.User{Username: "boss", IsAdmin: true}   // 其他超管，同样要保护
	staff := models.User{Username: "xiaoli", IsAdmin: false}

	cases := []struct {
		name    string
		enabled bool
		user    models.User
		wantErr bool
	}{
		{"非演示放行 admin", false, admin, false},
		{"演示拦截 admin", true, admin, true},
		{"演示拦截账号名为 admin 但已非超管", true, namedAdmin, true},
		{"演示拦截其他超管", true, otherAdmin, true},
		{"演示放行普通员工", true, staff, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withDemoMode(t, tc.enabled, "demo123")
			err := assertUserMutable(tc.user)
			if tc.wantErr {
				if !errors.Is(err, ErrDemoAdminLocked) {
					t.Fatalf("期望 ErrDemoAdminLocked，实际 %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("应放行，实际报错 %v", err)
			}
		})
	}
}

func TestDemoBlocksChangePasswordOfAdmin(t *testing.T) {
	setupTestDB(t)
	admin := seedDemoUser(t, "admin", "admin123", true)
	withDemoMode(t, true, "demo123")

	err := ChangePassword(admin.ID, "admin123", "hacked123")
	if !errors.Is(err, ErrDemoAdminLocked) {
		t.Fatalf("演示环境应拒绝 admin 改密，实际 %v", err)
	}

	var after models.User
	database.DB.First(&after, admin.ID)
	if !utils.CheckPassword("admin123", after.Password) {
		t.Fatalf("被拒绝后密码必须保持原值")
	}
}

func TestDemoAllowsChangePasswordOfStaff(t *testing.T) {
	setupTestDB(t)
	staff := seedDemoUser(t, "xiaoli", "old123", false)
	withDemoMode(t, true, "demo123")

	if err := ChangePassword(staff.ID, "old123", "new123"); err != nil {
		t.Fatalf("普通用户改密应放行，实际 %v", err)
	}
	var after models.User
	database.DB.First(&after, staff.ID)
	if !utils.CheckPassword("new123", after.Password) {
		t.Fatalf("密码应已更新")
	}
}

func TestDemoBlocksResetPasswordOfAdmin(t *testing.T) {
	setupTestDB(t)
	admin := seedDemoUser(t, "admin", "admin123", true)
	withDemoMode(t, true, "demo123")

	if err := ResetPassword(admin.ID, "hacked123"); !errors.Is(err, ErrDemoAdminLocked) {
		t.Fatalf("演示环境应拒绝重置 admin 密码，实际 %v", err)
	}
	var after models.User
	database.DB.First(&after, admin.ID)
	if !utils.CheckPassword("admin123", after.Password) {
		t.Fatalf("被拒绝后密码必须保持原值")
	}
}

func TestDemoBlocksToggleAndDeleteOfAdmin(t *testing.T) {
	setupTestDB(t)
	// is_admin 被清掉的 admin：既有逻辑里的 IsAdmin 判断放行，只能靠演示守卫挡住
	admin := seedDemoUser(t, "admin", "admin123", false)
	withDemoMode(t, true, "demo123")

	if err := ToggleUserStatus(admin.ID, 0); !errors.Is(err, ErrDemoAdminLocked) {
		t.Fatalf("演示环境应拒绝禁用 admin，实际 %v", err)
	}
	if err := DeleteUser(admin.ID); !errors.Is(err, ErrDemoAdminLocked) {
		t.Fatalf("演示环境应拒绝删除 admin，实际 %v", err)
	}

	var count int64
	database.DB.Model(&models.User{}).Where("id = ?", admin.ID).Count(&count)
	if count != 1 {
		t.Fatalf("admin 必须仍然存在")
	}
}

func TestDemoBlocksRoleChangeButAllowsProfileEdit(t *testing.T) {
	setupTestDB(t)
	admin := seedDemoUser(t, "admin", "admin123", true)
	withDemoMode(t, true, "demo123")

	// 改角色 = 可能降权，拦
	if err := UpdateUser(admin.ID, map[string]interface{}{}, []uint{9}, nil); !errors.Is(err, ErrDemoAdminLocked) {
		t.Fatalf("演示环境应拒绝改动 admin 的角色，实际 %v", err)
	}

	// 改昵称 = 不影响登录，放行
	if err := UpdateUser(admin.ID, map[string]interface{}{"real_name": "演示管理员"}, nil, nil); err != nil {
		t.Fatalf("改昵称应放行，实际 %v", err)
	}
	var after models.User
	database.DB.First(&after, admin.ID)
	if after.RealName != "演示管理员" {
		t.Fatalf("昵称应已更新，实际 %q", after.RealName)
	}
}

func TestNonDemoKeepsOriginalBehavior(t *testing.T) {
	setupTestDB(t)
	admin := seedDemoUser(t, "admin", "admin123", true)
	withDemoMode(t, false, "")

	// 非演示环境保持原状：改密可用（生产是这个行为，不能顺手改了）
	if err := ChangePassword(admin.ID, "admin123", "new123"); err != nil {
		t.Fatalf("非演示环境改密应可用，实际 %v", err)
	}
}
