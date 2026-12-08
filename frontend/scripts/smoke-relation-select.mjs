#!/usr/bin/env node
// 关联选择冒烟：守护「业务表单不再手填账户 / 成员主键」这条约束。
//
// 背景：购买次卡、充值录入、余额调整、积分调整、新增家庭成员这五处表单曾要求员工
// 输入数据库 ID，实际操作中必然填错。改成关联选择后发现一次回归的代价很低——
// 只要有人把 el-input-number 绑回 account_id，界面立刻退回「要填数字」的老体验。
// 所以用静态断言在构建期拦住，不依赖人工点页面。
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

// 1. 五个表单页都不得再出现绑定 account_id / member_id 的数字输入框
const formPages = [
  'src/views/barber/card/index.vue',
  'src/views/barber/stored-value/index.vue',
  'src/views/barber/points/index.vue',
  'src/views/barber/member/index.vue',
  'src/views/barber/consume/index.vue',
]
for (const page of formPages) {
  const src = read(page)
  const bareIdInput = /<el-input-number[^>]*v-model="[^"]*\.(account_id|member_id)"/.test(src)
  check(`${page} 仍有手填账户/成员 ID 的数字输入框`, !bareIdInput)
  // 只拦「表单里要员工填写主键」的标签。表格的「账户ID」展示列属于列表接口
  // 尚未返回账户称呼的历史遗留，不在本约束内（见 spec 非目标）。
  check(`${page} 表单仍出现「账户ID」「经办成员ID」标签`, !/<el-form-item[^>]*label="(账户|经办成员|成员)ID"/.test(src))
}

// 2. 账户选择器：远程搜索 + 防抖 + 竞态保护 + 带出成员信息
const accountSelect = read('src/components/AccountSelect.vue')
check('AccountSelect 未启用远程搜索', accountSelect.includes('remote'))
check('AccountSelect 缺少 300ms 防抖', accountSelect.includes('300'))
check('AccountSelect 未做竞态保护', accountSelect.includes('current !== seq'))
check('AccountSelect 未回传账户对象', accountSelect.includes("emit('change'"))
check('AccountSelect 未展示成员数', accountSelect.includes('member_count'))

// 3. 成员选择器：依赖账户、唯一成员自动选中、支持自由搜索（一次消费页）
const memberSelect = read('src/components/MemberSelect.vue')
check('MemberSelect 未依赖账户加载', memberSelect.includes('account_id: accountId'))
check('MemberSelect 缺少唯一成员自动选中', memberSelect.includes('autoSelectSole'))
check('MemberSelect 缺少「请先选择账户」的禁用提示', memberSelect.includes('请先选择账户'))
check('MemberSelect 未支持自由搜索', memberSelect.includes('freeSearch'))

// 4. 一次消费页：成员改为远程搜索，不再一次性拉 200 条
const consume = read('src/views/barber/consume/index.vue')
check('consume 未使用 MemberSelect', consume.includes('MemberSelect'))
check('consume 仍在预加载 200 条成员', !consume.includes('page_size: 200 }'))

// 5. 页面都用共用组件，不各自造选择器
const requirements = [
  ['src/views/barber/card/index.vue', 'AccountSelect'],
  ['src/views/barber/stored-value/index.vue', 'AccountSelect'],
  ['src/views/barber/points/index.vue', 'AccountSelect'],
  ['src/views/barber/member/index.vue', 'AccountSelect'],
]
for (const [page, comp] of requirements) {
  check(`${page} 未使用 ${comp}`, read(page).includes(comp))
}

// 6. 后端账户检索接口存在且三路匹配
const service = readFileSync(
  resolve(root, '../backend/services/barber_account_service.go'),
  'utf8',
)
check('后端缺少账户列表检索', service.includes('func ListAccounts'))
check('账户检索未覆盖手机号', /barber_accounts\.phone LIKE \?/.test(service))
check('账户检索未覆盖账户称呼', /barber_accounts\.title LIKE \?/.test(service))
check('账户检索未覆盖成员姓名', /m\.name LIKE \?/.test(service))
check('账户检索未脱敏手机号', service.includes('utils.MaskPhone'))

if (failures.length) {
  console.error('smoke:select 失败：')
  failures.forEach((f) => console.error(`  - ${f}`))
  process.exit(1)
}
console.log(
  'smoke:select 通过：五处表单无手填 ID / 账户远程搜索含防抖与竞态保护 / 成员按账户带出 / 后端三路检索',
)
