# 任务：收口部门管理（隐藏入口 / 收窄数据范围 / 过滤部门权限）

任务按**主文件**分组，每组是一次可独立提交的实现批次。S 档，2 批；每条任务都可单次会话完成并写出验证方式。

绝对路径均指本机仓库 `/Users/bennywen/project/bennywen/lfd-crm`。**实现铁律（与 design.md 一致）**：

1. 只改前端两个文件：`frontend/src/router/index.js` 与 `frontend/src/views/system/role/index.vue`。
2. MUST NOT 改 `frontend/src/layout/Layout.vue`（`meta.hidden` 分支已存在）、MUST NOT 改 `frontend/src/utils/permissionTree.js`（共用模块，权限管理列表页仍在用）。
3. MUST NOT 触碰 `backend/**`、`database/database.go` 的权限码声明、任何迁移、`openspec/specs/data-scope/` 与 `openspec/specs/department-hierarchy/`。
4. MUST NOT 删除 `frontend/src/views/system/dept/index.vue`（URL 仍可直达）。
5. 收窄的是**界面可选项**：后端 `data-scope` 五档语义与接口契约保持不变。

## 1. 菜单收口（frontend/src/router/index.js）

- [x] 1.1 【frontend】改 `/Users/bennywen/project/bennywen/lfd-crm/frontend/src/router/index.js`：给 `system` 分组下的 `dept` 叶子（`name: 'SystemDept'`）加 `meta.hidden: true`，其余字段（`path` / `name` / `component` / `meta.title` / `meta.icon` / `meta.permission: 'departments:view'`）MUST NOT 改动；在叶子上一行加注释「部门管理暂无业务接入，入口隐藏、路由保留可直达，见 hide-department-management」。MUST NOT 删除该叶子、MUST NOT 改 `system` 分组的 `redirect: '/system/user'`。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run build`（退出码 0）。

- [x] 1.2 【frontend】验证菜单与直达：`npm run dev` 后用超管登录，确认侧边栏「系统管理」组内无「部门管理」，其余五项仍在；地址栏直接访问 `/system/dept` 能正常渲染部门树（不 404、不 403）。
      验证：人工按上述三步核对；构建命令：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run dev`。

## 2. 数据范围与权限树收窄（frontend/src/views/system/role/index.vue）

- [x] 2.1 【frontend】改 `/Users/bennywen/project/bennywen/lfd-crm/frontend/src/views/system/role/index.vue`：`scopeOptions` 只保留 `{ label: '全部数据', value: 'all' }` 与 `{ label: '仅本人数据', value: 'self' }` 两项，删除 `dept_and_child` / `dept` / `custom` 三条；`el-select` 的 `placeholder` 保持「未配置（全量）」，使空值仍表达「未配置 = 全量」。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run build`。

- [x] 2.2 【frontend】同文件移除 `custom` 档的部门树与配套逻辑：删除模板里的 `<el-tree ref="deptTreeRef" ...>`、`deptTree` / `deptTreeRef` 声明、`loadDeptTree()` 及其调用、`collectDeptIds()`、`form.scope === 'custom'` 的空选校验分支；`setRoleDataScope` 调用改为只传 `{ scope: form.scope }`（不再传 `dept_ids`）；`getDepartmentTree` 若因此不再被引用，从 import 中一并去掉（MUST NOT 留未使用导入，否则 lint 报红）。`.scope-tip` 文案改为「未配置 = 全量可见；可选：全部数据 / 仅本人数据」。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run lint`（退出码 0，无 unused import）。

- [x] 2.3 【frontend】同文件在权限树建树前过滤部门权限：取完 `getAllPermissions` 的 `perms` 后先 `const visible = perms.filter((p) => !String(p.code || '').startsWith('departments:'))`，再 `permissionTree.value = buildPermissionTree(visible)`。MUST NOT 改 `@/utils/permissionTree`，MUST NOT 影响「权限管理」列表页。
      验证：`npm run build` 通过；`grep -n "departments:" frontend/src/utils/permissionTree.js` 仍只命中 `RESOURCE_LABELS` 里的一行（证明共用模块未动）。

- [x] 2.4 【frontend】人工确认三项：① 打开任一角色编辑弹窗，数据范围下拉只有「全部数据 / 仅本人数据」，切换时不再出现部门树、网络面板不再请求 `/api/departments/tree`；② 选「仅本人数据」保存后重开该角色仍显示「仅本人数据」，请求体 `scope=self` 且无 `dept_ids`；③ 打开「分配权限」弹窗，树内无「部门管理」分组，而「权限管理」列表页仍能查到 `departments:*` 四项。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run dev` + 浏览器人工核对上述三项。

## 3. 全量收口（跨端）

- [x] 3.1 【frontend】`cd /Users/bennywen/project/bennywen/lfd-crm && make lint` 与 `cd /Users/bennywen/project/bennywen/lfd-crm/frontend && npm run build` 均退出码 0；`make test` 保持绿（本变更不动后端，用于证明无回归）。若护栏报红，MUST 回头改方案，MUST NOT 改 `backend/internal/guard/**` 绕过。
      验证：`cd /Users/bennywen/project/bennywen/lfd-crm && make test && make lint && cd frontend && npm run build`。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 部门管理入口不进侧边栏但保留直达 / 管理员侧边栏不再出现部门管理 | `frontend/src/router/index.js` + `Layout.vue` 派生 | `cd frontend && npm run dev`，超管登录看「系统管理」分组 | 已确认 |
| 部门管理入口不进侧边栏但保留直达 / 直达地址仍可打开 | `frontend/src/router/index.js` | 同上，地址栏访问 `/system/dept` | 已确认 |
| 部门管理入口不进侧边栏但保留直达 / 无部门权限直达被拦 | `frontend/src/router/index.js` | 同上，用无 `departments:view` 的账号访问 `/system/dept` | 未覆盖（当前无缺少 departments:view 的账号；路由守卫规则沿用既有 403 逻辑未改） |
| 数据范围选择器只提供全量与仅本人 / 弹窗只列两档 | `frontend/src/views/system/role/index.vue` | `cd frontend && npm run dev`，打开角色编辑弹窗 | 已确认 |
| 数据范围选择器只提供全量与仅本人 / 选仅本人后保存生效 | 同上 | 同上，保存后重开并看请求体 | 已确认 |
| 数据范围选择器只提供全量与仅本人 / 不再渲染部门选择树 | 同上 | 同上，看网络面板无 `/departments/tree` | 已确认 |
| 分配权限树不展示部门权限码 / 无部门分组 | 同上 | 同上，打开「分配权限」弹窗 | 已确认 |
| 分配权限树不展示部门权限码 / 权限台账仍保留 | `frontend/src/utils/permissionTree.js`（不改） | 打开「权限管理」列表页搜索「部门」 | 已确认 |
