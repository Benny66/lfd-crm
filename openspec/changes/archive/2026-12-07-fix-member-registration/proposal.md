## Why

移动端新客登记是门店录入客户的唯一入口，当前有三处会让录入结果不可信：

1. **手机号格式校验有洞。** 后端 `controllers/barber_account.go:79-82` 的拦截条件是 `!IsMainlandPhone(NormalizePhone(req.Phone)) && len(req.Phone) == 11`——它把「原始串长度」当成了进入格式判定的前置条件，长度不为 11 时整个表达式为 false 即放行。于是 8 位纯数字、10 位纯数字、含字母的串都能穿过校验直接入库（开发库 `barber_accounts` id=1 实测就是一条 10 位纯数字账户，命中的正是这条路径），账户唯一标识失去可信基础；移动端 `Register.vue:108-109` 只校验 `trim().length !== 11`、`:92-93` 的查重也以长度 11 为前置，同样不判断是否大陆号段。
2. **生日是自由文本输入框。** `Register.vue` 的生日字段是普通 `van-field`，店员手输 `yyyy-MM-dd` 才能落库，输错只会在提交后被后端以「生日格式错误」打回，录入成本高且易错。
3. **登记后落地页出现「客户不存在」。** 生产环境上，移动端完成登记后跳转的客户详情会提示客户不存在，店员会怀疑数据没存进去，直接重复登记。

本变更把三处收口：手机号按大陆 11 位强制校验（前后端同口径、基于归一化值）、生日改为日期选择器、登记后跳转的 id 一律取创建接口响应值并把「不存在」类文案收拢到一处。

## What Changes

- **手机号格式强制（前后端同口径）**：判定规则 `^1[3-9]\d{9}$`，MUST 基于 `NormalizePhone` 后的值判断，MUST NOT 依赖原始串长度；**现有 `len(req.Phone) == 11` 守卫 MUST 被删除**（只加正则而保留该守卫，10 位纯数字仍会因 `len != 11` 走放行分支入库）。非法输入统一提示「请输入 11 位手机号」（业务码 `400`，HTTP 状态码 `200`，符合项目响应协议）。判定与脱敏复用 `backend/utils/barber_phone.go` 既有函数，不新增第二份定义。
- **唯一性边界不动**：账户手机号唯一性继续由数据库唯一索引兜底，撞索引转成「该手机号已存在账户」；「同号新增家庭成员」流程保持原样，账户-成员模型不重写。
- **移动端生日改日期选择**：`van-popup` + `van-date-picker`，产出 `yyyy-MM-dd`，可选上限为今天，允许留空。
- **登记后落地 id 取响应值**：跳转用的成员 id 一律取 `POST /accounts`（或 `POST /members`）响应里的 `member_id`，响应缺该字段时 MUST NOT 跳转，改为就地提示。
- **「不存在」类文案收拢**：移动端「不存在」类提示收拢到唯一一处常量，文案与后端现有语义对齐，页面不再各自拼措辞。
- **存量兼容**：强制校验只作用于新增账户（`POST /accounts`）与移动端登记页；存量非 11 位账户不清洗、不追溯，保持可查档、可开单、可导出，其成员的姓名/关系/头像/微信/生日/渠道/备注仍可通过既有 `PUT /members/:id` 更新。系统无更新账户手机号的接口，本变更不新增改号入口，「更新成员其它字段」不等于「可更新存量账户档案」。

## Capabilities

### New Capabilities

- `member-registration`: 移动端新客登记入口的录入与登记后落地——手机号前端同口径拦截、生日日期选择、登记成功后跳转 id 取自创建响应、「不存在」类提示的唯一来源。不重复定义后端判定规则，判定真值在 `barber-account`。

### Modified Capabilities

- `barber-account`: 「账户以手机号唯一标识」需求收紧——手机号格式从「仅 11 位原始串时判定」改为「无条件按归一化值判定大陆 11 位」，并补充存量非 11 位账户不受影响的边界场景。

## Impact

- **后端**：`backend/controllers/barber_account.go:79-82`（删除 `len(req.Phone) == 11` 守卫，判定下沉到 service）、`backend/services/barber_account_service.go`（`CreateAccountWithMember` 增加归一化后的 11 位判定）、`backend/services/barber_account_service_test.go`（新增格式与存量兼容单测）。`backend/utils/barber_phone.go` 只复用不修改。
- **移动端**：`mobile/src/views/barber/Register.vue`（手机号判定、生日选择器、跳转 id、防御）、`mobile/src/utils/barber.js`（前端唯一一份手机号判定）、`mobile/src/utils/messages.js`（新增，文案唯一来源）、`mobile/src/utils/request.js`（404 语义 fallback 走常量）、`mobile/components.d.ts`（Vant 组件按需注册自动重写）。
- **新增脚本**：`backend/scripts/smoke-member-registration.sh`（登记链路冒烟，一条命令可重复执行）。
- **接口契约**：`POST /accounts` 的错误语义收紧（原本能通过的 8/10 位号与含字母串改为返回业务码 `400`），请求与成功响应结构不变；`POST /members`、`GET /members/:id`、`GET /accounts/:id` 契约不变。
- **数据**：无表结构变更、无迁移、无存量数据清洗。
- **不受影响**：PC 端交互（`frontend/`）、账户-成员模型、`POST /members` 家庭成员流程、详情接口查询逻辑。
