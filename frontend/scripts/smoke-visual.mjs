#!/usr/bin/env node
// PC 视觉素材冒烟（openspec/changes/brand-visual-assets）。
//
// 守三件事：
//   1. EmptyBlock 引用的 4 张插画在 backend/static 下真实存在，且没超体积门槛；
//   2. 客户档案与订单列表的表格空态真的接了这个组件（不然白做）；
//   3. 登录背景图的两个配置字段指到 static 下真实存在的文件。
// 运行：npm run smoke:visual
import { existsSync, readFileSync, statSync } from 'node:fs'
import process from 'node:process'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const projectRoot = resolve(root, '..')
const read = (rel) => readFileSync(resolve(root, rel), 'utf8')
const staticPath = (name) => resolve(projectRoot, 'backend/static', name)

const failures = []
const check = (label, ok, hint) => {
  if (!ok) failures.push(`${label}${hint ? ` —— ${hint}` : ''}`)
}

// ---------- 1. 插画文件存在且体积达标 ----------
const block = read('src/components/EmptyBlock.vue')
const matches = [...block.matchAll(/'\/static\/(empty-[a-z-]+\.png)'/g)].map((m) => m[1])
const expected = ['empty-appointment.png', 'empty-member.png', 'empty-ledger.png', 'empty-forbidden.png']

check('EmptyBlock 引用的插画数量不对', matches.length === 4, `实际 ${matches.length} 个`)
for (const name of expected) {
  const file = staticPath(name)
  if (!existsSync(file)) {
    failures.push(`缺素材 backend/static/${name}`)
    continue
  }
  const kb = Math.ceil(statSync(file).size / 1024)
  check(`${name} 体积 ${kb}KB 超过 100KB 门槛`, kb <= 100)
}

// ---------- 2. 表格空态确实接上了 ----------
for (const [rel, type] of [
  ['src/views/barber/member/index.vue', 'member'],
  ['src/views/barber/order/index.vue', 'appointment'],
]) {
  const src = read(rel)
  check(`${rel} 未使用 EmptyBlock`, src.includes('EmptyBlock'))
  check(`${rel} 空态用了错误的插画类型（应为 ${type}）`, new RegExp(`<EmptyBlock type="${type}"`).test(src))
  check(`${rel} 表格缺少 #empty 插槽`, /<template #empty>/.test(src))
}

// ---------- 3. 登录背景图配置指向真实文件 ----------
const config = readFileSync(resolve(projectRoot, 'backend/config.yaml'), 'utf8')
for (const key of ['login_bg', 'login_bg_mobile']) {
  const m = config.match(new RegExp(`^\\s+${key}:\\s*"([^"]*)"`, 'm'))
  if (!m) {
    failures.push(`config.yaml 缺少 ${key}`)
    continue
  }
  if (!m[1]) {
    failures.push(`${key} 为空，登录页会退回纯渐变`)
    continue
  }
  check(`${key} 指向的 backend/static/${m[1]} 不存在`, existsSync(staticPath(m[1])))
}

if (failures.length) {
  process.stderr.write(`smoke:visual 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('smoke:visual 通过（插画文件 4 / 表格空态 2 / 登录背景 2）\n')
