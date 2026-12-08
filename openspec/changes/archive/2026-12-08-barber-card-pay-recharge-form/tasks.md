## 1. PC 一次消费：次卡支付折算

- [x] 1.1 在 `frontend/src/views/barber/consume/index.vue` 增加 `cardSubtotalOf(cardId)`：按卡绑定项目在 `form.items` 中找明细行，返回 `单价 × 数量 − 行折扣`（分）
- [x] 1.2 选卡（`card_id` 变化）时回写该行 `amount_yuan = 小计/100`、`card_times = 明细数量`，金额输入与次数输入均置只读
- [x] 1.3 `availableCards` 过滤为「账户有效 ∩ 绑定项目存在于订单 ∩ 未被其它次卡行占用」；行移除时释放占用
- [x] 1.4 次卡行缺卡或缺匹配明细时给出可见提示，且不参与 `allocated`

## 2. H5 结算：次卡支付折算

- [x] 2.1 在 `mobile/src/views/barber/Checkout.vue` 的 `allocated` 中把次卡行按明细小计计入，选卡时同步写 `amount_yuan`
- [x] 2.2 卡选择器按「订单项目存在 + 未被占用」过滤，选中后 `card_times` 固定为明细数量
- [x] 2.3 无可用卡时「+次卡」保持禁用（现有行为）且不再提供不可提交的组合

## 3. PC 储值充值：经办成员与错误反馈

- [x] 3.1 `frontend/src/views/barber/stored-value/index.vue` 把「经办成员ID」替换为成员下拉：账户 ID 变化（400ms 防抖）调用 `/api/members?account_id=`，默认选本人（`relation=1`），否则取第一条
- [x] 3.2 表单补前端校验与必填星号：账户未选、成员未选、本金 ≤ 0 时提示并不发请求
- [x] 3.3 `submitRecharge` 增加 `catch` → `ElMessage.error(err.message)`，失败时弹窗保持打开

## 4. 冒烟脚本

- [x] 4.1 新增 `frontend/scripts/smoke-payment-forms.mjs` 并在 `frontend/package.json` 注册 `smoke:forms`：断言次卡行金额折算函数存在、`method === 6` 金额只读、成员下拉与 `catch` 存在
- [x] 4.2 在 `mobile/scripts/smoke-workbench.mjs` 追加断言：`allocated` 计入次卡小计、`card_times` 对齐明细数量、卡选择器过滤项目

## 5. 验证与复测

- [x] 5.1 `cd frontend && npm run lint && npm run build && npm run smoke:forms`
- [x] 5.2 `cd mobile && npm run lint && npm run build && npm run smoke:workbench`
- [x] 5.3 `make lint` 与 `make test` 全绿
- [x] 5.4 实机复测：PC 用次卡核销男士精剪一单（差额归零、提交成功、卡剩 9 次、订单出现 method=6 支付行）
- [x] 5.5 实机复测：H5 用次卡核销一单；PC 充值只填账户 + 本金即成功，并在成员不属于账户时看到错误提示
