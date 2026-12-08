## ADDED Requirements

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
