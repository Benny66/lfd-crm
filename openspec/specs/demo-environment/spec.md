# demo-environment Specification

## Purpose

TBD - created by archiving change demo-mode-guard. Update Purpose after archive.

## Requirements

### Requirement: 演示模式由配置开启，且默认关闭

系统 SHALL 通过 `demo.enabled` 配置项决定是否进入演示模式，默认值 MUST 为 `false`。
配置 MUST 同时支持 `config.yaml` 与 `BASE_BACKEND_DEMO_ENABLED` 环境变量，环境变量优先。
前端 MUST 能通过 `GET /api/system/info` 的 `demo_mode` 字段得知当前是否演示环境。

#### Scenario: 默认配置不影响生产行为
- **WHEN** 配置中不存在 `demo` 段
- **THEN** `demo_mode` 为 `false`，所有既有写操作与提示保持不变

#### Scenario: 环境变量开启演示模式
- **WHEN** 部署侧设置 `BASE_BACKEND_DEMO_ENABLED=1` 且未配置 yaml
- **THEN** 服务启动后进入演示模式，`GET /api/system/info` 返回 `demo_mode: true`

#### Scenario: 关闭演示模式后限制自动解除
- **WHEN** 将 `demo.enabled` 改为 `false` 并重启
- **THEN** 退款、删除、导出、导入确认恢复可用，admin 不再被守卫拦截

### Requirement: 内置 admin 账号在演示模式下不可被改坏

演示模式下，系统 SHALL 拒绝任何会使内置管理员（`is_admin = true` 或账号名为 `admin`）失联的写操作：
自助修改密码、后台重置密码、禁用、删除、修改角色。
拒绝时 MUST 返回 400 与明确原因，且 MUST NOT 部分写入。

#### Scenario: 自助修改 admin 密码被拒
- **WHEN** 以 admin 登录并调用 `PUT /api/auth/password`
- **THEN** 返回 400，提示演示环境已锁定内置管理员账号，密码保持不变

#### Scenario: 后台重置 admin 密码被拒
- **WHEN** 其他有 `users:edit` 的用户调用 `POST /api/users/:id/reset-password` 且目标为 admin
- **THEN** 返回 400，密码保持不变

#### Scenario: 非 admin 用户改自己的密码不受影响
- **WHEN** 演示模式下普通用户修改自己的密码
- **THEN** 修改成功，不受管理员守卫影响

### Requirement: 演示模式启动自愈内置 admin

当 `demo.enabled = true` 且 `demo.admin_password` 非空时，服务每次启动 SHALL 将 admin 恢复为可登录状态：
- 账号不存在时重建，并绑定超管角色
- 账号存在时把密码重置为配置值、状态置为启用、`is_admin` 置为 true

#### Scenario: 密码被改后重启即可恢复
- **WHEN** admin 密码已被改为其他值，随后带演示配置重启服务
- **THEN** 可用 `demo.admin_password` 登录，日志记录一条自愈说明

#### Scenario: 账号被删除后重启自动重建
- **WHEN** admin 用户已被删除，随后带演示配置重启
- **THEN** 重新创建 admin 并绑定超管角色，同样可登录

#### Scenario: 未配置初始密码时不自愈
- **WHEN** `demo.enabled = true` 但 `demo.admin_password` 为空
- **THEN** 启动不修改 admin 密码，仅打印一条跳过说明，其余限制仍生效

### Requirement: 演示模式限制治理与破坏性写操作

演示模式下，系统 SHALL 在路由层统一拒绝以下请求，并返回 400 与可读原因：
- 退款类：`POST /orders/:id/refund`、`POST /orders/:id/partial-refund`、`POST /recharges/:id/refund`
- 删除类：所有 `DELETE` 方法的业务与系统接口
- 全量导出：所有路径以 `/export` 结尾的接口
- 导入写库：`/imports/:id/confirm`、`/import_batches/:id/confirm`、`/import_batches/:id/rollback`、`/import_batches/upload`
- 治理写：`POST/PUT/DELETE /users`、`/roles`、`/permissions`、`/departments`

同时 MUST NOT 拦截：登录、`GET /api/system/info`、开单与结算、充值、买卡、核销、编辑客户档案、导入预览等非破坏性写入。

#### Scenario: 演示模式退款被拒
- **WHEN** 演示模式下对已支付订单调用整单退款
- **THEN** 返回 400，提示演示环境不开放该操作，订单状态不变

#### Scenario: 删除与导出被拒
- **WHEN** 演示模式下调用任一 DELETE 接口或 `/export` 导出接口
- **THEN** 均返回 400，数据保持不变

#### Scenario: 开单链路不受影响
- **WHEN** 演示模式下完成一次开单、结算与充值
- **THEN** 全部成功，说明演示流程可完整走通

#### Scenario: 导入预览可用但确认被拒
- **WHEN** 演示模式下上传导入文件并预览
- **THEN** 预览返回校验结果；点击确认导入返回 400

### Requirement: 前端在演示模式下给出明确提示

演示模式下，PC 与 H5 SHALL 在页面顶部展示演示横幅，并将受限入口置灰或隐藏且给出原因；
受限入口 MUST 与后端拦截规则一致，避免用户点击后才看到报错。

#### Scenario: PC 顶部显示演示横幅
- **WHEN** 演示模式下登录 PC 端
- **THEN** 顶栏出现「演示环境 · 数据仅用于功能演示」提示

#### Scenario: 用户管理页受限按钮置灰
- **WHEN** 演示模式下打开用户管理页
- **THEN** 新增用户、重置密码、编辑角色、禁用、删除按钮不可用，hover 显示原因

#### Scenario: H5 我的页改密码入口置灰
- **WHEN** 演示模式下以 admin 打开 H5「我的」
- **THEN** 修改密码入口不可点击并提示演示环境已锁定
