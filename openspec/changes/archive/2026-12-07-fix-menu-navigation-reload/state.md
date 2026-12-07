# 变更状态

mode: fast（已声明降档：根因定位到配置层，修复面 = 1 个配置文件、无数据结构、无鉴权、任务 ≤6，原声明 standard/M 属根因未定时的保守起步）
档位: S
形态: PC 管理端（frontend/）开发环境菜单切换整页刷新的缺陷修复
技术栈: Vue 3 + Vite + Element Plus + Vue Router 4；关键依赖 unplugin-vue-components / unplugin-auto-import 的 ElementPlusResolver
验收方式: 冷启动（rm -rf node_modules/.vite）后启动 dev，逐一点击全部子菜单，Network 无新增 Document 请求、终端无 `new dependencies optimized`；npm run build + make lint 通过；组件样式无丢失（全局主题色与图标正常）
更新: 2026-12-07

假设：
- 形态：问题出现在 PC 管理端 `frontend/`，不是移动端 `mobile/`
- 技术栈：Vite dev server（若用户实际在打包产物里复现，则本假设不成立，需改判为 SPA fallback 分支）
- 验收方式：以「首次点击未访问过的子菜单不再整页 reload」为唯一可判定标准；dev HMR 属浏览器行为，无法自动化，由人工执行
