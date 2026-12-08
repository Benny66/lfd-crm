# 设计：通用店内员工表（发型师独立建模、历史迁移、数据范围分流）

## Context

### 现状（已核对代码，非二手结论）

**账号与角色**

- `models.User`（`backend/models/user.go:4-38`）只承载登录凭证与授权：`Username`、`Password`（bcrypt）、`RealName`、`Status`、`IsAdmin`、`Roles`、`DeptID`、`OpenID` 等；仓库内**没有员工 / 店员模型**（`BarberMember` 是客户家庭成员，语义不同）。
- 默认角色只有 `admin` / `user`（`database.go:161-165`）。`initBaseData` 末尾会把**全部权限**授予 admin（`syncRolePermissions(adminRole.ID, permissions)`），把所有 `:view` 授予 user（`code LIKE '%:view'`）；新增权限码只要注册进 `【gen:permissions】` 块就会自动纳入，无需手工重授权。
- `stylists:view` 已注册（`database.go:235`），`GET /api/stylists`（`router.go:203-206`）挂它且不挂 `DataScope`；`stylists` 已在 `internal/guard/datascope_wiring_test.go:60` 的豁免清单中。

**stylist_id 的两处落点**

- `BarberOrder.StylistID`（`backend/models/barber_order.go:23`）与 `BarberHaircutRecord.StylistID`（`backend/models/barber_haircut.go:26`）均 `gorm:"index;not null"`，当前直接存 `user.id`。
- 历史订单允许 `stylist_id = 0`，展示为「未指定」（`StylistUnassigned`，`barber_order_service.go:1159`）。
- `GetStylistList`（`barber_order_service.go:1163-1177`）按 `status=1` 查 users；`Stylist`（`:1154-1157`）只有 `ID` / `RealName`，无 `username`，前端 `consume/index.vue:40` 的 `s.real_name || s.username` 因此在 `real_name` 空时显示数字 id。
- 名字来源三处：`barber_report_service.go:808-833`（users 表 real_name→username）、`lookupUserNames`（`barber_order_service.go:1266`）、`hydrateHaircutRecords`（`barber_haircut_service.go`，已含 username 兜底）。

**数据范围链路（关键依赖）**

- `middleware.DataScope(resource)`（`backend/middleware/datascope.go:26`）从 context 取 `userID` / `isAdmin`，调用 `services.ResolveDataScope(userID, isAdmin, resource)`（签名见 `datascope_service.go:155`），把结果放进 context；`GetDataScope(c)` 由控制器透传给 service。
- `ResolveDataScope` 的 self 分支（`datascope_service.go:242`）写死 `scope.SelfID = userID`；`ApplyDataScope`（`datascope_scope.go:30-49`）用 `scope.SelfID` 匹配 `ScopeColumns.Owner`。
- 订单（`barber_order_service.go:1184`）与理发记录（`barber_haircut_service.go:371`）传 `ScopeColumns{Owner: "stylist_id"}`；充值 / 次卡 / 积分 / 导入批次传的是 `operator_id`，用户列表传 `users.id`。
- 结论：系统**隐含 `user.id == stylist.id`**。独立建模后必须让 `orders` / `haircut_records` 的 self 解析为关联 `staff.id`，否则发型师登录后列表为空；同时不能影响 `users` / `recharges` / `cards` 等资源的 self 语义。
- `ApplyDataScope` 的 fail-closed 约定必须保留：`scope == nil` 或拼不出原子条件一律 `1 = 0`，MUST NOT 降级为全量。

**护栏**

- `Test_AllModelsRegisteredInAutoMigrate`（`guard_test.go:232`）：models/ 中每个内嵌 `BaseModel` 的结构体必须在 `AutoMigrate` 列表，反向亦然。
- `Test_PermissionCodesRegisteredInBaseData`（`permission_registry_test.go`）：router.go 中的码必须在 `【gen:permissions】` 块注册。
- `Test_DataScopeWiringOnReadRoutes`（`datascope_wiring_test.go:82`）：带 `<res>:view` 的 GET 路由必须在同一行挂 `middleware.DataScope("<res>")`，除非 `<res>` 在 `dataScopeExemptResources` 中。
- `Test_FrontendPermissionCodesRegisteredInBackend`（`frontend_rbac_test.go:91`）：前端权限码必须在 router.go 出现。
- 前端路由两级结构：`barber/settings` 分组当前只有 `/barber/store-config` 一个叶子；新增一个叶子仍远低于单组上限。

**测试布局（已核对）**

- 后端单测：`backend/services/*_test.go`（`Test_<动词>_<场景>`，临时 sqlite）、`backend/database/*_test.go`；数据范围既有测试集中在 `backend/services/datascope_service_test.go`（`Test_DataScopeResolve*`）。
- 冒烟：`backend/scripts/smoke-*.sh`（临时 db + 随机端口 + `trap` 清理 + `jq` 断言）。
- 前端无单测框架，UI 场景标 `人工确认`；`cd frontend && npm run build` 与 `make lint` 兜底。

### 本次改动落点

新增 `models/barber_staff.go`、`database/staff_migration.go`、`services/staff_service.go`、`services/staff_names.go`、`controllers/staff.go`、4 个新测试文件；修改 `database/database.go`、`services/datascope_service.go`、`services/barber_order_service.go`、`services/barber_haircut_service.go`、`services/barber_report_service.go`（仅取名源）、`router/router.go`、`internal/guard/datascope_wiring_test.go`（仅豁免登记）、`cmd/seed-demo/main.go`；前端新增 1 页 + API + 路由。

## Goals / Non-Goals

**Goals**

1. 让登录账号与店内岗位分离，员工成为一等实体；发型师是岗位类型之一。
2. 一次性幂等迁移历史 `stylist_id`，升级不丢业绩、不造重复数据。
3. self 档对订单 / 理发记录按 `staff.id`，对其他资源保持 `user.id`，零回归。
4. 全站发型师名字从员工表取、账号兜底，修掉下拉框显示 id。
5. 店长可管理员工与账号关联；权限码与护栏全绿。

**Non-Goals**

1. 不删用户、不改 `users` 既有 CRUD 与字段；本变更没有 `is_stylist` 标记。
2. 不做门店 / 部门维度；员工名册无 `store_id`。
3. 不改报表聚合公式，只换取名源。
4. 不迁移历史订单金额 / 项目名 / 单价快照；不产生余额 / 积分变动或流水。
5. 不做员工登录、排班、提成、绩效规则。
6. 不改 `ApplyDataScope`、`middleware.DataScope` 实现，不改其他资源的 self 语义。

## Decisions

### D1 通用员工表 + 字符串岗位枚举 + 独立 id

**决定**：新增 `BarberStaff`（显式 `TableName() = "barber_staff"`），主键为独立自增 `id`；`stylist_id` 改存 `staff.id`。岗位类型用字符串常量 `barber` / `manager` / `receptionist` / `technician` + 服务层白名单。

**备选与否决**：

- 沿用 `User.is_stylist` 布尔标记（用户已推翻）：没有独立实体，无法承载店长 / 前台 / 技师，也无法表达「账号与岗位分离」。否决，旧规格整体作废。
- 每种岗位一张表（`stylists` / `managers` / ...）：新增岗位要建表、迁移、改所有引用列，直接违反「未来加岗位只加枚举值不改表」。否决。
- 岗位类型用 int 枚举：DB 里看到 `3` 无法自解释，新增岗位要同步维护数字映射与文档；字符串常量可读且同样满足「只加枚举值」。否决 int，选 string。

**代价**：字符串枚举占用略大、比较略慢，但员工表量级小（几十行），可忽略。

### D2 `UserID` 可空指针 + 唯一索引，不建物理外键

**决定**：`UserID *uint` + `gorm:"uniqueIndex"`。`NULL` = 未关联账号，允许多个；非 NULL 值唯一 = 一个账号最多关联一名员工。

**理由与备选**：

- 用 `uint` 零值表示未关联 + 唯一索引：多条未关联员工都会写 `0`，撞唯一索引，必须放弃唯一约束并在服务层反复查重。否决。
- 建物理外键 `user_id → users.id`：与项目既有约定不一致（`User.DeptID` 明确用 `-:migration` 跳过物理外键，引用完整性由服务层保证）；SQLite 打开 `PRAGMA foreign_keys=ON` 时还会让 `user_id=0` 之类的哨兵值插入失败。否决。
- 服务层校验：`link-user` 时校验用户存在且未被其他员工关联（唯一索引兜底）；`unlink-user` 只置 `NULL`。

**副作用**：未关联账号的员工可以成为发型师并承接订单，但没有账号能登录看到自己的 self 数据——这正是「无关联启用员工时 self 空集」场景的语义，可接受。

### D3 一次性幂等迁移：HasTable 闸门 + 单事务 + 复用同 user_id 员工

**决定**：在 `database.Init()` 的 `AutoMigrate` **之前**记录 `needsMigration := !DB.Migrator().HasTable(&models.BarberStaff{})`；迁移完成后若为真，调用 `migrateStylistIDsToStaff()`：

```
旧ID集合 = DISTINCT(orders.stylist_id > 0) ∪ DISTINCT(haircut_records.stylist_id > 0)
事务内：
  对每个旧ID：
    若存在 user_id = 旧ID 的员工 → 复用其 id
    否则 Create(BarberStaff{StaffNo: "MIG-"+旧ID, Name: 关联用户姓名或 "员工"+旧ID,
                             StaffType: barber, UserID: &旧ID, Status: 1, Sort: 0})
    映射[旧ID] = staff.id
  对两表按映射逐项 UPDATE stylist_id（只更新旧 ID 仍存在的行）
```

**备选与否决**：

- 每次启动都跑「查不到 staff 就建」：店长手工解绑 / 改名后再次启动会被重新对齐，人工决策被覆盖；且反复写库无意义。否决。
- 用独立迁移标记表 / 配置项：多一处状态要维护，`HasTable` 已精确表达「首次升级」这一事实。否决。
- 只迁移订单不迁移理发记录：self 档对理发记录仍按旧 id 匹配，改造后必然空集。否决。

**幂等保证**：闸门在表已存在时完全跳过；即使强制重跑，映射阶段优先复用同 `user_id` 员工，且旧 id 已被改写为 staff.id，第二次 UPDATE 命中 0 行，结果不变。

**顺序**：迁移 MUST 在 `AutoMigrate` 之后（表必须已存在）、对外服务之前；`seed-demo` 的示例数据 MUST 直接建员工并用 staff.id 写单，不依赖迁移兜底。

### D4 data scope self 按 resource 分流——签名不变，只改 self 分支

**决定**：

```go
// 签名不变：middleware 与全部路由零改动
func ResolveDataScope(userID uint, isAdmin bool, resource string) (*models.DataScope, error) {
    // ...上半部分完全不变...
    case models.DataScopeSelf:
        selfID, err := resolveSelfID(userID, resource)
        if err != nil {
            return nil, err
        }
        scope.SelfID = selfID
    // ...下半部分完全不变...
}

// 新增，仅 services 包内可见
func resolveSelfID(userID uint, resource string) (uint, error) {
    if resource != "orders" && resource != "haircut_records" {
        return userID, nil               // 其他资源零变化
    }
    var staff models.BarberStaff
    err := database.DB.Where("user_id = ? AND status = ?", userID, models.StaffStatusOn).
        Order("id ASC").First(&staff).Error
    if errors.Is(err, gorm.ErrRecordNotFound) {
        return 0, nil                    // fail-closed：ApplyDataScope 产出 1=0
    }
    if err != nil {
        return 0, err
    }
    return staff.ID, nil
}
```

**调用点**：唯一改动的调用点是 `ResolveDataScope` 内部的 `case models.DataScopeSelf`（`datascope_service.go:242`）。`middleware.DataScope`（`datascope.go:43`）仍原样调用 `ResolveDataScope(userID, isAdmin, resource)`；`ApplyDataScope` 与各 controller 的 `middleware.GetDataScope(c)` 透传全部不动。

**备选与否决**：

- 改 `ResolveDataScope` 签名为 `(userID, isAdmin, resource, selfID uint)` 并要求 middleware 传入 staff.id：要改 middleware、全部 20+ 条带 DataScope 的路由和所有调用点，且 middleware 得先查员工表，把资源解析逻辑泄漏到 HTTP 层。否决。
- 改 `ApplyDataScope` 增加 `OwnerIsStaff bool` 参数：所有 service 调用点都要改，且「谁是当前用户的 staff.id」仍然没人算。否决。
- 全局把 self 改成 staff.id：充值 / 次卡 / 积分 / 导入批次的 `operator_id` 存的是 `user.id`，会全部失效。否决——必须按 resource 白名单分流。
- 查不到员工时回退 `user.id`：迁移后 `stylist_id` 已是 staff.id，`user.id` 匹配不上会静默空集；更糟的是若新旧 id 恰好相同会把别人的订单放出来。否决，返回 0 fail-closed。

**回归锚点**：`Test_DataScopeResolveSingleScopes` / `Test_DataScopeResolveUnion` / `Test_DataScopeResolveResourceOverride` / `Test_DataScopeResolveRoleStatusIgnored`（`datascope_service_test.go`）保持通过；新增用例断言 `users` / `recharges` / `cards` 的 self 仍等于 `userID`。

### D5 取名统一：员工表优先，账号兜底，JSON 契约不变

**决定**：新增 `services.GetStaffDisplayNames(ids []uint) map[uint]string`，按 `staff.name`（trim 非空）→ `user.real_name` → `user.username` → `staff.id` 字符串返回。调用方：

- `GetStylistList` / `Stylist`：`id = staff.id`、`real_name = staff.name`、`username = 关联账号.username`，**JSON key 保持不变**，前端 `consume/index.vue` 不改。
- `lookupUserNames`（订单）、`hydrateHaircutRecords`（理发记录）、报表业绩名字：改为调用 `GetStaffDisplayNames`，`stylistDisplayName` 的 `stylist_id=0 → 未指定` 判定保留。
- 报表聚合公式（`barber_report_service.go:774-836` 的营业额 / 客单 / 复购 / 满意度）MUST NOT 改动，只替换 `userName` 映射的来源。

**备选与否决**：

- 前端统一改名：报表数据在后端聚合，前端拿不到关联账号，无法兜底；且会在三处再写一套口径。否决。
- 保持从 users 表按 id 取名：迁移后 `stylist_id` 是 staff.id，与 user.id 不再一致，会取错人或空。否决。
- 改前端 JSON 字段名（如 `real_name` → `staff_name`）：多一处前端改动，且 `consume/index.vue` 既有表达式本来正确，只是缺数据。否决。

**技术债（沿用上一版裁定）**：订单、报表、理发记录三处名字逻辑重复；本变更以 `GetStaffDisplayNames` 收口为新口径，但既有报表 / 理发记录的内联兜底仅改来源不强制重构为调用该函数，未来可进一步合并。

### D6 权限：候选沿用 `stylists:view`，员工管理新增 `staff:view` / `staff:edit`

**决定**：

| 接口 | 权限码 |
|---|---|
| `GET /api/stylists`（候选） | `stylists:view`（既有，零迁移） |
| `GET /api/staff`（列表） | `staff:view`（新增） |
| `POST /api/staff`、`PUT /api/staff/:id`、`PUT /api/staff/:id/link-user`、`PUT /api/staff/:id/unlink-user` | `staff:edit`（新增） |

两个新码 MUST 注册进 `database.go` 的 `【gen:permissions】` 块。既有 `initBaseData` 的授权逻辑会自动把新码授予 admin（全部）与 user（全部 `:view`），MUST NOT 手工改角色授权表。

`staff` MUST 加入 `dataScopeExemptResources`，理由「员工名册是全局配置数据，无归属维度，收窄会让店长看不到需要管理的员工」。这是对 `internal/guard/datascope_wiring_test.go` 的**唯一**触碰，不改 guard 判定逻辑、正则或其他豁免项。

**备选与否决**：

- 全部复用 `stylists:view` / `users:edit`：员工已是独立实体且管理范围含店长 / 前台 / 技师，`stylists` 语义错配；`users:edit` 会把「改账号」和「改员工岗位」混在一起。否决。
- 新增 `staff:delete` 给解绑：`unlink` 只更新 `user_id = NULL`，不删除任何行，挂 delete 码语义错配且要多授权一次。否决。
- 给 `GET /api/staff` 挂 `middleware.DataScope("staff")`：员工名册无归属 / 部门列，self 档会拼不出原子条件而恒空集，属功能回归；豁免是正确决策而非疏漏。否决。

### D7 测试布局

| 层 | 位置 | 命令来源 |
|---|---|---|
| 员工模型 / 迁移 | `backend/database/staff_migration_test.go` | `cd backend && go test ./database/ -run Test_StaffMigration` |
| 员工服务 | `backend/services/staff_service_test.go` | `cd backend && go test ./services/ -run Test_StaffService` |
| 取名 | `backend/services/staff_names_test.go` | `cd backend && go test ./services/ -run Test_GetStaffDisplayNames` |
| 数据范围 | `backend/services/datascope_service_test.go`（追加） | `cd backend && go test ./services/ -run Test_DataScopeResolve` |
| 候选 / 订单 | `backend/services/barber_order_service_test.go`（追加） | `cd backend && go test ./services/ -run Test_GetStylistList` |
| 护栏 | `backend/internal/guard/*_test.go`（既有，仅豁免登记） | `cd backend && go test ./internal/guard/` |
| 冒烟 | `backend/scripts/smoke-staff-management.sh`（新增） | `sh backend/scripts/smoke-staff-management.sh` |
| 前端 | 无单测框架 | `cd frontend && npm run build` + `make lint`，UI 标 `人工确认` |

## 响应码口径（HTTP 与业务码分离）

| 情形 | HTTP 状态码 | 响应体 `code` |
|---|---|---|
| 员工列表 / 新增 / 编辑 / 关联 / 解绑成功 | 200 | 200 |
| 工号重复、用户不存在或已被关联、岗位非法、姓名为空 | 200 | 400 |
| 员工不存在 | 200 | 404 |
| 缺少 `staff:view` / `staff:edit` | 403 | 403 |
| 数据范围解析失败 | 200 | 500（由 `middleware.DataScope` 既有约定产出） |

统一走 `utils.Success` / `utils.Fail`；禁止手写 `c.JSON`。候选接口仍是普通 JSON 响应。

## 与既有规格的边界

| 既有能力 | 边界 |
|---|---|
| `barber-order` / `barber-haircut` | `stylist_id` 列类型与 Owner 语义不变，只把指向对象从 `user.id` 换成 `staff.id`；写入校验、退款、快照、金额全部不动。 |
| `barber-report` | 聚合公式一条不改；只替换名字映射来源为员工表。 |
| `data-scope` | 五档语义与 `ApplyDataScope` 不变；self 仅对 `orders` / `haircut_records` 解析为 staff.id，其余资源保持 user.id。 |
| `frontend-rbac` / `menu-grouping` | 候选沿用 `stylists:view`；管理页用 `staff:view` / `staff:edit`，归入 `barber/settings`。 |
| `dependency-registry` | 不新增依赖。 |

## 不要动的文件与模块

| 禁止改动 | 原因 |
|---|---|
| `backend/services/datascope_scope.go`、`backend/middleware/datascope.go` | fail-closed 协议与中间件接线不变；本变更只在 `ResolveDataScope` 的 self 分支分流。 |
| `backend/router/router.go` 中既有 `/stylists` / `/orders` / `/haircut_records` / 用户 / 充值 / 次卡等路由 | 只新增 `/api/staff` 组，不改既有接线。 |
| `backend/models/user.go`、`users` 表 CRUD 控制器与服务 | 不删用户、不加标记列、不改既有行为。 |
| `backend/services/barber_report_service.go` 的聚合段（`:774-836`） | 只换取名源，公式不动。 |
| `backend/services/barber_order_service.go` / `barber_haircut_service.go` 的写入校验与快照逻辑 | 不迁移金额 / 项目快照。 |
| `backend/internal/guard/` 除 `datascope_wiring_test.go` 豁免清单一行外的任何内容 | 护栏是约束；`staff` 豁免是显式决策，不改判定逻辑。 |
| `frontend/src/views/barber/consume/index.vue`、`report/index.vue` | JSON 契约不变，前端表达式保持正确。 |
| `openspec/specs/**`、`openspec/changes/archive/**`、`add-service-item-batch-ops/**` | 主规格由归档器合并；已归档变更与另一进行中变更不改。 |
| `mobile/`、`miniapp/`、`deps.yaml` | 本次只做 PC 管理端，无新依赖。 |

## Risks / Trade-offs

| 风险 | 影响 | 缓解 |
|---|---|---|
| self 分流写错资源清单 | 充值 / 次卡等 self 误用 staff.id，全量失效 | 只在白名单 `{orders, haircut_records}` 映射，其余原样返回 userID；单测覆盖所有挂 DataScope 的资源 |
| 迁移前 HasTable 判定缺失 | 每次启动重建员工、覆盖人工解绑 / 改名 | 迁移前取闸门、迁移后执行；重复执行复用同 user_id 员工，测试断言幂等 |
| 旧 stylist_id 恰好等于新 staff.id | 迁移后看起来没变，掩盖映射错误 | 迁移测试断言 `staff.id != 旧 id` 的场景也能正确改写，并断言两表全部非 0 id 都在映射表中 |
| 员工无关联账号 | 该员工接单后无人能用 self 看到自己的订单 | 语义可接受：self 返回 0 空集；管理页显示空账号占位，店长可随时关联 |
| 未关联账号的多名员工 | 若用零值 + 唯一索引会冲突 | `UserID *uint` + 唯一索引，NULL 允许多个 |
| 名字源切换后报表历史名字变化 | 店长看到「阿伦（账号）」变成「阿伦」 | 这是统一口径的预期效果；有独立场景与回归测试 |
| 新增权限码导致非管理员 403 | 管理页打不开 | 注册进 `【gen:permissions】` 块；既有 `syncRolePermissions` 自动授权 admin 全量 / user 只读；guard 三项全绿 |
| 前端无测试框架 | 管理页交互无法自动化 | UI 场景标 `人工确认` 并写明具体动作；接口由单测 + 冒烟兜住 |

## 开放问题（已裁定，无待确认项）

1. **【已裁定】岗位类型用字符串**。理由见 D1：新增岗位只加常量与白名单，不改表、不迁移。
2. **【已裁定】`user_id` 可空唯一且无物理外键**。理由见 D2：允许多个未关联员工，账号最多关联一名员工；引用完整性由服务层保证。
3. **【已裁定】管理页路径 `/barber/staff` 归入 `barber/settings`**。员工名册属门店设置；与 `store-config` 并列，不新建分组，规避单组叶子上限。
4. **【已裁定】权限新增 `staff:view` / `staff:edit`，候选仍用 `stylists:view`**。理由见 D6：员工已是独立实体，沿用 `stylists:*` 语义错配；既有授权逻辑自动覆盖新码。
5. **【已裁定】`staff` 加入数据范围豁免清单**。员工名册无归属 / 部门维度，挂 DataScope 会让 self 档恒空集；这是决策不是疏漏。
6. **体量说明**：档位按实际评估为 **standard/L**，本变更 7 需求 / 30 场景 / 14 任务，低于 L 档 40 场景 / 24 任务上限。跨模型 + 迁移 + 数据范围 + 前后端，任务按「同一文件同一批次」合并，未靠拆细充数。
