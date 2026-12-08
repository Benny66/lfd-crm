## Context

`database.Init()` 在每次启动时执行 `AutoMigrate` → `initBaseData()` → `seedDefaultServiceItems()`。`initBaseData()` 现在的顺序是：

1. `roleCount == 0` 才创建 `admin` / `user` 两个角色；
2. `userCount == 0` 才创建 admin 账号并绑定 admin 角色；
3. 声明 61 个权限码 → `syncPermissions` 按 code 补齐；
4. 给 admin 角色同步全部权限、给 user 角色同步全部 `:view`；
5. `initBarberBaseData()`（门店配置 + 积分规则）。

`syncRolePermissions` 是「只增不删」的幂等追加。`barber_staff` 已存在，`user_id` 唯一，岗位类型常量有 `barber` / `manager` / `receptionist` / `technician`。

现有库：角色 2 个（admin 61 权限 / user 21 个只读），用户 admin + 3 个 demo 发型师，员工 3 条（各关联 demo 账号）。

## Goals / Non-Goals

**Goals:**

1. 新库与存量库启动后都有「店长 / 前台 / 发型师」三个可直接分配的角色。
2. 三个角色各有一套贴合岗位的权限，店主不需要勾权限就能用。
3. 三个账号与员工档案一次建好，开单能直接选到发型师。
4. 重复启动、改密码、改权限之后，初始化不再动这些数据。
5. 权限矩阵集中在一处，测试可直接引用同一份定义，避免规格与代码漂移。

**Non-Goals:**

- 不新增权限码，不调整既有 61 个权限的语义。
- 不做「一键重置默认角色权限」的接口或按钮。
- 不建技师/学徒角色（岗位常量保留，本次不出角色）。
- 不改角色管理、用户管理、员工管理的接口与前端页面。
- 不为默认账号强制改密（仅日志提示 + 文档说明）。

## Decisions

### D1 权限矩阵单独放 `database/default_staff_roles.go`

`database.go` 已经有 500 行，塞进三张权限表会更难读。新文件只存常量与定义：

```go
type defaultRoleDef struct {
    Code, Name, Description string
    Sort                    int
    Permissions             []string
}
type defaultAccountDef struct {
    Username, RealName, Password string
    RoleCode                     string
    StaffNo, StaffType           string
}
var DefaultStaffRoles = []defaultRoleDef{...}
var DefaultStaffAccounts = []defaultAccountDef{...}
```

测试可直接遍历 `DefaultStaffRoles` 断言数量与内容，不需要重复抄一遍期望值；`database.go` 只负责「确保存在 + 首次分配权限 + 建账号与员工」。

### D2 角色创建从「整表 Count == 0」改为按 code 逐条确认

原守卫在存量库永远为假，新角色补不进去。改为：

```go
func ensureRole(def defaultRoleDef) (role models.Role, created bool, err error)
```

用 `Where("code = ?", def.Code).First` 判断：命中直接返回 `created=false`；未命中才 `Create`。

保留原有的 admin/user 创建逻辑不变（它们已被 Guard 测试引用，改动面越小越好）。

### D3 权限只在该角色「本次新建」时分配

`syncRolePermissions` 只增不删，若每次启动都同步，店主从 `manager` 移除的 `orders:refund` 会在下次启动被补回。因此分配权限必须以 `created` 为条件。admin 的「每次全量同步」保持不变（系统角色语义不同）。

### D4 账号按 username 幂等，密码只在创建时写入

`Where("username = ?").First`：存在则跳过（不改密码、不改角色绑定、不改姓名）。这道判断同时避免「店主把 stylist 账号改成了别人的」被初始化覆盖。密码用 `bcrypt.GenerateFromPassword(..., bcrypt.DefaultCost)`，与 admin 一致。

### D5 员工档案按 user_id 幂等，工号冲突时跳过并记日志

`Where("user_id = ?").First`：已关联则跳过。`staff_no` 有唯一索引，若 `S001` 已被别的档案占用，`Create` 会失败——此时记一条 `log.Printf` 并继续，不中断启动（员工档案缺失只影响开单下拉，不应让服务起不来）。岗位类型映射：`manager→manager`、`receptionist→receptionist`、`stylist→barber`。

### D6 调用位置：`syncPermissions` 之后、`initBarberBaseData` 之前

角色创建本身不依赖权限，但权限分配需要 `permissions` 表已有记录，所以 `initDefaultStaffAccounts()` 放在 `syncPermissions(permissions)` 与 user 角色同步之后、`initBarberBaseData()` 之前。函数内部顺序：ensure 三角色 → 分配权限（仅新建）→ 建账号与角色绑定 → 建员工档案。

### D7 首次创建日志

```go
log.Printf("已创建默认账号 %s / %s（角色 %s），请登录后修改密码", username, password, roleCode)
```

只在 `created=true` 时打印。已有账号不打印，避免每次启动把密码刷进日志。

### D8 不新增权限码，复用现有 61 个

三张矩阵全部取自 `initBaseData` 已声明的 code。guard 的单向校验（router ⊆ initBaseData）不受影响；也不需要改权限声明块。

## Risks / Trade-offs

| 风险 | 处置 |
|---|---|
| 统一弱密码 `123456` 被滥用 | 账号 `is_admin=false`、权限按岗位收敛；创建时日志提示改密；规格写明初始密码仅用于首次登录 |
| 存量库里已有人手工建了 `manager` 角色但权限不同 | 按 code 命中即跳过，不覆盖；店主可自行调整 |
| 店主删掉的默认权限重启后回补 | 权限只在新角色创建时写入（D3），已存在角色不再触碰 |
| `staff_no` 与既有档案冲突导致员工没建上 | 记日志并继续，不阻塞启动；店主可在员工管理里手工补 |
| 三个账号出现在生产环境被误用 | 均为普通权限；店主可禁用或改密；不建 admin 级账号 |
| `roles` 表存在其他同 code 但大小写不同的历史数据 | code 唯一索引本身区分大小写，本次统一小写，冲突概率极低；冲突时 `First` 取到即跳过 |
