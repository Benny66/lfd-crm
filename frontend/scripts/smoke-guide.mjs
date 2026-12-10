#!/usr/bin/env node
// 操作指引静态冒烟：校验内容表结构与页面锚点是否一一对应。
// 设计目标：页面改版删掉 data-tour 时，构建期就能报红，而不是等用户点开引导才发现高亮错位。
import { readFileSync } from 'node:fs'
import process from 'node:process'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { GUIDE_FLOWS, GUIDE_VERSION } from '../src/guide/flows.js'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')

// 路由与页面文件的一一映射（新增流程页面时同步维护）
const ROUTE_FILE = {
  '/dashboard': 'src/views/dashboard/index.vue',
  '/barber/consume': 'src/views/barber/consume/index.vue',
  '/barber/order': 'src/views/barber/order/index.vue',
  '/barber/member': 'src/views/barber/member/index.vue',
  '/barber/stored-value': 'src/views/barber/stored-value/index.vue',
  '/barber/card': 'src/views/barber/card/index.vue',
  '/barber/report': 'src/views/barber/report/index.vue',
}

const EXPECTED_KEYS = ['order-payment', 'member-profile', 'recharge-card', 'report-reading']
const errors = []

if (!Number.isInteger(GUIDE_VERSION) || GUIDE_VERSION <= 0) {
  errors.push(`GUIDE_VERSION 必须为正整数，当前=${GUIDE_VERSION}`)
}

const keys = GUIDE_FLOWS.map((f) => f.key)
for (const k of EXPECTED_KEYS) {
  if (!keys.includes(k)) errors.push(`缺少流程 ${k}`)
}
if (new Set(keys).size !== keys.length) errors.push('流程 key 存在重复')

const seenTargets = new Map()

for (const flow of GUIDE_FLOWS) {
  if (!flow.title || !flow.desc || !flow.permission) {
    errors.push(`流程 ${flow.key} 缺少 title/desc/permission`)
  }
  if (!Array.isArray(flow.steps) || flow.steps.length < 3) {
    errors.push(`流程 ${flow.key} 步骤少于 3 条`)
    continue
  }
  for (const step of flow.steps) {
    const where = `${flow.key}#${step.target || '(no target)'}`
    for (const field of ['route', 'target', 'title', 'desc', 'placement']) {
      if (!step[field]) errors.push(`${where} 缺少字段 ${field}`)
    }
    if (!['top', 'bottom', 'left', 'right'].includes(step.placement)) {
      errors.push(`${where} placement 非法：${step.placement}`)
    }
    if (!ROUTE_FILE[step.route]) {
      errors.push(`${where} 路由未登记到 ROUTE_FILE：${step.route}`)
      continue
    }
    if (seenTargets.has(step.target)) {
      errors.push(`target 重复：${step.target}（${seenTargets.get(step.target)} 与 ${where}）`)
    } else {
      seenTargets.set(step.target, where)
    }

    const file = resolve(root, ROUTE_FILE[step.route])
    const source = readFileSync(file, 'utf8')
    // 支持两种写法：静态 data-tour="x"，以及按当前 tab 动态绑定 :data-tour="... 'x' ..."
    const hit = source
      .split('\n')
      .some(
        (line) =>
          line.includes('data-tour') &&
          (line.includes(`"${step.target}"`) || line.includes(`'${step.target}'`))
      )
    if (!hit) {
      errors.push(`${where} 在 ${ROUTE_FILE[step.route]} 中找不到 data-tour="${step.target}"`)
    }
  }
}

if (errors.length) {
  console.error(`✗ 操作指引冒烟失败，共 ${errors.length} 项：`)
  for (const e of errors) console.error(`  - ${e}`)
  process.exit(1)
}

const totalSteps = GUIDE_FLOWS.reduce((n, f) => n + f.steps.length, 0)
console.log(
  `✓ 操作指引冒烟通过：${GUIDE_FLOWS.length} 条流程 / ${totalSteps} 个步骤 / 锚点全部命中（v${GUIDE_VERSION}）`
)
