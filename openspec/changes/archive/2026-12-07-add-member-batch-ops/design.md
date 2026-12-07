# 设计：客户档案批量操作（导入 / 导出 / 模板 / 批量编辑）

## Context

### 现状（已核对代码，非二手结论）

**客户列表页**（`frontend/src/views/barber/member/index.vue`）

- 筛选条件：`keyword`（姓名模糊）、`phone_last_four`、`relation`、`source_channel`（第 165–172 行 `query` 对象；模板第 3–26 行）。
- 表格无多选列（`el-table` 第 35–63 行，列固定为 ID/头像/姓名/关系/手机号/账户ID/最近到店/状态/操作），右侧只有「详情」按钮。
- 工具条只有「新客登记」一个按钮（第 29–33 行），无导出/导入/批量编辑入口。
- 已有两个对话框可直接借用表单字段与枚举来源：新客登记（第 76–117 行）与新增家庭成员（第 120–141 行）。

**成员列表与编辑**（`backend/services/barber_account_service.go`）

- `MemberListFilter`（第 82–89 行）已支持 `Keyword` / `PhoneLastFour` / `AccountID` / `Relation` / `SourceChannel` / `Status`；`GetMemberList`（第 286 行起）按 `barber_members JOIN barber_accounts` 查询，手机号取 `barber_accounts.phone` 后脱敏返回。
- `CreateMember`（第 228 行起）校验姓名必填、姓名 ≤20 字、生日不晚于今天、门店配置的成员数上限（`MaxMembersPerAccount`，默认 6）。
- `UpdateMember`（第 447 行起）**不校验** `relation` / `source_channel` 的枚举范围（第 466–467、476–477 行直接写入）。这是既有事实，本变更不改它，但批量编辑必须自行校验，否则会批量放大非法值。

**手机号工具**（`backend/utils/barber_phone.go`）

- `IsMainlandPhone`（第 20 行）`^1[3-9]\d{9}$`。
- `NormalizePhone`（第 25 行）去空格、`-`、半/全角括号。
- `MaskPhone`（第 35 行）11 位及以上 `前3+****+后4`；7–10 位按长度补星（7 位时补 1 个星，否则恰好占满退化成明文）；3–6 位与 1–2 位另有兜底。**导出必须调它，不得自写截取。**

**既有存量储值导入**（`backend/services/barber_import_service.go`、`backend/controllers/barber_import.go`）

- 模板为 **CSV**（`GetImportTemplate` 第 43 行，UTF-8 BOM + 表头 + 示例行 + `#` 说明行）。
- 上传体积上限 10MB（`controllers/barber_import.go` 第 18 行常量、第 38 行判定），行数上限 `models.ImportMaxRows = 1000`（`models/barber_import.go` 第 100 行）。
- 逐行校验 `validateImportRow`（第 262 行）：`NormalizePhone` → `IsMainlandPhone` → 金额/积分。**校验失败时 `row.Phone = raw.Phone`（第 272 行）存原始串，成功时存 normalized（第 277 行）**——同批次两种表示混存。
- 文件内重复取最后一行：第 199–205 行用 `NormalizePhone` 建 `lastRowNoByPhone`，重复判定在第 237 行。这一处已经是 normalized 的，可沿用结论。
- **没有预查重**：`applyImportRow`（第 450 行）在确认阶段才 `tx.Where("phone = ?", row.Phone)` 查库，且依赖 `row.Phone` 已是 normalized。
- 确认走单事务（`ConfirmImport` 第 356 行），失败即整体回滚；批次状态机 预览/已确认/已回滚（`models/barber_import.go` 第 46–49 行）。

**路由与权限**

- 存量导入挂在 `/api/import_batches` 组（`router/router.go` 第 236–245 行），权限码 `import_batches:view/create/confirm/rollback`。
- `/api/members` 组（第 133–141 行）已有 `GET ""`、`GET /:id`、`POST ""`、`PUT /:id`、`PUT /:id/preference`、`POST /:id/consents`；权限码 `members:view` / `members:create` / `members:edit`。
- 权限码注册在 `database/database.go` 的 `【gen:permissions】` 块（第 196–267 行），`syncPermissions` 按 `code` 幂等补齐。
- `internal/guard/datascope_wiring_test.go`：每条带 `PermissionRequired("<res>:view")` 的 **GET** 路由必须在**同一行**紧跟 `middleware.DataScope("<res>")`，除非 `<res>` 在 `dataScopeExemptResources`（第 29 行起）中。**`members` 与 `accounts` 已在豁免清单**，理由为「客户档案无归属员工维度，配 self 档会让发型师看不到任何客户」。
- `internal/guard/frontend_rbac_test.go`：前端 `.vue/.js` 里出现的权限码必须在 `router.go` 出现过。

**存量的资产结构**（不可写）

`BarberAccount` 承载 `principal_balance_cents` / `gift_balance_cents` / `points_balance`（`models/barber_account.go` 第 42–46 行）；`barber-account` spec 明确「余额与积分字段 MUST NOT 提供任何直接编辑入口」。

### 本次改动落点

新增独立路由分组 `/api/member_batch`（5 条路由），新增 `controllers/member_batch.go` 与 4 个 `services/member_batch_*.go`，`models/barber_import.go` 加列，`services/barber_import_service.go` 加一条过滤条件。

## Goals / Non-Goals

**Goals**

1. 一次导入新建多个客户档案（账户 + 首位成员），且**导入前就能看到每一行为什么进不去库**。
2. 一次导出把当前筛选结果带走，手机号默认脱敏、不出完整号。
3. 一次把多行的「与户主关系 / 来源渠道 / 备注」改成同一个值，并且要么全改要么一行不改。
4. 复用已有批次设施与手机号工具，不新建表、不新增权限码、不新增依赖、不动护栏。

**Non-Goals**

1. 不按手机号更新已有档案（不做覆盖语义）。
2. 不做完整手机号导出、不加完整号权限码、不做导出二次验证。
3. 不做异步/后台任务导入（无队列设施）。
4. 不放开姓名 / 生日 / 成员状态 / 余额 / 积分的批量修改。
5. 不暴露导入批次回滚入口与导入历史明细页（延后）。
6. 不做导出字段自定义（延后）。

## Decisions

### D1 复用 `barber_import_batches` / `barber_import_rows`，加 `biz_type` 判别列

**决定**：`BarberImportBatch` 增加 `biz_type int`（`0 = 存量储值导入`（零值即存量，历史行不需要数据迁移）、`1 = 客户档案导入`）；`BarberImportRow` 增加 4 个**可空**列：`member_name`、`relation`、`source_channel`、`birthday`。既有 `title` / `remark` 列直接复用为「账户称呼」/「备注」。

**备选与否决**：

- 新建 `member_import_batches` / `member_import_rows`：四段式状态机（预览 → 确认，已确认不可重复确认）、逐行留痕、文件哈希幂等、逐行重算计数（`recountBatch`）在这套设施里已实现**并且已有 18 个测试**覆盖。复制一份等于把状态机维护两份，后续任何状态机修复要改两处，且两份会漂移。否决。
- 复用 `barber_import_batches` 但不加 `biz_type`：客户导入批次会出现在「存量储值导入批次」列表里，带着零值余额列与「回滚」按钮，属于显示层缺陷。否决。

**代价与约束**：

- 两类导入共用一个表，列语义部分重叠（`title` 在储值导入是「账户称呼」，在客户导入也是「账户称呼」，语义一致；`remark` 同理）。`principal_cents` / `gift_cents` / `points` 在客户导入行恒为 0，MUST NOT 被读取。
- 既有列表查询 MUST 加 `biz_type = 0` 过滤（`GetImportBatchList`，`services/barber_import_service.go` 第 519 行起）。这是本变更唯一触碰既有服务的地方，有独立测试与场景。
- `BarberImportRow` 的 `phone` 在客户导入路径 MUST 存 normalized（`barber-account` 的唯一索引在 `barber_accounts.phone` 上，混存 raw 会让同一号在批次里出现两种表示）。

### D2 同步实现，不做异步

**决定**：上传预览、确认导入、导出全部在同一 HTTP 请求内完成。

**理由与依据**：

- 上限已定：1000 行文本远小于 10MB（`controllers/barber_import.go` 第 16–18 行注释即此结论），excelize 解析 1000 行在百毫秒级。
- 澄清结论明确「无队列设施」；异步需要任务表 + 轮询接口 + 前端进度条 + 失败重试语义，是一整块新设施。
- 既有的存量导入（同样 1000 行、同样逐行写账户与流水）就是同步实现，且已有端到端冒烟覆盖。

**缓解**：预查重 MUST 用**一次 `IN` 查询**批量取存量手机号（不逐行 `SELECT`），确认阶段同理。1000 行的写库仍是 1000 次 INSERT，但全部在单事务内。

**重估条件**：若单店客户量导致导出超过数秒，先加导出条数上限（见开放问题 4），而不是上异步。

### D3 判定顺序固定：raw 判空 → NormalizePhone → 预查重 → 格式校验

**决定**：客户导入的逐行判定顺序 MUST 为

```
raw 判空 → NormalizePhone → 预查重（normalized 查存量账户）→ 格式校验（IsMainlandPhone）
```

查重与格式校验 MUST 共用同一个 normalized 值。

**为什么不能颠倒或并联**：

1. 若预查重直接用原始串查库，导入表里 `138 0000 0000` 这类带分隔符的合法号会**查不到**存量账户（`barber_accounts.phone` 存的是 normalized），于是被判「可导入」，确认时撞唯一索引。
2. 若先做格式校验再做预查重，则「已在库中但格式写法不标准」的行会先被报成「手机号格式错误」——原因给错了，店主会去改一个本来不需要改的号。用户已拍板「命中已存在直接判跳过并给原因，该行不再进入格式校验」。
3. 文件内重复判定 MUST 基于 normalized（第 199–205 行的既有做法已正确，新实现沿用）。若基于 raw，`13800000001` 与 `138-0000-0001` 会被判成两个号，两个都进库，第一个撞唯一索引。

**验收锚点**（能证明顺序的唯一样例）：3 行输入（已存在 / 格式非法 / 合法）→ `skipped=1`「手机号已存在」、`failed=1`「手机号格式错误」、可导入=1。若顺序颠倒，第一行会变成 failed，计数与原因都会错。

**同文件哈希的幂等口径（用户 2026-12-07 裁定，实现期发现）**

既有存量储值导入的幂等是「同 `file_hash` 直接拒，不看批次状态」（`services/barber_import_service.go` 第 178–189 行）。照抄到客户导入会产生可用性死角：用户上传→预览→想重来一次（文件没改），直接被拒「该文件已导入过」，而客户导入批次**没有回滚或删除入口**，等于没有第二次机会。因此客户导入改为按批次状态分支：

| 既有客户导入批次状态 | 行为 |
|---|---|
| 仍为预览态 | **复用**：不新建批次，直接返回既有批次的预览结果（批次 id/批次号/各计数不变，行数不翻倍） |
| 已确认 | **拒绝**：业务码 `400`「该文件已导入过」 |

为什么不是「一律拒绝」：预览态批次里没有任何账户或成员被写入，重复上传的语义就是「把同一份文件的预览再看一遍」，拒绝它不节省任何服务端成本，只增加用户操作成本（得改一个字节让哈希变）。为什么不是「预览态一律新建批次」：同一份文件反复上传会堆出多个内容完全相同的预览批次，之后无法分辨哪个是有效的那份；复用让「一份文件 = 一个预览批次」这条不变量成立。

### D4 只做新增，不做「按手机号更新」

**决定**：命中「手机号已存在」一律判跳过并给出原因，本次不提供任何覆盖/更新路径。

**理由**：

1. 更新语义与资产边界冲突：账户层承载余额/积分/等级，`barber-account` 明确禁止客户端写余额；一个「能改档案」的导入很容易被当成「能改账户」的入口。
2. 更新需要逐字段冲突策略（生日要不要覆盖？关系要不要覆盖？账户称呼呢？），用户未定义，自行假设会变成既定事实。
3. 维护已有档案已有入口：`PUT /api/members/:id`（可改姓名/关系/头像/微信/生日/渠道/备注）与本次新增的批量编辑。**注意：`PUT /api/members/:id` 是既有能力，本变更不改它；「导入能更新已有档案」是本变更的非目标，两者不可读成同一件事。**

### D5 路由放独立分组 `/api/member_batch`，不塞进 `/api/members` 静态段

**决定**：

| 方法与路径 | 权限码 |
|---|---|
| `GET /api/member_batch/template` | `members:view` |
| `POST /api/member_batch/imports` | `members:edit` |
| `POST /api/member_batch/imports/:id/confirm` | `members:edit` |
| `GET /api/member_batch/export` | `members:view` |
| `PUT /api/member_batch/batch-edit` | `members:edit` |

**备选与否决**：

- 塞进 `/api/members`（`GET /members/template`、`PUT /members/batch` 等）：`/api/members` 组已有 `GET /:id` 与 `PUT /:id`（`router.go` 第 136、138 行）。Gin 要求静态段**先于**参数路由注册（项目内已有两处注释说明这点：`roles/all`、`accounts/check-phone`），要新增 5 条静态段就意味着 5 条顺序约束，任何一条插错位置就 404 或 panic，且没有护栏能发现。否决。
- 复用 `/api/import_batches` 组：该组的权限码是 `import_batches:*`，客户导入需要 `members:*`，混挂会让「谁有导入权限」变成两个码的组合判断。否决。

**副作用（正面）**：两条带 `members:view` 的 GET 路由因 `members` 已在 `dataScopeExemptResources` 中，天然满足 `Test_DataScopeWiringOnReadRoutes`，**不需要改 `internal/guard`**。若改用 `member_batch` 作为资源名，就必须往豁免清单里加一项——那是在为一个不需要隔离的资源扩豁免面，且豁免清单的正确用法是「决策」而非「疏漏」。

### D6 批量编辑：3 字段白名单 + 单事务 + 行级失败走 200

**决定**：

- 请求体 `{ids: []uint, relation?: int, source_channel?: int, remark?: string}`。出现任何白名单外字段（`name` / `phone` / `birthday` / `status` / `balance` / `points` 等）→ `code` `400` 拒绝整批，**不采用「忽略未知字段」策略**（忽略会让店主以为改了）。
- 校验：`ids` 非空并去重；`relation ∈ 1..5`；`source_channel ∈ 1..8`；`remark` 字数 ≤500（与 `UpdateMember` 第 483 行一致）；三项全不传 → `code` `400`（空操作不发请求）。
- 执行：单事务。先在事务内一次 `IN` 查存在性；有缺失 id 则**回滚并不写任何行**，返回 `code` `200` + `data.updated_count=0` + `data.rows[{id, reason}]`。
- 枚举与长度这一类**请求级**非法 → `code` `400`（整个请求不成立，无需逐行）。

**为什么行级失败用 `code` `200` 而不是 `400`**：`utils.Fail` 的 `Data` 恒为 `nil`（`utils/response.go` 第 43–49 行），`400` 无法携带逐行原因；而用户口径要求「失败返回逐行原因」。用 `200 + updated_count + rows` 既能给出逐行原因，又不破坏响应协议、不需要为它新增 `FailWithData`。分层与导入预览一致：**请求级错误 → 4xx/5xx 业务码；行级结果 → 200 + 行明细**。

**为什么全有或全无**：部分成功会让店主无法判断「到底改没改」，而批量编辑的对象是不可见的多行。事务保证要么全改、要么一行不动。

**已知口径差异（显式不改）**：既有 `UpdateMember` 不校验 `relation` / `source_channel` 枚举。本变更**不给 `PUT /api/members/:id` 补校验**（那会改动既有能力的行为），只在批量接口自校验，避免批量放大非法值。此差异记入本文件「开放问题 7」。

### D7 导出复用 `MaskPhone`，列定义单一来源

**决定**：`services/member_batch_columns.go` 定义唯一一份 `[]MemberColumn{Key, Header, Value(row)}`，模板生成与导出生成都从它取列，且有单测断言两者列头逐字相同。

手机号列 MUST 调 `utils.MaskPhone`。理由：存量存在 7–10 位短号，`MaskPhone` 对 7 位会补 1 个星（`barber_phone.go` 第 44–48 行，注释明确说明自写截取会把短号退化成明文）。

导出 MUST NOT 含：余额、积分、微信、头像地址、账户状态、会员等级。理由见 D4（资产不进导出，避免把「导出文件」变成可对账的资产凭据）。

筛选 MUST 复用与 `GET /api/members` 相同的参数名，直接构造 `services.MemberListFilter`（不另写一套筛选逻辑，避免两处筛选条件漂移）。列表侧当前没有 `status` 筛选控件，但服务层与控制器已支持，导出一并接受（见开放问题 2）。

**导出单次上限 10000 行（用户 2026-12-07 追加拍板）**

- 常量 `ExportMaxRows = 10000` 定义在 `backend/models/barber_import.go`，与既有 `ImportMaxRows = 1000` 紧邻，同风格、单一来源，MUST NOT 写成魔法数。
- `ExportMembers` 先按筛选条件 `Count` 命中总数；`total > ExportMaxRows` 时直接返回哨兵错误 `ErrExportTooManyRows`，**不进入生成阶段**（判据用未分页的 total，而不是「写完一半发现超限」）。控制器把它映射为 `code` `400` + 固定文案「单次导出不能超过 10000 行，请缩小筛选范围」，不写 `Content-Disposition`、不返回任何文件字节。
- 恰好 10000 行 MUST 允许（上限语义是「不得超过」）。
- 备选与否决：① 不限上限——同步实现下一次导出把 10 万行读进内存再序列化，超时与内存双风险，用户已明确要求加上限；② 分页导出多文件——前端要负责合并，用户未要求，属新交互；③ 超限时截断到 10000 行——静默少数据比报错更危险（店主会以为导全了），否决。

### D8 10MB 体积判定下沉到 service

**决定**：`members:batch` 上传的 10MB 判定在 controller 与 service 各守一道：controller 用 `header.Size` 早退（避免把超大文件读进内存，与既有写法一致），service 再判 `len(data) > MaxImportFileBytes`。

**理由**：controller 层的 `header.Size` 在单测里不可构造（`services/*_test.go` 只测 service 层，无 HTTP 层测试设施）。下沉后「文件超 10MB 被拒」变成一条可在 `services` 包内重复执行的断言，而不是只能人工点。

### D9 不新增权限码

**决定**：只用 `members:view`（模板、导出）与 `members:edit`（预览、确认、批量编辑）。

**理由**：新增码要同时改 `router.go` 与 `database.go` 的 `【gen:permissions】` 块，否则 `Test_PermissionCodesRegisteredInBaseData` 报红；用户已拍板不新增码（导出不新增完整号权限码、不做二次验证）。`frontend_rbac` 护栏也会校验前端码在后端存在，复用现成码两边都稳。

### D10 生日与列语义映射

| 模板列 | 落库位置 |
|---|---|
| 账户手机号 | `barber_accounts.phone`（normalized） |
| 账户称呼 | `barber_accounts.title`（空则取成员姓名） |
| 成员姓名 | `barber_members.name` |
| 与户主关系 | `barber_members.relation`（1–5，空按 1「本人」处理——**推断，待确认**） |
| 来源渠道 | `barber_members.source_channel`（1–8，空按 0「未填」） |
| 生日 | `barber_members.birthday`（`YYYY-MM-DD`，不得晚于今天） |
| 备注 | `barber_members.remark`（≤500 字） |

## 响应码口径（HTTP 与业务码分离）

| 情形 | HTTP 状态码 | 响应体 `code` |
|---|---|---|
| 模板下载成功 | 200 | 无 `code`（文件流，协议既有例外） |
| 预览成功（含行级失败/跳过） | 200 | 200 |
| 文件行数 > 1000 | 200 | 400 |
| 文件体积 > 10MB | 200 | 400 |
| 非 Excel/CSV | 200 | 400 |
| 同文件哈希且既有批次已确认 | 200 | 400 |
| 同文件哈希且既有批次为预览态 | 200 | 200（返回既有预览） |
| 确认成功 | 200 | 200 |
| 批次不存在 | 200 | 404 |
| 已确认批次重复确认 | 200 | 400 |
| 导出成功（命中 ≤ 10000 行） | 200 | 无 `code`（文件流） |
| 导出命中行数 > 10000 | 200 | 400 |
| 批量编辑成功 | 200 | 200 |
| 批量编辑请求级参数非法（空 ids / 枚举非法 / 备注超长 / 禁用字段） | 200 | 400 |
| 批量编辑行级失败（含不存在成员） | 200 | 200（`updated_count=0` + 逐行原因） |
| 缺少 `members:view` / `members:edit` | 403 | 403 |

统一走 `utils.Success` / `utils.Fail` / `utils.Success` 系列；403 由 `middleware.PermissionRequired` 统一经 `utils.Forbidden` 产出（HTTP 403 + `code` 403）。

## 与既有规格的边界

| 既有能力 | 边界 |
|---|---|
| `barber-import`（存量储值导入） | 共用批次表但**不共用需求**：模板字段、期初余额流水、按手机号覆盖/跳过、24 小时回滚全部仍只作用于 `biz_type = 0`。本变更不产生任何余额、积分或流水。唯一实现侧影响是既有批次列表加 `biz_type = 0` 过滤，有独立场景与测试。 |
| `barber-account`（账户-成员模型） | 沿用「手机号唯一标识账户」「成员归属唯一账户」「余额与积分不可由客户端写入」「手机号默认脱敏」「来源渠道 / 与户主关系枚举取值」。本变更新增成员时不重新定义任何模式；成员数上限（默认 6）在本路径**不可达**（每个导入行都是新账户的第一个成员），见开放问题 6。 |
| `data-scope` | 客户档案已豁免行级范围，批量接口**不挂** `DataScope`，不改 `dataScopeExemptResources`。 |
| `frontend-rbac` / `frontend-guardrails` | 只复用 `members:view` / `members:edit`，不新增权限码；四个入口按钮用 `appStore.hasPermission` 控制。 |
| `dependency-registry` | 不新增依赖（excelize 已在 `deps.yaml`）；`make test` 的依赖护栏不受影响。 |

## 不要动的文件与模块

| 禁止改动 | 原因 |
|---|---|
| `backend/internal/guard/**` | 护栏是约束而非可调项。本设计刻意让新路由落在 `members` 资源名下以**不需要**改豁免清单；若实现时发现「必须改护栏才能过」，说明方案已偏离，应回头改方案。 |
| `backend/database/database.go`（整个文件，含 `【gen:permissions】` 与 `AutoMigrate`） | 不新增权限码、不新增表。`BarberImportBatch` / `BarberImportRow` 已在 `AutoMigrate` 列表内，加列由 GORM 自动迁移覆盖。 |
| `backend/utils/barber_phone.go` | 手机号规则唯一来源，只调用不改写。要改必须先论证（例如脱敏档位不足）。 |
| `backend/middleware/**` | 不新增中间件、不改鉴权/数据范围/日志中间件。 |
| `backend/services/barber_account_service.go` 的 `CreateMember` / `UpdateMember` | 既有能力，本变更不改其校验与行为；批量编辑自校验，不复用它的写入路径到「会放大非法值」的程度。 |
| `backend/services/barber_recharge_service.go`、`barber_points_service.go`、`barber_order_service.go`、`barber_balance*`、`barber_payment*` | 资产与交易模块。本变更 MUST NOT 产生余额/积分变动，MUST NOT 写流水。 |
| `backend/services/barber_import_service.go` 除「列表加 `biz_type = 0` 过滤」外的任何逻辑 | 存量导入的模板、解析、确认、回滚语义不动；`validateImportRow` / `applyImportRow` 保持原样（客户导入走自己的新函数）。 |
| `backend/_example/**` | 黄金路径范例，只读。 |
| `frontend/src/views/system/**` | 历史五件套，不是范例，不参照也不改动。 |
| `frontend/src/router/index.js` | 无新页面/菜单（批量操作是列表页内弹窗与按钮）。 |
| `openspec/specs/**`、`openspec/changes/archive/**` | 主规格由归档器合并；已归档变更不改。 |
| `mobile/`、`miniapp/` | 本次只做 PC 管理端。 |
| `deps.yaml` | 无新依赖。 |
| `backend/scripts/smoke.sh`、`backend/scripts/smoke-barber.sh` | 既有冒烟不动；新增 `smoke-member-batch.sh`。 |

## Risks / Trade-offs

| 风险 | 影响 | 缓解 |
|---|---|---|
| 两类导入共用一个行表，`principal_cents` / `gift_cents` / `points` 在客户导入行恒为 0 | 若有人误把客户导入批次按储值口径读，会看到「0 元」 | `biz_type` 判别 + 客户导入路径不读这三列 + 既有列表过滤 `biz_type = 0`，有测试断言 |
| 修改既有 `GetImportBatchList` 是行为改动 | 存量导入历史页可能出现回归 | 只加一个 `biz_type = 0` 条件（历史行零值即 0，天然匹配），并有独立单测与场景 |
| 1000 行同步确认耗时随行数线性上升 | 请求超时（默认服务端无显式超时配置，网关层可能 60s） | 预查重与存在性校验各用一次 `IN` 查询；实测基线写入 design 验证任务；重估路径为加导出/导入条数上限而非异步 |
| xlsx 的生日单元格被 Excel 存为日期序列号（如 `45000`） | 生日解析失败，行被判失败 | 列说明行写明 `YYYY-MM-DD`；解析同时接受日期序列号换算与文本（**推断，待确认**，见开放问题 5） |
| 自写脱敏把 7–10 位短号退化成明文 | 隐私泄露（存量确有短号） | MUST 调 `utils.MaskPhone`；单测覆盖 7 / 10 / 11 位 |
| 既有 `PUT /members/:id` 不校验枚举，批量接口自校验 | 两条写入路径口径不一致 | 显式记录（开放问题 7），本变更只在批量侧收紧；不改既有能力 |
| 前端没有测试框架 | 四个入口、导入三段式、批量编辑对话框无法自动化 | 三条前端场景全部标 `人工确认` 并写明具体动作；接口层由后端单测 + 冒烟脚本兜住 |
| 大店客户量大时导出耗时 | 单次导出可能数十秒 | 已由 10000 行上限 + `code` 400「请缩小筛选范围」封顶（用户 2026-12-07 拍板）；重估条件改为：若 10000 行导出实测仍超过网关超时，再评估上限下调或分页导出，而不是上异步 |

## 开放问题

1. **【推断，待确认】模板为 `.xlsx`，而非既有存量导入的 CSV**。理由：生日列在 CSV 里会被 Excel 自动转成日期序列号（用户原话已指出这一点）。若用户坚持 CSV，需改列定义与生日解析口径。
2. **【推断，待确认】导出跟随当前列表筛选条件**。列表页现有筛选为 `keyword` / `phone_last_four` / `relation` / `source_channel`，服务层另有 `status`。导出接口一并接受 `status`（与列表接口一致），但列表页当前不展示 `status` 控件。
3. **【推断，待确认】导入列清单与必填项**：账户手机号、账户称呼、成员姓名、与户主关系、来源渠道、生日、备注；必填为「账户手机号」与「成员姓名」。需出一版模板草样给用户过目后再定稿。
4. ~~**导出单次行数上限未定**~~ **已关闭：用户 2026-12-07 拍板为 10000 行上限**（超过返回 `code` `400`「单次导出不能超过 10000 行，请缩小筛选范围」，恰好 10000 行允许；常量 `ExportMaxRows` 与 `ImportMaxRows` 同处定义，见 D7）。
5. **生日列的 xlsx 日期类型解析口径未定**：是按 excelize 的 1900 纪元把序列号换算成日期，还是只接受 `YYYY-MM-DD` 文本、序列号一律判失败（错误原因更明确但用户体验差）。
6. **单账户成员数上限（默认 6）在本路径不可达**：因「只新增 + 预查重先行」，每个导入行都是新账户的第一个成员，永远不会触达上限。澄清阶段把它列为假设，本设计**确认其为不可达假设，不在本变更实现**（不加无意义的校验分支）；若后续放开「导入到已有账户」再启用。
7. **既有 `PUT /api/members/:id` 不校验 `relation` / `source_channel` 枚举**，与批量编辑自校验形成口径差异。本变更显式不改既有接口，是否需要给既有接口补校验由用户另行决定。
8. **导入批次回滚入口与导入历史明细页是否暴露在客户列表页**：本变更默认**不暴露**（延后项）。因此客户导入批次在本变更内没有 UI 可查，逐行结果只在预览响应里可见；若需要可查历史，需另开变更。
9. **体量说明：任务数 27 条，超 L 档上限 24 条 3 条**。超出部分全部来自用户闸门通过后追加的范围（4.3 实现 + 4.4 边界单测，导出 10000 行上限），另有 1 条来自实现期发现的幂等死角修复（3.4，预览态复用 / 已确认拒绝）。均不属定档失误，也未靠拆细既有任务充数——原 24 条维持首次定档不变。若必须严格回到 24 条，可将 4.3/4.4 并入 4.1/4.2、3.4 并入 2.2，代价是这三条独立验收点在任务层不再单独可见。
10. **10001 行超限的端到端 HTTP 断言未纳入冒烟**：`smoke-member-batch.sh` 是纯 HTTP 黑盒脚本，构造 10001 个客户需上千次写请求，会让冒烟变慢且脆弱。因此该场景的可判定证据落在 service 单测（`Test_MemberBatchExport_RejectsOverMaxRows`，断言哨兵错误与文案），controller 到 `code` `400` 的映射是单点三行代码（`errors.Is` → `utils.Fail`），由 6.1 任务的评审与既有 `Fail` 协议一致性兜住。若后续需要端到端证据，应新增一个造数入口（`cmd/seed-*`）再补冒烟段。
11. **客户档案导入批次暂无回滚或删除入口，复用预览是当前替代路径**：本变更不暴露批次回滚与历史明细（开放问题 8），因此「上传→预览→想重来」只能靠「预览态复用同一批次」这条幂等分支兜住（见 D3）；一旦该批次已被确认，同一文件无法再预览。若后续开放「导入批次回滚/删除」，应重新评估这条分支是否仍需保留。
