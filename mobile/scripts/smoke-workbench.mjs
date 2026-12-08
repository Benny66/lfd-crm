#!/usr/bin/env node
// H5 店员工作台静态冒烟：守住「底部导航」「首页三区块」「开单链路压栈」三个易退化点。
//
// 为什么静态校验：这三处都由页面模板与跳转方式决定，改回 push / 删掉锚点时
// 页面照样能跑，只有靠构建期报红才能在交付前发现。运行：npm run smoke:workbench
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

// 1. 四个 tab 根路由：缺 meta.tabRoot 时底部导航不会渲染
const router = read('src/router/index.js')
const tabRootCount = (router.match(/tabRoot:\s*true/g) || []).length
check('tab 根路由应为 4 个', tabRootCount === 4, `实际 ${tabRootCount} 个`)
check('缺少订单页路由 /barber/orders', router.includes("path: '/barber/orders'"))
check('缺少订单页组件 BarberOrders', router.includes("name: 'BarberOrders'"))

// 2. 底部导航：中间按钮必须按开单权分流，否则发型师会点进无权限页面
const tabBar = read('src/components/TabBar.vue')
check('TabBar 未读取 orders:create 权限', tabBar.includes("hasPermission('orders:create')"))
check('TabBar 缺少无权限时的「记一笔」文案', tabBar.includes('记一笔'))
check('TabBar 缺少开单流程跳转', tabBar.includes("redirect: canCreateOrder.value ? 'checkout' : 'haircut'"))
check('TabBar 未处理 iOS 安全区', tabBar.includes('env(safe-area-inset-bottom)'))

// 3. App.vue 必须按 meta.tabRoot 条件渲染导航
const app = read('src/App.vue')
check('App.vue 未渲染 TabBar', app.includes('<TabBar'))
check('App.vue 未按 meta.tabRoot 判断', app.includes("route.meta?.tabRoot === true"))

// 4. 首页三区块锚点：首页被改回列表时这里会红
const home = read('src/views/Home.vue')
for (const anchor of ['home-overview', 'home-grid', 'home-recent']) {
  check(`首页缺少区块 ${anchor}`, home.includes(`data-anchor="${anchor}"`))
}
check('首页未接今日概览接口', home.includes('getTodaySummary'))

// 5. 开单链路压栈：流程内三段必须用 replace，改回 push 会出现「返回一层层退」
const flow = {
  'src/views/barber/MemberSearch.vue': 'router.replace',
  'src/views/barber/MemberDetail.vue': 'router.replace',
  'src/views/barber/Checkout.vue': 'router.replace',
}
for (const [file, token] of Object.entries(flow)) {
  check(`${file} 的开单链路未使用 ${token}`, read(file).includes(token))
}

// 6. 次卡支付必须能凑平差额：金额按明细小计折算、次数对齐明细数量、卡按订单项目过滤
const checkout = read('src/views/barber/Checkout.vue')
check('Checkout 缺少 cardSubtotalCents 折算函数', checkout.includes('function cardSubtotalCents'))
check('Checkout 缺少 availableCardsFor 可选卡过滤', checkout.includes('function availableCardsFor'))
check('Checkout 选卡后未回写金额', checkout.includes('p.amount_yuan = Number(yuan(cardSubtotalCents(card)))'))
check('Checkout 未按明细数量锁定扣次', checkout.includes('p.card_times = li ? li.qty : 0'))
check('Checkout 次卡选择器未用过滤后的列表', checkout.includes('v-for="c in pickerCards"'))
check(
  'Checkout 仍未把次卡金额计入已分配',
  !checkout.includes('payments.value.reduce((sum, p) => sum + (p.method === 6 ? 0 : toCents(p.amount_yuan)), 0)'),
)

if (failures.length) {
  console.error('smoke:workbench 失败：')
  failures.forEach((f) => console.error(`  - ${f}`))
  process.exit(1)
}
console.log('smoke:workbench 通过：4 个 tab 根路由 / 导航分流 / 首页三区块 / 开单链路 replace / 次卡折算')
