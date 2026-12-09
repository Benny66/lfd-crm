package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// 演示环境曾经只有环境变量通道、yaml 段被静默忽略：用户配了 demo.enabled: true
// 却完全没生效，admin 密码照样能改。这个用例锁住 yaml 通道本身。
func TestApplyYAMLConfigDemoSection(t *testing.T) {
	cases := []struct {
		name       string
		yamlText   string
		wantEnable bool
		wantPwd    string
	}{
		{
			name: "yaml 开启演示并配置密码",
			yamlText: `
demo:
  enabled: true
  admin_password: "admin123"
`,
			wantEnable: true,
			wantPwd:    "admin123",
		},
		{
			name: "只开开关不配密码（只锁权限、不自愈）",
			yamlText: `
demo:
  enabled: true
`,
			wantEnable: true,
			wantPwd:    "",
		},
		{
			name: "yaml 显式关闭，保持默认",
			yamlText: `
demo:
  enabled: false
  admin_password: "admin123"
`,
			wantEnable: false,
			wantPwd:    "admin123",
		},
		{
			name: "完全没有 demo 段",
			yamlText: `
app:
  name: "LFD CRM"
`,
			wantEnable: false,
			wantPwd:    "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var yf yamlFile
			if err := yaml.Unmarshal([]byte(tc.yamlText), &yf); err != nil {
				t.Fatalf("解析 yaml 失败: %v", err)
			}

			// 还原到「代码默认值」状态再套 yaml，避免用例互相污染
			original := GlobalConfig.Demo
			GlobalConfig.Demo = DemoConfig{Enabled: false}
			t.Cleanup(func() { GlobalConfig.Demo = original })

			applyYAMLConfig(yf)

			if GlobalConfig.Demo.Enabled != tc.wantEnable {
				t.Fatalf("enabled 期望 %v，实际 %v", tc.wantEnable, GlobalConfig.Demo.Enabled)
			}
			if GlobalConfig.Demo.AdminPassword != tc.wantPwd {
				t.Fatalf("admin_password 期望 %q，实际 %q", tc.wantPwd, GlobalConfig.Demo.AdminPassword)
			}
		})
	}
}
