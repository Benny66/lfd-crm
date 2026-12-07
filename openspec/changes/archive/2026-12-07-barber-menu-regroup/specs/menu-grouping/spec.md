## ADDED Requirements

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

## MODIFIED Requirements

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
