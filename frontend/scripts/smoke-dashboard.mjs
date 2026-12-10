#!/usr/bin/env node
// 仪表盘与默认落点的静态冒烟：守住 openspec/changes/dashboard-landing 的四个易退化点。
//
// 为什么静态校验：这四处都能被「顺手改写法」而不报错——仪表盘分组被挪到菜单中间、
// 落点又回到报表优先、页面被删了但路由还在（运行时才 500）、接口路径写错。
// 运行：npm run smoke:dashboard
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

// 1. 路由：仪表盘分组必须是根 children 的第一项，且带权限码与 redirect
const router = read('src/router/index.js')
const childrenStart = router.indexOf('children: [')
check('路由根 children 未找到', childrenStart > 0)
const firstGroup = router.slice(childrenStart, childrenStart + 400)
check('仪表盘分组不在菜单首位', firstGroup.includes("path: 'dashboard'"), '根 children 第一项必须是 dashboard 分组')
check('仪表盘分组缺少 redirect 可达性声明', /path:\s*'dashboard',[\s\S]{0,200}redirect:\s*'\/dashboard'/.test(router))
check('仪表盘叶子缺少 dashboard:view 权限码', router.includes("permission: 'dashboard:view'"))
check('仪表盘分组缺少 flat 一级菜单标记', /path:\s*'dashboard',[\s\S]{0,200}flat:\s*true/.test(router))

// 2. 落点：仪表盘优先，且不再有报表特判
const landingStart = router.indexOf('function resolveLandingPath')
check('未找到 resolveLandingPath', landingStart > 0)
const landing = router.slice(landingStart, landingStart + 900)
check('落点未按 dashboard:view 进 /dashboard', /hasPermission\('dashboard:view'\)\)\s*return\s*'\/dashboard'/.test(landing))
check('落点仍保留 reports:view 特判', !landing.includes("reports:view"))
check('落点缺少首个可见叶子的兜底', landing.includes('group.children') && landing.includes("return '/403'"))

// 3. 页面与接口
const page = read('src/views/dashboard/index.vue')
check('仪表盘页面未调用 getDashboardOverview', page.includes('getDashboardOverview'))
check('仪表盘页面缺少今日三指标', ['order_count', 'paid_cents', 'pending_count'].every((k) => page.includes(k)))
check('仪表盘页面缺少趋势图', page.includes('ChartBox') && page.includes('trend'))
check('仪表盘页面缺少失败重试', page.includes('重试'))
check('待支付卡跳转目标不是订单页', page.includes("'/barber/order'"))
check('仪表盘页面错误地预填订单筛选 query', !page.includes('route.query') && !page.includes('router.push({'))

const api = read('src/api/index.js')
check('API 层缺少 getDashboardOverview', /export const getDashboardOverview[\s\S]{0,80}\/dashboard\/overview/.test(api))

// 4. 菜单渲染：flat 分组必须走一级菜单项分支
const layout = read('src/layout/Layout.vue')
check('Layout 未消费 flat 标记', layout.includes('group.flat'))
check('Layout 缺少一级菜单项分支', layout.includes('group.flat && group.children.length === 1'))

if (failures.length) {
  process.stderr.write(`smoke:dashboard 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('smoke:dashboard 通过（路由/落点/页面/接口 4 组 15 项）\n')
