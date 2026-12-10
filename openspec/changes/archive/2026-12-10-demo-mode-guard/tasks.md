# 任务：demo-mode-guard

## 批 1：后端

- [x] 1.1 `config/config.go`：新增 `DemoConfig{Enabled, AdminPassword}` 挂到 `Config.Demo`，默认 `Enabled:false`；env 覆盖 `BASE_BACKEND_DEMO_ENABLED` / `BASE_BACKEND_DEMO_ADMIN_PASSWORD`
- [x] 1.2 `config.yaml`（文件头已声明为示例模板，无单独 example 文件）：补 `demo` 段并注释「生产环境禁止开启」
- [x] 1.3 `database/demo.go`：`ensureDemoAdmin()` 实现缺失重建（含绑超管角色）与存在刷新（密码/状态/is_admin），全部打 `[demo]` 日志
- [x] 1.4 `database/database.go`：`Init()` 末尾调用 `ensureDemoAdmin()`
- [x] 1.5 `services/demo_guard.go`：`ErrDemoAdminLocked` / `demoModeOn` / `isDemoProtectedUser` / `assertUserMutable` 收口
- [x] 1.6 接入 5 个 service 入口：`ChangePassword`(auth 89)、`ResetPassword`(user 162)、`UpdateUser`(仅 role_ids 变更时)、`ToggleUserStatus`(176)、`DeleteUser`(148)
- [x] 1.7 `middleware/demo_guard.go`：`DemoGuard()` + 规则表常量 + 拒绝原因映射
- [x] 1.8 `router/router.go`：`protected` 组挂 `DemoGuard()`，确认不影响登录与 `system/info`
- [x] 1.9 `controllers/system.go`：`GetSystemInfo` 下发 `demo_mode` 与 `demo_notice`
- [x] 1.10 单测三份：`middleware/demo_guard_test.go`（规则矩阵）、`services/demo_guard_test.go`（admin 守卫）、`database/demo_test.go`（自愈三情形）

## 批 2：PC 前端

- [x] 2.1 `frontend/src/stores/app.js`：`fetchSystemInfo()` 增加 `demoMode` / `demoNotice`
- [x] 2.2 `frontend/src/layout/Layout.vue`：`demoMode` 时渲染顶栏演示横幅
- [x] 2.3 `frontend/src/views/system/user/index.vue`：新增/编辑角色/重置密码/禁用/删除五入口在演示下置灰 + tooltip 原因（并同步角色/权限/部门三页的写按钮）
- [x] 2.4 订单、充值、余额流水页：退款与导出按钮演示下置灰
- [x] 2.5 服务项目/成员导入页：确认与回滚按钮置灰，预览保留可用

## 批 3：H5 前端

- [x] 3.1 `mobile/src/stores/app.js`：`fetchSystemInfo()` 增加 `demoMode`
- [x] 3.2 `mobile/src/views/Mine.vue`：演示下 admin 改密码入口置灰 + 提示
- [x] 3.3 H5 订单详情：整单退款入口演示下置灰（另补 H5 首页顶部演示横幅）

## 批 4：守卫与验收

- [x] 4.1 `backend/scripts/smoke-demo.mjs`（或 make 目标）：断言 6 类拦截 400、3 类业务写入 200、关闭演示后全放行
- [x] 4.2 `make test` + `make smoke` + 四端 `make lint` / 构建（PC、H5、小程序 build:mp-weixin）
- [x] 4.3 实机验证：`BASE_BACKEND_DEMO_ENABLED=1` 起 8081，PC 5183 与 H5 5174 逐项点击取证（横幅、置灰、接口 400 文案）；再验证改密后重启自愈可登录（另补 H5 首页横幅）
