## Context

实测已确认两条链路的现状：

- PC `frontend/src/views/barber/consume/index.vue`：`form.payments` 每行 `{ method, amount_yuan, card_id, card_times }`；`allocated` 只累加 `amount_yuan`；次卡行（`method === 6`）金额输入 `disabled`、`addPayment` 里把 `amount_yuan` 直接写成 0。`availableCards` 目前只按账户拉取有效卡，未按订单项目过滤。
- H5 `mobile/src/views/barber/Checkout.vue`：同样的行结构与 `diff`/`canSubmit` 计算；`cardPayments` 只登记 `card_id` 与 `card_times`，金额不参与 `allocated`；选卡时把 `card_times` 设为订单项目总数量。
- 后端 `services/barber_order_service.go` 的 `validateCardPayments`：金额取 `matched.SubtotalCents`（明细行小计），并要求 `matched.Qty == p.CardTimes`（整行核销）；随后 `total := otherCents + storedValueCents + cardAmountTotal` 必须等于 `order.PaidCents`，否则 400「支付金额合计…与应收…不一致」。
- PC `frontend/src/views/barber/stored-value/index.vue`：`rechargeForm.member_id` 默认 0，模板里是 `el-input-number` 且无 required；`submitRecharge` 为 `try/finally`，无 `catch`。
- 后端 `CreateRecharge`：校验 `member` 存在且 `member.AccountID == in.AccountID`，控制器 `member_id` 带 `binding:"required"`。
- `/api/members?account_id=` 已支持（`MemberListFilter.AccountID`），控制器已解析该参数，无需后端改动。

## Goals / Non-Goals

**Goals:**

- 次卡支付在 PC 与 H5 都能选卡、自动折算出正确金额、差额归零、可提交，且与后端合计口径一致。
- PC 充值录入按正常操作路径（填账户 + 金额 + 勾告知）即可成功，任何失败都在界面上看得见。
- 两端各有一条可重复执行的冒烟命令守护这些约束。

**Non-Goals:**

- 不改后端金额口径、不改支付表结构、不迁移历史订单。
- 不做「次卡部分核销」（后端已明确整行核销，前端不引入半行）。
- 不改移动端次卡购买页、不改退款流程。
- 不处理实测中发现的其它问题（成员搜索不匹配手机号、今日实收是否扣退款、`createOrderTx` 用 users 表校验 stylist_id）。

## Decisions

**D1 金额口径取「订单明细小计」，不取卡的售价均摊。**
后端 `cardAmountTotal` 用的就是 `matched.SubtotalCents`，前端若按 `卡售价 ÷ 总次数 × 次数` 折算，只要项目改过价或卡是活动价，`total != paid` 就会 400。取明细小计保证前后端同源。

**D2 次数锁定为明细数量，不给手工改。**
后端要求 `matched.Qty == p.CardTimes`，界面上让店员改次数只会制造必然失败的请求。选卡后直接写 `card_times = 明细数量` 并置只读。

**D3 选卡后立刻回写金额，而不是在提交时补算。**
`allocated`/`diff` 是实时 computed，只有在行上写回金额，差额条才会即时归零、按钮才会亮。提交时再补算会让「按钮永远灰」的原始缺陷在视觉上依然存在。

**D4 可选卡 = 账户有效卡 ∩ 订单项目 ∩ 未被占用。**
后端会拒「次卡与订单项目不匹配」，前端提前过滤可避免用户点进死路；同一张卡被两行引用也会被后端 `coveredItemIDs` 拒掉，前端按「已被其它行选中」排除。

**D5 PC 充值经办成员改为按账户拉取的下拉，默认本人。**
与 H5 既有实现对齐（H5 默认「实测客户A（本人）」）。数据源复用 `/api/members?account_id=`，按 `relation` 找本人，找不到取第一个。账户 ID 变化时重新拉取并重置选择。

**D6 错误反馈走 catch + ElMessage.error，并补前端必填校验。**
后端 message 已经是中文可读文案（「经办成员不属于该账户」等），直接透出即可；同时把 `account_id`、`member_id`、`principal_cents` 的前端校验补齐，避免把明显非法的请求发出去。

**D7 冒烟脚本用静态断言，不引入浏览器依赖。**
沿用项目既有做法（`smoke-guide.mjs`、`smoke-workbench.mjs` 都是读源码做结构断言），保证 CI 与本地都能一条命令跑完。

## Risks / Trade-offs

- 次卡行金额只读会削弱「改价」灵活性：如果门店要给次卡客户额外折扣，需要先调整明细行折扣。这与后端「整行核销 + 明细小计」一致，属可接受取舍。
- PC 充值弹窗每次改账户都要请求一次成员列表：账户 ID 是手输数字，输入过程中会频繁触发。实现时对账户 ID 做 400ms 防抖，并在请求返回后校验 `account_id` 未再变化，避免竞态覆盖。
- 冒烟脚本只能证明源码结构，不能证明真实可提交；真实可提交由实测复测（PC 一次消费 + H5 结算各跑一单次卡单）作为证据补足，验收结论按「通过（含待人工确认）」处理时逐条列出。
