## Why

2026-12-08 的 PC + H5 核心链路实测中发现两处收银环节的界面缺陷，导致规格里已有的能力在真实操作中不可达：

1. 次卡支付两端都是死路。PC `consume/index.vue` 与 H5 `Checkout.vue` 在次卡支付行把金额固定为 0 且置只读（`disabled="method === 6"`），而提交条件是「支付拆分差额 = 0」；后端 `validateCardPayments` 实际按订单明细小计 `matched.SubtotalCents` 计入合计，前端不折算就永远凑不平差额。实测：开卡 CRD20261208000001（男士精剪 10 次）后，勾选男士精剪、选卡、次数 1，「确认消费」按钮持续 disabled。「次卡支付按项目扣减次数」这条需求在界面上完全无法触发。
2. PC 充值录入按字面填写必然失败且无反馈。弹窗里「经办成员ID」不带必填标记、默认值 0，后端 `CreateBarberRecharge` 的 `member_id` 是 `binding:"required"` → 直接 400；前端 `submitRecharge` 只有 `try/finally` 没有 `catch`，错误只落在浏览器 console，页面无任何提示。实测：账户 31 + 本金 500 提交后界面无变化、无报错，改为手填成员 41 才成功。H5 同功能已做成「默认带出本人」，PC 端与之不一致。

## What Changes

- PC 一次消费页：次卡支付行的金额按「该卡绑定项目在订单中的明细小计」自动折算并保持只读；扣减次数自动对齐该明细数量；选卡下拉只列出订单里存在、且未被其它次卡行占用的有效次卡。
- H5 结算页：同一口径，本地折算出次卡行金额参与「已分配/差额」计算，使「确认结算」在次卡场景可点击。
- PC 储值充值弹窗：经办成员由手填 ID 改为按账户加载的成员下拉，默认选中「本人」（无本人时取第一个）；未选成员时前端拦下并提示；`submitRecharge` 补 `catch` → `ElMessage.error`，任何接口失败都必须在界面上可见。
- 两端各补一份冒烟脚本，静态守护上述关键约束，可一条命令重复执行。

## Capabilities

### New Capabilities

（无）

### Modified Capabilities

- `barber-order`：新增「次卡支付行金额由订单明细自动折算且界面可提交」需求，补齐「次卡支付按项目扣减次数」在界面侧的前置条件。
- `barber-stored-value`：新增「充值录入的经办成员必须可选且校验失败必须可见」需求，补齐「充值写入账户层并分账」在界面侧的入口条件。

## Impact

- 前端（PC）：`frontend/src/views/barber/consume/index.vue`、`frontend/src/views/barber/stored-value/index.vue`、新增 `frontend/scripts/smoke-payment-forms.mjs`、`frontend/package.json`（加 `smoke:forms`）。
- 移动端：`mobile/src/views/barber/Checkout.vue`、`mobile/scripts/smoke-workbench.mjs`（追加次卡断言）。
- 后端：零改动。`validateCardPayments` 的金额口径不动；`/api/members?account_id=` 已存在（`MemberListFilter.AccountID`）。
- 数据：不改表结构、不迁移数据。历史订单中 `method=6` 的支付行金额本来就是明细小计，本次只让界面按同一口径折算。
