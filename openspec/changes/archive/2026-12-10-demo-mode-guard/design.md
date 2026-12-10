# 设计：演示环境模式与写操作限制

## 1. 限制为什么分四层

单一位置拦不住全部风险，四个位置各管一段，职责不重叠：

| 层 | 位置 | 管什么 | 为什么不能合并到别层 |
| --- | --- | --- | --- |
| 配置 | `config/config.go` | 开关与自愈密码 | 部署侧只改环境变量，不能依赖 yaml 写入权限 |
| 自愈 | `database/demo.go` | admin 可登录性 | 必须在任何请求前执行；只在「空库」时建号不够 |
| 精确守卫 | `services/demo_guard.go` | admin 身份相关的具体写操作 | 需要知道目标用户是不是 admin，路由层拿不到 |
| 类别拦截 | `middleware/demo_guard.go` | 退款 / 删除 / 导出 / 导入写库 / 治理写 | 40+ 接口逐个在 service 加判断必然漏；按方法+路径一网打尽 |

## 2. 配置段设计

```yaml
demo:
  enabled: false          # 演示环境开关，默认关闭
  admin_password: ""      # 非空时每次启动把 admin 密码刷成此值
```

- 结构体 `DemoConfig` 挂在 `Config` 下，键名 `demo`。
- 环境变量覆盖：`BASE_BACKEND_DEMO_ENABLED`（`1`/`true`）、`BASE_BACKEND_DEMO_ADMIN_PASSWORD`，与既有 `BASE_BACKEND_*` 前缀保持一致。
- `admin_password` 留空 = 只开启限制、不做密码自愈（避免误把生产密码刷成空/默认值）。

## 3. 启动自愈（`database/demo.go`）

```
ensureDemoAdmin():
  if !demo.enabled || admin_password == "" -> 打印跳过说明，return
  user = find(username=admin)
  if not exists:
      create(username=admin, password=bcrypt(admin_password), is_admin=true, status=1)
      bind admin role
      log "[demo] 内置管理员账号不存在，已按演示配置创建"
  else:
      updates: password=bcrypt, status=1, is_admin=true
      log "[demo] 内置管理员账号已按演示配置重置"
```

- 放在 `Init()` 末尾、所有种子数据之后，保证覆盖前面任何写入。
- `is_admin` 同时被 `Updates` 刷回，防止被降权后仍能登录但进不去。
- 每次启动都刷密码：演示站点重启是常态操作，等同于「恢复出厂」。

## 4. 精确守卫（`services/demo_guard.go`）

```go
ErrDemoAdminLocked = errors.New("演示环境已锁定内置管理员账号，不能修改账号或密码")

demoModeOn() bool                      // 读 GlobalConfig.Demo.Enabled
isDemoProtectedUser(u models.User)     // u.IsAdmin || u.Username == "admin"
assertUserMutable(u models.User) error // 非演示放行；命中返回 ErrDemoAdminLocked
```

接入点（5 处，全部在 service 层入口处，先于任何数据库写入）：

| 函数 | 文件:行 | 插入位置 |
| --- | --- | --- |
| `ChangePassword` | `services/auth_service.go:89` | 取到 user 之后第一行 |
| `ResetPassword` | `services/user_service.go:162` | 同上 |
| `UpdateUser` | `services/user_service.go:103` | 仅当入参含 `role_ids` 且目标为 admin 时拦（改昵称等不拦） |
| `ToggleUserStatus` | `services/user_service.go:176` | 现有 `IsAdmin && status==0` 判断之前 |
| `DeleteUser` | `services/user_service.go:148` | 现有 `IsAdmin` 判断之前 |

`UpdateUser` 的特殊处理：admin 改自己的昵称/头像不该被拦，只有「角色变更」会降权，因此只拦 `role_ids`。

## 5. 类别拦截中间件（`middleware/demo_guard.go`）

挂在 `protected` 组上，位于鉴权中间件之后、路由处理器之前。规则按顺序匹配，命中即 400：

```go
func DemoGuard() gin.HandlerFunc {
  return func(c *gin.Context) {
    if !demoEnabled() { c.Next(); return }
    path, method := c.FullPath(), c.Request.Method
    if hitDemoRestricted(method, path) {
        c.AbortWithStatusJSON(400, 业务错误体{code: 40301, msg: reasonOf(path)})
        return
    }
    c.Next()
  }
}

hitDemoRestricted(method, path):
  method == "DELETE"                                    -> true
  strings.HasSuffix(path, "/export")                    -> true
  strings.Contains(path, "/refund")                     -> true
  strings.Contains(path, "/imports/") && confirm/rollback -> true
  path == "/import_batches/upload" || endsWith("/confirm") || endsWith("/rollback") -> true
  governance: POST/PUT/DELETE on /users, /roles, /permissions, /departments -> true
  strings.HasSuffix(path, "/batch-edit")               -> true   // 一次改写几十条会员档案
```

关键取舍：

- **用 `c.FullPath()` 而不是 `c.Request.URL.Path`**：拿到注册时的模式串（如 `/orders/:id/refund`），规则稳定，不受实际 ID 干扰。
- **DELETE 全拦**：盘点过全部 DELETE 接口，演示场景没有一个是必需的；留白名单反而增加漏配风险。
- **导出全拦**：`/export` 结尾一网打尽 6 个全量导出（订单、成员、余额流水、服务项目、字典类型、字典项），且不误伤任何列表分页接口。
- **导入只拦写库步**：`POST /service_item_batch/imports`（预览）放行，`/imports/:id/confirm` 拦。演示能演「上传看到校验结果」，但不会真的灌一批脏数据。
- **治理写全拦**：新增用户、改角色、改权限都能间接绕过 admin 守卫（新建一个超管），必须在路由层关掉。
- **白名单实现方式**：不加白名单，用「正向规则只匹配破坏性模式」实现放行。业务写入天然不含这些模式，无需逐个声明。

## 6. system/info 出参

`controllers/system.go` 的 `GetSystemInfo` 追加两个字段（公开接口，无需鉴权）：

```go
"demo_mode":   config.GlobalConfig.Demo.Enabled,
"demo_notice": "演示环境 · 数据仅用于功能演示，可能随时重置",  // 仅 demo_mode 为 true 时有意义
```

前端两个 `stores/app.js` 的 `fetchSystemInfo()` 增加 `demoMode = data.demo_mode || false`。

## 7. 前端禁用策略

统一由 store 的 `demoMode` 驱动，避免各页面自己判断：

- PC `Layout.vue`：`demoMode` 时顶栏插一条 `.demo-banner`，样式用 warning 色，不遮内容。
- `views/system/user/index.vue`：新增、编辑角色、重置密码、禁用、删除五个入口 `:disabled="appStore.demoMode"` + `el-tooltip` 说明；后端仍拦，前端只是提前告知。
- 订单/充值/流水页：退款与导出按钮同样置灰。若某页没有 `demoMode` 依赖，直接 `computed(() => appStore.demoMode)`。
- H5 `Mine.vue`：改密码项在 `demoMode && user.is_admin` 时置灰并提示。
- 所有置灰处不隐藏按钮，只禁用——让访客知道系统有这个能力，是演示环境不给用。

## 8. 风险

- **配置误开**：`demo.enabled=true` 落到生产会导致退款、删除、导出全部不可用。缓解：默认 false，yaml 与 example 都写注释说明「生产环境禁止开启」；自愈日志带 `[demo]` 前缀便于排查。
- **自愈刷掉真实密码**：`admin_password` 若配了弱口令，演示站可被直接登录。演示站本就公开，风险可接受；但 yaml 注释须写明「仅演示环境使用」。
- **规则漂移**：以后新增接口若属破坏性但路径不含上述关键词（如 `POST /orders/:id/void`），中间件不会拦。缓解：把规则表集中在 `demo_guard.go` 顶部常量，并在 `AGENTS.md`/本 spec 中记一条「新增破坏性接口须登记规则」。
- **测试覆盖**：中间件规则矩阵用表驱动单测覆盖，避免手测遗漏。

## 9. 测试策略

- `middleware/demo_guard_test.go`：表驱动，覆盖 退款/删除/导出/导入确认回滚/治理写 全部命中，以及 开单/结算/充值/编辑/登录/预览 全部放行；`demo.enabled=false` 时全放行。
- `services/demo_guard_test.go`：admin 与普通用户 × 改密/重置/禁用/删除/改角色，断言拒绝或放行。
- `database/demo_test.go`：admin 缺失重建、密码被改后自愈、未配密码跳过三种情形（用内存 SQLite）。
- `scripts/smoke-demo.mjs`（或后端 `make smoke:demo`）：起服务前设 `BASE_BACKEND_DEMO_ENABLED=1`，断言 6 类拦截返回 400、3 类业务写入返回 200。
- 实机：两端登录取证，逐项点击受限按钮确认置灰与提示。
