# 任务：通用店内员工表（发型师独立建模、历史迁移、数据范围分流）

任务按**端与主文件**分组，每组是一次可独立提交的实现批次。每条任务可在单次会话内完成，并写明验证命令。所有验证命令使用绝对路径，可直接复制执行。

**实现铁律（与 design.md 一致）**：

1. 员工表独立自增 id，`stylist_id` 改存 `staff.id`；岗位类型用字符串枚举。
2. 历史迁移只在「迁移前表不存在」时执行一次，单事务、非 0 id、幂等、复用同 `user_id` 员工。
3. `ResolveDataScope` 签名不变；只有 `orders` / `haircut_records` 的 self 映射到 staff.id，其他资源仍 user.id；查不到员工返回 0（fail-closed）。
4. 取名链：员工 `name` → 关联账号 `real_name` → `username` → `staff.id`；候选 JSON 字段保持 `id` / `real_name` / `username`。
5. 不删用户、不改 users CRUD、不改报表聚合公式、不迁移金额 / 快照、不挂门店维度、不改 `ApplyDataScope` 与 middleware。

## 1. 员工模型与历史迁移（backend）

- [x] 1.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/models/barber_staff.go`：定义 `BarberStaff`（内嵌 `BaseModel`，显式 `TableName() string { return "barber_staff" }`），字段 `StaffNo string`（`size:32;uniqueIndex;not null`）、`Name string`（`size:50;not null`）、`Phone string`（`size:20`）、`StaffType string`（`size:20;index;not null`）、`UserID *uint`（`uniqueIndex`，可空）、`Status int`（`default:1`）、`Sort int`（`default:0`）；定义岗位常量 `StaffTypeBarber/Manager/Receptionist/Technician` 与状态常量 `StaffStatusOn/Off`。改 `/Users/shahao/Project/lfd-crm/backend/database/database.go`：在 `AutoMigrate` 列表加 `&models.BarberStaff{}`；在 `【gen:permissions】` 块加 `{Name:"查看员工", Code:"staff:view", Type:"api", Status:1}` 与 `{Name:"编辑员工", Code:"staff:edit", Type:"api", Status:1}`（Sort 不写死）。MUST NOT 建物理外键。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run Test_AllModelsRegisteredInAutoMigrate` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run Test_PermissionCodesRegisteredInBaseData`。

- [x] 1.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/database/staff_migration.go`：实现 `migrateStylistIDsToStaff()`——单事务内取 `barber_orders.stylist_id` 与 `barber_haircut_records.stylist_id` 非 0 并集；对每个旧 id 复用已存在 `user_id = 旧 id` 的员工或新建 `staff_type=barber`、`user_id=&旧id`、`staff_no="MIG-<旧id>"` 的员工；按 `旧id → staff.id` 映射更新两表。改 `database.Init()`：`AutoMigrate` 前取 `needsMigration := !DB.Migrator().HasTable(&models.BarberStaff{})`，迁移后若为真则调用。新建 `/Users/shahao/Project/lfd-crm/backend/database/staff_migration_test.go`，写 `Test_StaffMigration_MapsBothTables`、`Test_StaffMigration_SkipsZeroID`、`Test_StaffMigration_IdempotentOnRestart`、`Test_StaffMigration_ReusesExistingStaffForUser`、`Test_StaffMigration_LeavesAmountsAndSnapshotsUntouched`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration`。

- [x] 1.3 【backend】改 `/Users/shahao/Project/lfd-crm/backend/cmd/seed-demo/main.go`：`seedStylists` 改为同时创建 `BarberStaff` 记录（`staff_type=barber`、`user_id` 指向示例用户、唯一 `staff_no`），并返回可用的 staff id 集合；所有写订单 / 理发记录处（`main.go:712`、`:874` 附近）的 `StylistID` MUST 改为 staff.id，MUST NOT 再写 user.id。MUST NOT 改示例金额 / 项目快照生成逻辑。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 且 `cd /Users/shahao/Project/lfd-crm/backend && go vet ./cmd/seed-demo`。

## 2. 数据范围 self 分流（backend）

- [x] 2.1 【backend】改 `/Users/shahao/Project/lfd-crm/backend/services/datascope_service.go`：在 `ResolveDataScope(userID uint, isAdmin bool, resource string) (*models.DataScope, error)` 的 `case models.DataScopeSelf` 分支调用新增的 `resolveSelfID(userID uint, resource string) (uint, error)`；`resolveSelfID` 仅对 `orders` / `haircut_records` 查 `user_id = ? AND status = StaffStatusOn` 的启用员工并返回其 id（找不到返回 `0`，其他 DB 错误上抛），其余资源原样返回 `userID`。**函数签名 MUST NOT 改**；MUST NOT 改 `datascope_scope.go` 或 `middleware/datascope.go`。在 `/Users/shahao/Project/lfd-crm/backend/services/datascope_service_test.go` 追加 `Test_DataScopeResolveSelfUsesStaffIDForOrders`、`Test_DataScopeResolveSelfUsesStaffIDForHaircutRecords`、`Test_DataScopeResolveSelfStillUsesUserIDForOtherResources`、`Test_DataScopeResolveSelfEmptyWhenNoActiveStaff`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolve`。

- [x] 2.2 【backend】数据范围回归收口：确认 `/Users/shahao/Project/lfd-crm/backend/services/datascope_service_test.go` 既有 `Test_DataScopeResolveAdminShortCircuit`、`Test_DataScopeResolveNoRuleMeansAll`、`Test_DataScopeResolveSingleScopes`、`Test_DataScopeResolveCustomIsExact`、`Test_DataScopeResolveUnion`、`Test_DataScopeResolveResourceOverride`、`Test_DataScopeResolveRoleStatusIgnored` 全部保持通过；`cd backend && go test ./internal/guard/ -run Test_DataScopeWiringOnReadRoutes` 通过（新 `GET /api/staff` 使用 `staff:view`，`staff` 已登记豁免）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolve && cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run Test_DataScopeWiringOnReadRoutes`。

## 3. 候选与取名口径（backend）

- [x] 3.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/staff_names.go`：实现 `GetStaffDisplayNames(ids []uint) map[uint]string`，一次 `IN` 查员工表并按需一次 `IN` 查关联 users，按 `staff.name` → `user.real_name` → `user.username` → `staff.id` 字符串生成映射；同一函数名下提供 `GetStaffContacts(ids []uint)` 供候选补 `username`。新建 `/Users/shahao/Project/lfd-crm/backend/services/staff_names_test.go` 写 `Test_GetStaffDisplayNames_PrefersStaffName`、`Test_GetStaffDisplayNames_FallsBackToUserThenID`、`Test_GetStaffDisplayNames_UnlinkedStaff`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStaffDisplayNames`。

- [x] 3.2 【backend】改 `/Users/shahao/Project/lfd-crm/backend/services/barber_order_service.go`：`Stylist` 保持 JSON 字段 `id`/`real_name`/`username`，`real_name` 取 `staff.name`、`username` 取关联账号；`GetStylistList()` 改为查 `barber_staff` 的 `staff_type=barber AND status=1`，关联账号存在时附加 `users.status=1`，按 `staff.id ASC`。在 `/Users/shahao/Project/lfd-crm/backend/services/barber_order_service_test.go` 追加 `Test_GetStylistList_OnlyActiveBarbersWithEnabledAccounts`、`Test_GetStylistList_IncludesUsername`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStylistList`。

- [x] 3.3 【backend】改名字映射来源：`/Users/shahao/Project/lfd-crm/backend/services/barber_order_service.go` 的 `lookupUserNames` 改为按 `staff.id` 调 `GetStaffDisplayNames`，`stylistDisplayName` 保留 `stylist_id=0 → StylistUnassigned`；`/Users/shahao/Project/lfd-crm/backend/services/barber_haircut_service.go` 的 `hydrateHaircutRecords` 名字映射改调同一函数；`/Users/shahao/Project/lfd-crm/backend/services/barber_report_service.go` 的 `userName` 映射（`:808-833`）改调同一函数，**聚合公式一行不改**。在 `barber_order_service_test.go` 追加 `Test_OrderStylistName_UsesStaffFirst`、`Test_OrderStylistName_UnassignedStillShown`、`Test_ReportStylistName_UsesStaffAndIgnoresRoleChange`、`Test_HaircutStylistName_UsesStaff`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_OrderStylistName` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ReportStylistName_UsesStaffAndIgnoresRoleChange` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_HaircutStylistName_UsesStaff`。

## 4. 员工管理接口（backend）

- [x] 4.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/staff_service.go`：实现列表（含关联账号用户名，返回全部含停用）、新增（工号唯一 / 姓名非空 ≤50 / 岗位白名单 / 可未关联）、编辑（仅岗位与状态）、`LinkUser`（用户存在且未被其他员工关联，唯一索引兜底）、`UnlinkUser`（只置 `user_id=NULL`，不删用户、不改订单）。业务错误用 `errors.New`，由 controller 映射为业务码 `400`/`404`。分层铁律：MUST NOT import gin。新建 `/Users/shahao/Project/lfd-crm/backend/services/staff_service_test.go`，写 `Test_StaffService_ListIncludesAllAndUsernames`、`Test_StaffService_CreateUnlinkedTechnician`、`Test_StaffService_UpdateTypeAndStatus`、`Test_StaffService_LinkUserRejectsDuplicate`、`Test_StaffService_UnlinkKeepsOrders`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService`。

- [x] 4.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/controllers/staff.go`：5 个 handler，统一走 `utils.Success` / `utils.Fail`，禁止手写 `c.JSON`。改 `/Users/shahao/Project/lfd-crm/backend/router/router.go`：新增 `staffGroup := protected.Group("/staff")` 与 5 条路由——`GET ""`（`staff:view`）、`POST ""`、`PUT /:id`、`PUT /:id/link-user`、`PUT /:id/unlink-user`（后四条 `staff:edit`）；MUST NOT 挂 `DataScope`。改 `/Users/shahao/Project/lfd-crm/backend/internal/guard/datascope_wiring_test.go` 的 `dataScopeExemptResources` 加一行 `staff` 豁免并写明理由，MUST NOT 改 guard 逻辑或其他豁免项。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/`。

## 5. 前端（frontend）

- [x] 5.1 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/src/api/index.js`：新增 `getStaffList`、`createStaff`、`updateStaff`、`linkStaffUser`、`unlinkStaffUser`，MUST 走 `@/utils/request`。新建 `/Users/shahao/Project/lfd-crm/frontend/src/views/barber/staff/index.vue`：员工列表（工号 / 姓名 / 岗位 / 状态 / 关联账号）、新增与编辑表单、关联 / 解绑操作；操作按钮按 `appStore.hasPermission('staff:edit')` 控制，页面入口按 `staff:view`。MUST NOT 改动 `consume/index.vue` 与 `report/index.vue`。
      验证：`cd /Users/shahao/Project/lfd-crm/frontend && npm run build`。

- [x] 5.2 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/src/router/index.js`：在 `barber/settings` 分组 `children` 下新增叶子 `path: '/barber/staff'`、`name: 'BarberStaff'`、`component: () => import('@/views/barber/staff/index.vue')`、`meta: { title: '员工管理', icon: 'UserFilled', permission: 'staff:view' }`；MUST NOT 裸挂顶层或新建分组。本组收口：`make lint` 与前端构建。
      验证：`cd /Users/shahao/Project/lfd-crm && make lint` 且 `cd /Users/shahao/Project/lfd-crm/frontend && npm run build`。

## 6. 冒烟与全量验证（跨端）

- [x] 6.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/scripts/smoke-staff-management.sh`（照 `smoke-member-batch.sh`：临时 db + 随机端口 + 构建启动 + `trap` 清理 + `jq` 断言），覆盖：① 造旧库（订单 / 理发记录 `stylist_id = user.id` + `stylist_id=0`）→ 启动迁移 → 断言员工表按非 0 id 建发型师、两表 `stylist_id` 已换成 staff.id、`0` 保留，连续两次启动行数不变；② 建自岗角色用户并关联员工，断言其订单 / 理发记录列表只看到自己的、充值 / 次卡列表仍按 user.id；③ 候选只含在岗发型师且账号启用、`username` 字段存在（`real_name` 空时前端不显示 id）；④ 订单 / 报表 / 理发记录名字取员工表；⑤ 建只持 `stylists:view` 的用户，断言候选 200、员工列表 / 写接口 403。
      验证：`cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-staff-management.sh`（退出码 0），连续两次均退出码 0。

- [ ] 6.2 【backend】全量收口：`make test`（含 guard 四项）、`make smoke`（既有冒烟不回归）、`make lint`、`cd frontend && npm run build`。若护栏报红 MUST 回头改方案，MUST NOT 改 guard 判定逻辑绕过。
      验证：`cd /Users/shahao/Project/lfd-crm && make test && make smoke && make lint && cd frontend && npm run build`。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 通用店内员工模型与岗位类型 / 员工表字段与约束生效 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_CreateUnlinkedTechnician` | 待写 |
| 通用店内员工模型与岗位类型 / 岗位类型只加枚举不改表 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_UpdateTypeAndStatus` | 待写 |
| 通用店内员工模型与岗位类型 / 模型注册与护栏通过 | `backend/internal/guard/guard_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run Test_AllModelsRegisteredInAutoMigrate` | 待写 |
| 一次性幂等历史迁移 / 首次升级迁移两表 stylist_id | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_MapsBothTables` | 待写 |
| 一次性幂等历史迁移 / 历史 stylist_id=0 跳过 | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_SkipsZeroID` | 待写 |
| 一次性幂等历史迁移 / 重复执行迁移幂等 | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_IdempotentOnRestart` | 待写 |
| 一次性幂等历史迁移 / 已有同 user_id 员工时复用 | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_ReusesExistingStaffForUser` | 待写 |
| 一次性幂等历史迁移 / 迁移不动历史金额与快照 | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_LeavesAmountsAndSnapshotsUntouched` | 待写 |
| 数据范围 self 档按 resource 分流 / 订单 self 档按 staff.id 过滤 | `backend/services/datascope_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolveSelfUsesStaffIDForOrders` | 待写 |
| 数据范围 self 档按 resource 分流 / 理发记录 self 档按 staff.id 过滤 | `backend/services/datascope_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolveSelfUsesStaffIDForHaircutRecords` | 待写 |
| 数据范围 self 档按 resource 分流 / 其他资源 self 档仍按 user.id | `backend/services/datascope_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolveSelfStillUsesUserIDForOtherResources` | 待写 |
| 数据范围 self 档按 resource 分流 / 无关联启用员工时 self 档为空集 | `backend/services/datascope_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_DataScopeResolveSelfEmptyWhenNoActiveStaff` | 待写 |
| 候选与取名口径统一到员工表 / 候选只含在岗发型师且账号启用 | `backend/services/barber_order_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStylistList_OnlyActiveBarbersWithEnabledAccounts` | 待写 |
| 候选与取名口径统一到员工表 / 候选补发 username 修复 id 显示 | `backend/services/barber_order_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStylistList_IncludesUsername` | 待写 |
| 候选与取名口径统一到员工表 / 订单列表与详情从员工表取名 | `backend/services/barber_order_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_OrderStylistName_UsesStaffFirst` | 待写 |
| 候选与取名口径统一到员工表 / 未关联账号或未填姓名时兜底 | `backend/services/staff_names_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStaffDisplayNames_FallsBackToUserThenID` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_GetStaffDisplayNames_UnlinkedStaff` | 待写 |
| 候选与取名口径统一到员工表 / 取消关联或改岗不影响历史名字 | `backend/services/barber_order_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ReportStylistName_UsesStaffAndIgnoresRoleChange` | 待写 |
| 候选与取名口径统一到员工表 / 未指定订单仍显示未指定 | `backend/services/barber_order_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_OrderStylistName_UnassignedStillShown` | 待写 |
| 店长员工管理页与接口 / 员工列表含岗位状态与关联账号 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_ListIncludesAllAndUsernames` | 待写 |
| 店长员工管理页与接口 / 新增员工可未关联账号 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_CreateUnlinkedTechnician` | 待写 |
| 店长员工管理页与接口 / 编辑岗位与状态 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_UpdateTypeAndStatus` | 待写 |
| 店长员工管理页与接口 / 关联账号且禁止重复关联 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_LinkUserRejectsDuplicate` | 待写 |
| 店长员工管理页与接口 / 解绑账号不影响订单归属 | `backend/services/staff_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_StaffService_UnlinkKeepsOrders` | 待写 |
| 店长员工管理页与接口 / 缺少权限时管理接口被拒 | `backend/scripts/smoke-staff-management.sh` | `cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-staff-management.sh` | 待写 |
| 权限注册、护栏与边界 / 新权限码注册并自动授权 | `backend/internal/guard/permission_registry_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run Test_PermissionCodesRegisteredInBaseData` | 待写 |
| 权限注册、护栏与边界 / 三项护栏全绿 | `backend/internal/guard/datascope_wiring_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/` | 待写 |
| 权限注册、护栏与边界 / 既有能力零回归 | `backend/database/staff_migration_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_StaffMigration_LeavesAmountsAndSnapshotsUntouched` | 待写 |
| 员工管理前端 / 入口与操作按权限显示 | `frontend/src/views/barber/staff/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工打开「设置 → 员工管理」：admin 应看到列表与全部操作；只持 `staff:view` 的账号只看到列表、新增/编辑/关联/解绑隐藏 | 人工确认 |
| 员工管理前端 / 新增与编辑流程 | `frontend/src/views/barber/staff/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工新增一名技师后在列表核对岗位；再改为发型师并停用，确认候选中不再出现该员工 | 人工确认 |
| 员工管理前端 / 关联与解绑流程 | `frontend/src/views/barber/staff/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工把一名员工关联到已有账号，确认列表显示用户名；解绑后显示空账号占位，且用户管理页该账号仍在 | 人工确认 |
