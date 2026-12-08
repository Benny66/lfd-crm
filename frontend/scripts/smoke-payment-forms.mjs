#!/usr/bin/env node
// 收款表单静态冒烟：守护「次卡支付可提交」与「充值经办成员可选、失败可见」两条约束。
// 这两处曾经在真实操作中直接走不通（次卡行金额恒 0、充值默认成员 0 且报错静默），
// 回归时后端行为不会变、但界面很容易被改回去，所以用静态断言在构建期拦住。
import { readFileSync } from 'node:fs'
import process from 'node:process'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const read = (p) => readFileSync(resolve(root, p), 'utf8')
const failures = []
const check = (msg, ok) => {
  if (!ok) failures.push(msg)
}

// 1. 一次消费：次卡行金额按明细小计折算，且金额真的进入上报 payload
const consume = read('src/views/barber/consume/index.vue')
check('consume 缺少 cardSubtotalCents 折算函数', consume.includes('function cardSubtotalCents'))
check('consume 缺少 cardsForRow 可选卡过滤', consume.includes('function cardsForRow'))
check('consume 缺少 onCardSelect 选卡回写', consume.includes('function onCardSelect'))
check('consume 次卡行金额未保持只读', consume.includes('isEdit || row.method === 6'))
check(
  'consume 上报的次卡金额被硬编码为 0（后端会判「支付合计 ≠ 应收」）',
  !consume.includes('amount_cents: p.method === 6 ? 0'),
)
check('consume 次卡金额未进入 allocated', !consume.includes('p.method === 6 ? 0 : toCents(p.amount_yuan)'))
check('consume 未在项目数量变化时重算次卡行', consume.includes('watch(\n  selectedServices'))

// 2. 储值充值：经办成员必须是账户成员下拉，且失败必须可见
// 成员加载、默认本人、竞态保护已收敛到 components/MemberSelect.vue（见 smoke:select），
// 这里只保留本页应负责的部分：用组件而不是手填 ID、必填校验。
const stored = read('src/views/barber/stored-value/index.vue')
const memberSelect = read('src/components/MemberSelect.vue')
check('stored-value 未使用 MemberSelect', stored.includes('MemberSelect'))
check('stored-value 未传账户给成员选择器', stored.includes(':account-id="rechargeForm.account_id"'))
check('MemberSelect 未按账户加载成员', memberSelect.includes('account_id: accountId'))
check('MemberSelect 缺少「默认本人」规则', memberSelect.includes('m.relation === props.preferRelation'))
check('MemberSelect 未做搜索竞态保护', memberSelect.includes('current !== seq'))
check('stored-value 未校验经办成员', stored.includes('请选择经办成员'))
check('stored-value 充值失败未提示', /catch \(e\)[\s\S]{0,200}ElMessage\.error/.test(stored))
check('stored-value 仍保留手填成员 ID 的输入框', !stored.includes('经办成员ID'))
check('stored-value 仍保留手填账户 ID 的输入框', !stored.includes('v-model="rechargeForm.account_id" :min="1"'))

if (failures.length) {
  console.error('smoke:forms 失败：')
  failures.forEach((f) => console.error(`  - ${f}`))
  process.exit(1)
}
console.log('smoke:forms 通过：次卡行金额折算 / 可选卡过滤 / 上报金额 / 经办成员下拉 / 失败可见')
