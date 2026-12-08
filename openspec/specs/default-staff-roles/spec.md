# default-staff-roles Specification

## Purpose

TBD - created by archiving change add-default-staff-roles. Update Purpose after archive.

## Requirements

### Requirement: 三个默认角色按 code 幂等补建

系统初始化 MUST 按 `code` 逐个确认下列角色存在，不存在则创建；MUST NOT 再用「roles 表为空才创建」的整表守卫：

| code | 名称 | 说明 |
|---|---|---|
| `manager` | 店长 | 门店经营全流程，不含系统管理 |
| `receptionist` | 前台 | 接待、开单收款、建档充值 |
| `stylist` | 发型师 | 看单、看客户、记理发记录 |

角色属性 MUST 为 `Status=1`、`Sort` 在 `admin`/`user`（均为 0）之后依次为 10 / 20 / 30，使角色列表按「店长 → 前台 → 发型师」展示。已存在的同 `code` 角色 MUST 原样保留（名称、状态、排序、权限均不覆盖）。

#### Scenario: 全新库启动后三类角色齐备

- **WHEN** 空库首次启动并执行 `database.Init()`
- **THEN** `roles` 表中存在 `admin`、`user`、`manager`、`receptionist`、`stylist` 五个角色，三个新角色 `status=1`

#### Scenario: 存量库补齐缺失角色

- **WHEN** 库中已有 `admin` 与 `user`（无新角色）时启动
- **THEN** 补建 `manager`、`receptionist`、`stylist` 三条，原有两条角色记录字段不变

#### Scenario: 已存在的同 code 角色不被覆盖

- **WHEN** 店主已手工建了 `code=manager` 的角色并把名称改成「门店经理」、禁用了一个权限
- **THEN** 启动后该角色名称仍为「门店经理」，权限不被重新补齐，也不新增重复的 `manager` 行

### Requirement: 店长角色的权限矩阵

`manager` 角色首次创建时 MUST 写入下列 39 个权限码，MUST NOT 包含任何系统管理类权限（`users:*`、`roles:*`、`permissions:*`、`dict:*`、`logs:view`、`departments:*`）：

- 账户：`accounts:view` `accounts:create` `accounts:edit`
- 成员：`members:view` `members:create` `members:edit` `members:phone:view`
- 订单：`orders:view` `orders:create` `orders:refund` `orders:export`
- 发型师：`stylists:view`
- 充值：`recharges:view` `recharges:create` `recharges:refund` `recharges:adjust`
- 余额：`balance_ledgers:view` `balance_ledgers:export`
- 积分：`points_ledgers:view` `points_ledgers:adjust`
- 次卡：`cards:view` `cards:create`
- 导入：`import_batches:view` `import_batches:create` `import_batches:confirm` `import_batches:rollback`
- 服务项目：`service_items:view` `service_items:create` `service_items:edit` `service_items:delete`
- 门店配置：`store_config:view` `store_config:edit`
- 理发记录：`haircut_records:view` `haircut_records:create` `haircut_records:update` `haircut_records:delete`
- 报表：`reports:view`
- 员工：`staff:view` `staff:edit`

#### Scenario: 店长登录后看到经营全貌

- **WHEN** 以 `manager` 账号登录
- **THEN** 侧边栏可见客户、交易（订单/一次消费/储值/次卡/积分）、服务（理发记录/服务项目）、数据（统计报表/存量导入）、设置（门店配置/员工管理），落地页为 `/barber/report`

#### Scenario: 店长进不了系统管理

- **WHEN** 以 `manager` 账号直接访问 `/system/user`
- **THEN** 跳转 `/403`；分配权限树中也不出现系统管理分组

#### Scenario: 店长可退款但前台不可

- **WHEN** 店长打开订单详情、前台打开同一页
- **THEN** 店长看到「整单退款」按钮，前台不渲染该按钮（缺 `orders:refund`）

### Requirement: 前台角色的权限矩阵

`receptionist` 角色首次创建时 MUST 写入下列 20 个权限码，MUST NOT 包含退款、余额调整、积分调整、历史导入、员工管理、门店配置编辑与报表：

- 账户：`accounts:view` `accounts:create` `accounts:edit`
- 成员：`members:view` `members:create` `members:edit` `members:phone:view`
- 订单：`orders:view` `orders:create` `orders:export`
- 发型师：`stylists:view`
- 充值：`recharges:view` `recharges:create`
- 余额：`balance_ledgers:view`
- 积分：`points_ledgers:view`
- 次卡：`cards:view` `cards:create`
- 服务项目：`service_items:view`
- 理发记录：`haircut_records:view` `haircut_records:create`

#### Scenario: 前台能完成日常接待

- **WHEN** 以 `receptionist` 账号登录
- **THEN** 可以新建客户、开单、录充值、买次卡、记理发记录；侧边栏不出现「员工管理」「统计报表」「存量导入」，门店配置页只读

#### Scenario: 前台无法退款与调整余额

- **WHEN** 前台打开订单详情或储值页
- **THEN** 不渲染「整单退款」「手工调整余额」按钮；直接调用对应接口返回 403

### Requirement: 发型师角色的权限矩阵

`stylist` 角色首次创建时 MUST 仅写入 6 个权限码：`members:view`、`orders:view`、`service_items:view`、`haircut_records:view`、`haircut_records:create`、`haircut_records:update`。

#### Scenario: 发型师只看到与自己工作相关的菜单

- **WHEN** 以 `stylist` 账号登录
- **THEN** 侧边栏只有客户档案、订单、理发记录、服务项目；落地页为 `/barber/member`（无 `reports:view`，按菜单顺序取第一个有权页面）

#### Scenario: 发型师不能开单收款

- **WHEN** 发型师访问 `/barber/consume` 或 `/barber/stored-value`
- **THEN** 跳转 `/403`（缺 `orders:create` / `recharges:view`）

### Requirement: 默认账号与员工档案同步初始化

三个默认角色首次创建后，系统 MUST 按用户名幂等创建下列账号，并在同一次初始化中为其建立员工档案并关联 `user_id`：

| username | 姓名 | 初始密码 | 角色 | 员工工号 | 岗位类型 |
|---|---|---|---|---|---|
| `manager` | 店长 | `123456` | `manager` | `S001` | `manager` |
| `receptionist` | 前台 | `123456` | `receptionist` | `S002` | `receptionist` |
| `stylist` | 发型师 | `123456` | `stylist` | `S003` | `barber` |

账号 MUST 为 `status=1`、`is_admin=false`，密码 MUST 以 bcrypt 哈希落库。员工档案 MUST 为 `status=1`，`user_id` 唯一关联对应账号。

#### Scenario: 三个账号可直接登录

- **WHEN** 初始化完成后用 `manager` / `receptionist` / `stylist` 分别以 `123456` 登录
- **THEN** 均登录成功，返回的角色列表各自只有一个对应角色

#### Scenario: 开单时能选到发型师

- **WHEN** 店长在一次消费页打开发型师下拉
- **THEN** 列表中包含「发型师」这条员工档案（来源于 `barber_staff`，不是用户表）

#### Scenario: 员工档案与账号一一对应

- **WHEN** 打开员工管理页
- **THEN** 存在 `S001`/`S002`/`S003` 三条档案，岗位分别为店长/前台/发型师，且各自关联了对应登录账号

### Requirement: 初始化幂等且不覆盖店主改动

重复执行 `database.Init()` MUST NOT 产生重复角色、重复账号、重复员工档案，MUST NOT 重置已有账号密码，MUST NOT 恢复店主后来从默认角色上移除的权限。

账号仅在首次创建时于启动日志打印一次「用户名 / 初始密码」，后续启动 MUST NOT 再打印密码。

#### Scenario: 重启两次数据不翻倍

- **WHEN** 连续执行两次 `database.Init()`
- **THEN** `roles` 中 `manager` 只 1 行、`users` 中 `manager` 只 1 行、`barber_staff` 中 `S001` 只 1 行，`role_permissions` 中 `manager` 的权限数仍为 39

#### Scenario: 改过密码后重启不还原

- **WHEN** 店主把 `manager` 账号密码改成其他值后重启服务
- **THEN** 该账号仍可用新密码登录，`123456` 失效

#### Scenario: 店主收窄过权限后重启不补回

- **WHEN** 店主在角色管理里从 `manager` 角色移除了 `orders:refund` 后重启
- **THEN** 该角色仍不含 `orders:refund`

#### Scenario: 用户名已存在时不重复建

- **WHEN** 库中已存在一个普通账号 `username=stylist`（非本次初始化创建）
- **THEN** 初始化跳过该账号，不改其密码与角色，也不为其强行建员工档案
