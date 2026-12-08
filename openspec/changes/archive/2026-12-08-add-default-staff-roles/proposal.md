## Why

新装好的系统只有「超级管理员」和「普通用户」两个角色，以及一个 admin 账号。店主给员工开号时没有可选的岗位角色，只能手工勾权限，勾漏了就是「店员点开报表 403」或「前台能改门店配置」；员工档案还得先在「员工管理」里建一遍、再去「用户管理」里建账号并关联，两边容易对不上，开单时选不到发型师。

理发店的实际岗位是固定的三类：店长、前台收银、发型师。这三类角色的权限边界应该开箱即用，对应的登录账号与员工档案也应该一次建好，让店主登录后只需要改密码、改姓名，而不是从零拼权限。

## What Changes

- 初始化时按 `code` 幂等补建三个默认角色：`manager`（店长）、`receptionist`（前台）、`stylist`（发型师）。不再用「roles 表为空才建」的整表守卫，存量库也能补齐。
- 每个默认角色在**首次创建时**写入一份固定的权限矩阵；角色已存在则不再改动其权限（避免覆盖店主后来的调整）。
- 新增三个默认登录账号：`manager` / `receptionist` / `stylist`，初始密码统一 `123456`，姓名分别为「店长」「前台」「发型师」，均启用、非管理员。
- 同步创建三条员工档案（`S001` / `S002` / `S003`）并按岗位关联到对应账号：店长→manager、前台→receptionist、发型师→barber。开单时的发型师下拉可直接看到「发型师」。
- 初始化保持幂等：账号已存在不改密码、不重复建员工档案、重复启动不产生重复数据。
- 首次创建账号时在启动日志打印账号与初始密码（仅首次，之后不再打印）。

## Capabilities

### New Capabilities

- `default-staff-roles`: 店长 / 前台 / 发型师三类默认角色的权限矩阵，以及与之配套的默认账号、员工档案的幂等初始化。

### Modified Capabilities

无。既有的 `frontend-rbac`（登录落地与菜单权限）与权限码定义均不改动，本次只新增角色与账号数据。

## Impact

**后端**
- 修改：`backend/database/database.go`（角色创建改为按 code 幂等；新增 `initDefaultStaffAccounts` 并在 `syncPermissions` 之后调用）
- 新增：`backend/database/default_staff_roles.go`（权限矩阵与账号/员工定义，便于测试直接引用）
- 新增：`backend/database/default_staff_roles_test.go`

**不改**
- 权限码清单（不新增权限码）
- `backend/router/**`、`backend/services/**`（角色/用户接口原样可管理这些新数据）
- 前端（角色管理、用户管理、员工管理三页自动显示新数据）
- `deps.yaml`（无新依赖）

**数据影响**：现有 `base_backend.db` 在下次启动时补出 3 个角色 + 3 个账号 + 3 条员工档案；admin 与 3 个 demo 账号不受影响。
