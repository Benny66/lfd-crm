# stylist-management Specification

## Purpose

TBD - created by archiving change add-stylist-management. Update Purpose after archive.

## Requirements

### Requirement: 通用店内员工模型与岗位类型

系统 MUST 提供独立的通用员工表 `models.BarberStaff`（显式 `TableName()` 为 `barber_staff`，避免 GORM 复数化歧义），内嵌 `BaseModel`，字段 MUST 包含：

- `StaffNo string`：工号，`size:32`，唯一且非空；
- `Name string`：员工姓名，`size:50`，非空；
- `Phone string`：联系电话，`size:20`，可空；
- `StaffType string`：岗位类型，`size:20`，非空；
- `UserID *uint`：关联登录账号 `users.id`，可空（`NULL` = 未关联），非空值唯一；
- `Status int`：1 在岗 / 0 停用，默认 1；
- `Sort int`：排序值，默认 0。

岗位类型 MUST 使用字符串枚举（而非整数）：`barber`（发型师）、`manager`（店长）、`receptionist`（前台）、`technician`（技师）。系统 MUST 定义对应常量与服务层白名单；新增岗位 MUST 只需新增常量与白名单项，MUST NOT 改表结构或做数据迁移。

`UserID` MUST NOT 建物理外键；引用完整性由服务层校验。一个登录账号最多关联一名员工，允许多个员工处于未关联状态。

员工模型 MUST 注册进 `backend/database/database.go` 的 `AutoMigrate` 列表，并满足 `Test_AllModelsRegisteredInAutoMigrate`（正向与反向检查均通过）。

#### Scenario: 员工表字段与约束生效

- **WHEN** 对空库执行数据库初始化后写入两名员工：A 关联 `user_id=7`、B 未关联（`user_id = NULL`）
- **THEN** 两行 MUST 成功写入；B 的 `user_id` MUST 为 `NULL`；再写一名 `user_id=7` 的员工 MUST 被唯一索引拒绝

#### Scenario: 岗位类型只加枚举不改表

- **WHEN** 比对岗位类型定义与数据库表结构
- **THEN** 四个岗位 MUST 为字符串常量 `barber` / `manager` / `receptionist` / `technician`；新增第五种岗位 MUST 只改常量与白名单，MUST NOT 新增列或迁移数据

#### Scenario: 模型注册与护栏通过

- **WHEN** 执行 `Test_AllModelsRegisteredInAutoMigrate`
- **THEN** 测试 MUST 通过：`BarberStaff` 内嵌 `BaseModel` 且出现在 `AutoMigrate` 列表中，MUST NOT 因漏注册导致表不存在

### Requirement: 一次性幂等历史迁移

系统 MUST 在员工表由 AutoMigrate 新建时（迁移前 `Migrator().HasTable(&models.BarberStaff{}) == false`）执行一次历史迁移；表已存在的后续启动 MUST NOT 再执行迁移。

迁移 MUST 在单个数据库事务内完成：

1. 取 `barber_orders.stylist_id` 与 `barber_haircut_records.stylist_id` 中全部 `> 0` 的 id 之并集，`id = 0` MUST 跳过；
2. 对每个旧 id，若已存在 `user_id = 旧 id` 的员工则复用其 id，否则新建一条员工（`staff_type = barber`、`user_id = 旧 id`、`staff_no = MIG-<旧id>`、`status = 1`）；
3. 按 `旧 user.id → 新 staff.id` 映射更新两张表的 `stylist_id`。

迁移 MUST 幂等：重复执行 MUST NOT 产生重复员工、MUST NOT 重复改写；MUST NOT 新建登录用户、MUST NOT 删除用户；MUST NOT 改动历史订单的金额、项目名、单价快照或任何余额 / 积分 / 流水。

#### Scenario: 首次升级迁移两表 stylist_id

- **WHEN** 员工表尚不存在，库中订单引用 `stylist_id=7`、理发记录引用 `stylist_id=9`，执行数据库初始化
- **THEN** 员工表 MUST 新增两条 `staff_type=barber`、`user_id` 分别为 7 与 9 的员工；订单与理发记录的 `stylist_id` MUST 分别更新为这两名员工的新 `staff.id`；MUST NOT 新建用户

#### Scenario: 历史 stylist_id=0 跳过

- **WHEN** 历史订单中存在 `stylist_id = 0` 的行，执行首次迁移
- **THEN** 该行 MUST 保持 `stylist_id = 0`，MUST NOT 为它创建 `user_id=0` 的员工；该行在订单列表仍显示「未指定」

#### Scenario: 重复执行迁移幂等

- **WHEN** 首次迁移后再次启动服务，或在同一库上强制再执行一次迁移函数
- **THEN** 员工表行数 MUST 不变、MUST NOT 新增重复员工；订单 / 理发记录的 `stylist_id` MUST 保持为新 staff.id，MUST NOT 被再次改写

#### Scenario: 已有同 user_id 员工时复用

- **WHEN** 店长已手工创建一名 `user_id=7` 的员工，随后执行首次迁移，且订单引用 `stylist_id=7`
- **THEN** 迁移 MUST 复用该员工（MUST NOT 新建第二条同 `user_id` 员工），订单 `stylist_id` MUST 更新为该员工的 id

#### Scenario: 迁移不动历史金额与快照

- **WHEN** 一个历史订单含金额、项目名与 `unit_price_cents` 快照，执行首次迁移
- **THEN** 该订单的金额、项目名与单价快照 MUST 与迁移前完全一致；MUST NOT 产生任何余额 / 积分变动或流水

### Requirement: 数据范围 self 档按 resource 分流

`services.ResolveDataScope(userID uint, isAdmin bool, resource string) (*models.DataScope, error)` 的**函数签名 MUST 保持不变**；`middleware.DataScope` 与所有路由接线 MUST NOT 改动。

在 `case models.DataScopeSelf` 分支中，系统 MUST 调用新增的 `resolveSelfID(userID uint, resource string) (uint, error)`：

- 当 `resource` 为 `orders` 或 `haircut_records` 时，MUST 查询当前用户关联的**启用员工**并返回其 `staff.id`；未找到时 MUST 返回 `0`，由 `ApplyDataScope` 产出空集（fail-closed），MUST NOT 降级为 `user.id` 或全量；
- 当 `resource` 为其他值（`users`、`recharges`、`balance_ledgers`、`cards`、`points_ledgers`、`import_batches` 等）时，MUST 原样返回 `userID`，语义与既有实现完全一致。

`ApplyDataScope` 与 `ScopeColumns` MUST NOT 修改；订单与理发记录仍传 `ScopeColumns{Owner: "stylist_id"}`。`isAdmin` 直通 `{All:true}`、未配置规则 `{All:true}`、多规则并集、未知档位 fail-closed 等既有语义 MUST NOT 改变。

#### Scenario: 订单 self 档按 staff.id 过滤

- **WHEN** 用户 u（非管理员，角色 self 档）关联员工 s，订单表中分别有 `stylist_id=s.id` 与 `stylist_id=其他员工.id` 的行，请求订单列表
- **THEN** 返回的订单 MUST 只含 `stylist_id=s.id` 的行；MUST NOT 因 `s.id != u.id` 而返回空集

#### Scenario: 理发记录 self 档按 staff.id 过滤

- **WHEN** 同上用户请求理发记录列表
- **THEN** 返回的记录 MUST 只含 `stylist_id=s.id` 的行

#### Scenario: 其他资源 self 档仍按 user.id

- **WHEN** 同一用户请求充值记录、次卡、积分流水或用户列表（各自 self 档）
- **THEN** 过滤条件 MUST 仍使用 `user.id`（如 `operator_id = userID`、`users.id = userID`），MUST NOT 改用 staff.id，结果 MUST 与改造前一致

#### Scenario: 无关联启用员工时 self 档为空集

- **WHEN** 非管理员用户没有关联员工（或关联员工已停用），角色为 self 档，请求订单列表
- **THEN** `resolveSelfID` MUST 返回 `0`，列表 MUST 为空（fail-closed）；MUST NOT 回退成 `user.id` 匹配，MUST NOT 返回全量

### Requirement: 候选与取名口径统一到员工表

`GetStylistList()` MUST 从 `barber_staff` 查询候选，条件为 `staff_type = barber AND status = 1`；若员工有关联账号，还 MUST 要求该账号 `status = 1`（已禁用账号的员工不进候选）。结果 MUST 按 `staff.id ASC` 排列。

`Stylist` 结构 MUST 继续以 JSON 字段 `id`、`real_name`、`username` 下发：`id` 为 `staff.id`，`real_name` 取 `staff.name`，`username` 取关联账号的 `username`（未关联时为空串）。前端 `consume/index.vue` 的 `:label="s.real_name || s.username"` 表达式 MUST NOT 修改，本需求通过后端补发 `username` 修复显示数字 id 的缺陷。

系统 MUST 提供 `GetStaffDisplayNames(ids []uint) map[uint]string`，取名链固定为：`staff.name` 去空格非空 → 关联账号 `users.real_name` → 关联账号 `users.username` → `staff.id` 字符串。开单候选、订单列表 / 详情、报表业绩明细、理发记录列表 MUST 全部使用这条链；报表 MUST NOT 按岗位类型过滤历史数据，取消关联或改岗 MUST NOT 抹掉历史业绩名字。

`stylist_id = 0` 的历史订单 MUST 继续显示「未指定」（`StylistUnassigned`）。

#### Scenario: 候选只含在岗发型师且账号启用

- **WHEN** 库中含：发型师在岗且账号启用、发型师在岗但账号禁用、发型师已停用、店长在岗（关联账号启用）四类员工，调用 `GET /api/stylists`
- **THEN** 候选 MUST 只含第一类；其余三类 MUST NOT 出现

#### Scenario: 候选补发 username 修复 id 显示

- **WHEN** 某发型师 `staff.name` 为空、关联账号 `username` 为 `demo_stylist_alan`，前端用既有表达式渲染下拉框
- **THEN** 候选行 MUST 含 `username: "demo_stylist_alan"`，下拉框 MUST 显示该 username，MUST NOT 显示数字 id

#### Scenario: 订单列表与详情从员工表取名

- **WHEN** 订单 `stylist_id` 指向某员工，其 `staff.name` 为「阿伦」、关联账号 `real_name` 为「阿伦（账号）」
- **THEN** 订单列表与详情的 `stylist_name` MUST 均为「阿伦」（员工表优先），MUST NOT 取账号姓名

#### Scenario: 未关联账号或未填姓名时兜底

- **WHEN** 某员工 `staff.name` 为空且未关联账号，其 id 为 `42`；另一员工 `name` 为空但关联账号 `real_name=米娅`
- **THEN** 前者名字 MUST 为字符串 `"42"`，后者 MUST 为「米娅」；报表与理发记录 MUST 与订单使用同一结果

#### Scenario: 取消关联或改岗不影响历史名字

- **WHEN** 一名发型师已有区间内业绩，店长将其岗位改为 `receptionist` 或解绑登录账号，随后请求报表
- **THEN** 该发型师的历史业绩行 MUST 仍存在且 `stylist_name` 与变更前一致；报表聚合数值 MUST NOT 变化

#### Scenario: 未指定订单仍显示未指定

- **WHEN** 历史订单 `stylist_id = 0`，请求订单列表或详情
- **THEN** `stylist_name` MUST 仍为「未指定」，MUST NOT 因迁移或取名改造改变

### Requirement: 店长员工管理页与接口

系统 MUST 提供独立页面 `/barber/staff`，归入既有 `barber/settings` 分组、与 `store-config` 并列，MUST NOT 裸挂顶层或新建分组。页面 MUST 提供员工列表（工号 / 姓名 / 岗位 / 状态 / 关联账号）、新增员工、编辑岗位与状态、关联登录账号、解绑登录账号。

后端 MUST 提供 `/api/staff` 路由组：

| 方法与路径 | 权限码 | 说明 |
|---|---|---|
| `GET /api/staff` | `staff:view` | 员工列表，返回全部员工（含停用），带 `user_id` / `username` |
| `POST /api/staff` | `staff:edit` | 新增员工 |
| `PUT /api/staff/:id` | `staff:edit` | 编辑岗位与状态 |
| `PUT /api/staff/:id/link-user` | `staff:edit` | 关联登录账号 |
| `PUT /api/staff/:id/unlink-user` | `staff:edit` | 解绑登录账号 |

新增员工 MUST 校验工号唯一、姓名非空且 ≤50 字、岗位在白名单内；可创建未关联账号的员工。编辑 MUST 只接受岗位与状态，MUST NOT 改姓名 / 工号 / `user_id`。关联账号 MUST 校验目标用户存在且未被其他员工关联；解绑 MUST 只置 `user_id = NULL`，MUST NOT 删除用户、MUST NOT 改写订单 / 理发记录的 `stylist_id`。

权限不足 MUST 返回 HTTP 状态码 `403` 且业务码 `403`；业务校验失败 MUST 返回 HTTP `200` 与业务码 `400`。

#### Scenario: 员工列表含岗位状态与关联账号

- **WHEN** 店长打开员工管理页，库中有发型师 / 店长 / 前台 / 技师四类员工且部分未关联账号
- **THEN** 列表 MUST 展示全部员工（含 `status=0`），每行 MUST 含工号 / 姓名 / 岗位 / 状态 / 关联账号（未关联显示为空）

#### Scenario: 新增员工可未关联账号

- **WHEN** 店长新增一名岗位为 `technician`、未关联登录账号的员工
- **THEN** 返回 HTTP `200` 与业务码 `200`；员工 MUST 写入且 `user_id = NULL`；该员工 MUST NOT 出现在发型师候选中

#### Scenario: 编辑岗位与状态

- **WHEN** 店长把一名发型师的岗位改为 `receptionist` 并把状态改为 0
- **THEN** 该员工的 `staff_type` / `status` MUST 更新；该员工 MUST NOT 再出现在发型师候选；其历史订单的 `stylist_id` MUST 保持不变

#### Scenario: 关联账号且禁止重复关联

- **WHEN** 店长把用户 u 关联到员工 s1，随后尝试把同一用户关联到员工 s2
- **THEN** 第一次 MUST 成功且 s1.user_id = u.id；第二次 MUST 返回 HTTP `200` 与业务码 `400`，s2 MUST 保持未关联

#### Scenario: 解绑账号不影响订单归属

- **WHEN** 店长解绑某发型师的登录账号，该员工已有订单
- **THEN** 该员工 `user_id` MUST 变为 `NULL`；订单 `stylist_id` MUST 仍指向该员工；该员工的名字 MUST 仍取 `staff.name`

#### Scenario: 缺少权限时管理接口被拒

- **WHEN** 只持有 `stylists:view` 的账号调用员工列表或任一写接口
- **THEN** 五个接口均返回 HTTP 状态码 `403` 且业务码 `403`，MUST NOT 读取或修改任何员工

### Requirement: 权限注册、护栏与边界

系统 MUST 新增 `staff:view` 与 `staff:edit` 两个权限码，并在 `backend/database/database.go` 的 `【gen:permissions】` 块中注册。既有 `initBaseData` 的 `syncRolePermissions` MUST 自动把新码授予 admin 角色（全部权限）与 user 角色（全部 `:view`），MUST NOT 另行手工重授权既有角色。

`GET /api/staff` 使用 `staff:view`；系统 MUST 在 `backend/internal/guard/datascope_wiring_test.go` 的 `dataScopeExemptResources` 中以 `staff` 为键登记豁免并写明理由「员工名册是全局配置数据，无归属维度，收窄会让店长看不到需要管理的员工」。MUST NOT 修改 guard 的判定逻辑、正则或其他豁免项。

系统 MUST NOT：删除登录用户、改 `users` 既有 CRUD 与字段、引入门店维度（`store_id`）、改报表聚合公式、迁移历史订单金额 / 项目名 / 单价快照、产生余额 / 积分变动或流水、新增依赖。

#### Scenario: 新权限码注册并自动授权

- **WHEN** 执行数据库初始化并查询 `permissions` 与 `role_permissions`
- **THEN** `staff:view` 与 `staff:edit` MUST 各有一条权限记录；admin 角色 MUST 同时拥有两者，user 角色 MUST 拥有 `staff:view` 且 NOT 拥有 `staff:edit`

#### Scenario: 三项护栏全绿

- **WHEN** 执行 `Test_PermissionCodesRegisteredInBaseData`、`Test_AllModelsRegisteredInAutoMigrate`、`Test_DataScopeWiringOnReadRoutes` 与 `Test_FrontendPermissionCodesRegisteredInBackend`
- **THEN** 四项 MUST 全部通过：`staff:view`/`staff:edit` 已在权限块注册、员工模型已进迁移列表、`staff` 已登记数据范围豁免、前端权限码后端存在

#### Scenario: 既有能力零回归

- **WHEN** 比对改造前后的用户 CRUD、订单金额 / 项目快照、报表聚合公式与余额 / 积分流水
- **THEN** 这些能力的行为与数据 MUST 与改造前一致；MUST NOT 出现用户被删除、`store_id` 字段、余额 / 积分变动或流水

### Requirement: 员工管理前端

员工管理页 MUST 按 `staff:view` 显示入口，按 `staff:edit` 显示「新增 / 编辑 / 关联 / 解绑」操作；列表、表单提交与关联 / 解绑 MUST 调用 `/api/staff` 接口并在成功后刷新。

页面 MUST 在员工停用、岗位非发型师或未关联账号时给出可识别的展示（状态标签 / 岗位文案 / 空账号占位），MUST NOT 把 `staff.id` 当作姓名显示。

#### Scenario: 入口与操作按权限显示

- **WHEN** 以 admin 账号打开「设置 → 员工管理」，再换成只持有 `staff:view` 的账号
- **THEN** 前者 MUST 看到列表与全部操作按钮；后者 MUST 只看到列表，新增 / 编辑 / 关联 / 解绑 MUST 隐藏

#### Scenario: 新增与编辑流程

- **WHEN** 店长在页面新增一名「技师」并随后把其改为「发型师」且设为停用
- **THEN** 列表 MUST 在新增后出现该员工，编辑后岗位 / 状态 MUST 更新；候选中 MUST NOT 出现停用员工

#### Scenario: 关联与解绑流程

- **WHEN** 店长在页面把一名员工关联到已有登录账号，随后解绑
- **THEN** 关联后列表 MUST 显示该账号用户名；解绑后 MUST 显示空账号占位，且 MUST NOT 提示删除了用户
