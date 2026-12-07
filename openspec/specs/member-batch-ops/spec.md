# member-batch-ops Specification

## Purpose

TBD - created by archiving change add-member-batch-ops. Update Purpose after archive.

## Requirements

### Requirement: 导入模板与导出表头同源

系统 MUST 提供客户档案导入模板下载。模板 MUST 为 `.xlsx`，MUST 含表头、一行示例数据与以 `#` 开头的字段说明行。

模板列 MUST 恰好为下列 7 列，顺序即列顺序：账户手机号、账户称呼、成员姓名、与户主关系、来源渠道、生日、备注。

导出列 MUST 与模板列完全一致，且两处 MUST 由同一份列定义生成，MUST NOT 各自维护一份。

导入行的必填项 MUST 为「账户手机号」与「成员姓名」；其余列可留空。生日 MUST 接受 `YYYY-MM-DD` 文本。

模板下载属于文件流响应，是「所有接口返回 `{code, message, data}`」的既有例外（与 `GET /api/import_batches/template` 一致），MUST 直接返回文件内容与 `Content-Disposition`。

#### Scenario: 下载模板成功

- **WHEN** 店主调用 `GET /api/member_batch/template`
- **THEN** 返回 HTTP `200` 与 xlsx 文件流，文件首行为 7 列表头，含 1 行示例数据，含至少 1 行以 `#` 开头的字段说明

#### Scenario: 导出表头与模板列一致

- **WHEN** 取模板列定义与导出列定义比对
- **THEN** 两者的列数量、顺序与文案 MUST 完全一致（同一份列定义生成，MUST NOT 出现两份不同文案）

#### Scenario: 非授权角色下载模板被拒

- **WHEN** 不带 `members:view` 权限码的账号调用 `GET /api/member_batch/template`
- **THEN** 返回 HTTP 状态码 `403` 且响应体 `code` 为 `403`，MUST NOT 返回模板文件

### Requirement: 上传预览逐行判定（仅新增 + 预查重先行）

系统 MUST 在写入前提供预览，预览 MUST 返回逐行结果与成功 / 失败 / 跳过计数。

预览响应结构 MUST 沿用既有导入预览的形状（`services.ImportPreview`）：`data.batch` 含 `batch_no`、`total_rows`、`success_rows`（可导入行数）、`failed_rows`、`skipped_rows`；`data.rows` 为逐行数组，每行含 `row_no`、`phone`、`result`（0 待处理 / 1 成功 / 2 失败 / 3 跳过）、`error_msg`。前端 MUST 直接展示 `error_msg`，MUST NOT 自行改写原因文案。

逐行判定顺序 MUST 固定为：**raw 判空 → `utils.NormalizePhone` → 预查重（按 normalized 手机号查存量账户）→ 格式校验（`utils.IsMainlandPhone`）**。查重与格式校验 MUST 共用同一个 normalized 值；MUST NOT 用原始串查库。

本导入 MUST 只做新增：命中「手机号已存在」的行 MUST 判为跳过并给出原因「手机号已存在」，该行 MUST NOT 再进入格式校验。

文件内同一 normalized 手机号重复出现时 MUST 只采用最后一行，早期行 MUST 判为跳过并给出原因「手机号在文件内重复，采用最后一行」。

逐行结果落库时 `phone` MUST 为 normalized 值，MUST NOT 保留分隔符或首尾空格。

预览 MUST NOT 新建账户、MUST NOT 新建成员。

同一文件哈希的幂等 MUST 按既有客户档案导入批次的状态分支：既有批次仍为预览态时 MUST 复用该批次（不新建批次，直接返回既有预览结果，批次 id 与各项计数不变）；既有批次已确认时 MUST 拒绝，返回 HTTP `200` 与响应体 `code` `400`，message 为「该文件已导入过」。MUST NOT 采用「同哈希一律拒绝」——客户档案导入批次没有回滚或删除入口，一律拒绝会让「预览后想重来一次」的用户失去第二次机会。

行级失败 MUST NOT 导致接口返回 `400` 拒绝整批——请求级错误（文件格式、体积、行数）才返回 `400`。

#### Scenario: 预查重先于格式校验

- **WHEN** 上传一个 3 行文件：第 1 行手机号为库中已存在的 `13800000000`，第 2 行手机号为格式非法的 `1234567890`，第 3 行手机号为合法且库中不存在的 `13900000001`
- **THEN** 返回 HTTP `200` 与响应体 `code` `200`；跳过计数为 `1` 且第 1 行原因为「手机号已存在」；失败计数为 `1` 且第 2 行原因为「手机号格式错误」；可导入行数为 `1`（第 3 行），MUST NOT 因第 2 行格式非法而拒绝整个请求

#### Scenario: 带分隔符的合法号命中存量账户

- **WHEN** 库中已有账户 `13800000000`，导入行手机号写作 `138 0000 0000`
- **THEN** 该行 MUST 判为跳过，原因为「手机号已存在」（证明预查重用 normalized 值查库，而非原始串）

#### Scenario: 文件内重复号按 normalized 判重取最后一行

- **WHEN** 文件第 1 行手机号为 `13800000001`、第 4 行手机号为 `138-0000-0001`，该号库中不存在
- **THEN** 第 1 行 MUST 判为跳过，原因为「手机号在文件内重复，采用最后一行」；第 4 行 MUST 为可导入；可导入行数 MUST 为 `1`（MUST NOT 判成两个号都进库）

#### Scenario: 行结果按 normalized 手机号落库

- **WHEN** 文件行为 `138 0000 0002` 且校验通过
- **THEN** 该批次行记录的 `phone` MUST 为 `13800000002`，MUST NOT 保留空格

#### Scenario: 预览不写入任何账户与成员

- **WHEN** 预览返回
- **THEN** `barber_accounts` 与 `barber_members` 的行数 MUST 与预览前完全一致，MUST NOT 新建任何账户或成员

#### Scenario: 单次超过 1000 行被拒

- **WHEN** 上传含 1001 行数据的文件
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「单次导入不能超过 1000 行」

#### Scenario: 文件超过 10MB 被拒

- **WHEN** 上传体积为 10MB + 1 字节的文件
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「上传文件过大（上限 10MB）」

#### Scenario: 非 Excel/CSV 文件被拒

- **WHEN** 上传后缀为 `.txt` 的文件
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「仅支持 Excel 或 CSV 文件」

#### Scenario: 行级格式失败不构成请求级 400

- **WHEN** 文件中某行手机号为 10 位纯数字 `1234567890` 且库中不存在
- **THEN** 导入预览 MUST 返回 HTTP `200` 与响应体 `code` `200`，该行 MUST 判为失败并给出「手机号格式错误」；MUST NOT 像登记接口 `POST /api/accounts` 那样返回 `code` `400` 拒绝整个请求（两个界面的响应面不同是正确语义：登记是单条请求级校验，导入是逐行判定）

#### Scenario: 同文件哈希按批次状态幂等处理

- **WHEN** 上传与某个客户档案导入批次（`biz_type` 为客户档案导入）文件哈希相同的文件
- **THEN** MUST 按该既有批次的状态分支：既有批次仍为预览态时 MUST NOT 新建批次，MUST 直接返回该批次的预览结果（批次号与批次 id 不变、`total_rows` 与各计数不翻倍、逐行结果与上次一致）；既有批次已确认时 MUST 返回 HTTP `200` 与响应体 `code` `400`，message 为「该文件已导入过」，MUST NOT 新建批次、MUST NOT 写入任何账户或成员

### Requirement: 确认导入批量新建账户与首位成员

确认导入 MUST 在单个数据库事务内执行，只处理预览中判为可导入的行。

每个可导入行 MUST 新建 1 个账户与 1 个首位成员，并把导入列写入：成员姓名、与户主关系、来源渠道、生日、备注；成员首次到店时间 MUST 为创建时间。

账户称呼留空时 MUST 取该成员姓名；账户 `phone` MUST 为 normalized 值。

确认阶段 MUST 再按 normalized 手机号查重一次（覆盖「预览后、确认前该号被其他入口登记」的情形）：命中时 MUST 把该行判为失败并给出原因「手机号已存在」，同时 MUST 继续处理同批其他可导入行，MUST NOT 因此让整批回滚。

失败行与跳过行 MUST NOT 新建任何账户或成员。

批次「已确认」后 MUST NOT 再次确认。

#### Scenario: 确认后新建账户与成员并落库七列

- **WHEN** 确认一个含 2 个可导入行的批次
- **THEN** 返回响应体 `code` `200`；库中 MUST 新增 2 个账户（`phone` 为 normalized 值）与各自 1 个首位成员；成员的 `relation`、`source_channel`、`birthday`、`remark` MUST 与文件内容一致；批次状态 MUST 为已确认

#### Scenario: 账户称呼为空默认取成员姓名

- **WHEN** 某可导入行的账户称呼留空、成员姓名为「王姐」
- **THEN** 新建账户的 `title` MUST 为「王姐」

#### Scenario: 确认时手机号已被占用则该行失败其余成功

- **WHEN** 预览后、确认前，同一手机号被其他入口登记，店主随后确认该批次
- **THEN** 该行 MUST 判为失败并给出原因「手机号已存在」；同批其余可导入行 MUST 正常写入账户与成员；批次状态 MUST 为已确认

#### Scenario: 失败行与跳过行不写入

- **WHEN** 确认一个同时含失败行与跳过行的批次
- **THEN** 失败行与跳过行 MUST NOT 新建账户、MUST NOT 新建成员

#### Scenario: 确认不存在的批次

- **WHEN** 对不存在的批次号执行确认导入
- **THEN** 返回 HTTP `200` 与响应体 `code` `404`，message 为「导入批次不存在」

#### Scenario: 已确认批次不可重复确认

- **WHEN** 对状态为已确认的批次再次执行确认导入
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「该批次已确认导入」，MUST NOT 新建任何账户或成员

#### Scenario: 缺少写权限时写入类接口被拒

- **WHEN** 只持有 `members:view` 的账号调用上传预览、确认导入或批量编辑
- **THEN** 三个接口均返回 HTTP 状态码 `403` 且响应体 `code` 为 `403`，MUST NOT 产生批次记录、MUST NOT 修改任何成员

### Requirement: 导出当前筛选结果为 Excel 且手机号默认脱敏

导出 MUST 按当前列表筛选条件返回 `.xlsx`，筛选条件 MUST 与 `GET /api/members` 一致：`keyword`、`phone_last_four`、`relation`、`source_channel`、`status`。

导出列 MUST 与导入模板列完全一致；MUST NOT 输出余额、积分、微信、头像等字段；MUST NOT 提供完整手机号导出。

手机号 MUST 一律调用 `utils.MaskPhone` 脱敏，MUST NOT 自行截取前 3 位与后 4 位（存量存在 7–10 位短号，自写截取会把短号退化成明文）。

导出 MUST NOT 要求二次验证，MUST NOT 新增权限码；权限码 MUST 为 `members:view`。

导出 MUST 设置单次行数上限 10000 行。命中筛选条件的行数（未分页的命中总数）超过 10000 时 MUST NOT 生成文件，MUST 返回 HTTP `200` 与响应体 `code` `400`，message 固定为「单次导出不能超过 10000 行，请缩小筛选范围」。

上限值 MUST 以常量定义（与导入的 `ImportMaxRows = 1000` 同处），MUST NOT 散落成魔法数。判据 MUST 用未分页的命中总数，MUST NOT 用已写出的行数（避免先生成一半再报错）。

导出属于文件流响应，是响应协议的既有例外。

#### Scenario: 导出成功且表头与模板一致

- **WHEN** 店主调用 `GET /api/member_batch/export`
- **THEN** 返回 HTTP `200` 与 xlsx 文件流，首行 7 个表头的文案与顺序 MUST 与导入模板完全一致

#### Scenario: 手机号一律脱敏

- **WHEN** 导出结果包含 11 位号码 `13800000000` 与 7 位短号 `1234567`
- **THEN** 手机号列 MUST 分别为 `138****0000` 与 `123*4567`（短号按长度分档补星），MUST NOT 出现完整号码原文

#### Scenario: 导出跟随当前筛选条件

- **WHEN** 以 `relation=2&source_channel=3` 调用导出
- **THEN** 导出的每一行 MUST 同时满足该关系与该渠道，导出行数 MUST 等于同条件下列表接口返回的 `total`

#### Scenario: 导出超过 10000 行被拒

- **WHEN** 命中筛选条件的客户为 10001 行，调用导出
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「单次导出不能超过 10000 行，请缩小筛选范围」；`data` MUST 为 `null`，MUST NOT 生成或返回任何文件内容

#### Scenario: 恰好 10000 行正常导出

- **WHEN** 命中筛选条件的客户恰好 10000 行，调用导出
- **THEN** 返回 HTTP `200` 与 xlsx 文件流，数据行数（不含表头）MUST 为 10000（上限为「不得超过」，恰好等于上限 MUST 允许）

#### Scenario: 无查看权限时导出被拒

- **WHEN** 不带 `members:view` 权限码的账号调用导出
- **THEN** 返回 HTTP 状态码 `403` 且响应体 `code` 为 `403`，MUST NOT 返回任何文件内容

### Requirement: 批量编辑仅限三项属性且全有或全无

系统 MUST 支持对选中的多个成员整批统一设置「与户主关系」「来源渠道」「备注」中的一项或多项为同一个值。

请求体 MUST 只接受 `ids` 与这三个字段。出现姓名、手机号、生日、成员状态、余额、积分等字段时 MUST 返回 HTTP `200` 与响应体 `code` `400` 拒绝整批，MUST NOT 忽略后照常执行。

执行 MUST 为单事务：任一选中成员不存在或任一字段取值非法时 MUST NOT 修改任何行（全有或全无），并在 `data.rows` 中给出逐行原因。

三项取值的枚举 MUST 与既有定义一致：与户主关系为 1–5（本人 / 配偶 / 子女 / 父母 / 其他）；来源渠道可设置为 1–8（自然到店 / 老客推荐 / 美团 / 大众点评 / 抖音 / 小红书 / 微信 / 其他），`0` 表示「未填」、仅用于把该列清空回未填状态，MUST NOT 被当作一个新的渠道枚举值。批量编辑的枚举校验范围因此为：`relation ∈ 1..5`、`source_channel ∈ 0..8`。

备注长度 MUST ≤ 500 字（与 `PUT /api/members/:id` 一致）。

`ids` MUST 非空，重复 id MUST 去重后执行。

行级失败（选中行含不存在成员）MUST 以 `code` `200` + `updated_count=0` + 逐行原因返回，MUST NOT 用 `code` `400` 表达（`400` 专用于请求级参数错误）。

#### Scenario: 三项统一设置成功

- **WHEN** 选中 3 个成员，提交「与户主关系=2、来源渠道=3、备注=老客」
- **THEN** 返回 HTTP `200` 与响应体 `code` `200`，`data.updated_count` 为 `3`；三个成员的这三列 MUST 均为提交值

#### Scenario: 请求体含禁用字段被拒

- **WHEN** 请求体携带 `name`、`birthday` 或 `status` 任一字段
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 指明该字段不允许批量修改，MUST NOT 修改任何行

#### Scenario: 选中行含不存在成员时整批不生效

- **WHEN** `ids` 中含 1 个不存在的成员 id 与 2 个存在的成员 id
- **THEN** 返回 HTTP `200` 与响应体 `code` `200`，`data.updated_count` 为 `0`，`data.rows` 含该 id 的原因「成员不存在」；其余 2 个成员 MUST NOT 被修改

#### Scenario: 枚举值非法被拒

- **WHEN** 提交 `relation=9` 或 `source_channel=9`
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，MUST NOT 修改任何行

#### Scenario: 备注超长被拒

- **WHEN** 提交 501 字备注
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「备注不能超过 500 字」

#### Scenario: 未选中任何成员被拒

- **WHEN** 提交空 `ids` 数组
- **THEN** 返回 HTTP `200` 与响应体 `code` `400`，message 为「请选择要修改的成员」

### Requirement: 与既有能力的边界

客户档案导入 MUST 复用既有 `barber_import_batches` / `barber_import_rows` 批次设施，MUST 以 `biz_type` 列与「存量储值导入」批次区分；新增的成员列 MUST 可空，存量记录的行为 MUST NOT 改变。

存量储值导入批次列表 MUST NOT 出现客户档案导入批次。

批量接口 MUST NOT 挂行级数据范围（`members` 已在 `internal/guard` 的豁免清单中）；MUST NOT 新增权限码，只复用 `members:view` 与 `members:edit`。

批量接口 MUST NOT 接受余额、积分、姓名、生日、成员状态的写入；本变更 MUST NOT 产生任何余额或积分变动，MUST NOT 写任何流水。

#### Scenario: 存量储值导入批次列表不混入客户导入批次

- **WHEN** 库中同时存在 1 个存量储值导入批次与 1 个客户档案导入批次，调用既有导入批次列表
- **THEN** 返回列表 MUST 只含存量储值导入批次，MUST NOT 出现客户档案导入批次

#### Scenario: 批量接口未挂数据范围且护栏全绿

- **WHEN** 执行 `internal/guard` 的 `Test_DataScopeWiringOnReadRoutes`
- **THEN** 测试 MUST 通过（不带 `DataScope` 的 `members:view` GET 路由因 `members` 已登记为豁免资源而合法，MUST NOT 为此改动豁免清单）

#### Scenario: 前端用到的权限码后端已注册

- **WHEN** 执行 `internal/guard` 的 `Test_FrontendPermissionCodesRegisteredInBackend`
- **THEN** 测试 MUST 通过（前端只使用 `members:view` 与 `members:edit`，两者均已在 `router/router.go` 接线并在 `database.go` 的 `【gen:permissions】` 块注册）

### Requirement: 客户列表页四个批量入口

客户列表页 MUST 提供「下载模板」「导入」「导出」「批量编辑」四个入口，并按权限码控制可见性：模板与导出依赖 `members:view`，导入与批量编辑依赖 `members:edit`。

表格 MUST 提供多选列，批量编辑 MUST 基于勾选行执行。

导入 MUST 走「上传 → 预览 → 确认」三段：预览 MUST 展示成功 / 失败 / 跳过计数与逐行原因，只有点击确认后才写入，成功后 MUST 刷新列表。

批量编辑 MUST 在失败时展示逐行原因，MUST NOT 提示成功；成功时 MUST 提示实际更新行数并刷新列表。

#### Scenario: 四个入口按权限显示

- **WHEN** 以持有 `members:view` 与 `members:edit` 的店主账号打开客户列表页
- **THEN** 四个入口全部可见；换成一个只持有 `members:view` 的账号时，「导入」与「批量编辑」MUST 隐藏，「下载模板」与「导出」MUST 仍可见

#### Scenario: 导入三段式给出逐行原因

- **WHEN** 在导入对话框选择一个含已存在号与格式非法号的文件并上传
- **THEN** 弹窗 MUST 展示成功 / 失败 / 跳过计数与逐行原因（含「手机号已存在」与「手机号格式错误」）；点击确认前库中 MUST NOT 新增账户；确认成功后列表 MUST 刷新

#### Scenario: 批量编辑展示逐行失败

- **WHEN** 勾选若干行后提交批量编辑，其中含一个已被删除的成员
- **THEN** 前端 MUST 展示该行的失败原因且 MUST NOT 提示成功，列表 MUST 保持原值
