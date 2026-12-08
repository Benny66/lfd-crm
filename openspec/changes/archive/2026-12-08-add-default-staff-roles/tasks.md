# 任务：默认岗位角色与配套账号初始化

改动在后端 `backend/database/`，S 档 2 批：批 1 定义与初始化实现（4 条），批 2 测试与验收（4 条）。

路径均为本机 `/Users/bennywen/project/bennywen/lfd-crm`。**实现铁律（与 design.md 一致）**：

1. MUST NOT 新增权限码；三张矩阵只能取自 `initBaseData` 已有的 61 个 code。
2. MUST NOT 改 `backend/router/**`、`backend/services/**`、`frontend/**`、`deps.yaml`。
3. admin / user 两个既有角色的创建与权限同步逻辑 MUST 保持不变。
4. 权限只在该角色「本次新建」时分配；已存在角色 MUST NOT 被重新同步。
5. 账号只按 `username` 判断存在性，命中即跳过；MUST NOT 覆盖密码、姓名、角色绑定。
6. 所有新增写库操作 MUST 幂等（连续两次 `database.Init()` 结果一致）。
7. `go` 命令需 `export PATH="$HOME/.goenv/versions/1.26.2/bin:$PATH"`，且 MUST 在 `backend/` 下执行。

## 1. 定义与初始化实现

- [x] 1.1 【backend】新建 `backend/database/default_staff_roles.go`：定义 `defaultRoleDef{Code,Name,Description,Sort,Permissions}`、`defaultAccountDef{Username,RealName,Password,RoleCode,StaffNo,StaffType}`，导出 `DefaultStaffRoles`（manager sort10 / receptionist sort20 / stylist sort30，权限码严格按规格表：39 / 20 / 6 个）与 `DefaultStaffAccounts`（manager/S001、receptionist/S002、stylist/S003，密码均 `123456`，岗位 manager/receptionist/barber）。
      验证：`cd backend && go build ./...` 退出码 0；`grep -c '"' database/default_staff_roles.go` 合理即可，不要求计数。

- [x] 1.2 【backend】`backend/database/database.go`：新增 `ensureDefaultRole(def) (models.Role, bool, error)`（`Where("code = ?").First` 命中返回 `created=false`，未命中 `Create` 返回 true）；在 `initBaseData` 原有 admin/user 创建之后，遍历 `DefaultStaffRoles` 调用它，`created=true` 时按 code 查权限并 `syncRolePermissions`（权限不存在只记日志不中断）。
      验证：`go build ./...`；启动日志不再出现「角色已存在但仍被同步权限」的路径（代码审查）。

- [x] 1.3 【backend】`backend/database/database.go` 新增 `initDefaultStaffAccounts()`：遍历 `DefaultStaffAccounts`，按 `username` 查用户（存在则跳过）；新建时 bcrypt 加密密码、`Status=1`、`IsAdmin=false`，创建后绑定对应 role（`UserRole`）；随后按 `user_id` 查 `barber_staff`，无则用 `StaffNo/StaffType` 建档（`Status=1`），`staff_no` 冲突时 `log.Printf` 并继续。首次创建账号时打印「已创建默认账号 <username> / <password>（角色 <code>），请登录后修改密码」。
      验证：`go build ./...`；`grep -n "initDefaultStaffAccounts" database/database.go` 命中定义与调用两处。

- [x] 1.4 【backend】把 `initDefaultStaffAccounts()` 的调用放在 `initBaseData` 中 `syncPermissions` 与 user 只读权限同步之后、`initBarberBaseData()` 之前；MUST NOT 改动 admin 全量同步与 user 只读同步两段。
      验证：`go build ./...`；`git diff backend/database/database.go` 只含角色创建改造、两处新增函数与一行调用。

## 2. 测试与验收

- [x] 2.1 【backend】新建 `backend/database/default_staff_roles_test.go`（`package database`）：复用 `t.Setenv("BASE_BACKEND_DB_LOG","silent")` + 临时目录 sqlite + `config.GlobalConfig` 覆盖的方式跑真实 `database.Init()`（参照 `services/dict_service_test.go` 的 `setupSeededDictDB`），断言：① 五个角色齐备且三个新角色 `status=1`、sort 为 10/20/30；② 三个账号存在、`is_admin=false`、bcrypt 可校验 `123456`；③ 三条员工档案 `S001/S002/S003` 的岗位与 `user_id` 关联正确；④ `role_permissions` 中三个角色的权限数分别为 39/20/6，且 manager 不含 `users:view`、receptionist 不含 `orders:refund`、stylist 只含 6 个 code。
      验证：`cd backend && go test ./database/ -run TestDefaultStaffRoles -v` 通过。

- [x] 2.2 【backend】同文件补幂等与不覆盖用例：① 连续两次 `Init()` 后角色/账号/员工行数不变、manager 权限数仍 39；② 改 `manager` 密码后再次 `Init()`，新密码仍可校验、`123456` 失败；③ 删除 manager 的 `orders:refund` 后 `Init()`，该权限未被补回；④ 预置一个 `username=stylist` 的普通用户（不同角色）后 `Init()`，其密码与角色不被改动、且不新增第二条 `S003`。
      验证：`go test ./database/ -run TestDefaultStaffRolesIdempotent -v` 通过。

- [x] 2.3 【backend】全量校验：`export PATH="$HOME/.goenv/versions/1.26.2/bin:$PATH" && make lint && make test` 退出码 0（`make test` 含 guard：权限注册、分层、模型完整性）。
      验证：日志落 `/tmp/workbuddy-add-default-staff-roles-verify.log`。

- [x] 2.4 【backend】实机验证：重启后端（`go run` 或 `make dev`）后确认库中出现 3 角色 / 3 账号 / 3 员工；用 `manager` / `receptionist` / `stylist` + `123456` 分别登录，核对：① 落地页分别为 `/barber/report`、`/barber/member`、`/barber/member`；② 侧边栏可见项符合规格（店长无系统管理、前台无员工管理与报表、发型师只有四项）；③ `/system/user` 三个账号均 403；④ 一次消费页发型师下拉能看到「发型师」。
      验证（实测）：`curl` 登录三账号 → 权限数 39/20/6；接口鉴权 `/api/users`、`/api/logs/login` 三账号均 403、`/api/reports/store` 仅 manager 200；`/api/stylists` 下拉出现第 4 条「发型师 / stylist」；落地页与可见菜单由 `resolveLandingPath` 规则 + 角色权限与路由 `meta.permission` 求交核对（manager 12 项→`/barber/report`，receptionist 8 项、stylist 5 项→`/barber/member`）。
