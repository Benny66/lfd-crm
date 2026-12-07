# 任务：客户档案批量操作（导入 / 导出 / 模板 / 批量编辑）

任务按**端与主文件**分组，每组是一次可独立提交的实现批次。每条任务都能在单次会话内完成，并写明了验证方式。

后端任务的主文件路径一律为绝对路径；前端任务同理。所有验证命令均在项目根 `/Users/shahao/Project/lfd-crm` 下执行。

**实现铁律（与 design.md 一致，逐条来自已核对的代码事实）**

1. 逐行判定顺序固定：`raw 判空 → utils.NormalizePhone → 预查重 → utils.IsMainlandPhone`，查重与校验共用同一个 normalized 值。
2. `barber_import_rows.phone` 在客户导入路径一律存 normalized。
3. 文件内重复判定基于 normalized，取最后一行。
4. 手机号脱敏一律调 `utils.MaskPhone`，禁止自写前 3 后 4。
5. 不新增权限码、不新增表、不新增依赖、不改 `backend/internal/guard/**`、不改 `backend/database/database.go`。

## 1. 数据模型与列定义（backend）

- [x] 1.1 【backend】改 `/Users/shahao/Project/lfd-crm/backend/models/barber_import.go`：`BarberImportBatch` 增加 `BizType int`（`gorm:"index;not null;default:0"`，`json:"biz_type"`）；`BarberImportRow` 增加 4 个可空列 `MemberName string`（`size:20`）、`Relation int`、`SourceChannel int`、`Birthday *time.Time`；新增常量 `ImportBizTypeStoredValue = 0`、`ImportBizTypeMember = 1`。存量记录因零值即 0 无需数据迁移。
      验证：`cd backend && go build ./...` 且 `cd backend && go test ./services/ -run Test_ImportTemplate_ContainsHeaderAndSample`（既有存量导入不回归）。

- [x] 1.2 【backend】改 `/Users/shahao/Project/lfd-crm/backend/services/barber_import_service.go` 的 `GetImportBatchList`：查询加 `biz_type = ?`（`models.ImportBizTypeStoredValue`）条件，使存量储值导入批次列表不混入客户档案导入批次；其余逻辑（排序、分页、DataScope 透传）不动。在 `/Users/shahao/Project/lfd-crm/backend/services/barber_import_service_test.go` 增加 `Test_GetImportBatchList_ExcludesMemberImportBatches`（造 1 个 `biz_type=0` 与 1 个 `biz_type=1` 的批次，断言只返回前者）。
      验证：`cd backend && go test ./services/ -run Test_GetImportBatchList`。

- [x] 1.3 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_columns.go`：定义唯一一份列清单（7 列：账户手机号、账户称呼、成员姓名、与户主关系、来源渠道、生日、备注）与 `GetMemberImportTemplate() ([]byte, string)`（excelize 生成 `.xlsx`，含表头 + 1 行示例数据 + 以 `#` 开头的说明行，说明行写明「生日格式 YYYY-MM-DD」「手机号必填且为大陆 11 位」「成员姓名必填」）。新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_columns_test.go`，写 `Test_MemberBatchTemplate_ContainsHeaderSampleAndNote` 与 `Test_MemberBatchTemplate_HeadersMatchExportColumns`（后者断言模板列定义与导出列定义逐字相同）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchTemplate`。

## 2. 上传预览（backend）

- [x] 2.1 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service.go` 实现解析与预查重：`ParseMemberImportFile`（复用 excel/csv 解析思路，`.xlsx` 走 excelize、`.csv` 走标准库，跳过空行与 `#` 行、首行表头；行数上限 1000；`len(data) > MaxImportFileBytes`（10MB）判失败，把体积判定下沉到 service 以便单测）；预查重 MUST 用**一次 `IN` 查询**批量取出存量 `barber_accounts.phone` 集合，MUST NOT 逐行 SELECT；判定顺序固定 `raw 判空 → NormalizePhone → 预查重 → IsMainlandPhone`，命中存量直接判 `skipped`「手机号已存在」并跳过格式校验。
      验证：`cd backend && go build ./...`。

- [x] 2.2 【backend】同文件实现逐行校验与预览落库：姓名必填、姓名 ≤20 字、关系 `1..5`、渠道 `0..8`、生日 `YYYY-MM-DD` 且不晚于今天（同时接受 xlsx 日期序列号换算）、备注 ≤500 字；文件内同一 normalized 手机号重复时只采用最后一行，其余行判 `skipped`「手机号在文件内重复，采用最后一行」；落库批次（`biz_type = 1`、`ImportStatusPreview`）与逐行结果（`phone` 存 normalized、`title` 存账户称呼、4 个新列存成员字段），**MUST NOT 新建账户或成员**；返回逐行结果与成功/失败/跳过计数（复用 `recountBatch` 口径）。
      验证：`cd backend && go build ./...`。

- [x] 2.3 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service_test.go` 写关键验收单测：`Test_MemberBatchPreview_PrecheckBeforeFormat`（3 行：`13800000000` 已存在 / `1234567890` 格式非法 / `13900000001` 合法 → 断言 `skipped=1` 且原因为「手机号已存在」、`failed=1` 且原因为「手机号格式错误」、可导入=1）与 `Test_MemberBatchPreview_RowFailureDoesNotRejectRequest`（行级失败时函数返回预览且 `err == nil`，证明不是请求级 400）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchPreview_PrecheckBeforeFormat`。

- [x] 2.4 【backend】同测试文件写判重与落库单测：`Test_MemberBatchPreview_SeparatorPhoneHitsExistingAccount`（库存 `13800000000`，文件写 `138 0000 0000` → 判跳过）、`Test_MemberBatchPreview_NormalizedDuplicateUsesLastRow`（第 1 行 `13800000001`、第 4 行 `138-0000-0001` → 可导入=1）、`Test_MemberBatchPreview_StoresNormalizedPhone`（`138 0000 0002` → 行记录 `phone == "13800000002"`）、`Test_MemberBatchPreview_WritesNoAccountOrMember`（预览前后 `barber_accounts` / `barber_members` 行数不变）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchPreview_`。

- [x] 2.5 【backend】同测试文件写请求级边界单测：`Test_MemberBatchPreview_RejectsOverMaxRows`（1001 行 → 错误含「单次导入不能超过 1000 行」）、`Test_MemberBatchPreview_RejectsOversizeFile`（>10MB → 错误含「上传文件过大」）、`Test_MemberBatchPreview_RejectsUnsupportedFormat`（`.txt` → 错误含「仅支持 Excel 或 CSV 文件」）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchPreview_Rejects`。

## 3. 确认导入（backend）

- [x] 3.1 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service.go` 实现 `ConfirmMemberImport(batchID, operatorID)`：单事务；只处理 `result == Pending` 的行；每行新建 1 个账户（`phone` normalized、`title` 空则取成员姓名、`status`/`level` 用既有常量）与 1 个首位成员（姓名、关系、渠道、生日、备注、`first_visit_at = now`、`status` 正常）；确认阶段先用一次 `IN` 查询二次查重，命中则把该行判 `failed`「手机号已存在」并继续处理其他行（**不整批回滚**）；批次不存在返回 `ErrImportBatchNotFound`；已确认返回「该批次已确认导入」；已回滚返回「该批次已回滚」；成功后写审计日志（沿用 `WriteBarberAuditLog`，动作复用导入确认类型或不新增动作时说明）。
      验证：`cd backend && go build ./...`。

- [x] 3.2 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service_test.go` 写单测：`Test_MemberBatchConfirm_CreatesAccountAndMember`（2 个可导入行 → 2 账户 + 2 成员，七列与文件一致，批次状态已确认）、`Test_MemberBatchConfirm_EmptyTitleDefaultsToMemberName`（称呼空、姓名「王姐」→ `title == "王姐"`）、`Test_MemberBatchConfirm_SkipsFailedAndSkippedRows`（失败与跳过行不产生账户或成员）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchConfirm_`。

- [x] 3.3 【backend】同测试文件写单测：`Test_MemberBatchConfirm_RowFailsWhenPhoneTakenBeforeConfirm`（预览后手工插入同号账户 → 该行 failed「手机号已存在」、其余行成功、批次已确认）、`Test_MemberBatchConfirm_BatchNotFound`（`ErrImportBatchNotFound`）、`Test_MemberBatchConfirm_RejectsDuplicateConfirm`（已确认 → 错误「该批次已确认导入」且不新增账户）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchConfirm_`。

- [x] 3.4 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service.go` 实现「同文件哈希按批次状态幂等」：上传时按 `biz_type = 客户档案导入 AND file_hash = ?` 查既有批次——既有批次为**预览态**则 MUST NOT 新建批次，直接返回该批次的预览结果（批次 id、批次号、`total_rows` 与各计数一律不变）；既有批次为**已确认**则返回业务错误「该文件已导入过」（controller 转 `code` `400`）。MUST NOT 照抄存量储值导入的「同哈希一律拒绝」。在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_import_service_test.go` 写 `Test_MemberBatchPreview_SameFileReusesPreviewBatch`：同一文件连传两次 → 第二次返回同一批次 id、各计数不变、`barber_import_batches` 行数不变；把该批次置为已确认后再传 → 返回错误「该文件已导入过」且不新建批次。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchPreview_SameFileReusesPreviewBatch`。

## 4. 导出（backend）

- [x] 4.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_export_service.go` 实现 `ExportMembers(filter MemberListFilter) (content []byte, filename string, err error)`：直接复用 `services.MemberListFilter` 与成员列表的筛选语义（不另写筛选逻辑）；列取自 `member_batch_columns.go` 的同一份定义；手机号列 MUST 调 `utils.MaskPhone`；MUST NOT 输出余额、积分、微信、头像、账户状态、会员等级；用 excelize 生成 `.xlsx`，文件名含日期。
      验证：`cd backend && go build ./...`。

- [x] 4.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_export_service_test.go` 写单测：`Test_MemberBatchExport_HeadersMatchTemplate`（首行 7 个表头与模板列逐字一致）、`Test_MemberBatchExport_MasksPhone`（`13800000000` → `138****0000`，7 位 `1234567` → `123*4567`，全文不含完整号）、`Test_MemberBatchExport_FollowsFilter`（造 3 个成员，按 `relation=2&source_channel=3` 导出，行数与同条件列表 `total` 一致）。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchExport_`。

- [x] 4.3 【backend】实现导出单次上限 10000 行（用户追加范围）：在 `/Users/shahao/Project/lfd-crm/backend/models/barber_import.go` 紧邻 `ImportMaxRows` 定义常量 `ExportMaxRows = 10000`（MUST NOT 写魔法数）；在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_export_service.go` 的 `ExportMembers` 进入生成阶段**之前**先按筛选条件 `Count`，`total > models.ExportMaxRows` 时返回哨兵错误 `ErrExportTooManyRows`，错误文案固定为「单次导出不能超过 10000 行，请缩小筛选范围」；`total` 恰好 10000 时 MUST 正常导出（判据用未分页命中总数，MUST NOT 边写边判）。
      验证：`cd backend && go build ./...`。

- [x] 4.4 【backend】在 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_export_service_test.go` 写上限边界单测：`Test_MemberBatchExport_RejectsOverMaxRows`（造 10001 行命中数据 → 返回 `ErrExportTooManyRows` 且错误文案为「单次导出不能超过 10000 行，请缩小筛选范围」，返回的文件内容为空）与 `Test_MemberBatchExport_AllowsExactlyMaxRows`（10000 行 → 正常返回 xlsx，数据行数（不含表头）为 10000）。数据 MUST 用 `CreateInBatches` 批量插入，避免逐条创建导致测试过慢。
      验证：`cd backend && go test ./services/ -run Test_MemberBatchExport_RejectsOverMaxRows` 与 `cd backend && go test ./services/ -run Test_MemberBatchExport_AllowsExactlyMaxRows`。

## 5. 批量编辑（backend）

- [x] 5.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_edit_service.go` 实现 `BatchEditMembers(ids []uint, patch BatchEditPatch) (*BatchEditResult, error)`：`ids` 非空并去重，空则返回业务错误；白名单只接受 `relation` / `source_channel` / `remark`，无字段可改返回业务错误；`relation ∈ 1..5`、`source_channel ∈ 1..8`、`remark` 字数 ≤500；单事务内一次 `IN` 查存在性，有缺失 id 则回滚并返回 `updated_count=0` + `rows[{id, reason:"成员不存在"}]`；全部存在则一次 `IN` 更新并返回 `updated_count`。MUST NOT 触碰余额、积分、姓名、生日、状态。
      验证：`cd backend && go build ./...`。

- [x] 5.2 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/services/member_batch_edit_service_test.go` 写单测：`Test_BatchEditMembers_SetsThreeFields`（3 个成员 → `updated_count=3`，三列均为提交值）、`Test_BatchEditMembers_RejectsForbiddenField`（含 `name`/`birthday`/`status` → 错误且 0 行被改）、`Test_BatchEditMembers_AllOrNothingOnMissingMember`（含 1 个不存在 id → `updated_count=0`、2 个存在成员保持原值、`rows` 含「成员不存在」）、`Test_BatchEditMembers_RejectsInvalidEnum`（`relation=9` / `source_channel=9`）、`Test_BatchEditMembers_RejectsLongRemark`（501 字）、`Test_BatchEditMembers_RejectsEmptyIDs`。
      验证：`cd backend && go test ./services/ -run Test_BatchEditMembers_`。

## 6. 控制器与路由（backend）

- [x] 6.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/controllers/member_batch.go`：5 个 handler（`DownloadMemberImportTemplate`、`PreviewMemberImport`、`ConfirmMemberImport`、`ExportMembers`、`BatchEditMembers`）。模板与导出用 `c.Header("Content-Disposition", ...)` + `c.Data(200, xlsx mime, content)`（文件流是响应协议既有例外）；其余走 `utils.Success` / `utils.Fail` / `FailWithStatus`，**禁止手写 `c.JSON`**；批次不存在转 `code` `404`；`services.ErrExportTooManyRows` 用 `errors.Is` 判出后转 `code` `400` 且原样透传文案，MUST NOT 写 `Content-Disposition`、MUST NOT 返回任何文件字节；上传沿用 `c.Request.FormFile("file")` + `header.Size > 10MB` 早退。行级失败与批量编辑的行级原因一律以 `code` `200` + 数据结构返回，不得转 `400`。
      验证：`cd backend && go test ./internal/guard/ -run Test_ControllersMustNotWriteJSONDirectly`（通过）+ `cd backend && go build ./...`。

- [x] 6.2 【backend】改 `/Users/shahao/Project/lfd-crm/backend/router/router.go`：在 `【gen:routes】` 锚点之前新增 `memberBatchGroup := protected.Group("/member_batch")` 及 5 条路由——`GET /template`（`members:view`）、`POST /imports`（`members:edit`）、`POST /imports/:id/confirm`（`members:edit`）、`GET /export`（`members:view`）、`PUT /batch-edit`（`members:edit`）。MUST NOT 挂 `DataScope`（客户档案已豁免）、MUST NOT 新增权限码、MUST NOT 改动 `/api/import_batches` 组与 `/api/members` 组。
      验证：`cd backend && go test ./internal/guard/`（`Test_DataScopeWiringOnReadRoutes`、`Test_PermissionCodesRegisteredInBaseData`、`Test_FrontendPermissionCodesRegisteredInBackend` 全部通过）。

## 7. 前端（frontend）

- [x] 7.1 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/src/api/index.js`：新增 `downloadMemberImportTemplate`（`responseType: 'blob'`）、`previewMemberImport`（`FormData` + `multipart/form-data`）、`confirmMemberImport`、`exportMembers`（`responseType: 'blob'`）、`batchEditMembers`。MUST 走 `@/utils/request`，禁止直连 axios。
      验证：`cd frontend && npm run build`。

- [x] 7.2 【frontend】改 `/Users/shahao/Project/lfd-crm/frontend/src/views/barber/member/index.vue`：工具条新增四个入口（下载模板 / 导入 / 导出 / 批量编辑），用 `appStore.hasPermission('members:view')` 控制模板与导出、`members:edit` 控制导入与批量编辑；表格加 `@selection-change` 多选列与已选计数；导出时把当前 `query` 作为筛选参数并把 blob 落盘为文件。
      验证：`cd frontend && npm run build` 且 `make lint`。

- [x] 7.3 【frontend】同文件新增导入对话框：选择文件 → 上传预览 → 展示成功/失败/跳过计数与逐行原因（原因文案直接展示后端返回的 `error_msg`，含「手机号已存在」与「手机号格式错误」）→ 点「确认导入」才调 `confirmMemberImport` → 成功后关闭并 `fetchList()`。取消 MUST 不写入。
      验证：`cd frontend && npm run build`。

- [x] 7.4 【frontend】同文件新增批量编辑对话框：展示已选行数、三个字段（关系 `RELATION_OPTIONS`、渠道 `SOURCE_CHANNEL_OPTIONS`、备注 textarea ≤500 字），提交后按返回的 `updated_count` 提示成功行数，`rows` 非空时在对话框内逐行展示失败原因且不提示成功；成功后 `fetchList()` 并清空选中。
      验证：`cd frontend && npm run build`。

- [x] 7.5 【frontend】本组收口验证：`cd /Users/shahao/Project/lfd-crm/frontend && npm run build` 无错，`cd /Users/shahao/Project/lfd-crm && make lint` 通过（含 `eslint-rules/menu-group.js` 与 `no-restricted-imports`）。
      验证：`cd /Users/shahao/Project/lfd-crm && make lint`。

## 8. 提交冒烟脚本（跨端）

- [x] 8.1 【backend】新建 `/Users/shahao/Project/lfd-crm/backend/scripts/smoke-member-batch.sh`（照 `backend/scripts/smoke-barber.sh` 的结构：临时 db + 随机端口 + 构建启动 + `trap` 清理 + `jq` 断言），覆盖后端链路：登录 admin → 下载模板（断言 xlsx 文件头与表头含「成员姓名」）→ 构造 3 行 CSV（已存在号需先经登记接口创建 / 格式非法 / 合法）上传预览（断言 HTTP 200、业务码 200、`skipped_rows=1` 且原因「手机号已存在」、`failed_rows=1`、可导入=1）→ 确认导入（断言账户与成员已建、批次已确认）→ 导出（断言 xlsx 可下载、手机号列为 `138****0000`、无完整号）→ 批量编辑（断言 `updated_count` 与库中值）→ 建一个只有 `members:view` 的用户登录，断言模板与导出 HTTP 403、上传预览/确认/批量编辑 HTTP 403。
      验证：`cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-member-batch.sh`（退出码 0）。

- [x] 8.2 【backend】冒烟脚本可重复性与负向自检：连续执行两次均退出码 0（临时库天然隔离，不得依赖上一次残留）；故意把「已存在号」那一行的断言值改错一次，确认脚本会以非 0 退出（证明断言真的在断言，不是摆设），随后改回。
      验证：`cd /Users/shahao/Project/lfd-crm && sh backend/scripts/smoke-member-batch.sh && sh backend/scripts/smoke-member-batch.sh`。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 导入模板与导出表头同源 / 下载模板成功 | `backend/services/member_batch_columns_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchTemplate_ContainsHeaderSampleAndNote` | 已存在 |
| 导入模板与导出表头同源 / 导出表头与模板列一致 | `backend/services/member_batch_columns_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchTemplate_HeadersMatchExportColumns` | 已存在 |
| 导入模板与导出表头同源 / 非授权角色下载模板被拒 | `backend/scripts/smoke-member-batch.sh` | `sh backend/scripts/smoke-member-batch.sh` | 待写 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 预查重先于格式校验 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_PrecheckBeforeFormat` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 带分隔符的合法号命中存量账户 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_SeparatorPhoneHitsExistingAccount` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 文件内重复号按 normalized 判重取最后一行 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_NormalizedDuplicateUsesLastRow` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 行结果按 normalized 手机号落库 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_StoresNormalizedPhone` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 预览不写入任何账户与成员 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_WritesNoAccountOrMember` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 单次超过 1000 行被拒 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_RejectsOverMaxRows` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 文件超过 10MB 被拒 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_RejectsOversizeFile` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 非 Excel/CSV 文件被拒 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_RejectsUnsupportedFormat` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 行级格式失败不构成请求级 400 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_RowFailureDoesNotRejectRequest` | 已存在 |
| 上传预览逐行判定（仅新增 + 预查重先行） / 同文件哈希按批次状态幂等处理 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchPreview_SameFileReusesPreviewBatch` | 已存在 |
| 确认导入批量新建账户与首位成员 / 确认后新建账户与成员并落库七列 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_CreatesAccountAndMember` | 已存在 |
| 确认导入批量新建账户与首位成员 / 账户称呼为空默认取成员姓名 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_EmptyTitleDefaultsToMemberName` | 已存在 |
| 确认导入批量新建账户与首位成员 / 确认时手机号已被占用则该行失败其余成功 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_RowFailsWhenPhoneTakenBeforeConfirm` | 已存在 |
| 确认导入批量新建账户与首位成员 / 失败行与跳过行不写入 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_SkipsFailedAndSkippedRows` | 已存在 |
| 确认导入批量新建账户与首位成员 / 确认不存在的批次 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_BatchNotFound` | 已存在 |
| 确认导入批量新建账户与首位成员 / 已确认批次不可重复确认 | `backend/services/member_batch_import_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchConfirm_RejectsDuplicateConfirm` | 已存在 |
| 确认导入批量新建账户与首位成员 / 缺少写权限时写入类接口被拒 | `backend/scripts/smoke-member-batch.sh` | `sh backend/scripts/smoke-member-batch.sh` | 待写 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 导出成功且表头与模板一致 | `backend/services/member_batch_export_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchExport_HeadersMatchTemplate` | 已存在 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 手机号一律脱敏 | `backend/services/member_batch_export_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchExport_MasksPhone` | 已存在 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 导出跟随当前筛选条件 | `backend/services/member_batch_export_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchExport_FollowsFilter` | 已存在 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 导出超过 10000 行被拒 | `backend/services/member_batch_export_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchExport_RejectsOverMaxRows` | 已存在 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 恰好 10000 行正常导出 | `backend/services/member_batch_export_service_test.go` | `cd backend && go test ./services/ -run Test_MemberBatchExport_AllowsExactlyMaxRows` | 已存在 |
| 导出当前筛选结果为 Excel 且手机号默认脱敏 / 无查看权限时导出被拒 | `backend/scripts/smoke-member-batch.sh` | `sh backend/scripts/smoke-member-batch.sh` | 待写 |
| 批量编辑仅限三项属性且全有或全无 / 三项统一设置成功 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_SetsThreeFields` | 已存在 |
| 批量编辑仅限三项属性且全有或全无 / 请求体含禁用字段被拒 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_RejectsForbiddenField` | 已存在 |
| 批量编辑仅限三项属性且全有或全无 / 选中行含不存在成员时整批不生效 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_AllOrNothingOnMissingMember` | 已存在 |
| 批量编辑仅限三项属性且全有或全无 / 枚举值非法被拒 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_RejectsInvalidEnum` | 已存在 |
| 批量编辑仅限三项属性且全有或全无 / 备注超长被拒 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_RejectsLongRemark` | 已存在 |
| 批量编辑仅限三项属性且全有或全无 / 未选中任何成员被拒 | `backend/services/member_batch_edit_service_test.go` | `cd backend && go test ./services/ -run Test_BatchEditMembers_RejectsEmptyIDs` | 已存在 |
| 与既有能力的边界 / 存量储值导入批次列表不混入客户导入批次 | `backend/services/barber_import_service_test.go` | `cd backend && go test ./services/ -run Test_GetImportBatchList_ExcludesMemberImportBatches` | 已存在 |
| 与既有能力的边界 / 批量接口未挂数据范围且护栏全绿 | `backend/internal/guard/datascope_wiring_test.go` | `cd backend && go test ./internal/guard/ -run Test_DataScopeWiringOnReadRoutes` | 已存在 |
| 与既有能力的边界 / 前端用到的权限码后端已注册 | `backend/internal/guard/frontend_rbac_test.go` | `cd backend && go test ./internal/guard/ -run Test_FrontendPermissionCodesRegisteredInBackend` | 已存在 |
| 客户列表页四个批量入口 / 四个入口按权限显示 | `frontend/src/views/barber/member/index.vue` | `cd frontend && npm run dev`，人工打开「客户档案 → 客户列表」：先用店主账号确认四个入口全显；再换只持有 `members:view` 的账号确认「导入」「批量编辑」已隐藏、「下载模板」「导出」仍可见 | 人工确认 |
| 客户列表页四个批量入口 / 导入三段式给出逐行原因 | `frontend/src/views/barber/member/index.vue` | `cd frontend && npm run dev`，人工打开客户列表点「导入」，上传一个含「库中已存在号 + 10 位非法号 + 合法号」的 xlsx：核对弹窗展示「手机号已存在」「手机号格式错误」与三项计数；点确认前后各查一次列表，确认只有点确认后才出现新客户 | 人工确认 |
| 客户列表页四个批量入口 / 批量编辑展示逐行失败 | `frontend/src/views/barber/member/index.vue` | `cd frontend && npm run dev`，人工勾选 2 个客户并提交批量编辑（关系=配偶、渠道=美团）后核对列表已变；再在另一个标签页删掉其中一个成员后重试，确认弹窗展示「成员不存在」且提示不是成功 | 人工确认 |
