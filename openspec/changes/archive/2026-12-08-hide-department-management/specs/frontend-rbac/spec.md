## ADDED Requirements

### Requirement: 部门管理入口不进侧边栏但保留直达路由

侧边栏菜单 MUST NOT 渲染「部门管理」入口。`frontend/src/router/index.js` 中 `system` 分组下的 `dept` 叶子 MUST 保留（名称 `SystemDept`、组件 `@/views/system/dept/index.vue`、`meta.permission: 'departments:view'` 均不变），并 MUST 通过 `meta.hidden: true` 标记为「只走路由不进菜单」。

保留路由的理由是：部门表、接口与权限码本次都不删，运维仍需要一条能打开该页面的地址；恢复入口只需去掉 `meta.hidden`。菜单派生逻辑 MUST 继续由 `Layout.vue` 的 `meta.hidden` 分支过滤（该分支已存在，本次 MUST NOT 新增第二套过滤规则）。

#### Scenario: 管理员侧边栏不再出现部门管理

- **WHEN** 超级管理员（`isAdmin`）登录并展开「系统管理」分组
- **THEN** 组内叶子为「用户管理 / 角色管理 / 权限管理 / 字典管理 / 操作日志」，MUST NOT 出现「部门管理」

#### Scenario: 直达地址仍可打开部门管理页

- **WHEN** 持有 `departments:view` 的管理员在地址栏直接访问 `/system/dept`
- **THEN** 页面正常渲染部门树，路由不跳 404、不跳 403

#### Scenario: 无部门权限的用户直达被拦

- **WHEN** 不持有 `departments:view` 的用户直接访问 `/system/dept`
- **THEN** 路由守卫按既有规则跳转 403 页面，MUST NOT 渲染部门树

### Requirement: 数据范围选择器只提供全量与仅本人两档

角色编辑弹窗的「数据范围」选择器 MUST 只提供两个选项：`all`（标签「全部数据」，空值展示为「未配置（全量）」）与 `self`（标签「仅本人数据」）。`dept` / `dept_and_child` / `custom` 三档 MUST NOT 出现在选项中，随 `custom` 档出现的部门选择树 MUST NOT 渲染。

保存时提交的 `scope` 取值 MUST 落在 `all` / `self` 之内；`custom` 档专用的 `dept_ids` MUST NOT 再被提交（`collectDeptIds()` 与 `setRoleDataScope` 的部门集合入参一并移除）。

后端 `data-scope` 能力的五档语义 MUST 保持不变（`ApplyDataScope` 仍支持五档），本次只收窄**界面可选项**，MUST NOT 修改后端档位定义、MUST NOT 删除 `departments` 表或部门接口。

#### Scenario: 角色弹窗只列出两档

- **WHEN** 管理员打开任一角色的编辑弹窗并展开「数据范围」
- **THEN** 下拉只有「全部数据」与「仅本人数据」两项，MUST NOT 出现「本部门数据」「本部门及下级数据」「自定义部门数据」

#### Scenario: 选仅本人后保存生效

- **WHEN** 管理员把某角色的数据范围选为「仅本人数据」并保存
- **THEN** 提交体 `scope` 为 `self` 且不含 `dept_ids`，重新打开该角色时显示「仅本人数据」

#### Scenario: 不再渲染部门选择树

- **WHEN** 管理员展开「数据范围」并切换任一可用选项
- **THEN** 弹窗内 MUST NOT 出现带复选框的部门树，MUST NOT 因缺部门数据而请求 `/departments/tree`

### Requirement: 分配权限树不展示部门权限码

角色页「分配权限」弹窗的权限树 MUST NOT 包含 `departments:view` / `departments:create` / `departments:edit` / `departments:delete` 四项，`buildPermissionTree` 的入参 MUST 在做树之前按 `code` 前缀 `departments:` 过滤。

过滤 MUST 只发生在角色页，MUST NOT 改动共用模块 `frontend/src/utils/permissionTree.js`——「权限管理」列表页仍需要完整权限台账，隐藏台账会让已授出的部门权限无处可查。

#### Scenario: 分配权限弹窗无部门分组

- **WHEN** 管理员打开「分配权限」弹窗
- **THEN** 权限树不含「部门管理」分组，分组为「用户管理 / 角色管理 / 权限管理 / 字典管理 / 日志管理」等其余项

#### Scenario: 权限管理列表页仍保留部门权限台账

- **WHEN** 管理员打开「权限管理」列表页
- **THEN** 列表仍能查到 `departments:*` 四项，可用关键词「部门」筛出
