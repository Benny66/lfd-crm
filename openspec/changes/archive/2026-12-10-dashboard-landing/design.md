# 设计：仪表盘首页与默认落点

## 1. 为什么不复用报表接口

报表页 `GET /api/reports/store` 返回的是「区间汇总卡 + sections 映射」，没有逐日序列；它的窗口是今天/本周/本月/上月/自定义，也没有「近 7 天」这一档。要靠它拼出 7 个数据点，前端得发 7 次自定义区间请求，每次都可能命中 60 秒缓存、口径还可能不一致。

更关键的是权限：报表接口要 `reports:view`，前台没有。若仪表盘直接依赖它，前台会看到一堆空块。

**结论**：新增一个专用聚合接口 `GET /api/dashboard/overview`，一次返回今日汇总 + 7 日趋势，权限用 `dashboard:view`，统计口径复用现成的 `GetTodaySummary` 与订单模型，不碰报表服务。

## 2. 接口契约

```
GET /api/dashboard/overview
权限：dashboard:view（路由 PermissionRequired）+ DataScope("orders")
响应：
{
  "code": 200,
  "data": {
    "today": { "order_count": 3, "paid_cents": 120000, "pending_count": 1 },
    "trend": [
      { "date": "2026-12-04", "order_count": 2, "paid_cents": 80000 },
      ... 共 7 条，最后一条是今天
    ]
  }
}
```

- `today` 直接调 `services.GetTodaySummary(scope)`，与订单页今日汇总共用同一个函数，数字不可能不一致。
- `trend` 由 `services.GetDashboardOverview(scope)` 生成。

## 3. 趋势为什么在 Go 里聚合

SQLite 用 `date(paid_at)`、MySQL 用 `DATE(paid_at)`，写原生 SQL 就得按方言分支。而这个项目两种库都支持（`database.type` 可切）。

7 天门店订单量在几十到几千条量级，把 `paid_at, paid_cents` 取回内存、按本地日期归桶，成本可忽略，却换来零方言分支：

```go
start := 今天 00:00 - 6 天
end   := 明天 00:00
rows  := SELECT paid_at, paid_cents WHERE paid_at ∈ [start, end) AND status IN (已支付, 部分退款)  // 套 ApplyDataScope
buckets := 7 个桶，按本地日期初始化，值全 0
for row { 桶[date(row.PaidAt)] += 1 单 / row.PaidCents }
```

**口径必须与 `GetTodaySummary` 完全一致**（`paid_at` 区间 + 状态集合 + `SUM(paid_cents)` 不减退款），否则今天会出现「今日卡 1200、趋势末点 1100」的低级打架。这条在 design 里写死，实现时照抄 `GetTodaySummary` 的 where 条件。

## 4. 7 天还是「近 7 天」

取「今天往前 6 天 + 今天」，共 7 个点。UI 文案固定写「近 7 天（含今天）」，并在图表副标题标注它不等于报表页的「本周」——报表的周口径以周一为起点，两者在周三看到的数字本来就不同，不标注就会被当成 bug。

## 5. 落点解析改造

现状：

```js
function resolveLandingPath() {
  if (hasPermission('reports:view')) return '/barber/report'   // ← 删掉这条特判
  for (group of groups) for (leaf of group.children) { 首个有权限且非 hidden → return leaf.path }
  return '/403'
}
```

改为：

```js
function resolveLandingPath() {
  if (hasPermission('dashboard:view')) return '/dashboard'
  for (...) { 首个有权限且非 hidden → return leaf.path }
  return '/403'
}
```

删掉 `reports:view` 特判的理由：仪表盘分组排在菜单首位，有报表权限的人必然同时有仪表盘权限（店长两者都有、超管直通），特判永远不会命中；留着反而让「菜单顺序第一个有权限的」这条规则出现例外，以后调菜单顺序会踩坑。

`/dashboard` 自己的 `meta.permission = 'dashboard:view'`，与守卫里「声明了权限码的路由，无权限进 403」的通用分支天然对齐，不需要为它写特例。

## 6. 菜单位置与分组结构

在 `router/index.js` 根路由 `children` 数组最前面插入一个分组：

```js
{
  path: 'dashboard',
  meta: { title: '概览', icon: 'Odometer' },
  redirect: '/dashboard',
  children: [
    { path: '/dashboard', name: 'Dashboard', component: () => import('@/views/dashboard/index.vue'),
      meta: { title: '仪表盘', icon: 'Odometer', permission: 'dashboard:view' } },
  ],
}
```

- 分组带 `redirect`，满足 menu-grouping 的「分组必须可达」约束（首叶子绝对路径 + 分组 redirect 双保险）。
- 叶子 path 写绝对路径，与现有 barber 分组一致，避免拼接歧义。
- 既有分组的 path 与顺序都不动，新增只影响首位。

## 7. 老库补权限：只补一次

`initDefaultStaffAccounts()` 只在角色**新建**时授权（`if !created { continue }`），这是为了不覆盖店主后来的调整。所以老库升级后，店长/前台不会自动拿到 `dashboard:view`。

反过来，如果每次启动都「缺就补」，店主手动取消后会被反复授予，权限配置失控。

解法：**只在「本次启动才创建这个权限码」的那一次补授**。

```go
// initBaseData 内，syncPermissions 之前
var existed int64
DB.Model(&models.Permission{}).Where("code = ?", "dashboard:view").Count(&existed)

syncPermissions(permissions)          // 首次启动在这里插入 dashboard:view

// 只有本次才创建时，才给默认角色补
if existed == 0 {
    grantPermissionToRole("manager", "dashboard:view")
    grantPermissionToRole("receptionist", "dashboard:view")
}
```

- 首次启动：`existed == 0`，补授，打日志。
- 之后每次启动：`existed > 0`，跳过，店主的调整被尊重。
- 角色不存在（用户删过默认角色）时静默跳过，不报错。

## 8. 数据范围

接口挂 `middleware.DataScope("orders")`，service 里用 `ApplyDataScope(db.Model(&BarberOrder{}), scope, ScopeColumns{Owner: "stylist_id"})`，与 `GetTodaySummary` 完全同构。前台与店长的 scope 由角色数据范围决定，行为与订单页一致，不新增一套判定。

## 9. 前端页面结构

单文件 `frontend/src/views/dashboard/index.vue`：

1. 顶部：日期与问候（复用现有「系统管理员」称呼来源 `appStore.userInfo`）。
2. 三张指标卡：今日单数 / 今日实收 / 待支付。
3. 趋势卡：ECharts 折线（单数） + 柱（实收）双轴，X 轴 7 个日期，副标题「近 7 天（含今天）」。
4. 待办卡：待支付 > 0 可点击跳订单页；= 0 显示「今日待办已清空」。
5. 失败态：`el-result` + 重试按钮。

ECharts 已在报表页使用，沿用同一套按需引入方式，不新增依赖。

## 10. 风险

- **数字打架**：today 与 trend 末点若口径不一致，用户第一眼就会发现。缓解：today 直接复用 `GetTodaySummary`；trend 的 where 条件复制同一段，并用单测断言「末点 == today」。
- **趋势查询变慢**：7 天全量订单进内存。门店量级可接受；若单店日单量过千，再改为按需 SQL 聚合。已在 design 记录该上限。
- **权限补授时机**：若用户跳过若干版本、或手工改过 `permissions` 表导致 `dashboard:view` 已存在但角色没授，则不会自动补。可接受——店主可在角色管理里勾。
- **H5 与 PC 落点不一致**：本次只改 PC。H5 登录后仍是首页工作台，两个端「默认页不同」可能被当成 bug，需在验收摘要里明确这是有意为之。

## 11. 测试策略

- `services/dashboard_service_test.go`：7 天补 0、末点等于 `GetTodaySummary`、状态过滤（待支付不计入实收）、数据范围收窄。
- `database` 单测：`grantPermissionToRole` 幂等；`existed == 0` 才补授的分支（可用临时库模拟两次启动）。
- `backend/scripts/smoke-dashboard.sh`：admin 调接口 200 且 trend 长度 7；stylist 账号调接口 403；断言 manager/receptionist 角色含 `dashboard:view`。
- `frontend/scripts/smoke-dashboard.mjs`（静态）：路由首位是 dashboard 分组且带 `dashboard:view`；`resolveLandingPath` 里 dashboard 判断先于遍历且已无 `reports:view` 特判；页面文件存在并调用 overview 接口。
- 实机：admin、manager、stylist 三个账号分别登录看落点与菜单。
