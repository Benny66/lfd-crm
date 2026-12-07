## Context

基座（lfd-crm）当前只有通用能力（RBAC、部门、字典、日志、数据范围），无业务模块。理发店 PRD v1.2 定义了 11 个模块，本次取首个垂直切片：客户档案 → 开单结算 → 储值/次卡/积分 → 存量导入。

已由用户拍板的口径（阶段 0 澄清结果）：

| 口径 | 取值 |
|---|---|
| 交付范围 | 垂直切片：档案 + 订单 + 储值 + 积分 + 次卡 + 存量导入 |
| 端形态 | 店员 H5 落 `mobile/`（Vant），管理后台落 `frontend/`（Element Plus） |
| 多店 | 本次单店，业务表不带 `store_id` |
| 次卡 | 按项目计次，扣减次数；不与储值本金/赠送金分账 |
| 手机号 | 本次只做展示脱敏，不做字段级加密 |
| 存量导入 | 本次做 |

基座约束（读 AGENTS.md / backend/CLAUDE.md / internal/guard 得出）：

- 三层分层：`controller → service → model`，guard 测试静态强制（service 不得 import gin、controller 不得碰 GORM、controller 不得手写 `c.JSON`）
- 响应协议：`{code, message, data}`，分页 `{list, total, page, page_size}`；业务码 400/404/500 对应 HTTP 200，401/403 对应 HTTP 401/403
- 权限码：router.go 用到的每个 `PermissionRequired("x:y")` MUST 在 `database.go` 的 `【gen:permissions】` 块注册
- 数据范围：**每条带 `<res>:view` 的 GET 路由 MUST 同一行紧跟 `middleware.DataScope("<res>")`**，除非该资源在 `dataScopeExemptResources` 显式登记豁免
- 模型：每个内嵌 `BaseModel` 的结构体 MUST 出现在 `AutoMigrate` 列表
- 前端：路由 `meta.permission` 的权限码 MUST 已在后端 router.go 出现；菜单 MUST 归入分组（menu-grouping ESLint 规则）；禁止改 `Layout.vue`
- 依赖：新增直接依赖 MUST 登记 `deps.yaml`（本次不新增）

## Goals / Non-Goals

**Goals:**

- 打通「登记 → 查档 → 开单 → 储值/次卡/积分变动 → 存量导入」主干，业务数据可跑
- 资产（储值、积分、次卡）严格落在账户层，行为（订单、到店统计）严格落在成员层
- 每一笔余额与积分变动都有流水，余额恒等于流水合计
- 关键写操作（开单支付、退款、导入确认、导入回滚）在单事务内完成
- 跑通 `make test` / `make lint` / `make smoke`，并提交可重复执行的冒烟脚本
- 为后续模块（理发记录、预约、报表、预测）留下可复制的模块范式

**Non-Goals:**

- 理发记录、照片存档与对象存储
- 预约管理、提醒名单、爽约
- 五张统计报表、到店预测、流失评分、唤醒名单
- 积分兑换商品与核销、积分抵扣、积分过期
- 成员迁出、账户换号、账户合并、账户注销
- 多店隔离（`store_id`）、门店实体
- 手机号字段级加密
- 积分余额一致性的定时调度（本次仅提供手动触发接口）
- 部分退款

## Decisions

### 一、金额一律用整数分（int64）

所有金额字段（余额、单价、实收、赠送金）MUST 用 `int64` 存储「分」，MUST NOT 用 `float64` 或数据库 `decimal`。

**为什么这样选**：储值余额是账实一致的生命线，浮点累加会产生 `0.0000001` 级误差，导出对账时与纸质账对不上。整数分没有精度问题，且 SQLite 与 MySQL 行为一致。前端展示时统一除以 100 格式化为元。

**代价**：接口契约里金额单位是分，前端必须显式换算。已在 spec 中把「金额为非负整数（单位：分）」写成校验规则，避免误传元。

### 二、账户层与成员层的边界

| 层级 | 表 | 承载 |
|---|---|---|
| 账户 | `barber_accounts` | 手机号（唯一）、称呼、会员标识、等级、储值本金、储值赠送金、积分余额、累计充值本金、预付合同编号、状态 |
| 成员 | `barber_members` | 姓名、与户主关系、头像、微信号、生日、来源渠道、首次/最近到店、到店次数、累计消费、状态、备注 |

账户层字段 MUST NOT 出现在成员表；订单、偏好、到店统计 MUST NOT 出现在账户表。

**为什么这样选**：PRD 的核心设计。储值与积分在小店实际经营中是「一家人共用一张卡」，放账户层符合直觉且避免拆分纠纷；到店行为与偏好是个人属性，放成员层否则预测与流失判定失真（预测本次不做，但结构必须一次定对，否则后续迁移代价高）。

### 三、余额与积分只能由流水变更

账户的 `principal_balance`、`gift_balance`、`points_balance` MUST 只能由 service 层在事务中伴随流水写入更新，MUST NOT 接受客户端传入这三个字段作为写入值，MUST NOT 提供任何直接编辑入口。

**为什么这样选**：账实一致的唯一保证。spec 里明确「客户端传入余额被忽略」的场景。手工调整是唯一例外，但它也必须写流水（变动类型 `手工调整`）加审计日志。

**实现约束**：controller MUST NOT 解析余额字段进 service；service 的更新方法签名 MUST NOT 含余额入参，只含流水变动量。

### 四、权限码与数据范围接线

**权限码**（router.go 中使用，全部需注册进 `initBaseData`）：

| 资源 | 权限码 |
|---|---|
| accounts | `accounts:view` `accounts:create` `accounts:edit` |
| members | `members:view` `members:create` `members:edit` `members:phone:view` |
| orders | `orders:view` `orders:create` `orders:refund` |
| recharges | `recharges:view` `recharges:create` `recharges:adjust` |
| balance_ledgers | `balance_ledgers:view` `balance_ledgers:export` |
| points_ledgers | `points_ledgers:view` `points_ledgers:adjust` `points_ledgers:verify` |
| cards | `cards:view` `cards:create` |
| import_batches | `import_batches:view` `import_batches:create` `import_batches:confirm` `import_batches:rollback` |
| service_items | `service_items:view` `service_items:create` `service_items:edit` `service_items:delete` |
| store_config | `store_config:view` `store_config:edit` |

**DataScope 接线**：guard 强制每条 `<res>:view` 的 GET 路由必须挂 `DataScope` 或登记豁免。

| 资源 | 处理 | Owner 列 |
|---|---|---|
| orders | 挂 `DataScope("orders")` | `barber_orders.stylist_id` |
| recharges | 挂 `DataScope("recharges")` | `barber_recharges.operator_id` |
| balance_ledgers | 挂 `DataScope("balance_ledgers")` | `barber_balance_ledgers.operator_id` |
| points_ledgers | 挂 `DataScope("points_ledgers")` | `barber_points_ledgers.operator_id` |
| cards | 挂 `DataScope("cards")` | `barber_cards.operator_id` |
| import_batches | 挂 `DataScope("import_batches")` | `barber_import_batches.operator_id` |
| accounts / members / service_items / store_config | **登记进 `dataScopeExemptResources`** | — |

**为什么 accounts / members 必须豁免**：`ScopeColumns` 只有 `Owner` 与 `Dept` 两个维度，且 `ApplyDataScope` 在两个原子都拼不出时返回 `1 = 0`（空集，fail-closed）。客户档案没有「归属员工」列——客户不属于任何一个员工。PRD 要求发型师必须能查客户偏好与上次发型（这是产品的核心价值），若给 members 配 `self` 档会导致发型师**看不到任何客户**。单店场景下客户档案本就是全员可见的共享数据，行级隔离诉求不存在。豁免清单是 guard 官方预留的扩展方式（源码注释：「新增资源若要豁免，必须在本清单里显式登记并写明理由」），本次按该约定登记并写明理由。

**为什么 orders 挂 DataScope**：PRD 权限表要求「发型师开单仅本人订单」。`barber_orders.stylist_id` 天然是归属人列，`self` 档正好实现该隔离。

**已知的 DataScope 局限**：当前 `resource` 固定为 `"*"`，即角色的数据范围档位对所有资源统一生效。发型师配 `self` 档后，`orders` 按 stylist_id 收窄，而 `recharges`/`cards`/`import_batches` 也会按 operator_id 收窄（发型师本就无权做这些操作，权限码层面已被 `recharges:create` 等拦住）。若后续需要按资源细分档位，是独立变更。

### 五、模块划分与生成策略

**本次不使用 `make gen`，改为按 `backend/_example/` 范例手写三层。**

AGENTS.md 第 4 条要求「优先使用 `make gen`」，本次偏离的理由（生成器面向标准 CRUD 新模块，与本次的实际形态冲突）：

| 冲突点 | 生成器行为 | 本次需求 |
|---|---|---|
| 模型命名 | 生成无前缀的 `Account` / `Member` / `Order` | 已有精确设计的 `BarberAccount` / `BarberMember` / `BarberOrder`（含唯一索引与幂等键）。生成器产出的模型会与之语义重复，且因内嵌 `BaseModel` 会被模型完整性护栏强制注册进 `AutoMigrate`，建出无人使用的僵尸表 |
| 权限码 | 固定注入 4 个（`view/create/edit/delete`） | design 第四节已精确声明 30 个权限码：本次不需要 `delete`（账户注销、成员迁出都不做），需要生成器不产出的 `refund` / `adjust` / `export` / `confirm` / `rollback` / `verify` / `phone:view` |
| 路由形态 | 固定注入 5 条标准 CRUD（含 `DELETE`） | 账户/成员/订单/导入均无删除语义；需要查重、查看完整手机号、退款、导入确认与回滚、一致性校验、导出等非 CRUD 路由 |
| 前端页面 | 生成通用 CRUD 表格 | 成员详情是多 tab 聚合页、导入是预览确认流，生成后仍需重写 |

生成器的资源占用检查还会因 `accounts:view` 已在 `initBaseData` 注册而直接拒绝执行（`错误：权限码 accounts:view 已存在`）。

**仍然遵守的部分**：三层分层铁律、统一响应协议、权限码注册、模型注册 `AutoMigrate`、JSON tag snake_case、文件命名 snake_case，全部按 `backend/_example/` 与 `backend/CLAUDE.md` 执行。

**走完整三层（含路由与页面）的模块**：`account`、`member`、`order`、`recharge`、`card`、`import_batch`、`service_item`、`store_config`

**从属实体（无独立路由与页面，挂在宿主聚合下）**：`member_preference`、`consent_log`、`order_item`、`order_payment`、`balance_ledger`、`points_ledger`、`points_rule`

**复数化坑**：`scripts/pluralize.sh` 对以 `s` 结尾的词加 `es`，所以模块名 MUST NOT 叫 `points`（会产出 `pointses`）。积分相关模块名用 `points_ledger` / `points_rule`，复数化为 `points_ledgers` / `points_rules`。模块名 `import_batch` 复数化为 `import_batches`（ch 结尾加 es）。

### 六、事务边界

以下操作 MUST 在单个数据库事务内完成，任一步失败 MUST 整体回滚：

| 操作 | 事务内包含 |
|---|---|
| 订单支付 | 创建订单与明细、支付拆分、扣减储值（写余额流水）、扣减次卡次数（写使用记录）、发放积分（写积分流水）、更新成员累计消费/到店次数/最近到店 |
| 订单退款 | 订单状态变更、储值退回（写余额流水）、次卡次数退回、积分扣回（写积分流水）、成员统计回滚 |
| 导入确认 | 逐行创建/匹配账户、创建首位成员、写入期初余额流水与积分流水、更新账户余额 |
| 导入回滚 | 逐账户写入反向流水、恢复余额、批次状态变更 |
| 成员迁出 | 本次不做 |

**为什么这样选**：订单支付同时动账户余额、积分、成员统计三处，拆成多事务会出现「扣了储值没发积分」的中间态，对账时无法追溯。

### 七、幂等键落数据库唯一索引

| 幂等对象 | 幂等键 | 实现 |
|---|---|---|
| 积分发放 | `source_type + source_no + rule_key + member_id` | `barber_points_ledgers` 唯一索引 |
| 导入行 | `batch_no + phone` | `barber_import_rows` 唯一索引 |
| 导入文件 | `file_hash` | `barber_import_batches` 唯一索引 |
| 单据号 | 订单号/充值单号/次卡号/批次号 | 各表唯一索引 |

**为什么这样选**：幂等靠应用层判断会在并发下失效，唯一索引是最后一道防线。业务层先查后写，撞唯一索引时转为「已发放过」的明确错误而不是 500。

### 八、单据号生成

单据号格式：`<前缀><YYYYMMDD><6 位当日序列>`，如 `ORD20261207000001`。

**为什么这样选**：PRD 要求「订单号唯一，含日期与序列」。序列用「当日该前缀的最大序号 + 1」，在事务内查询并依赖唯一索引兜底。并发撞号时重试一次（最多 3 次），仍失败返回业务码 500。

**代价**：单店并发 ≤ 20，撞号概率低；不引入独立发号表，避免为小场景增加表与锁。

### 九、导入实现

- 解析与校验用已登记的 `github.com/xuri/excelize/v2`（CSV 走标准库 `encoding/csv`）
- 上传走 multipart，服务端内存解析，**不落磁盘**（1000 行上限，文件体积可控）
- 预览阶段只写 `barber_import_batches`（状态 `预览`）与 `barber_import_rows`，MUST NOT 触碰账户与余额
- 确认时按行处理：已存在手机号按店主选择的「覆盖/跳过」执行；不存在则新建账户与首位成员（姓名 `待补充`）
- 「期间无消费」判定口径：该批次导入的账户在批次确认时间之后**不存在** `barber_orders` 中状态为 `已支付` 或 `部分退款` 的订单
- 回滚生成反向流水而非删除流水，保证余额恒等于流水合计这一不变式不被破坏

**为什么不落磁盘**：单店场景文件小，省掉临时文件清理与路径穿越风险。

### 十、积分一致性校验

提供 `POST /points_ledgers/verify`（权限码 `points_ledgers:verify`），遍历全部账户比对 `points_balance` 与 `SUM(points_ledgers.amount)`，返回不一致清单。

**为什么不做定时调度**：基座没有调度框架，引入 cron 依赖需登记 `deps.yaml` 且属于基座级改动。手动触发已能满足「发现不一致时告警」的核心诉求，定时化留后续变更。

### 十二、店主与管理员的判定口径

spec 中多处出现「仅店主可操作」「仅店主或管理员可执行」，判定口径统一如下：

| 判定 | 实现 |
|---|---|
| 店主 | `users.is_admin = true`（基座超管），由 `middleware.AdminRequired()` 拦截 |
| 店主或管理员 | 持有对应权限码的角色（`store_config:edit`、`recharges:adjust`、`points_ledgers:adjust`、`points_ledgers:verify`、`import_batches:create/confirm/rollback`、`balance_ledgers:export`） |
| 店长 | 由店主通过角色授权获得上述权限码，系统不硬编码「店长」角色名 |

**为什么这样选**：基座的权限模型是 RBAC + `is_admin`，没有「店主」这一内建角色。硬编码角色名会让权限无法在界面上调整，违反基座的授权设计。PRD 的角色表通过「店主配权限、店长被授权」落地。

spec 中「非店主操作被拒」的验收场景，实现上表现为「无对应权限码的角色返回业务码 403、HTTP 状态码 403」。

### 十三、二次验证的实现方式

导出类接口（`balance_ledgers:export`）的二次验证 MUST 通过「重新校验当前登录用户的登录密码」实现。

**为什么这样选**：基座没有独立二次验证机制（无短信、无 OTP）。密码校验复用 `utils.CheckPassword`，不新增依赖与存储；导出是低频高风险操作，密码校验的体验成本可接受。

实现约束：二次验证 MUST 在同一请求内完成，MUST NOT 签发长期有效的验证票据。

### 十四、状态枚举的本次取值范围

为避免实现时把 PRD 全量枚举写进代码却只用其中一部分，本次明确取值范围：

| 字段 | 本次可用取值 | 预留但本次不产生 |
|---|---|---|
| `barber_accounts.status` | `正常` | `已注销`、`黑名单` |
| `barber_members.status` | `正常` | `已合并`、`已停用` |
| `barber_orders.status` | `待支付`、`已支付`、`已退款`、`已取消` | `部分退款` |
| `barber_cards.status` | `有效`、`已用尽` | `已退` |

预留值 MUST 在模型中以常量定义并注释「MUST NOT 在本次产生」，避免后续变更时误用。

### 十六、业务审计用独立表而非复用 OperationLog

PRD 3.11 要求审计日志记录「操作人、时间、对象、变更前后值、原因」。基座的 `models.OperationLog` 由 `OperationLogger` 中间件自动记录 HTTP 层信息（module/method/path/req_body），缺「对象」「变更前后值」「原因」三个字段，且是「所有请求的自动流水」而非「特定高风险动作的显式留痕」。

因此新建 `barber_audit_logs` 表（第 18 张表），两者并存、职责不同：

| 表 | 写入方 | 内容 |
|---|---|---|
| `operation_logs` | `OperationLogger` 中间件自动 | 所有请求的 HTTP 流水 |
| `barber_audit_logs` | service 层显式调用 `WriteBarberAuditLog` | 查看完整手机号、导出、余额/积分手工调整、退款、导入确认与回滚、门店配置变更 |

审计可见性由 `logs:view` 权限码控制，不做行级数据范围隔离（与基座 logs 同理：审计场景要求可核查全量）。

审计写入失败不阻断业务动作（否则审计表写不进去会导致门店无法开单），但 MUST 留下可见痕迹。

### 十七、储值与次卡的补充决策（批次 4 实现时确定）

**导出二次验证的密码走请求头 `X-Confirm-Password`**，不进 query 也不进 body。理由：query 会落进 access log；body 会被基座 `OperationLogger` 中间件整段记进 `operation_logs.req_body`，等于把登录密码明文写进日志表。请求头不在该中间件的记录范围内，且导出是低频操作，前端加一个密码输入框即可。

**余额流水「已当面告知客户」补登记用 `recharges:create` 权限码**，不新增权限码。理由：这是店员日常写操作（与充值同属「余额相关写动作」），而 `balance_ledgers` 只有 view/export 两个读权限；新增权限码会牵动权限树与前端菜单，且 30 个权限码已按 design 第四节锁定。若后续要把「告知登记」独立授权，再作为独立变更加码。

**充值本金 MUST 大于 0**（spec 只写了「非负整数」与「赠送可为 0」）。理由：本金是客户实付资金，本金为 0 等于无资金流入却增加余额，会破坏「余额 = 流水合计」与账实一致的审计基础。纯赠送场景应走活动赠送等有独立单据的路径。**此为推断口径，待用户确认**；若用户要求允许 0 本金纯赠送，只需去掉该校验，接口契约不变。

### 十八、订单与结算的补充决策（批次 5 实现时确定）

**开单与支付的关系**：`POST /orders` 只落「待支付」订单；`POST /orders/checkout` 是「开单即结算」的原子入口（单事务）。spec 要求「支付拆分校验失败时 MUST NOT 产生订单与任何余额变动」，只有原子入口能满足，故前端开单结算走 `checkout`，`POST /orders` + `POST /orders/:id/pay` 保留给「先落单、后结算」的场景。

**储值支付只登记一笔**（支付方式 `储值本金`），赠送金与本金各扣多少由系统按门店配置的扣减顺序决定；客户端直接指定 `储值赠送金` 金额会被拒绝（返回「储值支付请只登记一笔，由系统按门店配置顺序拆分」）。理由：若允许客户端指定赠送金扣减额，门店配置里的「扣减顺序」就形同虚设，而该配置正是 PRD 的合规要求。系统拆分后仍会在 `barber_order_payments` 里落两行（本金行与赠送金行），保证拆分合计等于实收。

**次卡整行核销**：次卡支付的扣减次数 MUST 等于所匹配明细的数量，不支持「一行明细里部分次数用卡、部分用现金」。理由：按比例拆分金额会产生除不尽的余数，破坏「拆分合计 = 实收」这条硬约束；整行核销金额恒等于该行小计，无误差。

**退款扣回积分允许余额为负**：整单退款按该订单发放的积分全额扣回（用户已拍板），即使客户已把积分花掉也照扣，余额可为负。理由：退款是客户权利，MUST NOT 因积分已消耗而拒绝退款；负余额会在后续消费获取时自然冲抵。**余额为负是推断口径，待用户确认**；若用户要求「只扣到 0」，改 `revokeOrderPoints` 的金额计算即可。

### 十九、积分的补充决策（批次 6 实现时确定）

**积分余额上限是「拒绝」而非「截断」**：spec 场景明确「发放后若余额将超过上限，系统 MUST 拒绝该笔发放，message 为『账户积分余额将超过上限 100000』」。因此 `appendPointsLedger` 在超限时返回错误，不做部分发放。代价是积分接近上限的账户会开不了单（支付事务回滚）——这是 spec 的取舍，已按规格实现；若后续要改为「发到上限为止」，改 `appendPointsLedger` 的超限分支即可。

**退款后再发放报错而非静默幂等**：`awardOrderPoints` 开头检查该订单号是否已有退款回滚流水，有则返回「该订单积分已发放过」。无回滚的重复触发仍走幂等（唯一索引 + 幂等键）静默返回已有流水，对齐 spec 两个场景的不同要求。

**`BarberPointsRule.Enabled` 带 `default:true`**：GORM 对带 default 标签的零值字段不写入、落库取默认值，故「建一条停用规则」必须显式 Update。业务代码只有 `UpdatePointsRule` 一个写入口（不提供建规则接口），不受该行为影响；测试中创建停用规则时需显式 Update。

### 二十、导入的补充决策（批次 7 实现时确定）

**导入行唯一索引改为（批次号 + 手机号 + 行号）**：spec 要求「同一手机号在文件内重复时提示并按最后一行处理，第 1 行标记为跳过」，且逐行结果可查。若唯一索引是（批次号 + 手机号），被跳过的重复行就写不进 `barber_import_rows`，预览与详情都看不到它们。幂等改由批次状态机保证（`ConfirmImport` 对「已确认」批次直接拒绝），同一批次的同一手机号不会被写两次期初流水，`barber_import_rows` 的唯一索引退化为「同一行不重复落库」。

**「覆盖」是累加期初流水，不是把余额重置为导入值**：spec 一处写「选择覆盖 → 账户余额按导入值设置并写期初流水」，另一处写「不同批次先后导入同一手机号 → 第二次在已有余额基础上累加并生成独立期初流水」。两句只有在「累加」下才自洽，且「余额 = 流水合计」这条不变式要求任何余额变化都必须有对应金额的流水（重置需要写差额流水，语义反而更乱）。因此实现为：账户已存在且选覆盖 → 写一条金额等于导入值的期初流水（余额累加）；选跳过 → 不写。**若用户要的是「重置为导入值」，需改 `applyImportRow` 为写差额流水**，记为待确认口径。

**回滚时余额不足则整批拒绝**：回滚按导入金额写反向流水；若某账户当前余额已小于导入金额（例如期间被手工调整过），整批回滚失败并返回「账户余额不足以回滚，请先核对」，避免把储值余额扣成负数。

**积分回滚用 `来源=导入` + `变动类型=回滚`**：spec 未指定回滚流水的来源取值，选用「导入」以保持与原流水同源可追溯，变动类型用 `回滚`。

### 二十二、储值退款原路退回（批次 10 冒烟发现的缺陷与修复）

**缺陷**：消费时系统按门店配置把一笔储值支付拆成「赠送金 + 本金」各写一条余额流水，但支付行只登记一笔 `method=4`（见第十八节）。原退款实现按支付行金额**全额退回本金**，导致客户用赠送金消费后，赠送金被「换成」本金——账户资产凭空增值，且与「余额 = 流水合计」不变式下的业务语义不符。冒烟脚本在「退款后本金余额」断言处第一次暴露（期望 100000，实际 110000）。

**修复**：`RefundOrder` 在退回储值前，先按 `ref_type=订单 + ref_no=订单号 + change_type=储值消费` 查出该订单的消费流水，累加还原实际扣减的本金与赠送金金额，**按同一拆分原路退回**；若流水缺失或合计与支付行金额对不上（历史数据），回退为全额退本金以保证金额守恒。多笔储值支付行只退一次，避免重复退回。

**为什么不用「按当前配置顺序重新拆」**：退款是原路冲正，必须与当初的扣减一致；若按当前配置重拆，客户会因门店中途改配置而凭空多得或少得赠送金。

单测：`Test_RefundOrder_StoreValueReturnedOriginalWay`（赠送金 100 + 本金 28 消费后退款，余额精确恢复为 100000 / 10000）。

### 二十一、双端页面划分

| 端 | 页面 |
|---|---|
| `mobile/`（Vant，店员 H5） | 新客登记（手机号查重 → 选成员/新增成员）、成员查档、成员详情（含偏好、余额、流水）、开单结算、充值、购买次卡 |
| `frontend/`（Element Plus，管理后台） | 账户与成员列表与详情、订单列表与详情、服务项目管理、门店配置、导入（模板下载/上传预览/确认/回滚）、积分与余额流水查询、一致性校验 |

**为什么这样分**：店员在手机/iPad 上做高频录入动作（登记、开单、充值），需要大按钮与少层级；管理后台是店主与店长在电脑上看全量数据与做配置，表格与筛选更重要。PRD 明确要求手机竖屏与 iPad 横屏两套布局，`mobile/` 天然承担前者。

## Risks / Trade-offs

| 风险 | 影响 | 应对 |
|---|---|---|
| **手机号明文存储** | PRD 要求 AES-256 字段级加密，本次只做脱敏。数据库泄露即泄露全部客户手机号 | 已由用户拍板。设计上预留迁移路径：后续加密时给 `barber_accounts` 增加 `phone_hash`（确定性哈希，唯一索引）与 `phone_cipher`（密文），检索走 hash、展示走 cipher，接口契约不变 |
| **单店不带 `store_id`** | 后续要多店需给全部业务表加列并迁移存量数据 | 数据模型已把账户/成员作为业务主键，多店只需加 `store_id` 并回填单一门店值；代价是全表迁移，故列为已知取舍 |
| **`accounts`/`members` 豁免数据范围** | 发型师能看到全店客户档案（含未服务过的） | 符合 PRD「发型师查本人服务过的成员 + 本店公开信息」的前半段，且查档是核心价值。若后续要收窄，需给 DataScope 增加子查询能力，属独立变更 |
| **修改 guard 测试文件** | 往 `dataScopeExemptResources` 加 4 个资源是对基座护栏的改动 | 这是护栏源码明确预留的扩展方式，每条都写明理由；不改护栏的判定逻辑本身 |
| **单据号并发撞号** | 高并发下创建订单失败 | 单店并发 ≤ 20；唯一索引兜底 + 最多 3 次重试；仍失败返回明确错误而非静默生成错误单号 |
| **整数分与前端元换算** | 前端漏换算会显示 100 倍错误 | API 契约字段名统一带 `_cents` 后缀的说明写在 design；前端封装统一格式化函数 |
| **导入回滚的「无消费」判定** | 判定口径含糊会导致回滚掉已消费的余额 | 口径已在本文件第九节写死：批次确认时间之后存在已支付/部分退款订单即拒绝回滚 |
| **规格场景数与任务数超 L 档上限** | 场景 131 条、任务 108 条，超出 L 档参考上限（场景 40 / 任务 24） | 理由：本次是基座首个业务切片，含 18 张新表、6 个能力、后端三层 + 双端页面，量级必然超出。已在闸门摘要单列说明 |

## 不要动的文件

| 文件 | 原因 |
|---|---|
| `frontend/src/layout/Layout.vue` | 菜单由路由派生，guard 禁止硬编码菜单 |
| `backend/_example/**` | 黄金路径唯一范例，`Test_GoldenPathExampleIntact` 会校验 |
| `backend/internal/guard/**` 的判定逻辑 | 只允许往 `dataScopeExemptResources` 追加条目并写明理由，不得改判定规则或正则 |
| `frontend/src/views/system/**`、`backend/` 下 system 模块 | 历史代码，禁止作为模仿对象 |
| `deps.yaml` | 本次不新增依赖，不改动 |
| `backend/router/router.go` 与 `backend/database/database.go` 的 `【gen:*】` 锚点 | 生成器与 guard 共同依赖 |
| `miniapp/**` | PRD 明确不做微信小程序 |
