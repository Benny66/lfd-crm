package middleware

import (
	"net/http"
	"strings"

	"base-backend/config"
	"base-backend/utils"

	"github.com/gin-gonic/gin"
)

// 演示环境的类别级拦截。
//
// 这里只处理「不看目标对象也能判定为危险」的操作：退款、删除、全量导出、
// 导入写库、治理写。至于「改的是不是内置 admin」，路由层拿不到目标用户，
// 由 services/demo_guard.go 的 assertUserMutable 精确判断。
//
// 用 c.FullPath()（注册时的模式串，如 /api/orders/:id/refund）而不是实际 URL：
// 规则按接口形态匹配，不受路径里 ID 的干扰，新增同类接口也自动被覆盖。
//
// 规则表刻意只做「正向匹配危险模式」，不加白名单：开单、结算、充值、核销、
// 编辑档案这些正常业务写天然不含下面的关键词，无需逐个声明放行。

// DemoRestrictCode 演示环境限制的统一业务码，前端可据此做提示态
const DemoRestrictCode = 40301

// demoGovernancePrefixes 治理类资源：账号与权限体系本身，演示环境一律只读
var demoGovernancePrefixes = []string{"/users", "/roles", "/permissions", "/departments"}

// DemoGuard 演示环境写操作拦截中间件，挂在 protected 组（JWT 之后）即可。
func DemoGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !config.GlobalConfig.Demo.Enabled {
			c.Next()
			return
		}
		if reason := demoRestrictReason(c.Request.Method, c.FullPath()); reason != "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, utils.Response{
				Code:    DemoRestrictCode,
				Message: reason,
			})
			return
		}
		c.Next()
	}
}

// demoRestrictReason 命中演示环境限制时返回拒绝原因，未命中返回空串。
// 抽成纯函数便于表驱动单测，不必起服务。
func demoRestrictReason(method, fullPath string) string {
	if fullPath == "" {
		return "" // 未匹配到任何路由，交给 404 处理
	}
	p := strings.TrimPrefix(fullPath, "/api")

	// 1. 删除：盘点过全部 DELETE 接口，演示场景没有一个是必需的
	if method == http.MethodDelete {
		return "演示环境不允许删除数据"
	}

	// 2. 全量导出：/export 结尾覆盖订单、成员、余额流水、服务项目、字典两类
	if strings.HasSuffix(p, "/export") {
		return "演示环境不开放全量导出"
	}

	// 3. 退款：整单、部分退款、充值退款（partial-refund 含 -refund，不能用 /refund 匹配）
	if strings.Contains(p, "refund") {
		return "演示环境不开放退款操作"
	}

	// 4. 导入写库：预览放行（不写库，能演流程），确认与回滚拦下
	if strings.Contains(p, "/imports/") && strings.HasSuffix(p, "/confirm") {
		return "演示环境不开放导入确认，可先预览校验结果"
	}
	if strings.HasPrefix(p, "/import_batches/") {
		switch {
		case strings.HasSuffix(p, "/upload"):
			return "演示环境不开放存量导入上传"
		case strings.HasSuffix(p, "/confirm"):
			return "演示环境不开放导入确认，可先预览校验结果"
		case strings.HasSuffix(p, "/rollback"):
			return "演示环境不开放导入回滚"
		}
	}

	// 5. 批量改写：一次动几十条会员档案，属破坏性数据操作
	if strings.HasSuffix(p, "/batch-edit") {
		return "演示环境不开放批量编辑"
	}

	// 6. 治理写：新增/编辑/删除账号、角色、权限、部门一律只读；
	//    否则可以自建一个超管绕过 admin 守卫
	if method != http.MethodGet {
		for _, prefix := range demoGovernancePrefixes {
			if p == prefix || strings.HasPrefix(p, prefix+"/") {
				return "演示环境不开放账号与权限的改动"
			}
		}
	}

	return ""
}
