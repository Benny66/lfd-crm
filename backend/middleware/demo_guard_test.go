package middleware

import "testing"

// 演示环境拦截规则矩阵：命中项必须给出原因，放行项必须为空串。
// 这张表就是 spec 里「限制治理与破坏性写操作」那一条的可执行版本，
// 以后新增接口若属破坏性，先在这里加一行再改规则。
func TestDemoRestrictReason(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		want   bool // true = 应被拦
	}{
		// —— 删除：全拦 ——
		{"删除用户", "DELETE", "/api/users/1", true},
		{"删除角色", "DELETE", "/api/roles/3", true},
		{"删除部门", "DELETE", "/api/departments/2", true},
		{"删除权限", "DELETE", "/api/permissions/9", true},
		{"清空操作日志", "DELETE", "/api/logs/operation", true},
		{"删除字典类型", "DELETE", "/api/dict/types/1", true},
		{"删除服务项目", "DELETE", "/api/service_items/4", true},
		{"删除理发记录", "DELETE", "/api/haircut_records/7", true},
		{"删除理发照片", "DELETE", "/api/haircut_records/7/photos/2", true},

		// —— 退款：整单 / 部分 / 充值 ——
		{"订单整单退款", "POST", "/api/orders/1/refund", true},
		{"订单部分退款", "POST", "/api/orders/1/partial-refund", true},
		{"充值退款", "POST", "/api/recharges/2/refund", true},

		// —— 全量导出 ——
		{"订单导出", "GET", "/api/orders/export", true},
		{"成员导出", "GET", "/api/member_batch/export", true},
		{"余额流水导出", "GET", "/api/balance_ledgers/export", true},
		{"服务项目导出", "GET", "/api/service_item_batch/export", true},
		{"字典类型导出", "GET", "/api/dict/types/export", true},
		{"字典项导出", "GET", "/api/dict/types/1/items/export", true},

		// —— 导入写库 ——
		{"服务项目导入确认", "POST", "/api/service_item_batch/imports/5/confirm", true},
		{"成员导入确认", "POST", "/api/member_batch/imports/6/confirm", true},
		{"存量导入上传", "POST", "/api/import_batches/upload", true},
		{"存量导入确认", "POST", "/api/import_batches/3/confirm", true},
		{"存量导入回滚", "POST", "/api/import_batches/3/rollback", true},

		// —— 批量改写 ——
		{"会员批量编辑", "PUT", "/api/member_batch/batch-edit", true},

		// —— 治理写 ——
		{"新增用户", "POST", "/api/users", true},
		{"编辑用户", "PUT", "/api/users/2", true},
		{"重置密码", "PUT", "/api/users/2/password", true},
		{"切换用户状态", "PUT", "/api/users/2/status", true},
		{"新增角色", "POST", "/api/roles", true},
		{"编辑权限", "PUT", "/api/permissions/1", true},
		{"新增部门", "POST", "/api/departments", true},

		// —— 必须放行的业务写入与读取 ——
		{"开单", "POST", "/api/orders", false},
		{"订单结算", "POST", "/api/orders/1/pay", false},
		{"充值", "POST", "/api/recharges", false},
		{"购买次卡", "POST", "/api/member_cards", false},
		{"编辑会员档案", "PUT", "/api/members/1", false},
		{"记一笔消费", "POST", "/api/haircut_records", false},
		{"订单列表", "GET", "/api/orders", false},
		{"订单详情", "GET", "/api/orders/1", false},
		{"用户列表", "GET", "/api/users", false},
		{"角色列表", "GET", "/api/roles", false},
		{"自助改密（交由 service 判断目标是否 admin）", "PUT", "/api/auth/password", false},
		{"登录", "POST", "/api/auth/login", false},
		{"系统信息", "GET", "/api/system/info", false},
		{"导入预览（不写库）", "POST", "/api/service_item_batch/imports", false},
		{"成员导入预览", "POST", "/api/member_batch/imports", false},
		{"存量导入模板下载", "GET", "/api/import_batches/template", false},
		{"未匹配路由", "GET", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason := demoRestrictReason(tc.method, tc.path)
			if tc.want && reason == "" {
				t.Fatalf("%s %s 应被演示环境拦截，实际放行", tc.method, tc.path)
			}
			if !tc.want && reason != "" {
				t.Fatalf("%s %s 不应被拦截，实际拒绝原因：%s", tc.method, tc.path, reason)
			}
		})
	}
}
