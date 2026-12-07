# barber-gap-order-refund — Tasks

## 1. 数据层与权限注册

- [x] 1.1 `backend/models/barber_order.go` 新增 `BarberOrderRefund` 模型（`refund_no` 唯一、`order_id`、`amount_cents`、`reason`、`refund_mode`、`items_json`、`operator_id`、`refunded_at`），并给 `BarberOrder` 增加 `RefundedCents` 字段；确认自动迁移生效（验证：`cd backend && go build ./... && go test ./models/...`）
- [x] 1.2 `backend/database/database.go` 权限表新增 `orders:export`（订单导出）与 `recharges:refund`（充值退款）；确认 guard 权限注册表测试通过（验证：`make test`）
  - 实现阶段补充：数据范围接线护栏要求 `:view` 读路由必须挂 DataScope，而发型师候选不能挂订单范围，故追加权限码 `stylists:view` 并在 `dataScopeExemptResources` 登记豁免理由（spec 与 design 已同步）。

## 2. 后端：开单发型师必填与候选列表

- [x] 2.1 `backend/services/barber_order_service.go` 在 `createOrderTx` 入口校验 `StylistID > 0` 且指向 `users.status = 1` 的员工，失败分别返回「必须选择发型师」「发型师不存在或已停用」（验证：新增单测 `Test_CreateOrder_RequiresStylist`，`go test ./services/...`）
- [x] 2.2 新增 `GetStylistList()`（只返回启用员工的 `id` + `real_name`）与控制器 `GetBarberStylistList`，路由 `GET /api/stylists`（权限码 `stylists:view`，不挂 DataScope，豁免已登记到 `dataScopeExemptResources`）（验证：单测 + `make smoke` 不回归）
- [x] 2.3 订单列表与详情出参补 `stylist_name`，`stylist_id = 0` 时返回「未指定」（验证：单测 `Test_GetOrderList_StylistNameFallback`）

## 3. 后端：订单部分退款

- [x] 3.1 `backend/services/barber_order_service.go` 新增 `PartialRefundOrder(orderID, in PartialRefundInput, operatorID)`：入参含 `amount_cents`、`reason`、`refund_mode`、`item_ids`；事务内前置校验（状态必须为 `已支付`、支付方式不含次卡、金额 `> 0` 且 `≤ 实收`、原因非空 ≤ 200 字、按行模式下所选行属于该订单且行小计合计等于金额）（验证：单测覆盖 5 条前置校验各自的拒绝分支）
- [x] 3.2 实现比例回滚：储值按「消费流水还原 + 比例拆分（尾差归本金）」原路退回并写 `退款` 余额流水；积分按 `round(points_earned × R / P)` 扣回并写 `回滚` 积分流水；成员累计消费减 `R`、到店次数减 1、最近到店时间保留（验证：单测 `Test_PartialRefund_ProportionalRollback` 断言三项金额）
- [x] 3.3 写退款记录 `barber_order_refunds`、更新订单 `status = 部分退款` 与 `refunded_cents`、写审计日志（验证：单测断言退款记录字段与审计记录）
- [x] 3.4 整单退款入口增加互斥校验：状态为 `部分退款` 的订单拒绝整单退款（message「该订单已部分退款，不可整单退款」）；状态为 `已退款` 的订单拒绝部分退款（验证：单测两条互斥分支）
- [x] 3.5 新增控制器 `PartialRefundBarberOrder` 与路由 `POST /api/orders/:id/partial-refund`（权限码 `orders:refund`）；订单详情出参补退款记录列表（验证：`make test` + 手工 curl 返回业务码 200/400）

## 4. 后端：订单筛选与导出

- [x] 4.1 `OrderListFilter` 增加 `MinPaidCents` / `MaxPaidCents`（闭区间）与 `StylistID` 已有项确认生效，`GetOrderList` 补金额区间条件（验证：单测 `Test_GetOrderList_AmountRange`）
- [x] 4.2 新增 `ExportOrders(filter, operatorID, password)`：用 excelize 生成 xlsx（订单号、消费成员、手机号后四位、发型师、应收、实收、支付方式、获得积分、状态、支付时间），密码校验复用 `VerifyOperatorPassword`，失败返回「密码校验失败」；写审计日志（验证：单测断言密码错误被拒 + 导出内容行数）
- [x] 4.3 新增控制器 `ExportBarberOrders` 与路由 `GET /api/orders/export`（权限码 `orders:export`，二次验证在 controller 内完成）（验证：手工 curl 校验 200/403 两种响应）

## 5. 后端：充值退款

- [x] 5.1 `backend/services/barber_recharge_service.go` 新增 `RefundRecharge(rechargeID, amountCents, reason, operatorID)`：事务内校验金额 `> 0` 且 `≤ 本金 − 已退`、原因非空；账户本金余额减少、赠送金不变；写 `退款` 余额流水（关联充值单号）；更新充值记录 `refunded_cents/refund_reason/refunded_at`（验证：单测 `Test_RefundRecharge_PrincipalOnly`）
- [x] 5.2 退款后重算账户会员状态与等级（本金与赠送金均为 0 且无有效次卡时 `is_member = false`）（验证：单测两条：退空后非会员 / 赠送金仍在时仍为会员）
- [x] 5.3 新增控制器 `RefundBarberRecharge` 与路由 `POST /api/recharges/:id/refund`（权限码 `recharges:refund`），写审计日志（验证：`make test` + 手工 curl 校验 200/400/403）

## 6. 管理后台前端

- [x] 6.1 `frontend/src/views/barber/order/index.vue`：新增实收金额下限/上限输入、发型师下拉（数据来自 `/api/stylists`）、导出按钮（点击弹密码二次验证框，下载 xlsx）（验证：`npm run build` + 浏览器手测筛选与导出）
- [x] 6.2 订单详情新增「部分退款」入口与弹窗：支持「按明细行勾选」与「按金额输入」两种方式，提交前展示将回滚的储值与积分预估，提交成功后刷新详情（验证：浏览器手测两种入口各一次）
- [x] 6.3 **不适用**：管理后台当前无开单入口（`views/` 下无 `createBarberOrder` 调用，仅 H5 `Checkout.vue` 开单），发型师必填已在 7.1 落地；后续若管理后台新增开单页 MUST 同步补发型师选择器
- [x] 6.4 `frontend/src/views/barber/member/detail.vue` 新增「订单」Tab，展示该成员订单分页列表（订单号、项目摘要、实收、积分、状态、支付时间），空态提示（验证：浏览器手测有订单与无订单两个成员）
- [x] 6.5 `frontend/src/views/barber/stored-value/index.vue` 充值记录新增「退款」入口与弹窗（金额、原因），列表展示已退金额（验证：浏览器手测退款一次并核对余额流水）

## 7. 店员 H5

- [x] 7.1 `mobile/src/views/barber/Checkout.vue` 新增发型师必填选择器（`van-picker`），数据来自 `/api/stylists`（验证：`npm run build` + 手机视口手测）
- [x] 7.2 `mobile/src/views/barber/MemberDetail.vue` 新增「订单」Tab 与账户成员切换（同一账户成员可直接切换查看）（验证：手机视口手测切换与订单列表）

## 8. 护栏与验收

- [x] 8.1 `make test` 全绿（含 guard 架构护栏、权限注册表、模型完整性）
- [x] 8.2 `make lint` 全绿（含四端 ESLint 与 menu-group 规则）
- [x] 8.3 `make smoke` 全绿
- [x] 8.4 提交冒烟脚本：`backend/scripts/smoke-barber.sh` 扩展「发型师必填 → 部分退款按比例回滚 → 充值退款只退本金 → 订单导出」四段断言，脚本可由一条命令重复执行（验证：`./backend/scripts/smoke-barber.sh` 退出码 0）
- [x] 8.5 双端浏览器实机走查：开单选发型师、订单部分退款（两种入口）、金额区间筛选与导出、成员详情订单 Tab、充值退款；记录走查结论到 `verify-report.md`（交付给用户）
