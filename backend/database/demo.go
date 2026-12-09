package database

import (
	"base-backend/config"
	"base-backend/models"
	"log"

	"golang.org/x/crypto/bcrypt"
)

// demoAdminUsername 内置超管账号名。演示环境里它是唯一入口，
// 所有「会让它失联」的写操作都要被挡掉（见 services/demo_guard.go）。
const demoAdminUsername = "admin"

// ensureDemoAdmin 演示环境启动自愈：把内置 admin 刷回可登录状态。
//
// 演示站点最怕的不是数据被改，而是 admin 密码被人点了「修改密码」之后
// 整站没人进得去——只能重部署。enabled = true 时每次启动：
//  1. admin 不存在就建出来（绑超管角色）
//  2. 密码重置为 demo.admin_password（未配置则跳过，避免把密码刷成空）
//  3. 状态恢复启用、超管标志恢复 true
//
// 只在启动时执行一次，不影响运行期的正常读写；非演示环境完全不进入。
func ensureDemoAdmin() {
	if !config.GlobalConfig.Demo.Enabled {
		return
	}
	password := config.GlobalConfig.Demo.AdminPassword
	if password == "" {
		log.Printf("[demo] 演示环境已开启，但未配置 demo.admin_password，跳过 admin 密码自愈")
		return
	}

	var admin models.User
	err := DB.Where("username = ?", demoAdminUsername).First(&admin).Error
	if err != nil {
		// 账号被删或从未创建：重建并绑定超管角色
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if hashErr != nil {
			log.Printf("[demo] admin 密码加密失败: %v", hashErr)
			return
		}
		admin = models.User{
			Username: demoAdminUsername,
			Password: string(hash),
			RealName: "系统管理员",
			Email:    "admin@company.com",
			Phone:    "13800138000",
			Status:   1,
			IsAdmin:  true,
		}
		if err := DB.Create(&admin).Error; err != nil {
			log.Printf("[demo] 重建 admin 失败: %v", err)
			return
		}
		var adminRole models.Role
		if DB.Where("code = ?", "admin").First(&adminRole).Error == nil && adminRole.ID > 0 {
			DB.Create(&models.UserRole{UserID: admin.ID, RoleID: adminRole.ID})
		}
		log.Printf("[demo] admin 不存在，已按演示环境配置重建")
		return
	}

	// 已有账号：密码与状态一起刷回，避免「密码被改」或「被禁用」导致进不去
	hash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if hashErr != nil {
		log.Printf("[demo] admin 密码加密失败: %v", hashErr)
		return
	}
	if err := DB.Model(&admin).Updates(map[string]interface{}{
		"password": string(hash),
		"status":   1,
		"is_admin": true,
	}).Error; err != nil {
		log.Printf("[demo] admin 自愈失败: %v", err)
		return
	}
	log.Printf("[demo] 演示环境：admin 密码已重置为配置值，状态已恢复启用")
}
