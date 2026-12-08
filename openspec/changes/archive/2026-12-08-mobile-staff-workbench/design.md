## Context

`mobile/` 是独立的 Vue3 + Vant 4 店员端，history base 跟随 vite `base`（dev `/`，build `/m/`）。现状：

- 首页 `views/Home.vue` 只有两组 `van-cell-group`：理发店 5 项（新客登记、成员查档、储值充值、购买次卡、余额流水）+ 常用功能 2 项。
- 没有底部导航；`App.vue` 只有一个 `router-view`。
- 所有二级页导航栏统一 `router.back()`；`Checkout.vue` 结算成功后 `router.push` 到客户详情，而客户详情又是从客户搜索页 push 进来的，于是栈变成「首页 → 搜索 → 详情 → 结算 → 详情」，返回要连按四次。
- 开单依赖「客户上下文」：`Checkout` 必须带 `member_id`，`HaircutRecord` 必须带成员与订单上下文，二者都不能独立成 tab。
- 权限已在前端可用：`stores/app.js` 有 `permissions` 与 `hasPermission(code)`，登录时写入。
- 后端订单列表 `GET /api/orders` 支持 `start` / `end`（按 `paid_at`）、`status`，带 `DataScope("orders")`，返回 `member_name` / `stylist_name` / `paid_cents`；但没有聚合接口，前端要算今日实收只能拉全量分页，超过一页就会少算。

## Goals / Non-Goals

**Goals:**

- 首页一屏内看清「今天怎么样」和「现在该做的四件事」。
- 开单从任意位置出发都只差一次点击，且结算完成后返回一定回到首页。
- 保留既有 `/barber/*` 链接可用，不破坏已交付的登记、充值、次卡、理发记录、余额流水页面。

**Non-Goals:**

- 不做 PC 端首页改造，不改 PC 路由与菜单。
- 不新增权限码；不改变发型师现有权限集合（因此发型师不开单）。
- 不做订单详情页、不做移动端退款。
- 不引入新的 UI 组件库或图表库。

## Decisions

### D1 首页三段式结构

问候区（店名 + 用户名 + 日期）、今日概览（单数 / 实收 / 待支付）、四宫格快捷、今日订单流（最近 5 单 + 查看全部）。

- 概览用三张等宽小卡，数字大字 + 标签小字，实收按元展示（后端给分，前端除以 100）。
- 宫格用 2×2 大按钮，图标 + 文案，触控区不小于 96px 高，适配单手操作。
- 今日订单流复用订单页的卡片组件，只渲染 5 条，底部「查看全部」跳订单 tab。
- 不引入图表：一屏内图表可读性差，且会拉高首屏依赖。

### D2 底部五格导航与中间凸起

新增 `components/TabBar.vue`，五格：首页 / 客户 / 开单 / 订单 / 我的。中间格为凸起圆形按钮，向上溢出导航条 12px。

- 显示条件：仅路由 `meta.tabRoot === true` 时渲染。给 `/`、`/barber/members`、`/barber/orders`、`/mine` 打标记；二级页不渲染，也就不需要手动补底部 padding。
- 中间按钮动作：`hasPermission('orders:create')` 为真 → `push('/barber/members?redirect=checkout')`；否则文案改为「记一笔」→ `push('/barber/members?redirect=haircut')`。这样不新增页面，复用既有客户选择页的 `redirect` 机制。
- 选中态按路由 `name` 判定，不按路径前缀（`/barber/members/:id` 属于二级页，不参与）。

### D3 今日概览走专用聚合接口

新增 `GET /api/orders/today-summary`，挂在 `orderGroup` 下，`PermissionRequired("orders:view")` + `DataScope("orders")`。

- 一次查询出三个数：`COUNT(*)`（今日已支付单）、`SUM(paid_cents)`、`COUNT(*) WHERE status = 待支付`。日期边界按服务端本地时区当日 00:00:00–23:59:59，由 `paid_at` 判定，与列表筛选同一字段，避免「首页数与列表数对不上」。
- 不改 `/api/orders` 的响应结构，前端仍可拉列表。
- 前端失败降级为「—」，不阻断首页。

### D4 开单链路压栈：三段互相 replace

进入开单流程后，客户选择 → 客户详情 → 开单结算三步一律 `router.replace`，而不是 `push`。

- 从首页中间按钮进入：`push(MemberSearch?redirect=checkout)` 建立新栈 → 选客户 `replace(MemberDetail?from=checkout)` → 点开单 `replace(Checkout?member_id=&from=checkout)` → 成功 `replace(MemberDetail)`。栈最终是「首页 → 客户详情」，返回即首页。
- 不带 `redirect` 的正常浏览（客户 tab 里点客户）仍用 `push`：栈是「首页 → 客户列表 → 客户详情」，返回回客户列表，符合浏览直觉。
- 从客户 tab 进入：客户 tab 本身是根页，`replace` 语义相同，最终返回落在客户 tab。
- 结算失败不跳转，错误提示留在开单页。
- `MemberSearch` 的 `redirect` 增加第三个取值 `haircut`，指向理发记录表单，供无开单权限的角色使用。

### D5 订单页

新增 `views/barber/Orders.vue`，顶部两个分段（今日 / 近 7 天），列表用 `van-list` 分页拉 `/api/orders`。

- 卡片字段：时间（HH:mm）、客户名、发型师名、金额、状态标签。
- 点击卡片 → `push(MemberDetail)`（订单页是二级页，此处用 push 保留返回订单页的能力）。
- 数据范围由后端 `DataScope` 保证，前端不做角色分支。

### D6 冒烟脚本

新增 `mobile/scripts/smoke-workbench.mjs`（`npm run smoke:workbench`），纯 Node 静态校验：

1. 路由表存在 5 个 tab 根路由且带 `meta.tabRoot`；
2. `TabBar.vue` 存在且中间按钮按 `orders:create` 分支；
3. `Checkout.vue`、`MemberSearch.vue`、`MemberDetail.vue` 的开单链路使用 `replace` 而非 `push`；
4. `Home.vue` 含概览、宫格、订单流三个区块的锚点类名。

页面上删掉任一锚点时构建期就报红，不依赖浏览器。

### D7 不动的文件

- `frontend/`（PC 端）全部不动。
- `backend/database/` 不动，不新增表、不新增权限码。
- `mobile/src/views/barber/{Recharge,BuyCard,BalanceLedger,HaircutRecord}.vue` 的业务逻辑不动，只允许改导航栏返回目标（若需要）。

## Risks / Trade-offs

| 风险 | 影响 | 应对 |
|---|---|---|
| 流程内详情页被结算页 replace 掉，用户在结算页点「返回」直接回来源 tab，看不到客户详情 | 想改单需重新搜客户 | 结算页顶部已展示客户与余额信息，够用；这是压平返回栈的直接代价，换来「随便怎么返回都回首页」 |
| 今日概览与订单列表口径不一致 | 用户质疑数字 | 两者都用 `paid_at` 与同一数据范围，且概览在同一事务读 |
| 中间按钮对发型师语义不同 | 角色困惑 | 按钮文案随权限切换为「记一笔」，图标用记录类而非收银类 |
| 五格导航遮挡 iOS 底部横条 | 点不到「我的」 | 导航条加 `padding-bottom: env(safe-area-inset-bottom)` |
| 首页并发三个请求 | 首屏慢 | 概览与最近订单并行发出，任一失败不影响另一块 |
