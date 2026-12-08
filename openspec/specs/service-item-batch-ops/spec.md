# service-item-batch-ops Specification

## Purpose

TBD - created by archiving change add-service-item-batch-ops. Update Purpose after archive.

## Requirements

### Requirement: 系统默认项目种子按名幂等写入

系统 MUST 在数据库初始化（迁移之后、对外提供服务之前）写入 14 项系统默认服务项目，定义如下表，顺序即默认排序值：

| 名称 | 分类 | 价格（分） | 时长（分钟） |
|---|---|---|---|
| 男士精剪 | 剪发 | 6800 | 45 |
| 女士剪发 | 剪发 | 9800 | 60 |
| 儿童剪发 | 剪发 | 4800 | 30 |
| 刘海修剪 | 剪发 | 2800 | 15 |
| 数码烫 | 烫染 | 59800 | 180 |
| 气垫烫 | 烫染 | 69800 | 180 |
| 全染 | 烫染 | 39800 | 120 |
| 挑染 | 烫染 | 49800 | 150 |
| 深层护理 | 护理 | 26800 | 60 |
| 头皮养护 | 护理 | 19800 | 45 |
| 蛋白矫正 | 护理 | 88800 | 180 |
| 洗吹造型 | 造型 | 3800 | 30 |
| 盘发造型 | 造型 | 16800 | 60 |
| 修眉 | 造型 | 2800 | 15 |

这 14 项 MUST 由**单一来源**定义；`seed-demo` 的 `itemDefs` MUST 引用同一份定义，MUST NOT 另存一份清单。

种子写入 MUST 按 `name` 精确匹配（去空格后比较）：库中不存在同名项目时 MUST 新建，字段取上表值、`status = 1`（上架）、`sort` 取序号；已存在同名项目时 MUST **整行跳过**。

种子 MUST NOT 覆盖任何已存在项目的 `name`、`category`、`price_cents`、`duration_minutes`、`status`、`sort`；MUST NOT 新建重复行；MUST NOT 改写历史订单明细。

**删除视为缺失（已裁定）**：店长删除某默认项目后，该项在库中不再存在；下次初始化 MUST 按上表原值重建它（名称 / 分类 / 价格分 / 分钟 / `status = 1` / 默认 `sort`）。「不覆盖店长改过的」只约束仍存在的行，与「系统默认项目始终可用」不矛盾。

系统初始化 MUST 可重复执行且结果幂等：连续重启后默认项目行数 MUST 保持为「种子创建的行 + 店长自建的行」，MUST NOT 因重启增加。

#### Scenario: 首次初始化写入 14 项默认项目

- **WHEN** 对一个空库执行数据库初始化（服务项目表为空）
- **THEN** 服务项目表 MUST 恰好新增 14 行，逐行的名称 / 分类 / 价格分 / 分钟 / 状态 / 排序 MUST 与上表一致，且全部为上架状态

#### Scenario: 重启不重复写入

- **WHEN** 首次初始化后再次对同一库执行初始化
- **THEN** 服务项目表行数 MUST 不变，MUST NOT 新增任何行，MUST NOT 报错

#### Scenario: 不覆盖店长改过的价格与状态

- **WHEN** 店长把「男士精剪」价格改为 7500 分并下架（`status = 0`），随后重启服务
- **THEN** 「男士精剪」的 `price_cents` MUST 仍为 7500、`status` MUST 仍为 0；其余 13 项也 MUST 保持店长改动后的值，MUST NOT 被种子复位

#### Scenario: 店长删除默认项后重启按原值重建

- **WHEN** 店长删除默认项目「修眉」（未被订单 / 次卡引用，故允许删除），随后重启服务执行初始化
- **THEN** 「修眉」MUST 重新出现，名称 / 分类 / 价格分 / 分钟 / 状态 / 排序 MUST 与上表原值一致（`造型` / `2800` 分 / `15` 分钟 / 上架）；服务项目表行数恢复为删除前的数量，MUST NOT 保留删除态

#### Scenario: seed-demo 与系统种子共用同一份定义

- **WHEN** 比对系统种子清单与 `cmd/seed-demo` 使用的项目清单
- **THEN** 两者 MUST 来自同一份定义（14 项的名称 / 分类 / 价格分 / 分钟完全一致），MUST NOT 出现两份各自维护的清单

### Requirement: 导入模板与导出表头同源

系统 MUST 提供服务项目导入模板下载。模板 MUST 为 `.xlsx`，MUST 含表头、一行示例数据与至少一行以 `#` 开头的字段说明行。

模板列 MUST 恰好为下列 6 列，顺序即列顺序：项目名称、分类、价格(元)、时长（分钟）、状态、排序。表头文字 MUST 逐字为「价格(元)」（半角括号）。必填列 MUST 为「项目名称」与「价格(元)」，其余列可留空。

「价格(元)」是**展示与录入单位**：店长填元，后端 MUST 按 ×100 换算为整数分后写入 `barber_service_items.price_cents`，与 `models.BarberServiceItem.PriceCents` 及 `seed-demo` 的 `itemDefs.Price`（分）口径一致。例如 `68.00` 元 MUST 落库为 `6800` 分，`68.05` 元 MUST 落库为 `6805` 分。MUST NOT 把模板里的数字直接当分写入。

导出列 MUST 与模板列完全一致，且两处 MUST 由同一份列定义生成，MUST NOT 各自维护一份。

模板下载属于文件流响应，是「所有接口返回 `{code, message, data}`」的既有例外，MUST 直接返回文件内容与 `Content-Disposition`。

#### Scenario: 下载模板成功且导出表头同源

- **WHEN** 店长调用 `GET /api/service_item_batch/template`
- **THEN** 返回 HTTP `200` 与 xlsx 文件流，首行 MUST 为上述 6 列表头，含 1 行示例数据，含至少 1 行以 `#` 开头的说明
- **WHEN** 取模板列定义与导出列定义比对
- **THEN** 两者列数量、顺序与文案 MUST 完全一致（同一份列定义生成，MUST NOT 出现两份不同文案）

#### Scenario: 无查看权限时模板与导出被拒

- **WHEN** 不带 `service_items:view` 权限码的账号调用模板下载或导出
- **THEN** 两个接口均返回 HTTP 状态码 `403` 且业务码 `403`，MUST NOT 返回任何文件内容

### Requirement: 上传预览逐行判定且行级失败不阻断

系统 MUST 在写入前提供预览，预览 MUST 返回逐行结果与成功 / 失败 / 跳过计数。预览响应 MUST 复用既有导入预览形状：`data.batch` 含 `batch_no`、`total_rows`、`success_rows`、`failed_rows`、`skipped_rows`；`data.rows` 每行含 `row_no`、`result`、`error_msg` 与项目名称。前端 MUST 直接展示 `error_msg`，MUST NOT 自行改写原因文案。

逐行校验 MUST 满足：项目名称去空格后非空且 ≤50 字；「价格(元)」列 MUST ≥0 且最多两位小数，后端 MUST 以十进制字符串按 **×100** 精确换算成整数分入库，MUST NOT 用浮点乘法；分类为自由文本（≤20 字，MUST NOT 强制枚举）；时长为 ≥0 的整数；状态接受「上架 / 下架 / 1 / 0」；排序为整数。

错误行 MUST 标注行号与原因后继续处理后续行：项目名称空 →「项目名称不能为空」；价格非法（负数 / 超过两位小数 / 非数字）→「价格必须为非负且最多两位小数」；时长非整数 →「时长必须为整数」。MUST NOT 因某行错误中止整批。

匹配口径 MUST 为项目名称去空格后精确匹配库中 `name`：

- 0 条匹配 → 判为可新建；
- 恰好 1 条 → 判为可更新该行；
- 多于 1 条 → 判为失败，原因为「项目名称存在多条，无法确定更新目标」。

文件内同一项目名称重复出现时 MUST 只采用最后一行，早先行 MUST 判跳过并给出原因「项目名称在文件内重复，采用最后一行」。

预览 MUST NOT 新建、更新或删除任何服务项目；MUST NOT 改写历史订单明细。

请求级错误（文件行数 > 1000、文件体积 > 10MB、非 Excel/CSV）MUST 返回 HTTP `200` 与业务码 `400`；行级失败 MUST NOT 导致请求级 `400`。文件体积与行数上限 MUST 复用既有常量 `MaxImportFileBytes` 与 `ImportMaxRows = 1000`，MUST NOT 另写魔法数。

同一文件哈希的幂等 MUST 按批次状态分支：既有批次仍为预览态时 MUST 复用该批次（不新建批次，直接返回既有预览结果，批次 id / 批次号 / 各计数不变）；既有批次已确认时 MUST 返回 HTTP `200` 与业务码 `400`，message 为「该文件已导入过」。

批量预览 MUST 只接受 `service_items:edit` 权限；文件内 MUST NOT 接受 `store_id` 等门店维度字段。

#### Scenario: 逐行判定且行级失败不阻断请求

- **WHEN** 上传 5 行文件：第 1 行「男士精剪」价格(元)=`75.00`（库中已存在，现值 6800 分），第 2 行项目名称为空，第 3 行「男士渐变剪」价格(元)=`58.00`（库中不存在），第 4 行价格(元)=`-1`，第 5 行时长=`1.5`
- **THEN** 返回 HTTP `200` 与业务码 `200`；成功计数为 `2`（第 1、3 行），失败计数为 `3`：第 2 行「项目名称不能为空」、第 4 行「价格必须为非负且最多两位小数」、第 5 行「时长必须为整数」；`data.rows` 每行 MUST 回显 `row_no` 与 `error_msg`；MUST NOT 因错误行拒绝整个请求
- **WHEN** 另一行价格(元)填写 `68.00` 与 `68.05` 且校验通过
- **THEN** 两行落库价格 MUST 分别为 `6800` 分与 `6805` 分（×100 换算），MUST NOT 把 `68.00` 直接当分写入，MUST NOT 因浮点乘法得到 `6804` 或其他近似值
- **WHEN** 预览返回后比对数据库
- **THEN** `barber_service_items` 行数 MUST 与预览前一致，MUST NOT 新建 / 更新 / 删除任何行，MUST NOT 改写历史订单明细

#### Scenario: 同名重复与库中多条的判定

- **WHEN** 文件内第 1 行与第 4 行均为「洗吹造型」，该名称库中只有一条；另有第 2 行「修眉」在库中存在两条同名记录
- **THEN** 第 1 行 MUST 判为跳过，原因为「项目名称在文件内重复，采用最后一行」；第 4 行 MUST 判为可更新；第 2 行 MUST 判为失败，原因为「项目名称存在多条，无法确定更新目标」

#### Scenario: 请求级边界被拒

- **WHEN** 分别上传 1001 行文件、10MB + 1 字节文件与 `.txt` 文件
- **THEN** 三次均返回 HTTP `200` 与业务码 `400`，message 分别包含「单次导入不能超过 1000 行」「上传文件过大」「仅支持 Excel 或 CSV 文件」，MUST NOT 写入任何批次行

#### Scenario: 同文件哈希按批次状态幂等处理

- **WHEN** 上传与某个服务项目导入批次（`biz_type = 2`）文件哈希相同的文件
- **THEN** 既有批次仍为预览态时 MUST 直接返回该批次的预览结果（批次 id / 批次号 / 各计数不变、行数不翻倍，MUST NOT 新建批次）；既有批次已确认时 MUST 返回 HTTP `200` 与业务码 `400`，message 为「该文件已导入过」，MUST NOT 新建批次或写入任何服务项目

#### Scenario: 缺少写权限时预览被拒

- **WHEN** 只持有 `service_items:view` 的账号调用上传预览
- **THEN** 返回 HTTP 状态码 `403` 且业务码 `403`，MUST NOT 产生批次记录、MUST NOT 修改任何服务项目

### Requirement: 确认导入按名新建或更新且单事务

确认导入 MUST 在单个数据库事务内执行，只处理预览中判为可新建 / 可更新的行；失败行与跳过行 MUST NOT 写入。

权限（用户已拍板）：确认接口 MUST 同时持有 `service_items:create` 与 `service_items:edit` 两个权限码（它既新建也更新），上传预览 MUST 持有 `service_items:edit`。MUST NOT 新增任何权限码。

每个可新建行 MUST 创建 1 个服务项目：`name`、`category`、`price_cents`、`duration_minutes` 取文件值，`status = 1`（上架），`sort` 取文件值（留空则取 0）。每个可更新行 MUST 只更新文件中填写的列：项目名称与价格(元)必填即必更新；分类 / 时长 / 状态 / 排序留空时 MUST 保持原值不变。

确认 MUST NOT 覆盖店长在预览后、确认前对同一项目所做的改动以外的字段；MUST NOT 改写 `barber_order_items` 中冗余的 `item_name` / `unit_price_cents` 快照。

批次状态 MUST 流转为「已确认」后 MUST NOT 再次确认。批次不存在 MUST 返回 HTTP `200` 与业务码 `404`，message 为「导入批次不存在」；重复确认 MUST 返回 HTTP `200` 与业务码 `400`，message 为「该批次已确认导入」。

#### Scenario: 按名新建与更新并落库六列

- **WHEN** 确认一个含 1 个可新建行（「男士渐变剪」）与 1 个可更新行（「男士精剪」价格(元)=`75.00`）的批次
- **THEN** 返回 HTTP `200` 与业务码 `200`；服务项目表新增 1 行且六列与文件一致；「男士精剪」的 `price_cents` MUST 为 `7500`（75.00 × 100），其他列保持原值；批次状态 MUST 为已确认
- **WHEN** 更新一个已有项目时文件的「分类 / 时长 / 状态 / 排序」四列全部留空，仅填项目名称与价格
- **THEN** 该项目 MUST 只更新 `price_cents`，其余四列 MUST 与更新前完全一致，MUST NOT 被清空或重置为默认值

#### Scenario: 失败行与跳过行不写入

- **WHEN** 确认一个同时含失败行与跳过行的批次
- **THEN** 失败行与跳过行 MUST NOT 新建或更新任何服务项目；同批可新建 / 可更新行 MUST 正常写入；批次状态 MUST 为已确认

#### Scenario: 批次不存在与重复确认被拒

- **WHEN** 对不存在的批次号执行确认，或对已确认批次再次确认
- **THEN** 前者返回 HTTP `200` 与业务码 `404`「导入批次不存在」；后者返回 HTTP `200` 与业务码 `400`「该批次已确认导入」；两者 MUST NOT 写入任何服务项目

#### Scenario: 确认导入需同时具备 create 与 edit

- **WHEN** 只持有 `service_items:edit`（缺 `service_items:create`）的账号调用确认导入，再换成同时持有两者的账号调用
- **THEN** 前者返回 HTTP 状态码 `403` 且业务码 `403`，MUST NOT 写入任何服务项目；后者返回 HTTP `200` 与业务码 `200`，正常写入

### Requirement: 导出当前筛选结果为 Excel

导出 MUST 按当前列表筛选条件返回 `.xlsx`，参数 MUST 与 `GET /api/service_items` 一致：`keyword`、`category`、`status`。

导出列 MUST 与导入模板列完全一致；MUST NOT 输出与模板无关的列。服务项目不含手机号、余额、积分等敏感字段，导出 MUST NOT 做脱敏处理（无敏感字段可脱敏）。导出权限码 MUST 为 `service_items:view`。导出属于文件流响应，是响应协议的既有例外。

导出 MUST NOT 接受 `store_id`，MUST NOT 按门店过滤（服务项目为全局配置数据）。

#### Scenario: 导出跟随筛选条件且表头与模板一致

- **WHEN** 以 `category=剪发&status=1` 调用导出
- **THEN** 返回 HTTP `200` 与 xlsx 文件流；每一行 MUST 同时满足该分类与上架状态，导出行数 MUST 等于同条件下列表接口的 `total`；首行 6 个表头 MUST 与导入模板逐字一致

### Requirement: 与既有能力的边界

批量导入 MUST 复用既有 `barber_import_batches` / `barber_import_rows` 批次设施，以新增的 `biz_type = 2`（服务项目导入）与存量储值导入（`0`）、客户档案导入（`1`）区分；MUST NOT 新建表。

服务项目导入行 MUST NOT 被存量储值导入或客户档案导入的读取路径读到；既有导入批次列表 MUST NOT 出现 `biz_type = 2` 的批次（该列表已有 `biz_type = 0` 过滤）。

批量接口 MUST NOT 挂行级数据范围（`service_items` 已在 `internal/guard` 的豁免清单中）；MUST NOT 新增权限码，只复用 `service_items:view`（模板 / 导出）、`service_items:edit`（预览）与 `service_items:create` + `service_items:edit`（确认）；MUST NOT 修改 `dataScopeExemptResources` 与 `internal/guard/**`。

批量写入 MUST NOT 产生任何余额、积分或流水变动；MUST NOT 改写历史订单明细的价格快照。

#### Scenario: 批次隔离与护栏全绿

- **WHEN** 库中同时存在 `biz_type = 0`、`1`、`2` 三个批次时调用既有导入批次列表，并执行 `internal/guard` 的 `Test_DataScopeWiringOnReadRoutes` 与 `Test_FrontendPermissionCodesRegisteredInBackend`
- **THEN** 既有列表 MUST 只返回 `biz_type = 0` 的批次；两项护栏测试 MUST 全绿（新 GET 路由使用 `service_items:view`，`service_items` 已登记豁免，MUST NOT 为此改动豁免清单）
- **WHEN** 一个历史订单引用了「男士精剪」，批量导入把该项目的现行价格从 6800 分改为 7500 分
- **THEN** 该订单明细中的 `item_name` 与 `unit_price_cents` MUST 保持 6800 分时的快照原值，MUST NOT 随批量改价变化

### Requirement: 服务项目页三个批量入口

服务项目页 MUST 提供「下载模板」「导入」「导出」三个入口。模板与导出入口按 `service_items:view` 控制可见性，导入入口按 `service_items:edit` 控制可见性。

导入 MUST 走「上传 → 预览 → 确认」三段：预览 MUST 展示成功 / 失败 / 跳过计数与逐行原因（原因文案直接展示后端 `error_msg`）；只有点击确认后才写入；成功后 MUST 刷新列表。取消 MUST NOT 写入。

导出 MUST 把当前筛选条件（`keyword`、`category`、`status`）传给后端并把返回的文件流落盘为 `.xlsx`。

#### Scenario: 三个入口按权限显示

- **WHEN** 以持有 `service_items:view` 与 `service_items:edit` 的店主账号打开服务项目页，再换成一个只持有 `service_items:view` 的账号
- **THEN** 前者 MUST 看到三个入口；后者 MUST 只看到「下载模板」与「导出」，「导入」MUST 隐藏

#### Scenario: 导入三段式给出逐行原因

- **WHEN** 在导入对话框上传一个含空项目名、库中已存在项目与库中不存在项目的文件
- **THEN** 弹窗 MUST 展示成功 / 失败 / 跳过计数与逐行原因（含「项目名称不能为空」）；点击确认前服务项目表 MUST NOT 变化；确认成功后列表 MUST 刷新且新项目可见

#### Scenario: 导出落盘为 Excel

- **WHEN** 以分类「剪发」筛选后点击「导出」
- **THEN** 浏览器 MUST 下载一个 `.xlsx` 文件，其表头与导入模板一致，且内容只含「剪发」分类的行
