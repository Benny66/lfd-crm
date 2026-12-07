# 设计：服务项目系统默认种子与批量操作

## Context

### 现状（已核对代码，非二手结论）

**服务项目模型与写入**（`backend/models/barber_catalog.go:11-25`、`backend/services/barber_catalog_service.go`）

- `BarberServiceItem` 字段：`Name`（size 50, not null）、`Category`（size 20, index）、`PriceCents int64`、`DurationMinutes int`、`Status int`（1 上架 / 0 下架）、`Sort int`。
- `CreateServiceItem`（`:64-95`）校验：名称非空、≤50 字、价格非负、时长非负；新建固定 `Status = 1`。`UpdateServiceItem` 逐字段校验并只更新传入字段（`:112-152`）。
- `DeleteServiceItem`（`:159-187`）已被订单或次卡引用时拒绝删除，要求改下架。因此「种子被删掉」只可能发生在未被引用项目上。
- `GetServiceItemList`（`:22-44`）筛选为 `keyword` / `category` / `status`，排序 `sort ASC, id ASC`；`service_items` 已在数据范围豁免清单（`datascope_wiring_test.go:53`）。

**种子来源**

- `backend/cmd/seed-demo/main.go:50-71` 定义 `itemDef{Name, Cat, Price, Minutes}` 与 14 项 `itemDefs`。
- `seedItems`（`:266-285`）已实现「同名复用、不覆盖价格」：`tx.Where("name = ?", d.Name).Limit(1).Find(&it)`，命中则跳过。这是本次系统种子的行为原型。
- `database.Init()`（`backend/database/database.go:23-153`）在 `AutoMigrate` 后调用 `initBaseData()`（`:152`、`:156`），后者只建默认角色 / 管理员 / 权限 / 字典，**不写任何服务项目**。
- `BarberServiceItem` 已在 `AutoMigrate` 列表内（`:84`），新增列 / 新表都无需额外登记迁移。

**批次设施**（`backend/models/barber_import.go`、`backend/services/member_batch_*`）

- `BarberImportBatch` 已有 `BizType int`（`:32`，`0 = 存量储值`、`1 = 客户档案`）；`BarberImportRow` 有 `BatchNo`（size 32）、`Phone`（size 20, not null）、`RowNo int`，三者组成唯一索引 `idx_import_row_batch_phone`。
- `GetImportBatchList` 已加 `biz_type = 0` 过滤（见 `add-member-batch-ops`），因此新增 `biz_type = 2` 的批次天然不会混入既有导入列表。
- 四段式（模板 → 预览 → 确认 → 导出）、`ImportPreview` 响应形状、`recountBatch` 逐行计数、同哈希「预览态复用 / 已确认拒绝」的幂等分支、10MB 体积判定与 `ImportMaxRows = 1000` 都在 `member-batch-ops` 中已实现且有测试。
- 行处理结果常量 `ImportRowResultPending/Success/Failed/Skipped = 0/1/2/3`（`:113-117`）。

**权限与路由**

- `service_items:view/create/edit/delete` 四个码均已在 `database.go` 的 `【gen:permissions】` 块注册（`:251-254`）。
- `GET /api/service_items` 等 5 条路由在 `router/router.go:152-158`，权限码如上；`service_items` 已在 `dataScopeExemptResources`（`datascope_wiring_test.go:53`），新 GET 路由使用 `service_items:view` 时无需挂 `DataScope`、无需改 guard。
- `frontend/src/views/barber/service-item/index.vue` 工具条当前只有「新增项目」按钮（按 `service_items:create` 显隐），表格无多选列，无导入 / 导出入口；筛选条件 `keyword` / `category` / `status`。
- `frontend/src/api/index.js:97-101` 已有 5 个服务项目 API，MUST 复用 `@/utils/request`。

**依赖与护栏**

- `github.com/xuri/excelize/v2` 已在 `deps.yaml:32` 登记（理由：导入导出通用库），`make test` 的依赖护栏不受影响。
- `backend/internal/guard/frontend_rbac_test.go` 校验前端权限码必须在 `router.go` 出现；本变更只复用已有码。
- 前端无单元测试框架；UI 场景只能标 `人工确认`。

**测试布局（已核对）**

- 后端单测：`backend/services/*_test.go`，`Test_<动词>_<场景>` 命名，测试内直接操作 `database.DB`（临时 sqlite）。服务项目既有测试 `backend/services/barber_catalog_service_test.go`（`Test_CreateServiceItem_Validates` 等）。
- 种子测试放 `backend/database/service_item_seed_test.go`（与种子实现同包），用临时 sqlite 造数，不依赖其他服务。
- 护栏：`backend/internal/guard/*_test.go`，由 `make test` 覆盖。
- 冒烟：`backend/scripts/smoke-*.sh`，临时 db + 随机端口 + `trap` 清理 + `jq` 断言；`smoke-member-batch.sh` 为模板。

### 本次改动落点

新增 `models/barber_service_item_seed.go`、`database/service_item_seed.go`、`services/service_item_batch_columns.go`、`services/service_item_batch_import_service.go`、`services/service_item_batch_export_service.go`、`controllers/service_item_batch.go` 与 4 个测试文件、1 个冒烟脚本；修改 `models/barber_import.go`（加 `biz_type=2` 常量与 6 个可空行列）、`database/database.go`（调用种子）、`cmd/seed-demo/main.go`（引用共享定义）、`router/router.go`（加 4 条路由）、前端 API 与页面。

## Goals / Non-Goals

**Goals**

1. 正常部署开箱即有 14 个常见项目，且店长的任何改动在重启后都保留。
2. 一次导入完成新建 + 改价 + 上下架，导入前就能看到每一行为什么进不去库。
3. 按当前筛选条件一键导出，表头与模板同源。
4. 复用既有批次设施与四段式范式，不新建表、不新增权限码、不新增依赖、不动 guard。

**Non-Goals**

1. 不做门店维度；服务项目是全局配置。
2. 不做批量删除、字段自定义、异步导入、批次列表 / 回滚入口。
3. 不新增权限码与依赖；不改 `internal/guard` 与 `dataScopeExemptResources`。
4. 不改存量储值导入 / 客户档案导入的需求语义。
5. 不改写历史订单的价格快照。

## Decisions

### D1 14 项单一来源 + 按名「存在即跳过」

**决定**：在 `backend/models/barber_service_item_seed.go` 定义 `var DefaultServiceItems = []ServiceItemSeedDef{...}`（14 项，含 Name / Category / PriceCents / DurationMinutes / Sort），`cmd/seed-demo` 的 `itemDefs` 改为从它派生（保留 `Weight` 等演示专属字段的独立部分）；`services/service_item_seed.go` 的 `SeedDefaultServiceItems()` 在初始化时逐项执行：

```go
if tx.Where("name = ?", def.Name).Limit(1).Find(&existing).RowsAffected > 0 { continue }
tx.Create(&models.BarberServiceItem{Name: def.Name, ..., Status: 1, Sort: def.Sort})
```

**备选与否决**：

- 把 14 项继续留在 `seed-demo` 里，正常初始化时调用 seed-demo 的命令：把「演示数据」与「系统默认数据」耦合，跑种子会连带生成订单 / 客户 / 发型师。否决。
- 用 `FirstOrCreate(&models.BarberServiceItem{Name: name}, defaults)`：`FirstOrCreate` 在按 `Name` 查不到会写入，语义接近，但它会写入 `defaults` 中未指定的零值字段，且 GORM 在并发 / 唯一索引缺失时行为不如显式 `Find + Create` 可控。否决——用显式两分支，代码更可读、可测。
- 同名存在时「更新到最新默认价」：店长改过的价格会被重启重置，与用户决策直接冲突。否决。

**代价**：`name` 目前**没有唯一索引**，因此同名多条是可能的；种子只按 `Find` 的第一条判定，批量导入则对「库中多条」显式判失败（D5），两者口径不同但都是「不猜测更新目标」的同一原则。是否加唯一索引见开放问题 1。

### D2 种子调用点放在 `initBaseData()` 之后

**决定**：14 项常量定义在 `models` 包（`models/barber_service_item_seed.go`）供双方引用；种子写入函数 `seedDefaultServiceItems()` 实现在 `backend/database/service_item_seed.go`（与 `initBaseData` 同包，直接操作 `DB`），由 `database.Init()` 在 `initBaseData()` 之后调用。

**备选与否决**：

- `services` 包实现、`database` 包 import `services`：会形成 `database → services → database` 循环依赖（几乎所有 services 都 import database）。否决。
- 在 `main.go` 启动时调用：脱离 `database.Init()` 的统一初始化语义，测试里直接调 `database.Init()` 会漏掉种子，且 `cmd/seed-demo` 等入口各自要记得调。否决。

**验收锚点**：单测直接调用 `database.Init()` 并断言 14 行存在；重启（再次调用 `Init()`）行数不变。

### D3 复用批次设施，新增 `biz_type = 2` 与 6 个可空行列

**决定**：

- `models.BarberImportBatch`：不新增列，只新增常量 `ImportBizTypeServiceItem = 2`。
- `models.BarberImportRow` 新增 6 个**可空**列：`ItemName string`（size 50）、`ItemCategory string`（size 20）、`ItemPriceCents int64`、`ItemDurationMinutes int`、`ItemStatus int`、`ItemSort int`。这些列在存量储值 / 客户档案导入行中恒为零值，MUST NOT 被那两条路径读取。
- 服务项目导入行的 `Phone` 列 MUST 写空字符串 `""`（满足 `not null`，且唯一索引含 `RowNo`，同一批次内不同行不会冲突）；MUST NOT 写项目名称——名称可能超过 `Phone` 的 size 20，且会污染手机号语义。
- 批次无 `store_id`：服务项目为全局配置。

**备选与否决**：

- 新建 `service_item_import_batches` / `service_item_import_rows`：四段式状态机、逐行留痕、文件哈希幂等、`recountBatch` 已经在 `member-batch-ops` 实现并有 18+ 测试；复制一份等于把状态机维护两份，后续修复要改两处且会漂移。否决。
- 复用批次表但不加 `biz_type`：服务项目批次会出现在既有「存量储值导入批次」列表里，带着零值余额列，属于显示层缺陷。否决。

**代价与约束**：`BarberImportRow` 的列数是三类导入之和，`phone` / `principal_cents` / `gift_cents` / `points` / `member_name` 等业务列在服务项导入行恒为 0 或空，MUST NOT 被读取；这条约束由测试与 code review 兜住（开放问题 2：是否拆表）。

### D4 模板列定义与「元 → 分」精确换算

**决定**：`services/service_item_batch_columns.go` 定义唯一一份 `[]ServiceItemColumn{Key, Header, Value/Parse}`，模板生成与导出生成都从它取列，并有单测断言两者列头逐字相同。

6 列：项目名称（必填，≤50 字）、分类（自由文本，`size:20`，**不强制枚举**）、`价格(元)`（半角括号，必填，≥0、最多两位小数）、时长（分钟）（≥0 整数）、状态（`上架` / `下架` / `1` / `0`，留空表示不改 / 新建默认上架）、排序（整数，留空表示不改 / 新建默认 0）。

**价格单位边界（用户已拍板，不得含糊）**：模板表头逐字为 `价格(元)`；店长填的是**元**，后端 MUST 按 **×100** 换算为整数分后写入 `barber_service_items.price_cents`。`68.00` 元 → `6800` 分、`68.05` 元 → `6805` 分，与 `models.BarberServiceItem.PriceCents` 及 `seed-demo` 的 `itemDefs.Price`（分）完全同一口径。换算 MUST 用十进制字符串解析（如 `strings.Split` + 补零到两位，或 `math/big.Rat`），MUST NOT 用 `float64 * 100` 后截断/四舍五入（用户可见的 `68.05` 会因浮点误差变成 `6804`）。MUST NOT 把模板数字直接当分写入。

模板为 `.xlsx`（与 `member-batch-ops` 一致），含表头 + 1 行示例 + `#` 说明行，说明行写明必填列与状态取值。

**备选与否决**：价格列直接填「分」：店长日常按元思考，模板里出现 `6800` 会让改价易错 100 倍，且与表头 `价格(元)` 自相矛盾。否决。接受浮点乘法：有精度风险且不可解释。否决。

### D5 按名匹配三分支 + 文件内重复取最后一行

**决定**：预览的逐行判定顺序为

```
raw 判空(项目名称) → TrimSpace → 文件内重复判定(取最后一行) → 库内同名计数(0/1/>1) → 字段校验(价格/分类/时长/状态/排序)
```

- 0 条匹配 → `可新建`；1 条 → `可更新该行`（记下目标 id）；>1 条 → `失败`「项目名称存在多条，无法确定更新目标」。
- 文件内同名重复 → 早先行 `跳过`「项目名称在文件内重复，采用最后一行」，最后一行参与判定。
- 行级失败 MUST NOT 返回请求级 `400`；请求级错误（格式 / 体积 / 行数）才返回 `400`。

**为什么不能先查库再判文件内重复**：若先把两行同名都判成「可更新」，确认时会更新同一行两次，最后一次覆盖第一次，而用户看到的是两条「成功」，与「取最后一行」的口径冲突。

**验收锚点**：3 行输入（文件内同名 2 行 + 库中多条 1 行）→ `skipped=1`「文件名内重复」、`failed=1`「库中多条」、可导入=1。

### D6 同步四段式 + 同哈希幂等分支

**决定**：模板下载、上传预览、确认导入、导出全部在同一 HTTP 请求内完成；预览只写批次与行，确认才写服务项目。上限已定（1000 行、10MB），`excelize` 解析百毫秒级；既有 `member-batch-ops` 就是同步实现并有端到端冒烟。异步需要任务表 + 轮询 + 重试语义，是一整块新设施，本变更不做。

同哈希幂等沿用 `member-batch-ops` 的分支：预览态复用、已确认拒绝。理由相同——本变更不暴露批次回滚 / 删除入口，「预览后想重来」只能靠复用预览批次兜住，一律拒绝会让用户没有第二次机会。

### D7 导出不设行数上限、不挂数据范围、不新增权限码

**决定**：

- 导出筛选参数与 `GET /api/service_items` 完全一致：`keyword` / `category` / `status`；不另写筛选逻辑。
- 不设导出行数上限：服务项目是全局配置，单店量级几十到几百行，与 `member-batch-ops` 的客户量级不同；若后续量级变化再评估（开放问题 3）。
- 权限码（用户已拍板）：`GET template` / `GET export` 用 `service_items:view`；`POST imports`（上传预览）用 `service_items:edit`；`POST imports/:id/confirm`（确认导入，既新建又更新）MUST 同时持有 `service_items:create` 与 `service_items:edit`。四个码全部既有，MUST NOT 新增。
- 导出无敏感字段（服务项目只有名称 / 分类 / 价格 / 时长 / 状态 / 排序），MUST NOT 做脱敏；与 `member-batch-ops` 的手机号脱敏是不同场景。
- 分类为自由文本（`size:20`），不强制枚举；列表与导出的分类筛选沿用 `GET /api/service_items` 既有 `category = ?` 语义。
- 不挂 `DataScope`：`service_items` 已在 `dataScopeExemptResources`（理由「全局配置，无归属维度，收窄会让开单下拉框消失」），因此不需要改 guard。

**备选与否决**：新增 `service_items:batch` 权限码：要同步改 `router.go` 与 `database.go` 的 `【gen:permissions】` 块、给角色重授权，并通过 `Test_PermissionCodesRegisteredInBaseData`；店长已有 `service_items:create` / `edit`，新增码没有授权粒度收益，用户已拍板不新增。否决。

### D8 测试布局

- 种子：`backend/database/service_item_seed_test.go`（与实现同包），用临时 sqlite 断言 14 行、幂等、不覆盖店长改动。
- 列定义 / 模板：`backend/services/service_item_batch_columns_test.go`，断言列头同源、示例行与 `#` 说明。
- 预览：`backend/services/service_item_batch_import_service_test.go`，覆盖逐行判定、文件内重复、库中多条、十进制换算、不写库、请求级边界、同哈希幂等。
- 确认：`backend/services/service_item_batch_import_service_test.go`（同文件），覆盖按名新建 / 更新、留空列保持、失败行不写、批次不存在 / 重复确认。
- 导出：`backend/services/service_item_batch_export_service_test.go`，覆盖表头同源与筛选跟随。
- 护栏：`backend/internal/guard/*_test.go`（既有，不修改）。
- 冒烟：`backend/scripts/smoke-service-item-batch.sh`。

## 响应码口径（HTTP 与业务码分离）

| 情形 | HTTP 状态码 | 响应体 `code` |
|---|---|---|
| 模板下载成功 | 200 | 无 `code`（文件流，协议既有例外） |
| 预览成功（含行级失败 / 跳过） | 200 | 200 |
| 文件行数 > 1000 | 200 | 400 |
| 文件体积 > 10MB | 200 | 400 |
| 非 Excel/CSV | 200 | 400 |
| 同哈希且既有批次已确认 | 200 | 400 |
| 同哈希且既有批次为预览态 | 200 | 200（返回既有预览） |
| 确认成功 | 200 | 200 |
| 批次不存在 | 200 | 404 |
| 已确认批次重复确认 | 200 | 400 |
| 导出成功 | 200 | 无 `code`（文件流） |
| 缺少 `service_items:view` / `service_items:edit` | 403 | 403 |

统一走 `utils.Success` / `utils.Fail`；403 由 `middleware.PermissionRequired` 经 `utils.Forbidden` 产出。请求级错误 → 4xx 业务码；行级结果 → 200 + 行明细。

## 与既有规格的边界

| 既有能力 | 边界 |
|---|---|
| `barber-catalog` | 服务项目六字段、单价非负、下架不进开单列表但保留历史明细——需求一条不改。种子只填初始行，批量写入只复用字段与校验。 |
| `barber-import`（存量储值） | 共用批次表但不共用需求；本变更 MUST NOT 产生余额 / 积分 / 流水。唯一实现影响是新增 `biz_type=2`，既有列表的 `biz_type=0` 过滤天然排除它。 |
| `member-batch-ops`（客户档案） | 共用四段式与预览响应形状；本变更不写账户 / 成员，不复用客户导入的行校验。 |
| `data-scope` | `service_items` 继续豁免；批量接口不挂 `DataScope`，不改豁免清单。 |
| `frontend-rbac` / `dependency-registry` | 只复用 `service_items:view` / `service_items:edit`；不新增依赖（excelize 已登记）。 |

## 不要动的文件与模块

| 禁止改动 | 原因 |
|---|---|
| `backend/internal/guard/**`、`dataScopeExemptResources` | 护栏是约束；方案刻意复用 `service_items:view` 以不需要改豁免清单。 |
| `backend/database/database.go` 的 `【gen:permissions】` 块与 `AutoMigrate` 列表 | 不新增权限码 / 表；只加一行种子调用。 |
| `backend/services/barber_catalog_service.go` 的 `CreateServiceItem` / `UpdateServiceItem` / `DeleteServiceItem` | 既有能力；批量路径自行校验并直接写模型，MUST NOT 改变单条接口行为。 |
| `backend/services/barber_import_service.go` 除 `biz_type` 常量外的解析 / 确认 / 回滚逻辑 | 存量导入与客户导入语义不动。 |
| `backend/services/member_batch_*.go` | 客户档案批量操作不动；本变更新建自己的 `service_item_batch_*`。 |
| `backend/models/barber_order.go`、`barber_order_item` 相关写入路径 | 历史订单的价格快照 MUST NOT 被改写。 |
| `frontend/src/router/index.js` | 无新页面 / 菜单（批量操作是列表页内按钮与弹窗）。 |
| `frontend/src/views/system/**`、`backend/_example/**` | 历史五件套 / 黄金范例，只读。 |
| `openspec/specs/**`、`openspec/changes/archive/**` | 主规格由归档器合并；已归档变更不改。 |
| `mobile/`、`miniapp/` | 本次只做 PC 管理端。 |
| `deps.yaml` | 无新依赖。 |
| 既有 `backend/scripts/smoke*.sh` | 不改既有脚本，只新增 `smoke-service-item-batch.sh`。 |

## Risks / Trade-offs

| 风险 | 影响 | 缓解 |
|---|---|---|
| `name` 无唯一索引，库中可出现同名多条 | 种子 / 批量更新的目标不唯一 | 预览对「库中多条」显式判失败并给原因；是否加唯一索引见开放问题 1 |
| 店长删除了某个默认项目 | 下次启动会按名重新种回来 | 明确为当前口径（「按 name 幂等写入」的字面语义）；若店长意图永久移除，见开放问题 4 |
| 批次行表被三类导入共用，`phone` 等服务项行恒为空 | 若有人误按储值口径读取，会看到「0 元 / 空号」 | `biz_type=2` 判别 + 服务项路径不读那些列 + 既有列表 `biz_type=0` 过滤，有测试断言 |
| 价格浮点换算误差 | `68.05` 变 `6804`，店长对不上账 | MUST 用十进制字符串解析；单测覆盖 `68.05` |
| `#` 说明行被当成数据行导入 | 多一行失败 | 解析时跳过空行与 `#` 开头行（与既有导入一致） |
| 1000 行同步确认耗时随行数线性上升 | 请求超时 | 预查存在性用一次 `IN` 查询；服务项目量级通常远小于 1000 |
| 前端无测试框架 | 三入口与导入三段式无法自动化 | UI 场景标 `人工确认` 并写明具体动作；接口层由单测 + 冒烟脚本兜住 |
| 批量改价误改历史订单 | 历史对账失真 | `barber_order_items` 冗余快照，批量写入只动 `barber_service_items`；有回归场景 |

## 测试布局

| 层 | 位置 | 命令来源 |
|---|---|---|
| 种子 | `backend/database/service_item_seed_test.go`（新增） | `cd backend && go test ./database/ -run Test_SeedDefaultServiceItems` |
| 列定义 / 模板 | `backend/services/service_item_batch_columns_test.go`（新增） | `cd backend && go test ./services/ -run Test_ServiceItemBatchTemplate` |
| 预览 / 确认 | `backend/services/service_item_batch_import_service_test.go`（新增） | `cd backend && go test ./services/ -run Test_ServiceItemBatchPreview` / `-run Test_ServiceItemBatchConfirm` |
| 导出 | `backend/services/service_item_batch_export_service_test.go`（新增） | `cd backend && go test ./services/ -run Test_ServiceItemBatchExport` |
| 护栏 | `backend/internal/guard/*_test.go`（既有，不修改） | `cd backend && go test ./internal/guard/` |
| 冒烟 | `backend/scripts/smoke-service-item-batch.sh`（新增） | `sh backend/scripts/smoke-service-item-batch.sh` |
| 前端 | 无测试框架 | `cd frontend && npm run build` + `make lint`，UI 标 `人工确认` |

## 开放问题（team-lead 2026-12-07 已全部裁定，无待确认项）

1. **【已裁定】不给 `barber_service_items.name` 加唯一索引**。理由：导入层已用 trim 后精确匹配保证幂等；加 DB 唯一索引会与历史可能存在的重复行冲突，且需要数据清洗，而数据清洗属于本变更非目标。保持现状，预览对「库中多条」判失败并给原因。
2. **【已裁定】被店长删除的默认项目在重启后按原值重建**。理由：种子按 `name` 缺失即创建，「不覆盖店长改过的」只约束仍存在的行；删除视为缺失，符合「系统默认项目始终可用」的意图。此行为已在 spec 中写成独立场景（删除默认项后重启重建）。
3. **【已裁定】导出不设行数上限**。理由：服务项目是全局配置、量级小（14 项默认值）；`member-batch-ops` 的 10000 行上限针对成员数据，给配置表加上限属过度设计。proposal 的 Non-Goals 与 design D7 均保持「不加上限」。
4. **【已裁定】复用 `barber_import_rows`，不拆独立批次表**。新增 6 个可空列，`phone` 等列在服务项行恒为空；若后续第三、第四类导入加入导致共享行表膨胀，另开变更评估拆表。
5. **【已裁定】状态列接受 `上架` / `下架` / `1` / `0`**；其他写法判失败并给出明确原因。
6. **体量说明**：档位 **standard/M**，本变更 7 需求 / 21 场景 / 12 任务，低于 M 档 40 场景 / 24 任务上限。未靠拆细任务充数；同义场景已合并（模板与表头同源、价格换算与不写库、留空列保持、批次隔离与历史快照）。
