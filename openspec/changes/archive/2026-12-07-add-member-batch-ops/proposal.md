# 客户档案批量操作（导入 / 导出 / 模板 / 批量编辑）

## Why

客户列表页当前只能逐条登记：一个 50 人的新客名单要重复点开表单 50 次；「来源渠道」「与户主关系」这类共用属性也只能一个个改；想把当前筛选出的客户名单带走做线下核对，系统里没有任何取数出口。结果是线下 Excel 与系统长期两份并存，且没有任何对齐手段。

这直接影响两件已有能力的效果：

- `barber-account` 定位客户档案为「查档是产品核心价值」，但档案进不来（只能手工一条条建）、出不去（不能导出），价值被卡在录入环节。
- `barber-import` 已经证明了「上传 → 预览 → 确认」这套四段式流程可用，但它只服务「存量储值导入」（金额、期初流水、覆盖/跳过），不解决建档问题。

本次做的事：让店主在客户列表页不逐个点开就能完成**批量录入**（一次导入新建客户）、**批量维护**（一次改多行共用属性）、**批量取数**（一次导出当前筛选结果）。

## What Changes

客户列表页（`frontend/src/views/barber/member/index.vue`）新增四个入口：

| 入口 | 行为 |
|---|---|
| 下载模板 | 下载 .xlsx 模板，含表头 + 1 行示例 + `#` 开头说明行 |
| 导入 | 上传文件 → 预览（成功/失败/跳过计数 + 逐行原因）→ 确认写入；**只新建，不更新已有档案** |
| 导出 | 按当前筛选条件导出 .xlsx，手机号默认脱敏；单次上限 10000 行，超过时不生成文件并提示缩小筛选范围 |
| 批量编辑 | 对勾选的多行统一设置「与户主关系 / 来源渠道 / 备注」，单事务全有或全无 |

后端新增 5 个接口（挂在独立路由分组 `/api/member_batch`，权限码复用 `members:view` 与 `members:edit`）：

| 方法与路径 | 权限码 | 说明 |
|---|---|---|
| `GET /api/member_batch/template` | `members:view` | 下载导入模板 |
| `POST /api/member_batch/imports` | `members:edit` | 上传并预览（写批次与逐行结果，不写账户与成员） |
| `POST /api/member_batch/imports/:id/confirm` | `members:edit` | 确认导入（单事务新建账户与首位成员） |
| `GET /api/member_batch/export` | `members:view` | 导出当前筛选结果（单次上限 10000 行，超限返回业务码 400） |
| `PUT /api/member_batch/batch-edit` | `members:edit` | 批量编辑三项属性 |

复用既有 `barber_import_batches` / `barber_import_rows` 批次设施（不新建表），以新增的 `biz_type` 列区分「存量储值导入」与「客户档案导入」。导出表头与导入模板列由同一份列定义生成。

导出单次上限 10000 行（用户追加范围）：命中筛选条件的行数超过 10000 时不生成文件，返回业务码 `400` 并提示缩小筛选范围；上限值落为常量，与导入的 1000 行上限同处定义。

**非目标**（明确不做）：

- 不做按手机号更新已有档案（命中「手机号已存在」直接判跳过）。
- 不做完整手机号导出，不新增完整号权限码，不做导出二次验证。
- 不做异步/后台任务导入（无队列设施）。
- 不放开姓名 / 生日 / 成员状态 / 余额 / 积分的批量修改。
- 不暴露导入批次回滚入口与导入历史明细页（延后）。
- 不提供导出字段自定义（延后）。

## Capabilities

### New Capabilities

- `member-batch-ops`: 客户档案的批量录入（模板/导入预览/确认）、批量取数（导出脱敏）、批量维护（三项属性统一设置），以及它们与既有 `barber-import` 批次设施、`barber-account` 手机号与成员模型、`data-scope` 豁免清单的边界。

### Modified Capabilities

无。

理由：客户导入批次虽然共用 `barber-import` 的批次表，但 `barber-import` 的需求文本（模板字段为储值列、期初流水、按手机号覆盖/跳过、24 小时回滚）全部针对「存量储值导入」，本变更不修改其中任何一条。唯一的实现侧影响是既有批次列表查询加 `biz_type = 0` 过滤，使其不混入客户导入批次——这属于实现细节（既有列表本来就只承载存量导入批次），不改变任何需求的可观察语义，故不写 delta。该过滤有独立验收（见 `specs/member-batch-ops/spec.md` 的「存量储值导入批次列表不混入客户导入批次」场景）。

## Impact

**后端**（`backend/`）

- 新增：`controllers/member_batch.go`、`services/member_batch_import_service.go`、`services/member_batch_columns.go`、`services/member_batch_edit_service.go`、`services/member_batch_export_service.go`、对应 `*_test.go`
- 修改：`models/barber_import.go`（`BarberImportBatch` 加 `biz_type`；`BarberImportRow` 加 4 个成员列）、`services/barber_import_service.go`（列表加 `biz_type = 0` 过滤）、`router/router.go`（新增 `/member_batch` 分组 5 条路由）
- 不新增：表、权限码、依赖（`github.com/xuri/excelize/v2` 已在 `deps.yaml` 登记）、中间件、`internal/guard` 改动

**前端**（`frontend/`）

- 修改：`src/api/index.js`（新增 5 个 API 函数）、`src/views/barber/member/index.vue`（工具条四入口、多选列、导入对话框、批量编辑对话框）
- 不改：`src/router/index.js`（无新页面/菜单）、`src/utils/barber.js`（枚举选项已存在，直接复用）

**验证**

- 新增冒烟脚本 `backend/scripts/smoke-member-batch.sh`（模板 → 预览 → 确认 → 导出 → 批量编辑 → 403 断言，一条命令可重复执行）
- `make test`（含内部护栏）、`make lint`、`cd frontend && npm run build`

**不影响的模块**

余额、积分、流水、订单、充值、次卡、理发记录、统计报表、数据范围解析与中间件、系统管理五件套。本变更不产生任何余额/积分变动，不写任何流水。
