## 1. 后端账户检索接口

- [x] 1.1 `services/barber_account_service.go` 新增 `AccountListFilter` 与 `AccountOption`，实现 `ListBarberAccounts`：keyword 同时模糊匹配 `phone`、`title` 与成员姓名子查询，返回账户摘要（含 `member_count`、前 3 个 `member_names`、余额与积分），手机号按 4-4 规则脱敏
- [x] 1.2 `controllers/barber_account.go` 新增 `GetBarberAccountList`，解析 `keyword`/`page`/`page_size`，`page_size` 上限 50，走 `utils.SuccessPage`
- [x] 1.3 `router/router.go` 注册 `GET /accounts`，中间件 `PermissionRequired("accounts:view")`，不挂 `DataScope`（与 `/accounts/:id` 一致）
- [x] 1.4 新增 `services/barber_account_list_test.go`：覆盖按称呼、按手机号片段、按成员姓名命中、无命中返回空、分页截断、手机号不出现明文
- [x] 1.5 `frontend/src/api/index.js` 新增 `getBarberAccountList(params)`

## 2. 共用关联选择组件

- [x] 2.1 新增 `frontend/src/components/AccountSelect.vue`：远程搜索（300ms 防抖 + 递增序号竞态保护），option 文案「称呼 · 脱敏手机号 · N 人」，`v-model` 绑定 `account_id`，`change` 回传账户对象，支持 `clearable` 与「无匹配账户」空态
- [x] 2.2 新增 `frontend/src/components/MemberSelect.vue`：`accountId > 0` 时按账户加载成员、唯一成员自动选中并触发 change；`accountId` 为 0 时退化为跨账户关键字搜索（复用 `/members?keyword=`），供一次消费页使用；账户为空且非自由搜索模式时禁用并提示「请先选择账户」

## 3. 页面接入

- [x] 3.1 `views/barber/card/index.vue`：「购买次卡」弹窗的账户ID、经办成员ID 改为 `AccountSelect` + `MemberSelect`，提交字段仍为 `account_id`/`member_id`
- [x] 3.2 `views/barber/stored-value/index.vue`：充值录入的账户ID 改为 `AccountSelect`，经办成员沿用既有 `watch(account_id)` 联动（改为由账户选择器的 change 驱动），删除「请先确认账户 ID」类提示
- [x] 3.3 `views/barber/stored-value/index.vue`：手工调整余额的账户ID 改为 `AccountSelect`
- [x] 3.4 `views/barber/points/index.vue`：手工调整积分的账户ID 改为 `AccountSelect`
- [x] 3.5 `views/barber/member/index.vue`：新增家庭成员的账户ID 改为 `AccountSelect`，选中后展示账户称呼与脱敏手机号
- [x] 3.6 `views/barber/{card,stored-value,points}/index.vue`：筛选区的 `account_id` 数字框改为 `AccountSelect`（`clearable`，清空即不限）
- [x] 3.7 `views/barber/consume/index.vue`：成员下拉改用 `MemberSelect` 的自由搜索模式，去掉 `page_size: 200` 的全量预加载

## 4. 验收

- [x] 4.1 新增 `frontend/scripts/smoke-relation-select.mjs` 并注册 npm script：断言五个弹窗中不存在绑定 `account_id`/`member_id` 的 `el-input-number`、账户搜索接口可返回预期命中、选择账户后成员下拉有选项
- [x] 4.2 跑 `make lint`、`make test`、`frontend` 侧 `npm run lint`/`npm run build`/新增冒烟脚本，全绿后实机走一遍五处表单与三处筛选，留证到 `/tmp/workbuddy-barber-relation-select-verify.log`
