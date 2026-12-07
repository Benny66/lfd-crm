# 服务项目：系统默认种子与批量操作（模板 / 导入 / 导出）

## Why

服务项目库现在是**空库起步**：`initBaseData()`（`backend/database/database.go:156`）只做 `AutoMigrate`，不写任何业务数据。店长第一次使用本系统要手工录入十几个常见项目（男士精剪、数码烫、深层护理……）。而同一批 14 个项目其实已经以 `itemDefs` 的形式写在 `backend/cmd/seed-demo/main.go:57-71` 里——它是**演示数据脚本**的私产，普通部署拿不到，两份项目库长期不一致。

录入之后也没有批量维护手段：改 10 个项目的价格要在列表页点 10 次「编辑」；想把当前项目表带走做线下核对或存档，系统里没有任何取数出口。

本次做两件事：

1. 把 seed-demo 的 14 项提取为**系统默认项目种子**，在正常初始化时按 `name` 幂等写入；已存在的项目一律跳过，**不覆盖店长改过的价格与状态**。
2. 给服务项目页补上批量能力：**下载模板 → 上传预览 → 确认写入 → 导出当前结果**，复用客户档案批量操作（`member-batch-ops`）已经验证过的四段式范式，错误行不阻断整批。

## What Changes

**系统默认种子**

- 14 项默认项目（名称 / 分类 / 价格分 / 分钟）从 `seed-demo` 提取到一份共享定义，供正常初始化与 `seed-demo` 共同引用，避免两份清单漂移。
- `database.Init()` 在迁移后按 `name` 精确匹配写入：不存在则创建（`status = 1 上架`、`sort` 按定义顺序），已存在则**整行跳过**，MUST NOT 覆盖任何字段。
- 重启不重复写入；店长改过的价格、状态、分类、时长、排序全部保留。删除默认项视为缺失，下次启动按原值重建（「系统默认项目始终可用」）。

**批量接口**（新增独立路由分组 `/api/service_item_batch`）

| 方法与路径 | 权限码 | 说明 |
|---|---|---|
| `GET /api/service_item_batch/template` | `service_items:view` | 下载 `.xlsx` 导入模板（表头 + 1 行示例 + `#` 说明行） |
| `POST /api/service_item_batch/imports` | `service_items:edit` | 上传并预览：逐行判定，写批次与逐行结果，不写服务项目 |
| `POST /api/service_item_batch/imports/:id/confirm` | `service_items:create` + `service_items:edit` | 确认写入：按 `name` 新建或更新，单事务，只处理预览通过的行（既新建又更新，故同时持有两个既有码） |
| `GET /api/service_item_batch/export` | `service_items:view` | 按当前筛选条件导出 `.xlsx`，表头与模板同源 |

- 模板列固定 6 列：项目名称、分类、`价格(元)`、时长（分钟）、状态、排序。表头逐字为半角括号的 `价格(元)`；必填为「项目名称」与 `价格(元)`。分类是自由文本（`size:20`，不强制枚举）。
- **价格单位边界**：店长在模板里填元，列校验 ≥0 且最多两位小数，后端按 **×100** 换算成整数分入库（`68.00` 元 = `6800` 分），与 `PriceCents` 和 `itemDefs` 的分口径一致；MUST NOT 把表内数字直接当分。
- 匹配口径：`name` 去空格后精确匹配。0 条匹配 → 新建；恰好 1 条匹配 → 更新该行；多于 1 条 → 判失败并给原因「项目名称存在多条，无法确定更新目标」。
- 文件内同名重复只采用最后一行，早先行判跳过并给原因。
- 预览按行给出成功 / 失败 / 跳过计数与逐行原因；行级失败 MUST NOT 让接口返回请求级错误，确认时 MUST NOT 阻断同批其他行。
- 批量写入复用既有 `barber_import_batches` / `barber_import_rows` 批次设施，以新增的 `biz_type = 2` 与「存量储值导入」(`0`)、「客户档案导入」(`1`) 区分；不新建表。
- 导出复用与 `GET /api/service_items` 相同的筛选参数（`keyword`、`category`、`status`），列定义与模板由同一份代码生成。

**前端**

- `frontend/src/api/index.js` 新增 4 个 API 函数。
- `frontend/src/views/barber/service-item/index.vue` 工具条新增「下载模板」「导入」「导出」三个入口，按 `service_items:view` / `service_items:edit` 控制可见性；导入走「上传 → 预览 → 确认」三段，预览展示逐行原因。
- 不新增页面 / 菜单 / 路由。

**非目标**（明确不做）

- 不做门店维度：服务项目是全局配置，`service_items` 已在 `data-scope` 豁免清单；导入 / 导出 MUST NOT 接受 `store_id`。
- 不新增权限码（复用 `service_items:view` / `service_items:create` / `service_items:edit`），不新增依赖（`excelize` 已在 `deps.yaml` 登记），不改 `internal/guard`。导出只含名称 / 分类 / 价格 / 时长 / 状态 / 排序，无敏感字段、无需脱敏。
- 不做批量删除、不做字段自定义、不做异步导入、不暴露批次列表 / 回滚入口。
- 不改存量储值导入与客户档案导入的任何需求语义；批量更新 MUST NOT 影响历史订单的项目名与单价快照。
- 不给导出设特殊行数上限（服务项目是全局配置、量级小；见 design D7）。

## Capabilities

### New Capabilities

- `service-item-batch-ops`: 系统默认项目种子（按名幂等、不覆盖店长改动）、服务项目导入模板 / 预览 / 确认 / 导出四段式、批次设施复用边界、权限与数据范围边界。

### Modified Capabilities

无。

理由：既有 `barber-catalog` 需求（服务项目必须含名称 / 分类 / 单价分 / 时长 / 上架状态 / 排序、单价非负、下架项目不进开单列表但保留历史明细）一条不改。种子只是给空库填充初始行，批量写入只是复用同一套字段与校验口径；`barber-import`（存量储值）与 `member-batch-ops`（客户档案）的需求文本也完全不动，本变更仅新增 `biz_type = 2` 的第三类批次（既有列表的 `biz_type = 0` 过滤天然排除它）。因此不写 delta spec。

## Impact

**后端**（`backend/`）

- 修改：`database/database.go`（迁移后调用种子函数）、`models/barber_import.go`（新增 `ImportBizTypeServiceItem = 2`；`BarberImportRow` 加 6 个可空项目列）、`cmd/seed-demo/main.go`（`itemDefs` 改为引用共享定义）。
- 新增：`models/barber_service_item_seed.go`（14 项单一来源）、`database/service_item_seed.go`、`services/service_item_batch_columns.go`、`services/service_item_batch_import_service.go`、`services/service_item_batch_export_service.go`、`controllers/service_item_batch.go`、对应 `*_test.go`、`scripts/smoke-service-item-batch.sh`。
- 不新增：表、权限码、依赖、中间件；不改 `internal/guard/**`、不改 `router/router.go` 的既有路由组。

**前端**（`frontend/`）

- 修改：`src/api/index.js`（4 个函数）、`src/views/barber/service-item/index.vue`（三入口 + 导入对话框 + 导出落盘）。
- 不改：`src/router/index.js`（无新页面）、`src/stores/**`。

**验证**

- 新增冒烟脚本 `backend/scripts/smoke-service-item-batch.sh`（模板 → 预览 → 确认 → 导出 → 403 断言，一条命令重复执行）。
- `make test`（含内部护栏）、`make lint`、`make smoke`、`cd frontend && npm run build`。

**不影响的模块**

账户 / 成员 / 余额 / 积分 / 流水 / 订单 / 退款 / 次卡 / 理发记录 / 统计报表 / 数据范围解析与中间件 / 系统管理五件套。本变更不产生任何资产变动，不写流水；批量改价 MUST NOT 改写历史订单明细中冗余的 `item_name` / `unit_price_cents` 快照。
