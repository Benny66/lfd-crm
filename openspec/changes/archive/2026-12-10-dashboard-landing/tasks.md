# 任务：dashboard-landing

## 批 1：后端

- [x] 1.1 `database/database.go`：权限清单新增 `{Name:"查看仪表盘", Code:"dashboard:view"}`；`initBaseData` 在 `syncPermissions` 前统计该码是否已存在，仅当本次新建时给默认角色补授
- [x] 1.2 `database/default_staff_roles.go`：`grantPermissionToRole(roleCode, permCode)` 幂等补授工具（角色或权限缺失时静默跳过并记日志）
- [x] 1.3 `services/dashboard_service.go`：`DashboardOverview{Today, Trend}` + `GetDashboardOverview(scope)`——today 复用 `GetTodaySummary`，趋势取 7 天订单在内存按本地日期归桶，缺失补 0
- [x] 1.4 `controllers/dashboard.go` + `router/router.go`：`GET /api/dashboard/overview`，挂 `PermissionRequired("dashboard:view")` 与 `DataScope("orders")`
- [x] 1.5 `services/dashboard_service_test.go`：7 点补 0、末点等于 today、待支付不计入实收、数据范围收窄
- [x] 1.6 `database` 单测：补授幂等 + 「仅首次补授」分支（模拟两次启动）

## 批 2：PC 前端

- [x] 2.1 `frontend/src/api/index.js`（或既有模块）：新增 `getDashboardOverview()`
- [x] 2.2 `frontend/src/views/dashboard/index.vue`：今日三卡 + 7 日趋势（ECharts）+ 待办入口 + 失败重试态
- [x] 2.3 `frontend/src/router/index.js`：`children` 首位插入「概览」分组与 `/dashboard` 叶子（带 `dashboard:view`、分组 redirect）
- [x] 2.4 `frontend/src/router/index.js`：`resolveLandingPath()` 改为「有 dashboard:view 进 /dashboard」，删除 `reports:view` 特判
- [x] 2.5 `frontend/scripts/smoke-dashboard.mjs` + `package.json` 的 `smoke:dashboard`：静态守住路由首位、落点优先级、页面存在与接口调用

## 批 3：验收

- [x] 3.1 `backend/scripts/smoke-dashboard.sh` + `Makefile` 的 `smoke-dashboard`：admin 200/trend=7、stylist 403、manager 与 receptionist 角色含 dashboard:view、老库补授只跑一次
- [x] 3.2 `go test ./...` + `make lint` + `make smoke` + `make smoke-demo` + 三端构建 + `npm run smoke:dashboard`
- [x] 3.3 实机：admin / manager / stylist 三个账号登录看落点与菜单首位，仪表盘数字与订单页今日汇总对照，截图取证
