# 通用店内员工表（发型师独立建模、历史迁移、数据范围分流）

## Why

当前系统把「发型师」等同于「一个启用的登录用户」：`GetStylistList()`（`backend/services/barber_order_service.go:1163`）只按 `status=1` 查 `models.User`，订单与理发记录的 `stylist_id` 直接存 `user.id`。这套隐式等价带来四个结构性问题：

1. **登录账号与店内角色无法分离**：`users` 只承载登录凭证（Username / bcrypt Password / LastLoginAt / LastLoginIP / Roles），仓库里没有任何员工 / 店员模型；一个账号无法表达「他是本店发型师、同时是店长」这类店内身份。
2. **岗位无法扩展**：发型师、店长、前台、技师只能靠用户表上的布尔 / 角色码猜测，未来加岗位就要改表或改角色语义。
3. **隐含的 id 耦合极脆弱**：`ResolveDataScope`（`backend/services/datascope_service.go:155`）的 self 档写死 `scope.SelfID = userID`，`ApplyDataScope`（`datascope_scope.go:30`）用它匹配 `Owner` 列；订单（`barber_order_service.go:1184`）与理发记录（`barber_haircut_service.go:371`）传的都是 `ScopeColumns{Owner: "stylist_id"}`。也就是说系统隐含 `user.id == stylist.id`，任何独立建模都必须同时解决 self 档解析，否则发型师登录后看不到自己的订单。
4. **名字展示错乱**：`Stylist`（`barber_order_service.go:1154-1157`）只有 `ID` / `RealName`、无 `username`，前端 `consume/index.vue:40` 的 `:label="s.real_name || s.username"` 在 `real_name` 为空时显示数字 id；报表 / 订单 / 理发记录三处各自从 users 表取名，口径重复且没有员工维度。

**用户已推翻早先的 `is_stylist` 标记方案**，本变更按新决策整体重做：发型师必须有独立数据模型；采用**通用店内员工表**承载店长 / 发型师 / 前台 / 技师等岗位，发型师只是岗位类型之一；员工表用**独立自增 id + `user_id` 关联登录账号**，订单 / 理发记录的 `stylist_id` 改存 `staff.id`。

## What Changes

**数据模型**

- 新增 `models.BarberStaff`（表名 `barber_staff`），字段：`StaffNo`（工号，唯一）、`Name`、`Phone`、`StaffType`（岗位类型，字符串枚举）、`UserID`（可空，关联 `users.id`）、`Status`、`Sort`，内嵌 `BaseModel`。
- `StaffType` 用**字符串**枚举而非 int：`barber`（发型师）、`manager`（店长）、`receptionist`（前台）、`technician`（技师）。理由：新增岗位只加一个常量与服务层白名单项，不改表结构、不做数据迁移；DB 里直接可读，避免「3 是什么意思」的解码成本。
- `UserID` 用可空指针 + 唯一索引：`NULL` 表示未关联登录账号（允许多个未关联员工），非 NULL 表示一个登录账号最多关联一名员工；**不建物理外键**，与既有的 `User.DeptID` 约定一致（引用完整性由服务层校验）。
- 模型 MUST 注册进 `database.go` 的 `AutoMigrate` 列表，满足 `Test_AllModelsRegisteredInAutoMigrate`。

**一次性幂等历史迁移**

- 迁移前以 `Migrator().HasTable(&models.BarberStaff{})` 判定是否首次升级；新表由 AutoMigrate 建出后，单事务执行：
  1. 取 `barber_orders.stylist_id` ∪ `barber_haircut_records.stylist_id` 中全部非 0 id；
  2. 每个旧 id 建一条员工（岗位 `barber`、`user_id = 旧 id`、`staff_no = MIG-<旧id>`）；若已有同 `user_id` 员工则复用，不重复建；
  3. 两表 `stylist_id` 按 `旧 user.id → 新 staff.id` 映射改写。
- `id = 0` 跳过；重复执行不产生重复员工、不重复改写；迁移只做一次（表已存在即跳过）。不迁移历史订单金额 / 项目快照。

**数据范围 self 档按 resource 分流**

- `ResolveDataScope(userID, isAdmin, resource)` 的**函数签名不变**，middleware 与全部路由接线不变；只在 `case DataScopeSelf` 分支调用新增的 `resolveSelfID(userID, resource)`：
  - `resource ∈ {orders, haircut_records}` → 查该用户关联的启用 `staff.id`；查不到返回 `0`，`ApplyDataScope` 自然产出空集（fail-closed）；
  - 其余 resource（`users`、`recharges`、`cards`、`balance_ledgers`、`points_ledgers`、`import_batches`）→ 仍返回 `userID`，语义零变化。
- 不修改 `ApplyDataScope`、`middleware.DataScope`、`GetDataScope`；不修改任何既有路由。

**取名口径统一**

- 新增 `GetStaffDisplayNames(ids []uint)`：优先取员工表 `staff.name`，为空时按 `user_id` 关联 `users.real_name → username → staff.id` 字符串兜底。
- 开单候选 `GET /api/stylists` 改查员工表（`staff_type=barber AND status=1`，关联账号存在时还要求其 `status=1`）；`Stylist` 结构补发 `username`（来自关联账号），保持 JSON 字段 `id` / `real_name`（取 `staff.name`）/ `username` 不变，前端 `consume/index.vue` 表达式无需改。
- 订单列表 / 详情、报表业绩、理发记录三处取名统一走 `GetStaffDisplayNames`，只换取名源，**不改报表聚合公式**；`stylist_id = 0` 仍显示「未指定」。

**店长管理页与接口**

- 新增独立页面 `/barber/staff`，归入既有 `barber/settings` 分组（与 `store-config` 并列）。理由：员工名册是门店设置而非交易数据，且在设置分组下不新增菜单分组（避免单调组上限风险）。
- 接口（新增独立路由组 `/api/staff`）：列表（含岗位 / 状态 / 关联账号）、新增员工、编辑岗位与状态、关联登录账号、解绑登录账号。
- 权限裁定：候选接口继续用既有 `stylists:view`（零迁移）；员工管理新增 `staff:view` / `staff:edit` 两个码并在 `database.go` 的 `【gen:permissions】` 块注册。理由：员工已是独立实体，继续借用 `stylists:*` 会语义错配，且管理范围包含非发型师岗位。既有 `initBaseData` 会把新码幂等授予 admin 角色（全部权限）与 user 角色（全部 `:view`），无需人工重授权。`staff` 资源加入 `dataScopeExemptResources` 并写明理由（全员名册无归属维度），这是对 guard 的唯一触碰，不改 guard 逻辑。

**非目标**（明确不做）

- 不删除登录用户、不改 `users` 既有 CRUD 与字段（本变更不含 `is_stylist` 标记）。
- 不做门店 / 部门维度；员工名册与订单 / 理发记录仍无 `store_id`。
- 不改报表聚合口径（营业额 / 客单 / 复购 / 满意度），只换取名源。
- 不迁移历史订单金额、项目名与单价快照；不改余额 / 积分 / 流水 / 账户 / 成员。
- 不做员工登录、不做排班 / 提成 / 绩效规则。
- 不改 `ApplyDataScope` 与 `middleware.DataScope` 的实现，不改除 `orders` / `haircut_records` 外任何资源的 self 语义。

## Capabilities

### New Capabilities

- `staff-management`: 通用店内员工模型与岗位枚举、一次性历史迁移、`stylist_id` 语义从 `user.id` 改为 `staff.id`、data scope self 按 resource 分流、全站取名切换员工表、店长员工管理页与接口，以及与 `barber-order` / `barber-report` / `data-scope` / `frontend-rbac` 的边界。

### Modified Capabilities

无。

理由：`barber-order` 与 `barber-haircut` 的订单 / 理发记录字段、统计口径、写入流程一条不改，只把 `stylist_id` 的**指向对象**从用户换成员工并做一次性数据迁移——这是数据语义的实现层变更，不产生新的可观察需求（店长看到的仍是同一个发型师）。`barber-report` 的聚合公式不动；`data-scope` 的五档语义不动，self 档对两个资源的「归属人」定义随 Owner 列改变而更新，其余资源零变化。因此不写 delta spec。

## Impact

**后端**（`backend/`）

- 修改：`database/database.go`（AutoMigrate 加 `&models.BarberStaff{}`、权限块加 2 个码）、`services/datascope_service.go`（self 分支按 resource 分流 + 新增 `resolveSelfID`）、`services/barber_order_service.go`（`GetStylistList`、`Stylist`、`lookupUserNames`、订单写入校验）、`services/barber_haircut_service.go`（取名与校验）、`services/barber_report_service.go`（取名源，仅名字映射）、`internal/guard/datascope_wiring_test.go`（`staff` 豁免登记）、`cmd/seed-demo/main.go`（示例发型师建员工记录并用 staff.id 写订单 / 理发记录）。
- 新增：`models/barber_staff.go`、`database/staff_migration.go`、`services/staff_service.go`、`services/staff_names.go`、`controllers/staff.go`、`services/staff_migration_test.go`、`services/staff_service_test.go`、`services/staff_names_test.go`、`services/datascope_service_test.go`（追加用例）、`backend/scripts/smoke-staff-management.sh`。
- 不新增依赖；不改 `utils/**`、`middleware/**`（除豁免清单登记在 guard 测试文件外不改 guard 逻辑）。

**前端**（`frontend/`）

- 新增：`src/views/barber/staff/index.vue`。
- 修改：`src/api/index.js`（员工管理 API）、`src/router/index.js`（设置分组下加 1 个叶子）；`consume/index.vue` 与 `report/index.vue` 不改（后端保持 JSON 字段契约）。

**验证**

- 新增冒烟 `backend/scripts/smoke-staff-management.sh`：迁移幂等 → self 数据范围 → 候选过滤 → 名字口径 → 403。
- `make test`（含 guard 三项）、`make lint`、`make smoke`、`cd frontend && npm run build`。

**不影响的模块**

账户 / 成员 / 余额 / 积分 / 流水 / 充值 / 次卡 / 退款 / 统计聚合公式 / 数据范围其他资源 / 系统管理五件套行为。本变更不产生任何资产变动、不写流水。
