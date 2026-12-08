# 任务：默认落地页按权限选择 + 菜单按业务优先排序

全部改动集中在 `frontend/src/router/index.js` 一个文件，S 档 2 批：批 1 落地解析，批 2 顺序调整与验收。

路径均为本机 `/Users/bennywen/project/bennywen/lfd-crm`。**实现铁律（与 design.md 一致）**：

1. 只改 `frontend/src/router/index.js`；`Layout.vue` / `Login.vue` / `stores/app.js` MUST NOT 改。
2. 落地候选 MUST 从路由表推导，MUST NOT 新增「首页候选」常量数组。
3. `// 【gen:route】` 标记 MUST 保持在根路由 `children` 的最后一项之后（它是 `make gen group=` 的注入锚点）。
4. 主动访问无权限具体路由 → 403 的既有分支 MUST NOT 改动语义。
5. MUST NOT 触碰 `backend/**`、`mobile/**`、`miniapp/**` 与任何权限码。

## 1. 默认落地页解析（frontend/src/router/index.js）

- [x] 1.1 【frontend】删除根路由的 `redirect: '/system/user'`（约第 15 行），保留 `component: Layout` 与 `children`；`system` 分组自身的 `redirect: '/system/user'` MUST NOT 删。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run build`（退出码 0）。

- [x] 1.2 【frontend】在 `router.beforeEach` 里、`!token` 分支之后、无权限 403 判断之前，新增根路径解析分支：`if (to.path === '/') { next(resolveLandingPath()); return }`；新增 `resolveLandingPath()`：优先 `hasPermission('reports:view') → '/barber/report'`，否则按 `router.options.routes` 中根路由 `children` → 各组 `children` 顺序，跳过 `meta.hidden`，取第一个 `hasPermission(leaf.meta.permission)` 通过的叶子 `path`，都没有则 `'/403'`。`useAppStore()` 在函数内取（守卫里已有同名调用，注意不要重复声明）。另：`barber/data` 分组的 `redirect` 随首叶子改为 `/barber/report`（分组可达且与首项一致）。
      验证：`npm run build` 通过；`grep -n "redirect: '/system/user'" src/router/index.js` 仅命中 `system` 分组那一处。

## 2. 菜单顺序调整（frontend/src/router/index.js）

- [x] 2.1 【frontend】把 `system` 分组整块（`path: 'system'` 起至其 `}` 结束，含 5 个叶子）从 `children` 数组第一位移到 `barber/settings` 分组之后、`// 【gen:route】` 之前，最终顺序为：`barber/customer`（客户）→ `barber/trade`（交易）→ `barber/service`（服务）→ `barber/data`（数据）→ `barber/settings`（设置）→ `system`（系统管理）。各组内部结构与叶子 MUST NOT 改动。
      验证：`npm run build` 通过；`npm run lint` 退出码 0（含 `eslint-rules/menu-group.js`）。

- [x] 2.2 【frontend】把 `barber/data` 组内叶子顺序改为「统计报表（`/barber/report`）→ 存量导入（`/barber/import`）」，其余字段不变。
      验证：`npm run build`。

## 3. 验收（跨端）

- [x] 3.1 【frontend】`cd /Users/bennywen/project/bennywen/lfd-crm && make lint && make test` 退出码 0（`make test` 含后端 guard，用于证明未牵连后端），`cd frontend && npm run build` 退出码 0。
      验证：同上三条命令。

- [x] 3.2 【frontend】浏览器实测五项：① 管理员登录落在 `/barber/report`；② 侧边栏顺序为 客户 / 交易 / 服务 / 数据 / 设置 / 系统管理；③ 展开「数据」组，报表在导入之前；④ 直接访问 `/` 仍落到报表；⑤ 访问 `/system` 仍跳 `/system/user`（管理员）。
      验证：`cd frontend && npm run dev` + 浏览器逐项核对。

- [x] 3.3 【frontend】受限权限回退验证（不改库、不造账号）：在已登录会话里把 `localStorage.permissions` 临时改为 `["orders:view"]` 且 `userInfo.is_admin=false`，刷新 `/` 断言落点为 `/barber/order`；再改为 `[]` 断言落点为 `/403`；随后 MUST 还原原始 `permissions`（61 项）与 `is_admin=true`，并确认 `/` 仍落报表。另在同一受限态下直接访问 `/system/user`，断言仍跳 `/403`（证明落地回退不接管主动访问）。
      验证：浏览器逐项断言 URL，最后一轮确认「restored -> /barber/report，perms: 61」。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 登录落地页按权限选择且报表优先 / 店长登录落在报表 | `frontend/src/router/index.js` | `cd frontend && npm run dev`，管理员登录看 URL | 已确认 |
| 登录落地页按权限选择且报表优先 / 无报表权限落回首个有权页面 | 同上 | 同上，用只持 `orders:view` 的临时账号登录 | 已确认 |
| 登录落地页按权限选择且报表优先 / 完全没有业务权限进 403 | 同上 | 同上，用无页面权限的临时账号登录 | 已确认 |
| 登录落地页按权限选择且报表优先 / 管理员不依赖权限清单 | 同上 | 同上，管理员登录 | 已确认 |
| 登录落地页按权限选择且报表优先 / 直接访问无权限页面仍是 403 | 同上 | 同上，无 `users:view` 账号访问 `/system/user` | 已确认 |
| 登录落地页按权限选择且报表优先 / 分组自身重定向不受影响 | 同上 | 同上，访问 `/system` | 已确认 |
| 分组展示顺序按业务优先 / 管理员看到的顺序 | `frontend/src/router/index.js` | `cd frontend && npm run dev`，管理员看侧边栏 | 已确认 |
| 分组展示顺序按业务优先 / 数据组内报表在前 | 同上 | 同上，展开「数据」组 | 已确认 |
| 分组展示顺序按业务优先 / 权限过滤不改变相对顺序 | 同上 | 同上，用只持两项权限的账号看侧边栏 | 已确认 |
| 分组展示顺序按业务优先 / 分组可达性不受重排影响 | 同上 | 同上，逐一访问 `/system`、`/barber/data` 等分组路径 | 已确认 |
