## Context

成员详情「偏好与禁忌」页（`frontend/src/views/barber/member/detail.vue:95-120`）有五个多选下拉——发型标签、染发标签、禁忌标签、时间偏好、服务偏好——当前均为 `multiple filterable allow-create default-first-option` 的 `el-select`，但**未提供任何 `el-option`**，实际是零选项空框，只能靠店员逐字手敲。这导致标签写法不一、没有默认清单、健康类禁忌易绕过门禁。

系统已有字典模块（`DictType` / `DictItem` + `GET /api/dict/code/:code`，见 `backend/services/dict_service.go:88-100`）提供「类型 + 键值对选项」的通用能力，已有 `initBaseData` 基础数据初始化钩子，已有喜好保存接口 `PUT /api/members/:id/preference`（`backend/router/router.go:139`）与 service 层敏感同意门禁（`backend/services/barber_account_service.go:519-584`）。本变更在这些既有能力之上做增量，不新建平行体系。

档位 L：跨前后端 + dict seed + 五个下拉 + 健康类 consent 门禁。规格共 6 条需求 / 29 条场景，tasks 共 15 条任务，均在 L 档范围内（场景 ≤40、任务 ≤24），无需超额说明。

## Goals / Non-Goals

**Goals:**
- 五个下拉具备系统默认可选项，写法统一、开箱可用。
- 支持字典页集中新增自定义标签并回显到下拉。
- 每个下拉可一键跳转字典页并定位到对应类型。
- 健康类禁忌保存前强制走既有 sensitive 同意留痕门禁。
- 偏好保存正确落库、刷新回显一致。
- 全程复用既有接口/路由/权限码，零新增表/页/路由/权限码。

**Non-Goals:**
- 不新建标签表、标签管理页、标签路由、标签权限码。
- `allow-create` 临时输入不回写字典池；只有字典页集中新增进公共池。
- 不加 `store_id`（单店，全局共享）。
- 不改偏好存储结构（`BarberMemberPreference` 五字段与 JSON 数组字符串语义不变）。
- 不改动 `dict-management-split` 已有的字典页左右分栏、导入导出语义。
- 不向 `system` 菜单分组新增叶子（已满 6，menu-grouping 上限 6）。
- 不新增第二套健康类判定逻辑或门禁机制（见 D4.1：仅扩展既有词表常量，不改 `containsSensitiveTaboo` 算法与 service 层门禁位置）。

## Decisions

### D1：为什么复用 dict 而不新建标签表
五个偏好标签本质是「一组有中文展示值、可排序、可启用/禁用的选项」，与 `DictItem`（`label`/`value`/`sort`/`status`）字段一一对应；字典页已提供增删改查与导入导出。新建独立标签表意味着新增 model + migration + CRUD service/controller + 路由 + 权限码 + 管理页，而 `system` 分组已满 6 叶子（`eslint-rules/menu-group.js:14` 的 `MAX_GROUP_LEAVES = 6`），再加页面会触发 `make lint` 红灯。复用 dict 是唯一能同时满足「零新增码/页/路由」与「可维护默认清单」的方案。
- 否决方案：新建 `member_tag` 表 + 独立管理页——违反零新增码约束，且 menu-grouping 不允许。
- 否决方案：把默认清单硬编码进前端常量（`LENGTH_PREF_OPTIONS` 式）——无法集中维护、无禁用/排序、不构成公共池。

### D2：为什么 allow-create 不回写字典池
`el-select` 的 `allow-create` 产生的临时值只写入 `prefForm` 的数组并随 `PUT /members/:id/preference` 落到偏好字段；保存链路中不调用任何字典写接口。若自动回写，会导致：① 页面保存偏好这一日常动作隐式污染全局字典池；② 绕过 `dict:create` 权限与字典页的审计；③ 拼写各异的临时词涌入公共池。因此需求明确规定临时项只属于该成员的偏好，字典池的新增唯一入口是字典页（受 `dict:create` 保护）。现有代码本就如此（保存偏好只调 `saveBarberPreference`），本变更是显式固化该行为，不需删改。
- 否决方案：保存时把 `allow-create` 新词自动 `CreateDictItem`——权限与数据治理风险，且偏离用户已拍板口径。

### D3：为什么跳转复用字典页而不新建页
需求要求「一键跳转字典页维护」。字典页 `frontend/src/views/system/dict/index.vue` 已有完整的左右分栏与新增弹窗，新增字典项走 `POST /api/dict/items`（`dict:create`）。只需让「新增标签」链接跳 `/system/dict` 并带 `code` query，字典页在 `onMounted` 读取 query、在 `fetchTypes` 结果里按 `code` 找到对应类型并 `handleTypeRowClick` 选中即可。这样零新增页面/路由/权限码，也不触碰已满的 `system` 分组。
- 否决方案：新建「标签维护」专用页——触发 menu-grouping 上限红灯，且重复造轮子。

### D4：健康类禁忌的 sensitive 校验挂在哪一层
挂在 **service 层** `services.SavePreference`（`backend/services/barber_account_service.go:519-584`），具体是 `containsSensitiveTaboo(in.TabooTags)` 命中后查 `BarberConsentLog` 是否存在 `consent_type = ConsentTypeSensitive(2)` 的留痕，无则 `errors.New("需先取得敏感信息单独同意")`。controller `SaveBarberPreference`（`backend/controllers/barber_account.go:288`）把该 error 转成 `utils.Fail(c, 400, err.Error())`，即业务码 `400`、HTTP `200`。
- 不改判定逻辑：复用既有 `sensitiveTabooKeywords = ["头皮敏感","酒精过敏","过敏","敏感"]` 与 `containsSensitiveTaboo` 的子串匹配，MUST NOT 新增第二套判定。
- 不放前端：前端只做跳转引导（跳到「同意留痕」tab 登记 `consent_type = 2`），真正的拒绝由 service 层统一执行，防止绕过接口的直接调用。
- 前端配合：保存偏好若收到业务码 400 且 message 为该文案，用 `ElMessage` 提示并引导到同意留痕 tab（既有请求封装已把非 200 code 交给调用方，见 `frontend/CLAUDE.md` 第 3 节）。

### D4.1：扩展 sensitiveTabooKeywords 覆盖清单内全部健康类项（已决定）

**决定**：在既有 `sensitiveTabooKeywords`（`backend/services/barber_account_service.go:514`，现为 `["头皮敏感","酒精过敏","过敏","敏感"]`）上补入「孕期哺乳期」「忌含氨染膏」两项，**只扩词表常量，不改门禁机制**。这两个词作为 `taboo_tags` 的精确值加入后，由既有 `containsSensitiveTaboo` 的子串匹配命中，走同一条 sensitive 留痕门禁与同一响应（业务码 `400` / HTTP `200`、message「需先取得敏感信息单独同意」）。

**理由（消除规格自相矛盾）**：已确认的禁忌默认清单明确包含「孕期哺乳期」「忌含氨染膏」，且「健康类禁忌须 sensitive 同意留痕」是用户已拍板口径。若门禁词表不覆盖这两项，验收场景「选健康类禁忌未同意时保存被拒」对这两个清单值就不成立——清单说是健康类、门禁却不拦，规格自相矛盾。因此扩展词表是**落实已拍板口径**，不是新增待用户拍板的口径；不再列为开放问题。

**影响面**：仅一处常量数组 + 一条单测（tasks 3.2，落 `backend/services/barber_account_service_test.go`）。不改 `containsSensitiveTaboo` 算法、不改 `SavePreference` 逻辑与错误文案、不改 controller 转码、不改前端交互、不新增权限码/路由/表。副作用可控：仅使这两个值的门禁从「漏放行」变为「按口径拦截」；「不做漂染」「不剪短」「忌拉扯」等非健康类项词表仍不命中，行为不变（既有测试 `Test_SavePreference_NonSensitiveTabooAllowed` 覆盖）。

### D5：seed 幂等策略与新增钩子位置
**位置**：在 `backend/database/database.go` 的 `initBaseData()` 内新增一次调用（建议紧随现有通用字典 seed 块 `:270-287` 之后，或并入 `initBarberBaseData()` `:315` 入口），新增独立函数如 `initMemberPreferenceDictTags()`。不改动现有通用字典 seed 的 `dictCount == 0` 守卫——该守卫只在整表为空时写入，无法覆盖「已有字典但缺五类标签」的升级场景，故新函数 MUST 独立、按 `code` 逐个判断。

**幂等策略**（对齐 `CLAUDE.md` "先 Count 再 Create" 与 `syncPermissions` 的按 code 补齐思路）：
1. 对每类，用 `SELECT count(*) FROM dict_types WHERE code = ?` 判断：为 0 才 `Create` `DictType{Name, Code, Status:1, Sort:...}`，取回其 `ID`；非 0 则取现有 `ID`。**不覆盖**既存类型。
2. 对每个默认项，按 `(dict_type_id, value)` 判重：不存在才 `Create` `DictItem{Label: text, Value: text, Sort: i+1, Status:1}`。重复启动不会重复插入。
3. **不覆盖店员改动**：对已存在的 `DictItem`（如被禁用或改过 `sort`），seed MUST NOT 回写 `status`/`sort`/`label`。这靠「存在即跳过整条」实现，而非 `upsert`。
4. `label = value` 取同一中文文本，保证下拉展示、偏好存储、字典项值三者一致（`prefForm` 各字段保存的是文本数组，见 `detail.vue:302-312` 与 `barber_account_service.go` 的 `marshalTags`）。
5. `Sort` 用清单内的固定序号（1..8）是允许的——`dict` 不是权限码，不涉及 `syncPermissions` 的「动态最大值」约束。

**验证**：`backend/scripts/smoke-member-preference-tags.sh` 需在临时 db 上连续启动两次，断言五类 `code` 的项数不翻倍、且 `GET /api/dict/code/:code` 返回清单顺序。

### D6：code 与 query 参数约定（推断，待确认）
- 五个 `DictType.code` 取 `hairstyle_tags` / `color_tags` / `taboo_tags` / `time_prefs` / `service_prefs`，依据是与 `prefForm` 字段同名（便于对照、减少映射错配）。**推断，待确认**。
- 跳转 query 参数名建议 `code`，值取上述 code。**推断，待确认**（team-lead 已给定「带 query 定位 DictType」，但未指定参数名；字典页与下拉链接两侧须一致，故在实现里取一个并两端共用）。
- 若后续确认要改名，只需改 `detail.vue` 五个链接与 `dict/index.vue` 的读取处，seed code 与接口映射同步调整；不影响架构。

### D7：不改偏好存储结构
`BarberMemberPreference` 的 `HairstyleTags/ColorTags/TabooTags/TimePrefs/ServicePrefs` 均为 `string`（JSON 数组）。service 的 `marshalTags` / `toPreferenceView` 已负责序列化与还原（既有测试 `Test_GetMemberDetail_PreferenceTagsAreArrays` 覆盖数组出参）。本变更只让这些数组的**来源**从「手敲」变成「字典选项 + 手敲」，存储与出参零改动。

### D8：哪些文件别动
- `backend/router/router.go`：五个接口均已注册（dict `:116`、preference `:139`），不加路由。
- `backend/controllers/dict.go`、`backend/controllers/barber_account.go`：接口与错误转码已正确，不改逻辑（除非 helper 需要最小确认，见 tasks）。
- `backend/services/dict_service.go`：`GetDictItemsByCode` 已按 `code` + `status=1` + `sort` 过滤，不改。
- `backend/services/barber_account_service.go`：仅扩展 `sensitiveTabooKeywords` 词表常量（见 D4.1 / tasks 3.2）；`containsSensitiveTaboo` 算法与 `SavePreference` 逻辑不改。
- `backend/database/database.go`：只**新增** `initMemberPreferenceDictTags()` 及其调用，不动通用字典 seed 守卫与权限声明块。
- `backend/models/*`：不新增/修改模型（dict 与 preference 模型均已存在）。
- `frontend/src/router/index.js`：不加页面/路由，`system` 分组保持 6 叶子。
- `frontend/src/api/index.js`：`getDictItemsByCode`（`:60`）与 `saveBarberPreference`（`:85`）已存在，不改。
- `openspec/specs/barber-account/spec.md`、`openspec/specs/dict-management-split/spec.md`：不改主规格（本变更是新增能力，非需求级修改）。
- `internal/guard/*`、`eslint-rules/menu-group.js`：不改护栏本身。

## Risks / Trade-offs

- **健康类词表覆盖（已解决，见 D4.1）**：既有词表原本漏掉「孕期哺乳期」「忌含氨染膏」，与已确认清单和「健康类须留痕」口径冲突；本变更扩展词表常量消除该矛盾，影响面仅一处常量 + 一条单测，门禁机制不变。
- **字典类型被误删**：店员若在字典页删除某 `DictType`（级联删 `DictItem`），下拉会拿到业务码 404。缓解：初始化幂等会在服务重启时补种，但运行期删除仍需人工恢复；列为开放问题。
- **query 参数名两端不一致**：`detail.vue` 写入与 `dict/index.vue` 读取必须用同名参数，否则定位失效。缓解：tasks 中用同一常量、同一冒烟/人工确认覆盖。
- **seed 与通用字典守卫耦合**：若把补种误塞进 `dictCount == 0` 块，升级库会缺种子。缓解：D5 明确独立函数与按 code 判断，冒烟脚本覆盖「已有字典再补种」。
- **测试基建**：后端 `setupBarberTestDB`（`barber_account_service_test.go:19`）的 AutoMigrate 列表**未含 `DictType`/`DictItem`**；新增字典单测需单独迁移这两张表（在同一临时库补 AutoMigrate），否则 `GetDictItemsByCode` 测试会因表不存在失败。tasks 已显式包含此步。
- **前端无测试框架**：`frontend/package.json` 无 test 脚本/依赖，交互场景只能人工确认；`npm run build` 作为前端可构建的自动验证。

## 开放问题

1. **（推断，待确认）五个 `DictType.code` 取值**：`hairstyle_tags` / `color_tags` / `taboo_tags` / `time_prefs` / `service_prefs`，依据与 `prefForm` 字段同名；需 team-lead 确认。
2. **（推断，待确认）跳转 query 参数名**：建议 `code`，值取上述 `DictType.code`；需 team-lead 确认，且 `detail.vue` 与 `dict/index.vue` 必须一致。

（健康类词表覆盖已按 D4.1 决定扩展，不再是开放问题。）
