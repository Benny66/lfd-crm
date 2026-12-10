package controllers

import (
	"base-backend/config"
	"base-backend/services"
	"base-backend/utils"

	"github.com/gin-gonic/gin"
)

// GetSystemInfo 获取系统信息（供前端展示品牌名称、logo、favicon、页脚）
func GetSystemInfo(c *gin.Context) {
	app := config.GlobalConfig.App

	name := app.Name
	if name == "" {
		name = app.Subtitle
	}
	if name == "" {
		name = "LFD CRM"
	}

	// logo/favicon：文件名拼成静态路径；favicon 缺省回退 logo
	logo := staticURL(app.Logo)
	favicon := staticURL(app.Favicon)
	if favicon == "" {
		favicon = logo
	}
	// logo_mark：方形标志，供折叠态侧边栏与小尺寸方形槽位使用；缺省回退 logo
	logoMark := staticURL(app.LogoMark)
	if logoMark == "" {
		logoMark = logo
	}

	// 演示环境标识：前端据此展示演示横幅并置灰受限入口。
	// 该接口是公开的（登录页也要提示），只能下发开关本身，不能带任何凭证信息。
	demoMode := config.GlobalConfig.Demo.Enabled
	demoNotice := ""
	if demoMode {
		demoNotice = "演示环境 · 数据仅用于功能演示，可能随时重置"
	}

	utils.Success(c, gin.H{
		"name":            name,
		"subtitle":        app.Subtitle,
		"logo":            logo,
		"logo_mark":       logoMark,
		"favicon":         favicon,
		"footer":          app.Footer,
		"login_bg":        staticURL(app.LoginBg),
		"login_bg_mobile": staticURL(app.LoginBgMobile),
		"demo_mode":       demoMode,
		"demo_notice":     demoNotice,
		// 品牌色（openspec/changes/brand-color-single-source）：主色由后端从 logo 采样，
		// 三端消费同一个值。小程序没有 DOM 取不了色，靠这两个字段才能跟随主题。
		"primary_color": services.PrimaryColor(),
		"danger_color":  services.DangerColor,
	})
}

// staticURL 把配置里的文件名拼成静态资源路径；空文件名返回空串。
func staticURL(file string) string {
	if file == "" {
		return ""
	}
	return "/static/" + file
}
