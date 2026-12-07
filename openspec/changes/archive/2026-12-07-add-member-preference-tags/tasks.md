## 1. 后端 · 字典种子初始化（主文件：/Users/shahao/Project/lfd-crm/backend/database/database.go）

- [x] 1.1 新增 `initMemberPreferenceDictTags()`：定义五类 `DictType`（`code` = `hairstyle_tags`/`color_tags`/`taboo_tags`/`time_prefs`/`service_prefs`，中文名按已确认清单）与 40 个默认 `DictItem` 常量表；按 `code` 逐个 `Count` 判重，为 0 才建类型；每项按 `(dict_type_id, value)` 判重，不存在才建，`label = value` 取清单中文文本、`sort = 序号+1`、`status = 1`；已存在项整条跳过（不覆盖 `status`/`sort`/`label`）。验证：`cd backend && go build ./...` 通过；临时库首次初始化后五类各 8 项。
- [x] 1.2 将 `initMemberPreferenceDictTags()` 挂入 `initBaseData()`（紧随通用字典 seed 块 `database.go:270-287` 之后），并确认不改动通用字典 seed 的 `dictCount == 0` 守卫与权限声明块。验证：分别对「空库」与「已有 `user_status` 等字典但缺五类标签」两种临时库启动，五类标签均被补齐（由任务 6.1 的冒烟脚本覆盖）。

## 2. 后端 · 字典按 code 查询单测（主文件：/Users/shahao/Project/lfd-crm/backend/services/dict_service_test.go，新建）

- [x] 2.1 新建 `dict_service_test.go`，在其测试库准备步骤中对 `DictType`/`DictItem` 补 `AutoMigrate`（既有 `setupBarberTestDB` 的迁移列表未含这两张表，MUST 补），并提供写入测试字典项的 helper。验证：`cd backend && go test ./services -run TestGetDictItemsByCode -v` 能跑到新用例（非「no tests to run」）。
- [x] 2.2 覆盖 `GetDictItemsByCode`：同一类型写入 3 项（含 1 项 `status = 0`、不同 `sort`），断言仅返回 2 个启用项且按 `sort ASC, id ASC` 有序；再断言不存在的 `code` 返回 `errors.New("字典类型不存在")`。验证：`cd backend && go test ./services -run TestGetDictItemsByCode -v` 全绿。
- [x] 2.3 覆盖五类种子默认清单落库后的按 code 查询（与任务 1.1 联调）：初始化后逐个 code 断言返回 8 项、顺序与已确认清单一致、`label == value`。验证：`cd backend && go test ./services -run TestGetDictItemsByCode -v` 全绿。

## 3. 后端 · 偏好存储与健康类词表（主文件：/Users/shahao/Project/lfd-crm/backend/services/barber_account_service.go；测试文件：/Users/shahao/Project/lfd-crm/backend/services/barber_account_service_test.go）

- [x] 3.1 新增一条用例，保存含发型/染发/禁忌/时间/服务五类标签（各含默认项与临时输入项）的偏好，经 `GetMemberDetail` 断言五个字段均还原为字符串数组且逐一与提交值相等（现有 `Test_GetMemberDetail_PreferenceTagsAreArrays` 只断言了其中两类，需补全五字段）。健康类禁忌项须先写 `ConsentTypeSensitive` 留痕以避免门禁干扰。验证：`cd backend && go test ./services -run TestSavePreference_FiveTagFieldsRoundTrip -v` 全绿。
- [x] 3.2 扩展 `backend/services/barber_account_service.go` 的 `sensitiveTabooKeywords`，在现有 `["头皮敏感","酒精过敏","过敏","敏感"]` 上补入「孕期哺乳期」「忌含氨染膏」，使已确认禁忌清单中全部健康类项均被 `containsSensitiveTaboo` 命中；只改词表常量，不改 `containsSensitiveTaboo` 算法与 `SavePreference` 门禁机制。在 `backend/services/barber_account_service_test.go` 补单测（如 `Test_SavePreference_ExtendedHealthTabooNeedsConsent`，沿用 `setupBarberTestDB` / `mustCreateAccount`）：无 `ConsentTypeSensitive` 留痕时保存含「孕期哺乳期」或「忌含氨染膏」的禁忌，断言 `SavePreference` 返回「需先取得敏感信息单独同意」且偏好未写入；补一条 `consent_type = 2` 留痕后再次保存同一标签断言成功。验证：`cd backend && go test ./services -run Test_SavePreference_ExtendedHealthTabooNeedsConsent -v` 全绿。

## 4. 前端 · 五个下拉接字典接口（主文件：/Users/shahao/Project/lfd-crm/frontend/src/views/barber/member/detail.vue）

- [x] 4.1 从 `@/api` 引入既有 `getDictItemsByCode`；新增五个 `ref` 存各下拉选项；在 `fetchDetail`（或 `onMounted`）中用 `Promise.all` 按五个 `code`（`hairstyle_tags`/`color_tags`/`taboo_tags`/`time_prefs`/`service_prefs`）并发拉取选项，失败时静默降级为空数组并给一次提示，不阻断详情渲染。验证：`cd frontend && npm run build` 成功；人工确认五个下拉出现默认项。
- [x] 4.2 把五个 `el-select` 从零选项改为 `v-for` 渲染 `el-option`，`:label`/`:value` 均取字典项 `label`（种子 `label = value`），保留 `multiple filterable allow-create default-first-option`；`allow-create` 临时值只进 `prefForm` 数组。验证：`cd frontend && npm run build` 成功；人工确认可多选、可临时输入。
- [x] 4.3 在 `submitPreference` 的失败分支识别「需先取得敏感信息单独同意」文案，`ElMessage` 提示并把 `activeTab` 切到 `consent` 引导登记 `consent_type = 2` 留痕；既有请求封装已把业务码 400 交给调用方，不要在全局拦截里吞掉。验证：`cd frontend && npm run build` 成功；人工确认无同意保存健康类禁忌时被提示并切页。

## 5. 前端 · 新增标签跳转与字典页定位（主文件：/Users/shahao/Project/lfd-crm/frontend/src/views/barber/member/detail.vue；配合：/Users/shahao/Project/lfd-crm/frontend/src/views/system/dict/index.vue）

- [x] 5.1 在五个下拉旁各加「新增标签」链接（仅 `appStore.hasPermission('dict:create')` 时显示更稳妥），点击执行 `router.push({ name: 'SystemDict', query: { code: '<对应code>' } })`；五个链接分别带 `hairstyle_tags`/`color_tags`/`taboo_tags`/`time_prefs`/`service_prefs`。query 参数名 `code` 为**推断，待确认**，须与 5.2 一致。验证：`cd frontend && npm run build` 成功；人工确认跳转后 URL 带正确 query。
- [x] 5.2 在 `dict/index.vue` 引入 `useRoute`，在 `onMounted`/`fetchTypes` 拿到类型列表后按 `route.query.code` 找到匹配类型并调用 `handleTypeRowClick` 选中；无匹配或 query 缺失时保持既有「首条自动选中」默认行为。验证：`cd frontend && npm run build` 成功；人工确认跳转到 `?code=color_tags` 时左栏高亮染发标签、右栏显示其字典项。
- [x] 5.3 自检：`frontend/src/router/index.js` 的 `system` 分组仍为 6 叶子、未新增路由；`initBaseData` 权限声明块未新增标签相关权限码；`frontend/src/api/index.js` 的 `getDictItemsByCode`（`:60`）与 `saveBarberPreference`（`:85`）未改动。验证：`make lint` 全绿（menu-grouping 规则通过）。

## 6. 冒烟脚本与全量验证（主文件：/Users/shahao/Project/lfd-crm/backend/scripts/smoke-member-preference-tags.sh，新建）

- [x] 6.1 **提交冒烟脚本**：新建 `backend/scripts/smoke-member-preference-tags.sh`，沿用 `backend/scripts/smoke-member-registration.sh` 的「临时 db + 随机端口 + 构建启动 + 登录取 token + `api()` helper + `expect_code`/`expect_eq` 断言 + `trap cleanup`」结构，且**连续执行两次都应退出码 0**。脚本 MUST 覆盖：① 首次启动后逐个 `GET /api/dict/code/<code>` 断言返回已确认清单的 8 项、顺序与 `label == value`；② 禁用一项后重启断言该下拉不再返回该项且总数不增；③ 重启两次断言五类项数不翻倍；④ `POST /api/dict/items` 为某类新增一项后再 `GET /api/dict/code/<code>` 断言可见，且断言响应/库记录无 `store_id`；⑤ `GET /api/dict/code/not_exist` 断言业务码 `404`、message「字典类型不存在」；⑥ 登记成员后 `PUT /api/members/:id/preference` 保存五类标签（含一个 `allow-create` 临时词）再 `GET /api/members/:id` 断言五字段回读一致且含该临时词，同时断言 `GET /api/dict/code/<对应类>` 不含该临时词、字典项总数未因保存偏好而增加；⑦ 再保存一次不同值断言覆盖为最新；⑧ 无敏感同意时分别保存含「头皮敏感」「孕期哺乳期」「忌含氨染膏」的禁忌，各断言业务码 `400`、message「需先取得敏感信息单独同意」且偏好未变，补 `consent_type = 2` 留痕后三者均可保存。验证：一条可重复命令 `bash backend/scripts/smoke-member-preference-tags.sh` 退出码 0。
- [x] 6.2 全量验证：`make test`（含 internal/guard）、`make lint`、`cd backend && go build ./...`、`cd frontend && npm run build` 四项全绿；对照下方「场景 ↔ 用例映射」逐条确认 `待写` 用例已落地、`人工确认` 项已列入验收清单。验证：四条命令依次执行均退出码 0。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| 五类字典种子 / 首次初始化创建五个字典类型及默认项 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五类字典种子 / 已有字典数据时仍补齐五类种子 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五类字典种子 / 重复初始化不产生重复项 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五类字典种子 / 店员改动过的默认项不被初始化覆盖 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五类字典种子 / 默认项启用且排序稳定 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五个下拉 / 五个下拉按各自 code 拉取选项替换零选项 | `frontend/src/views/barber/member/detail.vue`（人工：打开成员详情→「偏好与禁忌」，确认五个下拉均显示默认项且可多选） | — | `人工确认` |
| 五个下拉 / 选项按 sort 升序且仅展示启用项 | `backend/services/dict_service_test.go` | `cd backend && go test ./services -run TestGetDictItemsByCode -v` | `待写` |
| 五个下拉 / 字典类型不存在时返回业务码404 | `backend/scripts/smoke-member-preference-tags.sh` | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五个下拉 / 无字典查看权限时拉取选项被拒 | 接口（人工：用无 `dict:view` 的账号登录后请求 `GET /api/dict/code/hairstyle_tags`，观察 HTTP 403、业务码 403） | — | `人工确认` |
| 五个下拉 / allow-create 临时输入不回写字典池 | `backend/scripts/smoke-member-preference-tags.sh`（保存含临时项的偏好后断言 `GET /api/dict/code` 不含该词） | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 五个下拉 / 保存偏好不触发字典写接口 | `backend/scripts/smoke-member-preference-tags.sh`（保存偏好前后断言字典项总数不变） | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 健康类门禁 / 未取得敏感同意时保存健康类禁忌被拒 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_SensitiveTabooNeedsConsent`） | `cd backend && go test ./services -run Test_SavePreference_SensitiveTabooNeedsConsent -v` | `已存在` |
| 健康类门禁 / 孕期哺乳期与忌含氨染膏未同意时保存被拒 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_ExtendedHealthTabooNeedsConsent`，任务 3.2 新建） | `cd backend && go test ./services -run Test_SavePreference_ExtendedHealthTabooNeedsConsent -v` | `待写` |
| 健康类门禁 / 补齐敏感同意后可保存健康类禁忌 | `backend/services/barber_account_service_test.go`（同上用例后半段） | `cd backend && go test ./services -run Test_SavePreference_SensitiveTabooNeedsConsent -v` | `已存在` |
| 健康类门禁 / 非健康类禁忌无需敏感同意 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_NonSensitiveTabooAllowed`） | `cd backend && go test ./services -run Test_SavePreference_NonSensitiveTabooAllowed -v` | `已存在` |
| 健康类门禁 / 门禁拒绝时不产生任何偏好写入 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_SensitiveTabooNeedsConsent` 含「偏好 MUST NOT 写入」断言） | `cd backend && go test ./services -run Test_SavePreference_SensitiveTabooNeedsConsent -v` | `已存在` |
| 健康类门禁 / 门禁在 service 层统一生效 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_SensitiveTabooNeedsConsent` 直接调 service） | `cd backend && go test ./services -run Test_SavePreference_SensitiveTabooNeedsConsent -v` | `已存在` |
| 新增标签入口 / 点击新增标签跳转并携带定位参数 | `frontend/src/views/barber/member/detail.vue`（人工：点「发型标签」旁「新增标签」，观察 URL 含 `code=hairstyle_tags`；其余四类同理） | — | `人工确认` |
| 新增标签入口 / 字典页按 query 选中对应字典类型 | `frontend/src/views/system/dict/index.vue`（人工：访问 `/system/dict?code=color_tags`，确认左栏高亮染发标签、右栏显示其字典项） | — | `人工确认` |
| 新增标签入口 / query 无法匹配时不阻断字典页 | `frontend/src/views/system/dict/index.vue`（人工：访问 `/system/dict?code=not_exist`，确认页面正常、默认选中首条、无报错白屏） | — | `人工确认` |
| 新增标签入口 / 不新增页面路由与权限码 | 源码核查（人工：确认 `frontend/src/router/index.js` 的 `system` 分组仍为 6 叶子、`database.go` 权限块无新增标签码，并跑 `make lint`） | — | `人工确认` |
| 字典页公共池 / 字典页新增标签进入公共池 | `backend/scripts/smoke-member-preference-tags.sh`（`POST /api/dict/items` 后 `GET /api/dict/code` 断言新项可见） | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 字典页公共池 / 无创建权限时新增被拒 | 接口（人工：用无 `dict:create` 的账号 `POST /api/dict/items`，观察 HTTP 403、业务码 403 且未写入） | — | `人工确认` |
| 字典页公共池 / 新增标签全局共享无门店维度 | `backend/scripts/smoke-member-preference-tags.sh`（断言新增字典项响应与库记录无 `store_id` 字段） | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 偏好落库回显 / 五字段 JSON 数组存取 | `backend/services/barber_account_service_test.go`（`TestSavePreference_FiveTagFieldsRoundTrip`，任务 3.1 新建） | `cd backend && go test ./services -run TestSavePreference_FiveTagFieldsRoundTrip -v` | `待写` |
| 偏好落库回显 / 保存覆盖为最新偏好 | `backend/scripts/smoke-member-preference-tags.sh`（连续保存两次不同值，断言回读为第二次） | `bash backend/scripts/smoke-member-preference-tags.sh` | `待写` |
| 偏好落库回显 / 刷新后回显与提交一致 | `frontend/src/views/barber/member/detail.vue`（人工：保存含默认项与临时项的偏好后 F5 刷新，确认五个下拉选中值与保存时一致） | — | `人工确认` |
| 偏好落库回显 / 同账户成员偏好互不影响 | `backend/services/barber_account_service_test.go`（`Test_SavePreference_IndependentPerMember`） | `cd backend && go test ./services -run Test_SavePreference_IndependentPerMember -v` | `已存在` |
| 偏好落库回显 / 无编辑权限时保存偏好被拒 | 接口（人工：用无 `members:edit` 的账号 `PUT /api/members/:id/preference`，观察 HTTP 403、业务码 403 且未写入） | — | `人工确认` |
