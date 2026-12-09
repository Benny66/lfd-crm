## Why

2026-12-09 对两端 25 个页面做了交互盘点（`docs/理发店/交互优化盘点-2026-12-09.md`），问题集中在三类：

1. **「填 ID」没清干净**：上一轮 `barber-relation-select` 只覆盖 PC 表单，移动端余额流水页仍在提示「输入账户ID查询」，两端列表仍在显示 `账户ID 31` 这类数字。
2. **信息到了手伸不出去**：报表能列出流失客户和未二访新客，但名单是只读文本表格，没法一键看客户、取号、标回访；移动端订单只能跳成员详情，看不到本单明细与退款。
3. **交互承诺与实际行为错位**：「编辑消费」进去只有备注能改；移动端结算页 5 个支付按钮挤成一条 24px 高的细缝；首页有权限的 6 个入口只渲染 4 个；编辑态的成员控件渲染成空白灰块。

这些都是店员每天要点几十次的地方，不修会持续消耗信任。

## What Changes

**批 1｜移动端手感 + PC 视觉修补（不碰后端）**
- 移动端余额流水页去掉手输账户 ID，改为「当前客户 + 换客户」
- 结算页支付方式改 2×3 网格、按钮高度 ≥44px；项目区限高滚动 + 关键字过滤
- 首页宫格按权限渲染全部入口（不再 `slice(0,4)`）
- 成员详情增加「充值」入口
- 查档页触底加载 + 空态「去登记新客」；列表副标题去掉账户 ID
- 充值页快捷金额（500/1000/2000/3000）、去掉账户标签里的 ID
- 「我的」页猫头像改首字母头像；改密码弹窗校验失败不关闭；退出登录二次确认
- PC 订单号列宽、编辑态成员空白块修复

**批 2｜按人检索与列表称谓（后端 + 两端）**
- `GET /api/orders` 增加 `keyword`，同时匹配成员姓名与账户称呼（复用账户列表的多路 LIKE 思路）
- PC 订单页筛选改为按人搜索；移动端订单页增加状态筛选
- `/members`、`/cards`、`/recharges`、`/balance_ledgers`、`/points_ledgers` 返回账户称呼，表格「账户ID」列改为「账户」
- 订单详情「次卡ID」改为「卡号 · 项目名」

**批 3｜报表名单行动闭环**
- 流失 / 新客 / 预测三张名单增加行操作：查看客户、查看/复制手机号（受 `members:phone:view` 控制）、标记已回访
- `barber_members` 增加 `last_follow_up_at`，提供标记接口；名单展示距上次联系天数

**批 4｜移动端订单详情**
- 新增 H5 订单详情页：明细、支付拆分、关联流水、退款（受 `orders:refund` 控制）
- 订单卡点击进详情，成员入口保留在详情内

**编辑消费边界（贯穿批 2）**
- 待支付订单放开项目 / 数量 / 折扣编辑，重算应收
- 已支付订单锁定项目与金额，只允许改备注；入口文案按状态区分

## Capabilities

### New Capabilities
- 无

### Modified Capabilities
- `mobile-workbench`: 首页宫格渲染全部有权限入口；移动端禁止要求手输主键；触控目标与表单复用规范；移动端订单详情
- `barber-relation-select`: 检索与展示口径从「表单选择器」扩展到「列表筛选」与「表格称谓」
- `consume-workflow`: 编辑边界按订单状态区分，待支付可改项目与折扣
- `barber-report`: 名单必须可执行动作（查看客户 / 取手机号 / 标记回访）

## Impact

- 后端：`services/barber_order_service.go`（OrderListFilter + Keyword、列表返回账户称呼）、`services/barber_account_service.go`（MemberBrief + AccountTitle）、`services/barber_card_service.go` / `barber_stored_value_service.go` / 积分服务（列表加称呼）、`services/barber_report_service.go`（名单行补字段 + 标记回访）、`services/barber_consume_service.go`（待支付改项目）、`models/barber_member.go`（加列）、`controllers/*`、`router/router.go`
- 前端 PC：`views/barber/order|consume|card|stored-value|points|member|report`
- 前端 H5：`views/Home|Mine|barber/{MemberSearch,MemberDetail,Checkout,Recharge,BalanceLedger,Orders,OrderDetail}`
- 新增：`mobile/src/views/barber/OrderDetail.vue`、`frontend/scripts/smoke-ux.mjs`、`mobile/scripts/smoke-ux.mjs`
- 数据：`barber_members` 增加 `last_follow_up_at`（AutoMigrate 加列，无历史数据迁移）
- 不涉及：第三方依赖、构建链、部署方式
