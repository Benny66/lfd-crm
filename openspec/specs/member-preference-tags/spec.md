# member-preference-tags Specification

## Purpose

TBD - created by archiving change add-member-preference-tags. Update Purpose after archive.

## Requirements

### Requirement: 五类偏好标签字典类型与推荐默认项由系统幂等初始化
系统 MUST 在 `initBaseData` 中以字典模块（`DictType` / `DictItem`）为五类会员偏好标签各建立一个字典类型，并写入推荐默认项作为种子。初始化 MUST 按 `code` 幂等：已存在同名 `code` 的字典类型或其默认项时 MUST 跳过，不得重复创建、不得覆盖店员在字典页改动过的标签。

五种 `DictType` 的 `code`（**推断，待确认**：依据成员详情 `prefForm` 的同名字段名）与目标中文名 MUST 为：`hairstyle_tags`（发型标签）、`color_tags`（染发标签）、`taboo_tags`（禁忌标签）、`time_prefs`（时间偏好）、`service_prefs`（服务偏好）。这些 `code` MUST 与前端拉取下拉选项时使用的 `code` 完全一致。

推荐默认项（已确认清单，MUST 逐条写入，`sort` 按下列顺序递增、`status = 1` 启用）：
- 发型标签 `hairstyle_tags`：短发 / 长发 / 中长发 / 刘海 / 卷发 / 寸头 / 锁骨发 / 蓬松感
- 染发标签 `color_tags`：黑色 / 深棕 / 栗色 / 亚麻色 / 金色 / 灰色 / 酒红 / 挑染
- 禁忌标签 `taboo_tags`：头皮敏感 / 染膏过敏 / 孕期哺乳期 / 不做漂染 / 不剪短 / 忌含氨染膏 / 气味敏感 / 忌拉扯
- 时间偏好 `time_prefs`：工作日白天 / 工作日晚间 / 周末 / 上午 / 下午 / 晚上 / 需预约 / 不赶时间
- 服务偏好 `service_prefs`：安静不闲聊 / 喜欢聊天 / 指定发型师 / 拒绝推销 / 慢一点 / 快一点 / 重造型 / 只洗剪

默认项的 `label` 与 `value` MUST 取相同中文文本，使下拉展示值、偏好存储值与字典项值三者一致。禁忌标签中的健康类项（「头皮敏感」「染膏过敏」「气味敏感」「孕期哺乳期」「忌含氨染膏」）MUST 触发敏感信息同意门禁（见「健康类禁忌保存前须通过既有敏感同意门禁」）。

系统 MUST NOT 为标签新增独立数据表、独立管理页面、独立路由或独立权限码；标签选项 MUST 完全寄居在既有字典表内，且 MUST NOT 附加 `store_id`（单店全局共享）。

#### Scenario: 首次初始化创建五个字典类型及默认项
- **WHEN** 一套空库首次执行 `initBaseData`，五类标签 `code` 均不存在
- **THEN** 系统 MUST 创建 5 个 `DictType` 并按已确认清单写入全部 40 个默认 `DictItem`，每项 `status = 1`、`sort` 按清单顺序递增、`label = value` 为清单中文文本

#### Scenario: 已有字典数据时仍补齐五类种子
- **WHEN** 库中已存在通用字典（如 `user_status`、`common_status`），但五类标签 `code` 尚不存在
- **THEN** 系统 MUST 仍补齐这 5 个 `DictType` 及其默认项；现有字典 seed 的「`DictType` 整表 `Count == 0` 才写入」守卫 MUST NOT 阻止本补种

#### Scenario: 重复初始化不产生重复项
- **WHEN** 连续两次（或更多次）执行初始化，五类标签已存在
- **THEN** 系统 MUST NOT 新建同 `code` 的字典类型，MUST NOT 重复写入同 `label`/`value` 的默认项；库中各类 `DictType` 恒为 1 条、默认项恒为清单指定条数

#### Scenario: 店员改动过的默认项不被初始化覆盖
- **WHEN** 店员在字典页禁用某默认项（如「刘海」`status = 0`）或修改了其 `sort`，随后服务重启再次初始化
- **THEN** 该字典项的 `status` 与 `sort` MUST 保持店员修改后的值，初始化 MUST NOT 覆盖为种子默认值

#### Scenario: 默认项启用且排序稳定
- **WHEN** 初始化完成后按 `code` 查询任一标签字典类型的启用项
- **THEN** 返回项 MUST 全部为 `status = 1`，且按 `sort ASC, id ASC` 顺序与已确认清单顺序一致

### Requirement: 五个标签下拉从字典接口取选项并保留临时输入
成员详情「偏好与禁忌」页的发型标签、染发标签、禁忌标签、时间偏好、服务偏好五个多选下拉 MUST 通过 `GET /api/dict/code/:code` 拉取各自字典类型的启用项作为 `el-option`，替换当前零选项状态。五个下拉与 `code` 的对应关系 MUST 为：发型标签→`hairstyle_tags`、染发标签→`color_tags`、禁忌标签→`taboo_tags`、时间偏好→`time_prefs`、服务偏好→`service_prefs`（**推断，待确认**：与 `prefForm` 字段同名）。

选项 MUST 使用字典项的 `label` 作为展示文本、`value` 作为绑定值；由于种子阶段 `label = value`，对默认项二者一致。系统 MUST 仅展示启用项（`status = 1`）并按 `sort ASC, id ASC` 顺序呈现。五个下拉 MUST 保留 `multiple filterable allow-create default-first-option` 行为：店员可选择多个默认项，也可临时输入清单外文本。

临时输入（`allow-create`）MUST NOT 回写字典池：输入值 MUST 只进入 `prefForm` 对应数组并随偏好保存，MUST NOT 触发任何 `POST /api/dict/items` 或等效写入。字典公共池的新增 MUST 只能由字典页承接（见「字典页集中新增的标签进入全局公共池」）。

#### Scenario: 五个下拉按各自 code 拉取选项替换零选项
- **WHEN** 店员打开某成员详情并切换到「偏好与禁忌」页，五类字典种子已就绪
- **THEN** 前端 MUST 分别请求 `GET /api/dict/code/hairstyle_tags`、`color_tags`、`taboo_tags`、`time_prefs`、`service_prefs`，五个下拉 MUST 各自渲染出对应清单的选项，MUST NOT 再是零选项

#### Scenario: 选项按 sort 升序且仅展示启用项
- **WHEN** 某字典类型含 8 个默认项，其中 1 个被店员在字典页设为禁用（`status = 0`）
- **THEN** 下拉 MUST 仅展示其余 7 个启用项，且顺序与 `sort` 升序一致；禁用项 MUST NOT 出现在下拉中

#### Scenario: 字典类型不存在时返回业务码404
- **WHEN** 客户端请求 `GET /api/dict/code/not_exist`，库中无此 `code`
- **THEN** 接口 MUST 返回业务码 `404`、HTTP 状态码 `200`，message 为「字典类型不存在」（与既有 `GetDictItemsByCode` controller 的 `utils.Fail(c, 404, ...)` 响应一致）

#### Scenario: 无字典查看权限时拉取选项被拒
- **WHEN** 无 `dict:view` 权限的用户请求 `GET /api/dict/code/hairstyle_tags`
- **THEN** 后端 MUST 返回 HTTP 状态码 `403`、业务码 `403`（`middleware.PermissionRequired("dict:view")` 的 `Forbidden` 响应）

#### Scenario: allow-create 临时输入不回写字典池
- **WHEN** 店员在某下拉临时输入「特殊卷度」并保存偏好，随后再次打开该下拉
- **THEN** 「特殊卷度」MUST 随偏好落库并回显在该成员的选中值中，但 `GET /api/dict/code/hairstyle_tags` 的返回项 MUST NOT 包含「特殊卷度」，字典公共池未被写入

#### Scenario: 保存偏好不触发字典写接口
- **WHEN** 店员点击「保存偏好」提交五个下拉的任意组合
- **THEN** 前端 MUST 仅调用 `PUT /api/members/:id/preference`，MUST NOT 调用 `POST /api/dict/items` 或任何字典写接口

### Requirement: 健康类禁忌保存前须通过既有敏感同意门禁
保存含健康类禁忌的偏好时，系统 MUST 走既有 `services.SavePreference` 中的敏感信息同意校验：当 `taboo_tags` 经既有 `containsSensitiveTaboo` 判定含健康类关键词，而该成员尚无 `consent_type = 2`（`ConsentTypeSensitive`）的同意留痕时，MUST 拒绝保存。该门禁 MUST 位于 service 层，对任何调用方统一生效，MUST NOT 仅依赖前端拦截。

健康类判定 MUST 复用既有 `sensitiveTabooKeywords` 与 `containsSensitiveTaboo` 的子串匹配机制，MUST NOT 新增第二套判定逻辑。为使「健康类禁忌须 sensitive 同意留痕」对已确认清单全部生效，服务层 `sensitiveTabooKeywords` 词表 MUST 扩展覆盖「孕期哺乳期」「忌含氨染膏」这两个新增默认项（二者语义属健康类，但既有词表不含「敏感/过敏」子串而未命中）；扩展后 `taboo_tags` 含这两项之一且无 sensitive 留痕时 MUST 被拒绝。扩展仅限词表常量，不改变子串匹配机制、门禁所在层与错误响应。

门禁失败 MUST 返回业务码 `400`、HTTP 状态码 `200`，message 为「需先取得敏感信息单独同意」，且偏好 MUST NOT 被写入。成员须通过既有同意留痕入口（`POST /api/members/:id/consents`，`consent_type = 2`）补齐留痕后方可保存。

#### Scenario: 未取得敏感同意时保存健康类禁忌被拒
- **WHEN** 店员为尚无 `ConsentTypeSensitive` 留痕的成员保存含「头皮敏感」或「染膏过敏」的禁忌标签
- **THEN** 接口 MUST 返回业务码 `400`、HTTP 状态码 `200`，message 为「需先取得敏感信息单独同意」，偏好 MUST NOT 被写入

#### Scenario: 孕期哺乳期与忌含氨染膏未同意时保存被拒
- **WHEN** 店员为尚无 `ConsentTypeSensitive` 留痕的成员分别保存含「孕期哺乳期」或含「忌含氨染膏」的禁忌标签
- **THEN** 接口 MUST 返回业务码 `400`、HTTP 状态码 `200`，message 为「需先取得敏感信息单独同意」，偏好 MUST NOT 被写入；店员先登记一条 `consent_type = 2` 的同意留痕后再次保存同一标签，接口 MUST 返回业务码 `200`，偏好 MUST 落库成功

#### Scenario: 补齐敏感同意后可保存健康类禁忌
- **WHEN** 店员先为该成员登记一条 `consent_type = 2` 的同意留痕，再保存含「头皮敏感」的禁忌标签
- **THEN** 接口 MUST 返回业务码 `200`，偏好 MUST 落库成功

#### Scenario: 非健康类禁忌无需敏感同意
- **WHEN** 店员为无敏感同意留痕的成员保存仅含「不剪短」「不做漂染」的禁忌标签
- **THEN** 接口 MUST 返回业务码 `200`，保存成功（既有词表不命中这些项）

#### Scenario: 门禁拒绝时不产生任何偏好写入
- **WHEN** 保存含健康类禁忌的请求因缺同意被拒
- **THEN** 该成员的偏好记录 MUST 保持原值不变；若此前无偏好记录，MUST NOT 新建记录

#### Scenario: 门禁在 service 层统一生效
- **WHEN** 任意调用方（含绕过前端的直接接口调用）提交含健康类禁忌且无同意的偏好
- **THEN** MUST 由 `services.SavePreference` 拒绝，行为与经页面提交一致，MUST NOT 因调用方不同而放行

### Requirement: 每个标签下拉提供跳转字典页的新增标签入口
五个标签下拉旁 MUST 各提供一个「新增标签」链接。链接 MUST 跳转至既有字典页 `/system/dict`，并通过 query 携带目标字典类型的 `code`，使字典页加载后自动选中该类型并定位到右栏字典项列表。query 参数名 MUST 由前端与字典页约定一致（**推断，待确认**：建议 `code`，值与 5 个 `DictType.code` 之一相同）。

该入口 MUST 复用既有路由与页面，MUST NOT 新增页面、路由、`meta.permission` 或权限码。`system` 分组已有 6 个可见叶子（menu-grouping 单组上限 6），MUST NOT 向该分组新增叶子。跳转目标页面受既有 `dict:view` 权限保护；无权限用户访问时按既有路由守卫与后端权限响应处理。

#### Scenario: 点击新增标签跳转并携带定位参数
- **WHEN** 店员在「发型标签」下拉旁点击「新增标签」
- **THEN** 路由 MUST 跳转到 `/system/dict` 并携带 `code = hairstyle_tags`（或约定参数名）；其余四个下拉的链接 MUST 分别携带 `color_tags`、`taboo_tags`、`time_prefs`、`service_prefs`

#### Scenario: 字典页按 query 选中对应字典类型
- **WHEN** 店员由「染发标签」的「新增标签」跳转到 `/system/dict?code=color_tags`，字典页加载完成
- **THEN** 左栏 MUST 高亮选中 `color_tags` 对应的字典类型，右栏 MUST 展示该类型的字典项，MUST NOT 停在默认的第一个类型

#### Scenario: query 无法匹配时不阻断字典页
- **WHEN** 店员直接访问 `/system/dict?code=not_exist` 或 query 缺失
- **THEN** 字典页 MUST 正常加载，按既有默认行为（首条类型自动选中）展示，MUST NOT 报错或白屏

#### Scenario: 不新增页面路由与权限码
- **WHEN** 检查本变更的路由与权限改动
- **THEN** `frontend/src/router/index.js` 的 `system` 分组 MUST 仍为 6 个叶子，MUST NOT 新增路由；`initBaseData` 权限声明块 MUST NOT 新增字典或标签相关权限码

### Requirement: 字典页集中新增的标签进入全局公共池并回显到下拉
店员在字典页对五类字典类型新增字典项 MUST 走既有 `POST /api/dict/items`（`dict:create` 权限），写入的字典项进入全局公共池并对所有成员可见。新增项 MUST 默认启用（`status = 1`）并按 `sort` 参与下拉排序。已完成种子初始化后，字典页仍是标签公共池常态维护的唯一入口。

系统 MUST NOT 为标签引入 `store_id` 或门店隔离维度；新增标签 MUST 对全部门店成员生效。无 `dict:create` 权限的用户 MUST NOT 能新增字典项。

#### Scenario: 字典页新增标签进入公共池
- **WHEN** 有 `dict:create` 权限的店员在字典页为 `hairstyle_tags` 新增一项「堆叠卷」
- **THEN** 接口 MUST 返回业务码 `200`，新项以 `status = 1` 落库；刷新成员详情后该下拉 MUST 可见「堆叠卷」

#### Scenario: 无创建权限时新增被拒
- **WHEN** 无 `dict:create` 权限的用户尝试 `POST /api/dict/items`
- **THEN** 后端 MUST 返回 HTTP 状态码 `403`、业务码 `403`，MUST NOT 写入任何字典项

#### Scenario: 新增标签全局共享无门店维度
- **WHEN** 店员在字典页新增任一标签
- **THEN** 该标签 MUST NOT 携带或依赖 `store_id`，MUST 对系统内所有成员的同类下拉可见

### Requirement: 偏好五字段保存后落库并回显一致
系统 MUST 继续通过 `PUT /api/members/:id/preference` 保存偏好，五类标签字段（发型、染发、禁忌、时间、服务）以 JSON 数组字符串落库，保存 MUST 覆盖为最新偏好。保存成功后重新拉取成员详情，五个下拉的选中值 MUST 与提交值一致，包括 `allow-create` 的临时输入项。保存 MUST 受 `members:edit` 权限保护。

#### Scenario: 五字段 JSON 数组存取
- **WHEN** 店员保存含发型、染发、禁忌、时间、服务五类标签的偏好
- **THEN** 五个字段 MUST 各自以 JSON 数组字符串落库，详情出参 MUST 还原为字符串数组（MUST NOT 回传 JSON 字符串本身）

#### Scenario: 保存覆盖为最新偏好
- **WHEN** 店员修改部分标签后再次保存
- **THEN** 偏好记录 MUST 被覆盖为最新值，MUST NOT 与旧值合并叠加

#### Scenario: 刷新后回显与提交一致
- **WHEN** 店员保存含默认项与临时输入项的偏好后刷新成员详情
- **THEN** 五个下拉的选中值 MUST 与保存时完全一致，含临时输入项的文本

#### Scenario: 同账户成员偏好互不影响
- **WHEN** 店员为成员甲保存某禁忌标签，随后查看同账户成员乙
- **THEN** 成员乙的偏好 MUST 保持不变，MUST NOT 出现甲的标签

#### Scenario: 无编辑权限时保存偏好被拒
- **WHEN** 无 `members:edit` 权限的用户请求 `PUT /api/members/:id/preference`
- **THEN** 后端 MUST 返回 HTTP 状态码 `403`、业务码 `403`，MUST NOT 写入偏好
