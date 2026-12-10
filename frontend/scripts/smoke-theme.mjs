#!/usr/bin/env node
// PC 端品牌主题静态冒烟（openspec/changes/brand-color-single-source）。
//
// 守三件事：
//   1. store 优先消费后端下发的 primary_color（PC 与 H5 必须同色，不能各算一遍）；
//   2. 本地 canvas 提取仍在（老后端兜底路径不许被删）；
//   3. 主题变量仍是注入 :root 的那一套（Element Plus 换肤靠它）。
// 运行：npm run smoke:theme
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

const store = read('src/stores/app.js')

check('store 未消费后端 primary_color', store.includes('primary_color'))
check('applyBrandTheme 未接收后端主色参数', /applyBrandTheme\(logoUrl, primaryColor/.test(store))
check('系统信息未把主色传给 applyBrandTheme', /applyBrandTheme\(logo \|\| '', primary_color/.test(store))
check('未消费后端 danger_color（危险按钮会回落 Element 内置红）', store.includes('danger_color'))
check('危险色未注入 --el-color-danger', store.includes("'--el-color-danger': danger"))
check('后端主色未做格式校验（应只认 #rrggbb）', store.includes('/^#[0-9a-fA-F]{6}$/'))
check('老后端兜底被删（本地提取路径不见了）', store.includes('extractDominantColor(logoUrl)'))
check('无 logo 时未注入默认主色', store.includes('deriveThemeVars(DEFAULT_PRIMARY)'))

const colorExtract = read('src/utils/colorExtract.js')
check('deriveThemeVars 未派生 Element 主色', colorExtract.includes("'--el-color-primary': primary"))
check('DEFAULT_PRIMARY 取值变更', colorExtract.includes("export const DEFAULT_PRIMARY = '#1f6feb'"))

if (failures.length) {
  process.stderr.write(`smoke:theme 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('smoke:theme 通过（后端主色 / 兜底链 / 危险色 / Element 变量 4 组 10 项）\n')
