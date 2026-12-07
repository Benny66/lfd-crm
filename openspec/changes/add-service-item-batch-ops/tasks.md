# 任务：服务项目系统默认种子与批量操作（模板 / 导入 / 导出）

任务按**端与主文件**分组，每组是一次可独立提交的实现批次。每条任务可在单次会话内完成，并写明验证命令。

所有验证命令均使用绝对路径，可直接复制执行。**实现铁律（与 design.md 一致）**：

1. 14 项默认项目是单一来源，按 `name` 精确匹配；存在即整行跳过，MUST NOT 覆盖店长改动。
2. 批量导入用 `biz_type = 2` 复用既有批次设施；服务项目行的 `phone` 写空串，不写项目名。
3. 模板与导出列由同一份列定义生成；价格以十进制字符串精确换算成分。
4. 逐行判定：raw 判空 → TrimSpace → 文件内重复取最后一行 → 库内同名计数（0/1/>1）→ 字段校验。
5. 不新增权限码 / 表 / 依赖，不改 `internal/guard/**`，不写资产流水，不改写历史订单快照。

## 1. 系统默认种子（backend）

- [x] 1.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/models/barber_service_item_seed.go`：定义 `type ServiceItemSeedDef struct{ Name, Category string; PriceCents int64; DurationMinutes, Sort int }` 与 `var DefaultServiceItems = []ServiceItemSeedDef{...}`，逐项填入 spec 表的 14 行（名称 / 分类 / 价格分 / 分钟 / 顺序即 sort）。改 `/Users/shahao/Project/lfd-crm/backend/cmd/seed-demo/main.go` 的 `itemDefs`（`:57-71`），改为从 `models.DefaultServiceItems` 派生（演示专属的 `Weight` 字段仍在本地定义并按下标 / 名称对应），MUST NOT 保留第二份 14 项清单。在 `/Users/shahao/Project/lfd-crm/backend/database/service_item_seed_test.go` 写 `Test_SeedDefaultServiceItems_DefinitionMatchesSeedDemo`，断言两份清单逐项一致且恰好 14 项。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_DefinitionMatchesSeedDemo`。

- [x] 1.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/database/service_item_seed.go` 实现 `seedDefaultServiceItems()`：对 `models.DefaultServiceItems` 逐项 `Where("name = ?", def.Name).Limit(1).Find(&existing)`，命中则**整行跳过**（不更新任何字段），未命中则 `Create` 一个 `BarberServiceItem{Name, Category, PriceCents, DurationMinutes, Status: 1, Sort: def.Sort}`；MUST NOT 创建重复行。改 `/Users/shahao/Project/lfd-crm/backend/database/database.go` 的 `Init()`，在 `initBaseData()` 之后调用该函数。在 `/Users/shahao/Project/lfd-crm/backend/database/service_item_seed_test.go` 写 `Test_SeedDefaultServiceItems_Creates14`、`Test_SeedDefaultServiceItems_IdempotentOnRestart`（连续调用两次行数不变）、`Test_SeedDefaultServiceItems_DoesNotOverwriteManagerEdits`（改价并下架后再次初始化，价格 / 状态不变）与 `Test_SeedDefaultServiceItems_RestoresDeletedDefault`（删除默认项「修眉」后再次初始化，按上表原值重建：造型 / 2800 分 / 15 分钟 / 上架 / 默认 sort）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems`。

## 2. 列定义与模板（backend）

- [x] 2.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_columns.go`：定义唯一一份列清单（6 列：项目名称、分类、`价格(元)`（半角括号）、时长（分钟）、状态、排序；必填为项目名称与 `价格(元)`，分类为 free text ≤20 字不强制枚举）与 `GetServiceItemImportTemplate() ([]byte, string)`（excelize 生成 `.xlsx`，含表头 + 1 行示例 + 以 `#` 开头的说明行，说明行写明必填列与状态接受「上架 / 下架 / 1 / 0」）。导出列 MUST 从同一份定义取。新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_columns_test.go`，写 `Test_ServiceItemBatchTemplate_ContainsHeaderSampleAndNote` 与 `Test_ServiceItemBatchTemplate_HeadersMatchExportColumns`（断言模板与导出列头逐字一致）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchTemplate`。

## 3. 批次模型与上传预览（backend）

- [x] 3.1 【backend】改 `/Users/shahao/Project/lfd-crm/backend/models/barber_import.go`：新增常量 `ImportBizTypeServiceItem = 2`（紧邻 `ImportBizTypeMember`）；`BarberImportRow` 增加 6 个可空列 `ItemName string`（size 50）、`ItemCategory string`（size 20）、`ItemPriceCents int64`、`ItemDurationMinutes int`、`ItemStatus int`、`ItemSort int`。存量行因零值不迁移。新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_import_service.go` 实现解析与预览：`ParseServiceItemFile`（`.xlsx` 走 excelize、`.csv` 走标准库，跳过空行与 `#` 行，首行表头；行数上限 `models.ImportMaxRows = 1000`；体积 > `MaxImportFileBytes` 判请求级错误，判定下沉 service 以便单测）；逐行判定顺序固定 `raw 判空 → TrimSpace → 文件内重复取最后一行 → 库内同名计数 IN 查询 → 字段校验`；`价格(元)` 校验 ≥0 且最多两位小数，后端按 **×100** 用十进制字符串精确换算成整数分（`68.00` → `6800`、`68.05` → `6805`，与 `PriceCents` / `itemDefs.Price` 同口径），MUST NOT 用 `float64 * 100` 或把表中数字直接当分；落库批次 `biz_type = 2`、`ImportStatusPreview` 与逐行结果（`phone` 写 `""`，项目字段写 6 个新列），MUST NOT 新建 / 更新服务项目。MUST NOT 逐行 SELECT 查库。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...`。

- [x] 3.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_import_service_test.go`，写预览关键单测：`Test_ServiceItemBatchPreview_RowFailureDoesNotRejectRequest`（5 行：可更新（价格(元)=75.00）/ 空项目名 / 可新建（58.00）/ 价格 -1 / 时长 1.5 → 成功 2、失败 3，原因分别为「项目名称不能为空」「价格必须为非负且最多两位小数」「时长必须为整数」，`data.rows` 回显 `row_no` 与 `error_msg`，函数返回预览且 `err == nil`）、`Test_ServiceItemBatchPreview_DuplicateNames`（文件内同名取最后一行 + 库中同名多条判失败）、`Test_ServiceItemBatchPreview_PriceDecimalExact`（`68.00` → `6800` 分、`68.05` → `6805` 分）、`Test_ServiceItemBatchPreview_WritesNoServiceItem`（预览前后服务项目表行数不变）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_`。

- [x] 3.3 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_import_service_test.go` 写请求级与幂等单测：`Test_ServiceItemBatchPreview_RejectsRequestLevelErrors`（1001 行 / >10MB / `.txt` 三类，分别断言「单次导入不能超过 1000 行」「上传文件过大」「仅支持 Excel 或 CSV 文件」）、`Test_ServiceItemBatchPreview_SameFileReusesPreviewBatch`（同哈希连传两次 → 第二次返回同一批次 id、各计数不变、批行数不变；把批次置为已确认后再传 → 返回「该文件已导入过」且不新建批次）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_RejectsRequestLevelErrors` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_SameFileReusesPreviewBatch`。

## 4. 确认导入（backend）

- [ ] 4.1 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_import_service.go` 实现 `ConfirmServiceItemImport(batchID uint) error`：单事务；只处理 `result == Pending` 的行；0 匹配行 `Create` 新项目（六列取文件值，`status=1`，`sort` 空则 0），1 匹配行按 `Update` **只更新文件中填写的列**（项目名称与价格必更新，分类 / 时长 / 状态 / 排序留空则保持原值）；批次不存在返回 `ErrImportBatchNotFound`，已确认返回「该批次已确认导入」；失败行与跳过行不写入；MUST NOT 触碰 `barber_order_items`。在同测试文件写 `Test_ServiceItemBatchConfirm_CreatesAndUpdatesBy_Name`（1 新建 + 1 改价，六列与目标行正确）、`Test_ServiceItemBatchConfirm_EmptyColumnsKeepOriginal`（四列留空只改价）、`Test_ServiceItemBatchConfirm_SkipsFailedAndSkippedRows`、`Test_ServiceItemBatchConfirm_BatchNotFoundAndDuplicateConfirm`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchConfirm_`。

## 5. 导出（backend）

- [ ] 5.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_export_service.go` 实现 `ExportServiceItems(filter ServiceItemFilter) ([]byte, string, error)`：直接复用 `services.ServiceItemFilter`（`keyword` / `category` / `status`，不另写筛选逻辑）；列取自 `service_item_batch_columns.go` 的同一份定义；用 excelize 生成 `.xlsx`，文件名含日期；MUST NOT 接受 `store_id`、MUST NOT 按门店过滤。新建 `/Users/shahao/Project/lfd-crm/backend/services/service_item_batch_export_service_test.go` 写 `Test_ServiceItemBatchExport_HeadersMatchTemplate` 与 `Test_ServiceItemBatchExport_FollowsFilter`（造 3 个项目，按 `category=剪发&status=1` 导出行数与同条件列表 `total` 一致）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchExport_`。

## 6. 控制器与路由（backend）

- [ ] 6.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/controllers/service_item_batch.go`：4 个 handler（`DownloadServiceItemImportTemplate`、`PreviewServiceItemImport`、`ConfirmServiceItemImport`、`ExportServiceItems`）。模板与导出用 `c.Header("Content-Disposition", ...)` + `c.Data(200, xlsx mime, content)`（文件流是响应协议既有例外）；其余走 `utils.Success` / `utils.Fail`，禁止手写 `c.JSON`；批次不存在转业务码 `404`，已确认重复确认 / 同哈希已确认 / 请求级错误转业务码 `400` 且原样透传文案；上传用 `c.Request.FormFile("file")` + `header.Size > 10MB` 早退。改 `/Users/shahao/Project/lfd-crm/backend/router/router.go`：新增 `serviceItemBatchGroup := protected.Group("/service_item_batch")` 与 4 条路由——`GET /template`（`service_items:view`）、`POST /imports`（`service_items:edit`）、`POST /imports/:id/confirm`（**同时**挂 `service_items:create` 与 `service_items:edit` 两个中间件）、`GET /export`（`service_items:view`）；MUST NOT 挂 `DataScope`、MUST NOT 新增权限码、MUST NOT 改既有 `/service_items` 组。导出无敏感字段、无需脱敏。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/`。

## 7. 前端（frontend）

- [ ] 7.1 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/src/api/index.js`：新增 `downloadServiceItemImportTemplate`（`responseType: 'blob'`）、`previewServiceItemImport`（`FormData` + `multipart/form-data`）、`confirmServiceItemImport`、`exportServiceItems`（`responseType: 'blob'`），MUST 走 `@/utils/request`。改 `/Users/shahao/Project/lfd-crm/frontend/src/views/barber/service-item/index.vue`：工具条新增「下载模板」「导入」「导出」三入口，用 `appStore.hasPermission('service_items:view')` 控制模板与导出、`service_items:edit` 控制导入；新增导入对话框（选择文件 → 上传预览 → 展示成功 / 失败 / 跳过计数与逐行 `error_msg` → 点确认才调确认接口 → 成功后 `fetchList()`，取消不写入）；导出把当前 `query`（`keyword` / `category` / `status`）传给后端并把 blob 落盘为 `.xlsx`。MUST NOT 改 `src/router/index.js`。
      验证：`cd /Users/shahao/Project/lfd-crm/frontend && npm run build` 且 `cd /Users/shahao/Project/lfd-crm && make lint`。

## 8. 冒烟与全量验证（跨端）

- [ ] 8.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/scripts/smoke-service-item-batch.sh`（照 `smoke-member-batch.sh` 结构：临时 db + 随机端口 + 构建启动 + `trap` 清理 + `jq` 断言）：登录 admin → 断言系统种子 14 项存在 → 下载模板（断言 xlsx 文件头与 6 列表头）→ 构造 3 行 xlsx/csv（库中已存在项目改价 / 空项目名 / 新项目）上传预览（断言 HTTP 200、业务码 200、成功 2 失败 1 且原因「项目名称不能为空」）→ 确认（断言新增 1 行、已存在项目改价、空名行未写入）→ 导出（断言 xlsx 表头与模板一致、只含筛选分类）→ 建一个只有 `service_items:view` 的用户登录，断言模板与导出 HTTP 200、上传预览与确认 HTTP 403 → 再建一个不含 `service_items:view` 的用户登录，断言模板与导出均 HTTP 403 → 建一个只有 `service_items:edit`（缺 `service_items:create`）的用户，断言预览 HTTP 200、确认 HTTP 403。
      验证：`cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-service-item-batch.sh`（退出码 0），连续两次均退出码 0。

- [ ] 8.2 【backend】全量收口：`make test`（含 `internal/guard` 与依赖护栏）、`make smoke`（既有冒烟不回归）、`make lint`、`cd frontend && npm run build`。若护栏报红，MUST 回头改方案，MUST NOT 修改 `backend/internal/guard/**` 或 `dataScopeExemptResources` 绕过。
      验证：`cd /Users/shahao/Project/lfd-crm && make test && make smoke && make lint && cd frontend && npm run build`。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 系统默认项目种子按名幂等写入 / 首次初始化写入 14 项默认项目 | `backend/database/service_item_seed_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_Creates14` | 待写 |
| 系统默认项目种子按名幂等写入 / 重启不重复写入 | `backend/database/service_item_seed_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_IdempotentOnRestart` | 待写 |
| 系统默认项目种子按名幂等写入 / 不覆盖店长改过的价格与状态 | `backend/database/service_item_seed_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_DoesNotOverwriteManagerEdits` | 待写 |
| 系统默认项目种子按名幂等写入 / 店长删除默认项后重启按原值重建 | `backend/database/service_item_seed_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_RestoresDeletedDefault` | 待写 |
| 系统默认项目种子按名幂等写入 / seed-demo 与系统种子共用同一份定义 | `backend/database/service_item_seed_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./database/ -run Test_SeedDefaultServiceItems_DefinitionMatchesSeedDemo` | 待写 |
| 导入模板与导出表头同源 / 下载模板成功且导出表头同源 | `backend/services/service_item_batch_columns_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchTemplate_ContainsHeaderSampleAndNote` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchTemplate_HeadersMatchExportColumns` | 待写 |
| 导入模板与导出表头同源 / 无查看权限时模板与导出被拒 | `backend/scripts/smoke-service-item-batch.sh` | `cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-service-item-batch.sh` | 待写 |
| 上传预览逐行判定且行级失败不阻断 / 逐行判定且行级失败不阻断请求 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_RowFailureDoesNotRejectRequest` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_PriceDecimalExact` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_WritesNoServiceItem` | 待写 |
| 上传预览逐行判定且行级失败不阻断 / 同名重复与库中多条的判定 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_DuplicateNames` | 待写 |
| 上传预览逐行判定且行级失败不阻断 / 请求级边界被拒 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_RejectsRequestLevelErrors` | 待写 |
| 上传预览逐行判定且行级失败不阻断 / 同文件哈希按批次状态幂等处理 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchPreview_SameFileReusesPreviewBatch` | 待写 |
| 上传预览逐行判定且行级失败不阻断 / 缺少写权限时预览被拒 | `backend/scripts/smoke-service-item-batch.sh` | `cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-service-item-batch.sh` | 待写 |
| 确认导入按名新建或更新且单事务 / 按名新建与更新并落库六列 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchConfirm_CreatesAndUpdatesBy_Name` | 待写 |
| 确认导入按名新建或更新且单事务 / 失败行与跳过行不写入 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchConfirm_SkipsFailedAndSkippedRows` | 待写 |
| 确认导入按名新建或更新且单事务 / 批次不存在与重复确认被拒 | `backend/services/service_item_batch_import_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchConfirm_BatchNotFoundAndDuplicateConfirm` | 待写 |
| 确认导入按名新建或更新且单事务 / 确认导入需同时具备 create 与 edit | `backend/scripts/smoke-service-item-batch.sh` | `cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-service-item-batch.sh` | 待写 |
| 导出当前筛选结果为 Excel / 导出跟随筛选条件且表头与模板一致 | `backend/services/service_item_batch_export_service_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchExport_FollowsFilter` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchExport_HeadersMatchTemplate` | 待写 |
| 与既有能力的边界 / 批次隔离与护栏全绿 | `backend/internal/guard/datascope_wiring_test.go` | `cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/` 且 `cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_ServiceItemBatchConfirm_CreatesAndUpdatesBy_Name` | 待写 |
| 服务项目页三个批量入口 / 三个入口按权限显示 | `frontend/src/views/barber/service-item/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工打开「服务 → 服务项目」：店主账号应看到下载模板 / 导入 / 导出三个入口；换成只有 `service_items:view` 的账号，「导入」必须隐藏、另两个仍可见 | 人工确认 |
| 服务项目页三个批量入口 / 导入三段式给出逐行原因 | `frontend/src/views/barber/service-item/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工点「导入」上传一个含空项目名 + 库中已存在项目 + 新项目的文件：核对弹窗展示成功/失败/跳过计数与「项目名称不能为空」；点确认前后各查一次列表，确认只有点确认后新项目才出现 | 人工确认 |
| 服务项目页三个批量入口 / 导出落盘为 Excel | `frontend/src/views/barber/service-item/index.vue` | `cd /Users/shahao/Project/lfd-crm/frontend && npm run dev`，人工把分类筛选设为「剪发」后点「导出」：确认下载的是 .xlsx，表头为 6 列且内容只含剪发分类 | 人工确认 |
