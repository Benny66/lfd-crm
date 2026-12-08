# H5 店员工作台

## 实现铁律

1. MUST NOT 改动 `frontend/` 下任何文件（PC 端不在本次范围）。
2. MUST NOT 新增权限码；`orders:view` 已注册，直接复用。
3. 后端新增接口 MUST 带 `DataScope("orders")`，禁止绕过数据范围做全店统计。
4. 开单链路的 `replace` 语义 MUST 由冒烟脚本静态守护，后续改回 `push` 要报红。
5. 移动端所有跳转 MUST 使用 `router.push` / `router.replace` 显式方法，禁止 `window.location`。
6. `go` 命令需 `export PATH="$HOME/.goenv/versions/1.26.2/bin:$PATH"`，且 MUST 在 `backend/` 下执行；移动端命令 MUST 在 `mobile/` 下执行。

## 1. 后端今日概览接口

- [x] 1.1 【backend】`services/barber_order_service.go` 新增 `GetTodaySummary(scope *models.DataScope) (TodaySummary, error)`：以服务端本地时区当日 00:00:00–23:59:59 为界、按 `barber_orders.paid_at` 判定，返回 `OrderCount`（今日已支付单数）、`PaidCents`（今日实收合计，分）、`PendingCount`（今日创建且未支付单数）；统计查询 MUST 经 `ApplyDataScope(..., ScopeColumns{Owner: "stylist_id"})`。
      验证：`go build ./...` 通过；`grep -n "GetTodaySummary" services/barber_order_service.go` 命中。

- [x] 1.2 【backend】`controllers/barber_order.go` 新增 `GetBarberTodaySummary`，读 `middleware.GetDataScope(c)` 调用服务层，成功走 `utils.Success`，失败 `utils.Fail(c, 500, ...)`；`router/router.go` 在 `orderGroup` 内注册 `GET /orders/today-summary`，挂 `PermissionRequired("orders:view")` + `DataScope("orders")`。
      验证：`go build ./...`；`grep -n "today-summary" router/router.go` 命中。

- [x] 1.3 【backend】`services/barber_order_today_summary_test.go`（`package services`，搭台范式同 `dict_service_test.go`）：断言 ① 今日两笔已支付 + 一笔待支付 → 单数 2、实收等于两笔之和、待支付 1；② 昨日已支付单不计入；③ 传入限定本人的 `DataScope` 时只统计该员工经手的单。
      验证：`cd backend && go test ./services/ -run TestGetTodaySummary -v` 通过。

- [x] 1.4 【backend】全量校验：`make lint && make test` 退出码 0，日志落 `/tmp/workbuddy-mobile-staff-workbench-verify.log`。
      验证：日志末行 `ok` 或退出码 0。

## 2. 移动端骨架：导航 / 首页 / 订单页

- [x] 2.1 【mobile】新增 `src/components/TabBar.vue`：五格（首页/客户/开单/订单/我的），中间格为凸起圆形按钮，向上溢出 12px；中间按钮按 `appStore.hasPermission('orders:create')` 决定文案与目标——有权为「开单」跳 `/barber/members?redirect=checkout`，无权为「记一笔」跳 `/barber/members?redirect=haircut`；选中态按 `route.name` 判定；容器加 `padding-bottom: env(safe-area-inset-bottom)`。
      验证：`npm run lint` 通过。

- [x] 2.2 【mobile】`src/router/index.js`：为 `/`、`/barber/members`、`/barber/orders`、`/mine` 加 `meta: { tabRoot: true }`；新增 `/barber/orders` 路由指向 `views/barber/Orders.vue`。
      验证：`grep -c "tabRoot" src/router/index.js` 返回 4。

- [x] 2.3 【mobile】`src/api/index.js` 新增 `getTodaySummary()` 与 `getBarberOrderList(params)`，后者透传 `start` / `end` / `status` / `page` / `page_size`。
      验证：`grep -n "getTodaySummary\|getBarberOrderList" src/api/index.js` 各命中一处。

- [x] 2.4 【mobile】重写 `src/views/Home.vue` 为三段式工作台：问候区、今日概览（三张指标卡，失败降级为「—」）、2×2 快捷宫格（按权限过滤：开单 / 新客登记 / 客户查档 / 储值充值）、今日订单流（最近 5 单 + 查看全部）。今日订单与概览并行请求，任一失败不影响另一块。
      验证：`npm run lint`；页面锚点类名 `home-overview`、`home-grid`、`home-recent` 存在（冒烟脚本校验）。

- [x] 2.5 【mobile】新增 `src/views/barber/Orders.vue`：顶部「今日 / 近 7 天」分段切换，`van-list` 分页拉 `/api/orders`，卡片展示时间、客户、发型师、金额、状态；点击卡片 `push` 到客户详情；空列表展示空状态。
      验证：`npm run lint`。

- [x] 2.6 【mobile】`src/App.vue` 在 `router-view` 之后按 `route.meta.tabRoot` 条件渲染 `TabBar`；确认二级页不渲染导航。
      验证：`grep -n "TabBar" src/App.vue` 命中。

## 3. 开单链路返回语义与冒烟

- [x] 3.1 【mobile】`src/views/barber/MemberSearch.vue`：`redirect` 支持第三个取值 `haircut`（选中客户后进入理发记录表单，携带 `member_id` 与 `account_id`）；原有 `recharge` / `buy-card` / `balance-ledger` 分支不变。
      验证：`npm run lint`。

- [x] 3.2 【mobile】`MemberSearch.vue` 选客户进入详情时改用 `router.replace`；`MemberDetail.vue` 进入开单结算页时改用 `router.replace`；`Register.vue` 进入结算页同样改 `replace`。
      验证：`grep -n "router.replace" src/views/barber/MemberSearch.vue src/views/barber/MemberDetail.vue src/views/barber/Register.vue` 各命中一处以上。

- [x] 3.3 【mobile】`src/views/barber/Checkout.vue`：结算成功后 `router.replace` 到当前客户详情（不再 `push`）；失败停留在本页并提示。导航栏返回键保持 `router.back()`。
      验证：`grep -n "router.replace" src/views/barber/Checkout.vue` 命中。

- [x] 3.4 【mobile】新增 `scripts/smoke-workbench.mjs` 并在 `package.json` 注册 `"smoke:workbench": "node scripts/smoke-workbench.mjs"`：校验 ① 四个 tab 根路由带 `meta.tabRoot`；② `TabBar.vue` 存在且含 `orders:create` 分支；③ 开单链路三处使用 `replace`；④ `Home.vue` 含 `home-overview` / `home-grid` / `home-recent` 三个锚点；任一不满足以非 0 退出。
      验证：`npm run smoke:workbench` 退出码 0。

- [x] 3.5 【mobile】全量校验：`cd mobile && npm run lint && npm run build && npm run smoke:workbench` 退出码 0；`cd frontend && npm run lint` 确认 PC 端未受影响。
      验证：日志追加 `/tmp/workbuddy-mobile-staff-workbench-verify.log`。
