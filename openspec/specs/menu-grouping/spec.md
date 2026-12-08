# menu-grouping Specification

## Purpose

前端侧边栏菜单从一级平铺升级为「分组容器 + 叶子页面」两级的能力：路由嵌套声明、Layout 分组渲染与空分组隐藏、`make gen` 的分组注入，以及把「菜单必须归组」编译成 ESLint 红灯的结构护栏。

## Requirements

### Requirement: 菜单呈两级分组结构且 URL 保持不变

`path === '/'` 路由的 `children` MUST 采用两层结构：外层为分组容器（有 `path` + `meta.title` + `meta.icon`，无 `component`、无 `name`），内层为叶子页面。存量「系统管理」五件套（用户/角色/权限/字典/日志）MUST 收进 `path: 'system'` 的分组。理发店业务 MUST 按功能域分为「客户」「交易」「服务」「数据」「设置」五个分组，不得再使用单一的「理发店」大分组承载全部业务页面。

每个分组的首个叶子 MUST 使用空串 path（Vue Router 默认子路由），或分组自身声明 `redirect`，使直接访问分组路径（如 `/assets`、`/barber/customer`）渲染目标页面而非 404。

分组化只改变菜单结构，MUST NOT 改变任何叶子的 `path`、`name` 与 `meta.permission`：存量 URL（如 `/system/user`、`/barber/order`）与权限码（如 `users:view`、`orders:view`）MUST 保持完全一致。

#### Scenario: 访问迁移后的系统管理页面

- **WHEN** 用户访问 `/system/user`

- **THEN** URL、路由名与权限校验结果与改动前完全一致（分组只改变了菜单结构，不改变寻址）

#### Scenario: 直接访问分组路径

- **WHEN** 用户直接输入 `/assets`（`assets` 分组的首叶子 `path: ''`）

- **THEN** 渲染该分组的首叶子页面，而非 404

#### Scenario: 分组容器不带组件与路由名

- **WHEN** 检查 `path === '/'` 下的分组节点声明

- **THEN** 分组节点只有 `path` 与 `meta`，没有 `component`、没有 `name`

#### Scenario: 理发店业务改由五个功能域分组承载

- **WHEN** 以管理员身份登录并展开侧边栏

- **THEN** 依次可见「客户」「交易」「服务」「数据」「设置」五个分组，客户档案在「客户」下，订单/储值与次卡充值/次卡/积分在「交易」下，服务项目在「服务」下，存量导入在「数据」下，门店配置在「设置」下

#### Scenario: 重排后存量 URL 不变

- **WHEN** 直接访问 `/barber/order`、`/barber/member`、`/barber/stored-value`

- **THEN** 渲染与重排前相同的页面，URL 与权限码均未变化

#### Scenario: 访问理发店根路径

- **WHEN** 用户访问 `/barber`

- **THEN** 重定向到 `/barber/member`（客户档案），不出现 404

### Requirement: 侧边栏按分组渲染叶子并丢弃空分组

Layout.vue 的菜单 MUST 先按 `meta.permission` 过滤每组叶子（缺省可见、`isAdmin` 直通），再丢弃叶子数为零的分组，最后渲染为 `el-sub-menu`（分组，仅展开/收起）与 `el-menu-item`（叶子）两级。

分组 MUST 不可被点击导航（纯容器）。过滤后总可见菜单数为 0 时 MUST 渲染空态提示（沿用 `frontend-rbac` 的「零可见菜单不得白屏」）。

#### Scenario: 只被授予部分叶子

- **WHEN** 某用户仅拥有 `logs:view`

- **THEN** 「系统管理」分组渲染且内部只有「操作日志」一项

#### Scenario: 分组下叶子全无权限

- **WHEN** 某用户对「系统管理」下全部叶子（`users:view`/`roles:view`/…）均无权限

- **THEN** 「系统管理」分组整体不渲染，不留空壳标题

#### Scenario: 管理员看到全部分组与叶子

- **WHEN** 以 `isAdmin` 为 true 的用户登录

- **THEN** 所有分组与其全部叶子渲染，管理员直通不依赖 `permissions` 数组

#### Scenario: 点击分组不导航

- **WHEN** 用户点击分组标题（`el-sub-menu`）

- **THEN** 仅展开/收起子项，不触发路由跳转

#### Scenario: 全部菜单不可见时

- **WHEN** 过滤后可见分组数为 0

- **THEN** 侧边栏渲染空态提示，不呈现空白

### Requirement: 菜单结构由 ESLint 规则强制

项目 MUST 提供作用于 `frontend/src/router/index.js` 的 ESLint 自定义规则（AST 层，非 Go guard），把下列「菜单卫生」要求编译为红灯；规则解析不到根路由时必须报错而非静默放行：

- `path === '/'` 的 children 中，叶子（无 `children` 属性）禁止裸挂顶层，除非 `meta.standalone === true`

- 分组节点必须有非空 `meta.title` 与 `meta.icon`

- 分组的 `children` 不得为空

- 叶子必须有 `meta.title`、`meta.icon`、`meta.permission`

- 分组必须可达：存在 `path: ''` 的子项或分组自身声明了 `redirect`

#### Scenario: AI 把新模块裸挂在顶层

- **WHEN** 某 AI 在 `path === '/'` 的 children 顶层直接加一条无 `children` 的路由

- **THEN** `make lint` 报错，提示「菜单项必须归属于分组」，并指向报错行

#### Scenario: 分组缺图标或标题

- **WHEN** 分组节点声明了 `children` 但 `meta` 缺 `icon` 或 `title` 为空串

- **THEN** `make lint` 报错，指明分组位置与缺失字段

#### Scenario: 空分组

- **WHEN** 分组节点的 `children` 为空数组

- **THEN** `make lint` 报错，提示移除空分组

#### Scenario: 叶子缺权限码

- **WHEN** 叶子页面缺少 `meta.permission`

- **THEN** `make lint` 报错，提示补充权限码

#### Scenario: 规则解析失效时不得静默通过

- **WHEN** `router/index.js` 的路由声明写法变化，导致规则找不到根路由对象

- **THEN** 规则报错提示「路由结构写法可能已变更」，而非当作「无违规」放行

### Requirement: make gen 支持把新模块注入分组

`make gen` MUST 支持 `group=<分组 path>` 参数：

- 指定一个**已存在**的分组时，把新模块作为叶子注入该分组的 `children`

- **未指定**或分组不存在时，新建一个分组（分组 `path` 取模块复数名，首叶子 `path: ''`），使新模块 URL 保持为 `/assets` 形态

- 生成完成后提示中 MUST 输出最终 URL 与「把 `title` 换成中文」的 TODO

#### Scenario: 注入已有分组

- **WHEN** 执行 `make gen name=asset_category group=asset`

- **THEN** 新叶子注入 `path: 'asset'` 分组的 `children`，URL 为 `/asset/asset_category`（子 path 取模块复数名），已有分组其他叶子不受影响

#### Scenario: 未指定 group 时自建分组

- **WHEN** 执行 `make gen name=asset`（不带 `group`）

- **THEN** 生成 `path: 'assets'` 的新分组 + 首叶子 `path: ''`，URL 为 `/assets`，与改动前 `make gen` 的寻址一致

#### Scenario: 自建分组的菜单合法可过 lint

- **WHEN** 执行上述自建分组后运行 `make lint`

- **THEN** 不触发「裸挂顶层/缺字段」等结构违规

#### Scenario: 注入已有分组不破坏结构

- **WHEN** 注入目标分组含多个既有叶子

- **THEN** 生成器在数组边界内插入，既有叶子与注释不被破坏，`make lint` 与 `make test` 均通过

### Requirement: 单个分组的叶子数不得超过 6 个

`path === '/'` 下每个分组的 `children` 叶子数 MUST ≤ 6（`meta.hidden: true` 的下钻页不计入）。超过 6 个时 MUST 按功能域拆成多个一级分组，而不是继续向同一分组追加。

该约束 MUST 由 `eslint-rules/menu-group.js` 在 AST 层强制，报错文案 MUST 指明该分组当前叶子数与拆分方向（按功能域拆组），不得只报「超过上限」。

#### Scenario: 分组叶子数超限

- **WHEN** 某个分组声明了 7 个及以上可见叶子
- **THEN** `make lint` 报错，指出该分组、当前叶子数与「按功能域拆分为多个分组」的处理方式

#### Scenario: 下钻页不计入上限

- **WHEN** 某分组有 6 个可见叶子 + 1 个 `meta.hidden: true` 的详情页
- **THEN** 不报错（隐藏下钻页不占用菜单宽度）

#### Scenario: 拆分后重新通过

- **WHEN** 把 7 个叶子按功能域拆成两个分组（如 4 + 3）
- **THEN** `make lint` 通过，且所有叶子 URL 与权限码保持不变

### Requirement: 分组展示顺序按业务优先、系统管理置末

侧边栏分组 MUST 按下列顺序呈现（顺序即 `router.options.routes` 中根路由 `children` 的数组顺序，`Layout.vue` MUST NOT 另写排序表）：

| 序 | 分组 | 依据 |
|---|---|---|
| 1 | 客户 | 开单前第一动作是找客户 |
| 2 | 交易 | 门店营收主流程，频次最高 |
| 3 | 服务 | 服务留档与价目维护 |
| 4 | 数据 | 经营复盘；组内「统计报表」在「存量导入」之前 |
| 5 | 设置 | 低频配置 |
| 6 | 系统管理 | 仅超管使用，MUST 位于最后 |

`系统管理` MUST NOT 出现在第一项。分组内「统计报表」MUST 排在「存量导入」之前，与默认落地页保持一致。

#### Scenario: 管理员看到的顺序

- **WHEN** 管理员登录后展开侧边栏
- **THEN** 自上而下依次为「客户 / 交易 / 服务 / 数据 / 设置 / 系统管理」

#### Scenario: 数据组内报表在前

- **WHEN** 管理员展开「数据」分组
- **THEN** 第一项为「统计报表」，第二项为「存量导入」

#### Scenario: 权限过滤不改变相对顺序

- **WHEN** 只持有 `orders:view` 与 `reports:view` 的用户登录
- **THEN** 侧边栏只保留「交易」「数据」两个分组，且「交易」仍排在「数据」之前（过滤只删项，不重排）

#### Scenario: 分组可达性不受重排影响

- **WHEN** 重排后直接访问 `/system`、`/barber/data` 等分组路径
- **THEN** 仍按各分组自身的 `redirect` 或首叶子空 `path` 渲染目标页面，MUST NOT 404
