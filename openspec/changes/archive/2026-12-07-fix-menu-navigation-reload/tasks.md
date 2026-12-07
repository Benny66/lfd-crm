## 1. 修复按需样式注入（frontend）

- [x] 1.1 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/vite.config.js`：给 `AutoImport` 与 `Components` 两处插件里的 `ElementPlusResolver()` 都加 `{ importStyle: false }`，停止向页面按需注入 `element-plus/es/components/*/style/css`；`main.js` 的全量注册（`app.use(ElementPlus)`）与全局样式引入（`import 'element-plus/dist/index.css'`）MUST NOT 改动。
      验证：`grep -n "importStyle" /Users/shahao/Project/lfd-crm/frontend/vite.config.js` 命中两处且均为 `false`；`grep -n "element-plus/dist/index.css" /Users/shahao/Project/lfd-crm/frontend/src/main.js` 仍命中。

- [x] 1.2 【frontend】静态断言：确认不存在第二种按需样式注入来源（`grep -rn "element-plus/es/components" /Users/shahao/Project/lfd-crm/frontend/src /Users/shahao/Project/lfd-crm/frontend/vite.config.js` 无业务侧命中），并确认没有新增 `optimizeDeps` 之类的绕行配置（本变更 MUST NOT 用预声明依赖列表来掩盖根因）。
      验证：上述 grep 结果为空；`git diff frontend/vite.config.js` 只含 `importStyle: false` 两处新增。

- [x] 1.3 【frontend】构建与 lint：`cd /Users/shahao/Project/lfd-crm/frontend && npm run build` 与 `cd /Users/shahao/Project/lfd-crm && make lint` 均退出码 0，构建产物中仍包含 Element Plus 样式（构建日志或 dist 产物可验证）。
      验证：两条命令退出码 0。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| `frontend-menu-reload` / 冷启动后首次点击任一未访问过的子菜单 | 人工确认（浏览器 + dev server 终端） | `cd frontend && rm -rf node_modules/.vite && npm run dev`，人工动作：打开首页后首次点击一个本次会话未打开过的子菜单，确认 Network 无新增 Document 请求、终端无 `new dependencies optimized` | 人工确认 |
| `frontend-menu-reload` / 连续切换多个子菜单 | 人工确认（浏览器） | 同上 dev server，人工动作：依次点击全部子菜单，确认侧栏折叠状态、已展开分组、滚动位置均保持 | 人工确认 |
| `frontend-menu-reload` / 组件样式仍然完整 | 人工确认（浏览器目视） | 同上 dev server，人工动作：打开列表页与含弹窗/日期选择器/图标的表单页，确认无无样式裸 DOM | 人工确认 |
| `frontend-menu-reload` / 生产构建不受影响 | `frontend/vite.config.js`（配置层，无单测框架） | `cd frontend && npm run build` 且 `cd .. && make lint` | 人工确认 |
