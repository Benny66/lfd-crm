#!/usr/bin/env node
// PC 端交互补全静态冒烟：守住本次 barber-ux-completion 的四个易退化点。
//
// 为什么静态校验：这四处都能被「顺手改回旧写法」而不报错——列又能塞回账户ID、
// 筛选框又变回手机号后四位、报表名单又只剩展示没有操作。运行：npm run smoke:ux
import { readFileSync } from 'node:fs'
import process from 'node:process'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const read = (rel) => readFileSync(resolve(root, rel), 'utf8')

const failures = []
const check = (label, ok, hint) => {
  if (!ok) failures.push(`${label}${hint ? ` —— ${hint}` : ''}`)
}

// 1. 订单页：按人检索 + 账户称呼列（不能退回手机号后四位）
const order = read('src/views/barber/order/index.vue')
check('订单页缺少按人检索输入框', order.includes('placeholder="姓名 / 手机号 / 账户称呼"'))
check('订单页仍在用 phone_last_four 筛选', !order.includes('query.phone_last_four'))
check('订单页成员列未展示账户称呼', order.includes('row.account_title'))
check('订单页缺少次卡「卡号 · 项目」展示', order.includes('card_briefs') && order.includes('cardLabel'))

// 2. 四张列表：不许再出现「账户ID」列
const listPages = [
  'src/views/barber/member/index.vue',
  'src/views/barber/card/index.vue',
  'src/views/barber/stored-value/index.vue',
  'src/views/barber/points/index.vue',
]
for (const p of listPages) {
  const s = read(p)
  check(`${p} 仍在显示「账户ID」列`, !s.includes('label="账户ID"'))
  check(`${p} 缺少账户称呼列`, s.includes('account_title'))
}
const points = read('src/views/barber/points/index.vue')
check('积分流水仍在显示「成员ID」列', !points.includes('label="成员ID"'))

// 3. 报表名单行操作
const report = read('src/views/barber/report/index.vue')
for (const token of ['标记已回访', '查看客户', '仅看未联系', 'last_follow_up_at']) {
  check(`报表页缺少「${token}」`, report.includes(token))
}
check('报表标记回访后未强制刷新缓存', report.includes('load(true)'))

// 4. 编辑消费：待支付可改、已支付锁定
const consume = read('src/views/barber/consume/index.vue')
check('编辑消费缺少 itemsLocked 口径', consume.includes('itemsLocked'))
check('编辑消费缺少待支付/已支付提示', consume.includes('已支付订单：只能修改备注与理发档案'))
check('编辑消费编辑态仍在提交支付', !consume.includes('payments: payments.value'))

// 5. MemberSelect 禁用态必须用纯文本兜底（Element Plus 下拉未展开时 option 不渲染）
const memberSelect = read('src/components/MemberSelect.vue')
check('MemberSelect 缺少禁用态纯文本回显', memberSelect.includes('member-plain'))

if (failures.length) {
  process.stderr.write(`smoke:ux 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('smoke:ux 通过（PC 端 5 组 24 项）\n')
