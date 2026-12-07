# frontend-menu-reload Specification

## Purpose

TBD - created by archiving change fix-menu-navigation-reload. Update Purpose after archive.

## Requirements

### Requirement: 开发环境切换菜单不得触发整页刷新

PC 管理端在开发环境（Vite dev server）下，用户点击侧边栏子菜单时 MUST 只发生 SPA 路由切换，MUST NOT 触发整页重载（浏览器重新请求 Document、应用状态与侧栏折叠状态被重置）。

根因 MUST 被消除，而非靠调大阈值或忽略日志掩盖：Element Plus 组件的样式 MUST 由 `main.js` 中已引入的全量样式表 `element-plus/dist/index.css` 提供，构建插件 MUST NOT 再向页面按需注入 `element-plus/es/components/*/style/css`——该按需注入会让 Vite 在首次访问某个此前未加载的路由时把新的样式路径当作新依赖、重新预构建并强制整页 reload。

生产构建产物行为 MUST 保持不变：组件样式完整性、主题色、图标均 MUST 与修复前一致；MUST NOT 通过移除 Element Plus 全量注册或删除全局样式表来规避问题。

#### Scenario: 冷启动后首次点击任一未访问过的子菜单
- **WHEN** 删除 `frontend/node_modules/.vite` 后启动 dev server，打开首页，首次点击一个本次会话从未打开过的子菜单
- **THEN** 页面 MUST NOT 整页重载（Network 中 MUST NOT 出现新的 Document 类型请求），dev server 终端 MUST NOT 输出 `new dependencies optimized` 或 `optimized dependencies changed`

#### Scenario: 连续切换多个子菜单
- **WHEN** 在同一会话内依次点击全部子菜单（含系统管理与业务模块）
- **THEN** 每次点击 MUST 只更新路由视图，侧边栏折叠状态、已展开的分组、页面滚动位置 MUST 保持不变，MUST NOT 出现任何整页刷新

#### Scenario: 组件样式仍然完整
- **WHEN** 打开任一列表页与表单页（含弹窗、表格、日期选择器、图标）
- **THEN** 组件外观 MUST 与修复前一致，MUST NOT 出现无样式裸 DOM；`npm run build` MUST 成功且构建产物中仍包含 Element Plus 样式

#### Scenario: 生产构建不受影响
- **WHEN** 执行 `npm run build`
- **THEN** 构建 MUST 成功，且 MUST NOT 引入新的构建告警或丢失样式；本变更 MUST NOT 改变任何业务组件的行为
