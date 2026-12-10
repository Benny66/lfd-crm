#!/usr/bin/env node
// 品牌主题静态冒烟（openspec/changes/brand-color-single-source）。
//
// 守的是四件「改完很容易被改回去」的事：
//   1. Vant 主题变量必须被注入——少了这两行，全站按钮立刻回到 Vant 默认蓝；
//   2. .vue 里不许出现主题色字面值——回退值留着，等于「变量失效」永远暴露不出来；
//   3. 消费后端下发的主色——有人把 applyBrandTheme 改回「只认 logo」就退化；
//   4. 退出登录仍然是 danger——有人为了「全站一个色」把危险按钮也刷成主色。
// 运行：npm run smoke:theme
import { readFileSync, readdirSync, statSync } from 'node:fs'
import process from 'node:process'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const read = (rel) => readFileSync(resolve(root, rel), 'utf8')

const failures = []
const check = (label, ok, hint) => {
  if (!ok) failures.push(`${label}${hint ? ` —— ${hint}` : ''}`)
}

// ---------- 1. Vant 变量必须注入 ----------
const colorExtract = read('src/utils/colorExtract.js')
check('deriveThemeVars 未注入 --van-primary-color', colorExtract.includes("'--van-primary-color': primary"))
check('deriveThemeVars 未注入 --van-danger-color', colorExtract.includes("'--van-danger-color':"))
check('DANGER_COLOR 常量缺失或取值变更', colorExtract.includes("export const DANGER_COLOR = '#d64545'"))

// ---------- 2. .vue 里不许有主题色字面值 ----------
const FORBIDDEN = ['#1989fa', '#409eff', '#3f9bff', '#ee0a24']
const offenders = []
function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) {
      walk(p)
      continue
    }
    if (!p.endsWith('.vue')) continue
    const src = readFileSync(p, 'utf8')
    src.split('\n').forEach((line, i) => {
      // 注释行允许提到这些色值：改动的解释需要写出「原来是什么」
      const code = line.replace(/\/\/.*$/, '').replace(/\/\*.*?\*\//g, '')
      if (/^\s*\*/.test(line) || /<!--/.test(line)) return
      for (const c of FORBIDDEN) {
        if (code.toLowerCase().includes(c)) offenders.push(`${p.replace(root + '/', '')}:${i + 1} ${c}`)
      }
    })
  }
}
walk(resolve(root, 'src'))
check('存在硬编码主题色', offenders.length === 0, offenders.slice(0, 6).join(' / '))

// 装饰色盘允许有字面值，但必须与主题色分开存放
const palette = read('src/utils/palette.js')
check('装饰色盘文件缺失或被并入别处', palette.includes('ACTION_PALETTE'))

// ---------- 3. 消费后端下发的主色 ----------
const store = read('src/stores/app.js')
check('store 未消费 primary_color', store.includes('primary_color'))
check('applyBrandTheme 未接收后端主色参数', /applyBrandTheme\(logoUrl, primaryColor, dangerColor\)/.test(store))
check('store 未把系统信息里的主色传下去', /applyBrandTheme\(logo \|\| '', primary_color, danger_color\)/.test(store))
check('无 logo 时未注入默认主色（按钮会回到 Vant 默认蓝）', store.includes('deriveThemeVars(DEFAULT_PRIMARY)'))

// ---------- 3.5 品牌信息必须在应用根组件拉 ----------
// 曾只有 登录页/首页 拉 system/info：从分享链接或刷新直接进 /mine、/barber/orders，
// 主题变量从未注入，页面又回到 Vant 默认蓝红。根组件拉一次才算真正全局。
const appRoot = read('src/App.vue')
check('App.vue 未拉取系统信息（非首页直达时主题会丢失）', appRoot.includes('fetchSystemInfo'))

// ---------- 3.8 空状态必须走 EmptyState（brand-visual-assets） ----------
// Vant 默认灰插画与深藏青品牌色不在一个语言里；直接写 <van-empty 会绕过统一封装，
// 换图时又得满仓库找。EmptyState.vue 自己当然要用 van-empty，故排除自身。
const bareEmpty = []
function walkVue(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) {
      walkVue(p)
      continue
    }
    if (!p.endsWith('.vue')) continue
    if (p.endsWith('components/EmptyState.vue')) continue
    const src = readFileSync(p, 'utf8')
    if (/<van-empty[\s>]/.test(src)) bareEmpty.push(p.replace(root + '/', ''))
  }
}
walkVue(resolve(root, 'src'))
check('存在绕过 EmptyState 的裸 van-empty', bareEmpty.length === 0, bareEmpty.slice(0, 5).join(' / '))

// ---------- 4. 危险按钮保持 danger 语义 ----------
const mine = read('src/views/Mine.vue')
check('退出登录不再是 danger 按钮', /type="danger"[^>]*@click="handleLogout"/.test(mine))

if (failures.length) {
  process.stderr.write(`smoke:theme 失败 ${failures.length} 项：\n${failures.map((f) => `- ${f}`).join('\n')}\n`)
  process.exit(1)
}
process.stdout.write('smoke:theme 通过（Vant 变量 / 无硬编码 / 后端主色 / 全局注入 / 空状态封装 / 危险语义 6 组 14 项）\n')
