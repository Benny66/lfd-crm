#!/usr/bin/env node
// H5 端交互补全静态冒烟：守住「不手输主键」「宫格全量」「支付按钮可点」「订单详情可达」四点。
//
// 这些问题改回旧写法后页面照样能跑，只能靠构建期报红拦。运行：npm run smoke:ux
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

// 1. 禁止手输账户 ID
const ledger = read('src/views/barber/BalanceLedger.vue')
check('余额流水页仍要求手输账户 ID', !ledger.includes('placeholder="输入账户ID"') && !ledger.includes('按账户ID查询'))
check('余额流水页缺少当前客户选择入口', ledger.includes('MemberSearch') || ledger.includes('redirect=balance-ledger'))

const recharge = read('src/views/barber/Recharge.vue')
check('充值页账户标签仍在拼「（ID」', !recharge.includes('（ID'))
check('充值页缺少快捷金额', recharge.includes('QUICK_AMOUNTS'))

// 2. 首页宫格不得截断
const home = read('src/views/Home.vue')
check('首页宫格仍在截断为 4 项', !home.includes('.slice(0, 4)'))
check('首页缺少宫格锚点', home.includes('home-grid'))

// 3. 结算页支付按钮可点（不低于 44px、2 列网格）
const checkout = read('src/views/barber/Checkout.vue')
check('结算页缺少 pay-grid 布局', checkout.includes('pay-grid'))
check('结算页支付按钮高度不足 44px', /height:\s*44px/.test(checkout))
check('结算页缺少补齐差额逻辑', checkout.includes('fillDiff'))
check('结算页项目区缺少内部滚动', checkout.includes('item-scroll'))

// 4. 订单详情页可达且具备退款入口
const router = read('src/router/index.js')
check('未注册订单详情路由 /barber/orders/:id', router.includes("path: '/barber/orders/:id'"))
const orderDetail = read('src/views/barber/OrderDetail.vue')
check('订单详情缺少整单退款', orderDetail.includes('refundBarberOrder'))
check('订单详情缺少查看客户', orderDetail.includes('打开成员详情') || orderDetail.includes('/barber/members/'))
check('订单详情退款未按状态限制', orderDetail.includes('canRefundThisOrder'))
const orders = read('src/views/barber/Orders.vue')
check('订单卡片仍直接跳成员页', !orders.includes('@click="openMember(o)"'))
check('订单卡片未跳订单详情', orders.includes('openOrder'))

// 5. 我的页：改密码二次校验 + 退出确认
const mine = read('src/views/Mine.vue')
check('我的页缺少退出二次确认', mine.includes('showConfirmDialog'))
check('我的页改密码缺少提交前校验', mine.includes('handleChangePassword'))

if (failures.length) {
  process.stderr.write(`mobile smoke:ux 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('mobile smoke:ux 通过（H5 端 5 组 18 项）\n')
