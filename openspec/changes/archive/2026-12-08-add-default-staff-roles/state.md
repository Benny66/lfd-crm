# 变更状态

mode: standard
档位: S（1 能力 / 17 场景 / 8 任务 / 2 批）
形态: 后端数据初始化；新增三角色权限矩阵 + 三账号 + 三员工档案
技术栈: Go 1.26 + GORM + bcrypt；复用既有 roles/users/user_roles/role_permissions/barber_staff 表
验收方式: go test ./database + make lint + make test + 重启实机登录三账号核对权限与菜单
更新: 2026-12-08

## 验收结论

结论：通过（含待人工确认）

证据（日志 `/tmp/workbuddy-add-default-staff-roles-verify.log`、`/tmp/workbuddy-backend-default-roles.log`）：

- 构建层：`make lint` 0，`go build ./...` 0。
- 逻辑层：`go test ./database/ -run 'TestDefaultStaffRoles'` 2 个用例全通过；`make test` 0（含 guard）。
- 交互层（接口实证）：实机库 5 角色（sort 0/0/10/20/30）、3 账号绑定正确角色、3 员工档案 S001/S002/S003；三账号登录权限数 39/20/6；`/api/users`、`/api/logs/login` 三账号均 403，`/api/reports/store` 仅 manager 200，`/api/staff` 仅 manager 200，`/api/stylists` 仅 manager 与 receptionist 200 且下拉含第 4 条「发型师」；二次重启无新建日志、行数不变。
- 视觉层：未做浏览器截图。

待人工确认：

1. 用 manager / receptionist / stylist（密码 123456）在浏览器登录，确认侧边栏可见项：店长 12 项无系统管理、前台 8 项无员工管理与报表、发型师 5 项。
2. 确认落地页分别为统计报表、客户档案、客户档案。

## 偏离记录

- `frontend/src/guide/storage.js` 的本地键前缀由 `guide:done` 改为 `guide.done`：原写法被 `internal/guard` 的前端 RBAC 护栏误判为权限码，导致基线 `make test` 红灯（上一轮操作指引交付时已存在，非本变更引入）。仅改存储键字面量，行为不变，代价是旧的「已看过」标记失效、引导会重新弹一次。
