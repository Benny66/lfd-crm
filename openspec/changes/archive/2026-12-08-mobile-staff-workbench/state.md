# 变更状态

mode: standard
档位: M（1 能力 / 22 场景 / 15 任务 / 3 批）
形态: H5 店员端界面改造 + 后端一个只读聚合接口
技术栈: Vue3 + Vant 4 + vue-router 4（mobile）；Go 1.26 + GORM（backend）
验收方式: go test ./services + make test + mobile lint/build/smoke:workbench；浏览器按账号核对首页与返回栈
更新: 2026-12-08

## 已定口径

1. 首页结构：今日概览 + 四宫格快捷 + 今日订单流（用户选定）。
2. 底部形态：五个 tab，中间凸起开单按钮（用户选定）。
3. 开单成功后落到客户详情（用户选定）；由此推导：流程内三段一律 replace，使客户详情之后的返回落在首页。

## 验收结论

结论：通过（含待人工确认）

证据（日志 `/tmp/workbuddy-mobile-staff-workbench-verify.log`、`-verify2.log`、`-verify3.log`）：

- 构建层：`make lint` 0、`make test` 0、`mobile npm run lint` 0、`mobile npm run build` 0、`npm run smoke:workbench` 0。
- 逻辑层：`TestGetTodaySummary` 与 `TestGetTodaySummary_EmptyScopeDenies` 通过（今日单数/实收/待支付、昨日单不计入、本人范围只算自己、空范围 fail-closed）。
- 接口层（实机）：`GET /api/orders/today-summary` 三账号均 200 且返回 `{order_count,paid_cents,pending_count}`；无 token 401；实机库今日 0 单，与接口 0 一致。
- 交互层（浏览器实测）：首页三段式渲染、底部五格、中间凸起；订单页今日/近 7 天（15 单）卡片正常；从中间按钮 → 选客户 → 详情 → 结算，三次跳转 `history.length` 未增长，返回一次直接回首页；客户 tab 浏览路径进详情返回回客户列表。

待人工确认：

1. 结算成功的落点未实测——为避免向真实库写入测试订单，未点击「确认结算」。落点逻辑为 `replace` 到客户详情，已由冒烟脚本守住跳转方式。
2. 发型师视角（中间按钮变「记一笔」）未做浏览器实测——需用 stylist 账号登录确认；未做是因为切换账号需要再次接管登录。

## 遗留发现（本变更范围外）

订单校验的 `stylist_id` 指向 `users.id`，而开单下拉 `/api/stylists` 返回的是 `barber_staff.id`。两者在同一库里不相等（staff 1/2/3 ↔ user 5/6/7），意味着从 H5 开单选发型师时业绩会记到错误的人（或落到 admin 名下）。本次未修，已单独提出。
