package services

import (
	"base-backend/config"
	"base-backend/models"
	"errors"
)

// 演示环境的内置超管保护。
//
// 演示站点是给客户点开就看的环境，admin 是唯一入口：一次误点的「修改密码」
// 或「重置密码」就能让整站没人进得去。config.demo.enabled = true 时，
// 所有会让 admin 失联的写操作在这里统一拒绝——不依赖前端是否隐藏了按钮，
// 也不依赖调用方是哪个入口（自助改密、后台重置密码都走这一处）。

// demoAdminUsername 与 database 包里的自愈逻辑保持同一个账号名
const demoAdminUsername = "admin"

// ErrDemoAdminLocked 演示环境拒绝改动内置管理员时的统一错误
var ErrDemoAdminLocked = errors.New("演示环境已锁定内置管理员账号，不能修改账号或密码")

// demoModeOn 演示环境是否开启
func demoModeOn() bool {
	return config.GlobalConfig.Demo.Enabled
}

// isDemoProtectedUser 是否是演示环境要保护的内置管理员（按超管标志或账号名认定）
func isDemoProtectedUser(u models.User) bool {
	return u.IsAdmin || u.Username == demoAdminUsername
}

// assertUserMutable 演示环境下拦截对内置管理员的账号级改动（改密、重置、禁用、删除、改角色）。
// 普通字段如邮箱、姓名属于演示时可改范围，不在这里拦。
func assertUserMutable(u models.User) error {
	if !demoModeOn() {
		return nil
	}
	if isDemoProtectedUser(u) {
		return ErrDemoAdminLocked
	}
	return nil
}
