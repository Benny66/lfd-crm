# frontend-rbac Specification

## Purpose
把「后端 RBAC 已在 `router.go` 逐条接线、权限码已随登录返回，但前端菜单不过滤、按钮不隐藏、无权限路由无兜底」这一断链补上：侧边栏菜单从路由声明派生并按权限过滤，无权限的操作按钮从 DOM 中移除，无权限路由跳转 403、未匹配路由渲染 404；并把「前端用到的权限码必须在后端注册过」编译成会失败的 guard 测试。

## Requirements

### Requirement: 菜单必须由路由声明派生并按权限过滤

侧边栏菜单 MUST 从 `router.options.routes` 中 `path === '/'` 记录的 `children` 派生，呈现「分组容器 → 叶子页面」两级。过滤 MUST 分两步：先按每项 `meta.permission` 用 `hasPermission()` 过滤每组叶子，再丢弃叶子数为零的分组（空分组不得以空壳标题残留）。`meta.permission` 缺省的路由 MUST 视为「登录即可见」并保留。管理员（`isAdmin`）MUST 看到全部菜单。分组的层级结构 MUST 由 `menu-grouping` 能力约束（叶子禁止裸挂顶层）。

#### Scenario: 只被授予日志查看权限的用户

- **WHEN** 某用户仅拥有 `logs:view` 权限并登录
- **THEN** 侧边栏渲染「系统管理」分组，组内只有「操作日志」一项，其余叶子不渲染

#### Scenario: 分组下所有叶子均无权限

- **WHEN** 某用户对「系统管理」分组内全部叶子（`users:view`/`roles:view`/`permissions:view`/`dict:view`/`logs:view`）均无权限
- **THEN** 该分组整体不渲染，不留空分组标题

#### Scenario: 管理员不受过滤影响

- **WHEN** 以 `isAdmin` 为 true 的用户登录
- **THEN** 全部分组与其全部叶子渲染（管理员直通，不依赖 `permissions` 数组内容）

#### Scenario: 未声明权限码的公共叶子

- **WHEN** 某叶子路由的 `meta` 未声明 `permission`
- **THEN** 该叶子对所有已登录用户可见

### Requirement: 菜单数据源唯一，禁止硬编码副本

`frontend/src/layout/Layout.vue` MUST NOT 包含菜单路径字面量（如 `'/system/'`）。
添加新菜单项 MUST 只需修改 `frontend/src/router/index.js` 一处（用 `menu-grouping` 的两级结构：先定位归属分组，或新建分组）。

#### Scenario: AI 在 Layout 中新增一份菜单数组

- **WHEN** `Layout.vue` 出现 `'/system/'` 开头的路径字面量
- **THEN** guard 测试失败，提示菜单必须从路由声明派生

#### Scenario: 新增业务模块

- **WHEN** 通过 `make gen name=<模块> group=<分组>` 生成模块并注入路由
- **THEN** 菜单在该分组下自动出现并按权限过滤，无需改动 `Layout.vue`；自建分组时 URL 为 `/assets` 形态（见 `menu-grouping` 与 `ai-scaffold-codegen`）

### Requirement: 无权限路由必须跳转 403 页面且不得死循环

路由守卫 MUST 在 `to.meta.permission` 存在且 `hasPermission()` 为假时跳转 `/403`。
守卫的**白名单判断 MUST 先于权限判断**，`/login` 与 `/403` MUST 被无条件放行。

#### Scenario: 直接输入无权限页面的 URL

- **WHEN** 无 `users:view` 的用户直接访问 `/system/user`
- **THEN** 跳转 `/403` 并渲染 403 页面

#### Scenario: 403 页面自身不得触发重定向

- **WHEN** 用户被重定向到 `/403`，守卫再次执行
- **THEN** `/403` 命中白名单并被放行，**不得**再次跳转到 `/403`（无死循环）

#### Scenario: 未登录访问受保护路由

- **WHEN** 无 token 的用户访问 `/system/user`
- **THEN** 跳转 `/login`

### Requirement: 未匹配路由必须渲染 404 页面

路由表 MUST 包含 catch-all 兜底路由，渲染 404 页面。

#### Scenario: 访问不存在的路径

- **WHEN** 用户访问 `/no-such-page`
- **THEN** 渲染 404 页面，而非空白内容区

### Requirement: 无权限的操作按钮必须从 DOM 移除

`v-permission` 指令 MUST 在用户无对应权限时将该元素**从 DOM 中移除**
（`el.parentNode?.removeChild(el)`），而非使用 `v-show` 隐藏或 `disabled` 禁用。
指令 MUST 支持 `string` 与 `string[]` 两种取值，数组语义为「拥有任一即可」。

#### Scenario: 无删除权限的用户查看用户列表

- **WHEN** 用户缺少 `users:delete`
- **THEN** 每行的「删除」按钮**不存在于 DOM**（不可被 Tab 聚焦，不占布局空间）

#### Scenario: 多码任一满足

- **WHEN** 元素声明 `v-permission="['users:edit', 'users:create']"` 且用户拥有其中任一
- **THEN** 元素正常渲染

#### Scenario: 一个码都没有

- **WHEN** 用户对数组中所有码均无权限
- **THEN** 元素从 DOM 移除

### Requirement: 超管专属操作必须按 isAdmin 判断

后端以 `AdminRequired()`（而非权限码）保护的操作，前端 MUST 用 `appStore.isAdmin` 判断显隐，
MUST NOT 对其挂 `v-permission`（这类操作在权限表中没有对应码，挂码会被 guard 报红）。

#### Scenario: 清空操作日志按钮

- **WHEN** 渲染「清空操作日志」按钮（后端 `router.go` 以 `AdminRequired()` 保护）
- **THEN** 该按钮以 `v-if="appStore.isAdmin"` 控制显隐，非管理员看不到

### Requirement: 前端使用的权限码必须在后端注册过

前端使用的每个权限码 MUST 能在后端 `router.go` 的 `PermissionRequired("...")` 集合中找到。

扫描范围为 `frontend/src` 下 `.vue` / `.js` 中出现的 `v-permission="..."` 与 `meta.permission`。
本校验 MUST 为单向（前端 ⊆ 后端），MUST NOT 断言反向包含。

#### Scenario: 前端用了后端未注册的码

- **WHEN** 某 `.vue` 出现 `v-permission="'users:export'"`，而 `router.go` 中无 `PermissionRequired("users:export")`
- **THEN** guard 测试失败，指明文件、权限码与「后端缺失」方向

#### Scenario: 后端有码而前端未使用（不得误报）

- **WHEN** `router.go` 中存在 `PermissionRequired("roles:view")`，但前端没有对应的 `v-permission` 用法
- **THEN** guard 测试通过（反向不做断言）

#### Scenario: 移动端不在扫描范围内

- **WHEN** guard 收集前端权限码集合
- **THEN** 只扫描 `frontend/src`，不扫描 `mobile/src`（移动端无菜单与 RBAC 需求）

### Requirement: 前端权限过滤不得成为安全边界

菜单过滤与 `v-permission` MUST 仅被视为交互体验优化。后端 MUST 保留全部既有
`PermissionRequired` / `AdminRequired` 校验，前端过滤 MUST NOT 替代或弱化任何后端校验。

#### Scenario: 绕过前端直接调用接口

- **WHEN** 无 `users:delete` 的用户以有效 token 直接请求 `DELETE /api/users/:id`
- **THEN** 后端仍返回 403

### Requirement: 零可见菜单时不得白屏

当过滤后可见菜单数为 0 时，侧边栏 MUST 渲染空状态提示（如 `el-empty`），MUST NOT 呈现空白。

#### Scenario: 用户未被授予任何权限

- **WHEN** 某用户 `permissions` 为空数组并登录
- **THEN** 侧边栏显示空状态提示文案，而非无内容

### Requirement: 默认角色必须可开箱演示权限差异

「普通用户」角色 MUST 在种子数据中被授予 5 个 `:view` 只读权限，使 clone 后可直接对比
管理员与普通用户的菜单与按钮差异。

#### Scenario: 全新数据库初始化后以普通用户登录

- **WHEN** 数据库首次初始化，创建一个仅绑定「普通用户」角色的账号并登录
- **THEN** 该用户看到全部 5 个菜单，但增/删/改类按钮均不渲染

### Requirement: 护栏解析失效时必须报红而非静默通过

guard 测试 MUST 在权限码解析结果为空时以 `t.Fatalf` 失败，MUST NOT 当作「无引用」静默通过。

判定范围：从 `router.go` 解析出的后端码集合，或从 `frontend/src` 解析出的前端码集合，任一为空即 Fatal。

#### Scenario: 权限码写法变更导致正则失效

- **WHEN** `PermissionRequired` 被重构为变量传参（如 `PermissionRequired(consts.PermUserView)`），
  导致正则解析不到任何码
- **THEN** guard 测试 Fatal，提示「若权限码写法已变更，请同步更新本护栏的解析规则」

### Requirement: 文档对五件套的定位必须自洽

`README.md` 与 `AGENTS.md` 对 `views/system/` 五件套的定位描述 MUST 一致：
五件套是**开箱即用的能力实现**，但 MUST NOT 被描述为代码范例；新增业务模块的代码范例
MUST 唯一指向 `backend/_example/`。

#### Scenario: AI 在两份文档中读到矛盾指引

- **WHEN** 查阅 README 与 AGENTS.md 关于「新增模块参考谁」
- **THEN** 两份文档给出一致答案：`backend/_example/`

### Requirement: 零新依赖且纳入统一验证入口

本能力 MUST NOT 引入任何第三方前端或 Go 依赖（`v-permission` 为 Vue 原生指令，
guard 使用标准库 `regexp`）。新增 guard MUST 由 `make test` 一并执行。

#### Scenario: 依赖清单不变

- **WHEN** 本 change 落地后检查 `deps.yaml`
- **THEN** 无新增登记项

#### Scenario: 纳入统一验证入口

- **WHEN** 执行 `make test`
- **THEN** 新增的 `frontend_rbac_test.go` 随 guard 包一同执行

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

### Requirement: 登录落地页按权限选择且报表优先

访问根路径 `/` 时，系统 MUST 按下列优先级解析落点，MUST NOT 使用静态 `redirect` 直接指向某个固定页面：

1. 持有 `reports:view` → `/barber/report`；
2. 否则按菜单顺序（`router.options.routes` 中 `path === '/'` 记录的 `children` 顺序，分组内按叶子顺序）取第一个**可见**（无 `meta.hidden`）且 `hasPermission(meta.permission)` 通过的叶子；
3. 一个可用页面都没有 → `/403`。

候选来源 MUST 由路由表推导，MUST NOT 另写一份「首页候选」常量清单。解析 MUST 在全局守卫内完成，且 MUST 早于「无权限跳 403」的既有判断（根路径自身不声明 `permission`，因此不会被那条规则劫持）。

主动访问某个声明了 `permission` 的具体路由而缺该权限时，MUST 继续按既有规则跳 `/403`；本次不给这类访问做落地回退。

#### Scenario: 店长登录后落在统计报表

- **WHEN** 持有 `reports:view` 的用户登录（`Login.vue` 执行 `router.push('/')`）
- **THEN** 最终 URL 为 `/barber/report`，渲染统计报表页，MUST NOT 停留在 `/system/user`

#### Scenario: 无报表权限的账号落回第一个有权限的页面

- **WHEN** 不持有 `reports:view`、但持有 `orders:view` 的用户登录
- **THEN** 落点为菜单顺序中第一个通过权限判断的可见叶子（按当前顺序为 `/barber/order`），MUST NOT 进 `/403`

#### Scenario: 完全没有业务权限时进 403

- **WHEN** 用户不持有任何声明了 `permission` 的页面所需权限（且非管理员）
- **THEN** 落点为 `/403`，页面渲染「无权限」而 MUST NOT 出现白屏或死循环

#### Scenario: 管理员落地不依赖权限清单

- **WHEN** `isAdmin` 的管理员登录
- **THEN** 落点为 `/barber/report`（`hasPermission` 对管理员恒真）

#### Scenario: 直接访问无权限页面仍是 403

- **WHEN** 用户已在系统内，直接在地址栏访问一个自己没有权限的页面（如无 `users:view` 访问 `/system/user`）
- **THEN** 跳转 `/403`，行为与本次改动前一致，MUST NOT 被落地回退逻辑接管

#### Scenario: 分组自身重定向不受影响

- **WHEN** 用户直接访问 `/system`
- **THEN** 仍按 `system` 分组自身的 `redirect` 跳到 `/system/user`（有权限时），MUST NOT 改为落地页解析
