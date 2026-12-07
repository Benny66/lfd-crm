# member-registration Specification

## Purpose

TBD - created by archiving change fix-member-registration. Update Purpose after archive.

## Requirements

### Requirement: 登记手机号由前端按大陆 11 位同口径拦截
移动端新客登记页在提交前 MUST 判定手机号是否为大陆 11 位（`^1[3-9]\d{9}$`）。判定 MUST 基于归一化值——先去除首尾空白与空格、短横线、中英文括号，再匹配；MUST NOT 依赖原始输入串的长度。拦截时 MUST 只提示「请输入 11 位手机号」，并 MUST NOT 发出 `POST /accounts` 请求。

需要替换的现有实现（`mobile/src/views/barber/Register.vue`）：提交前长度校验在 `:108-109`（`form.phone.trim().length !== 11`），失焦查重早退在 `:92-93`（`if (phone.length !== 11) return`）。这两处 MUST 改为调用同一判定函数，MUST NOT 再以 `length !== 11` 作为放行条件。

前端判定 MUST 与 `barber-account` 的「账户以手机号唯一标识」保持同口径（同一正则、同一归一化步骤），且前端 MUST 只有一处实现（`mobile/src/utils/barber.js`），页面 MUST NOT 内联正则或自行拼接判定。

前端放行 MUST NOT 被视为最终判定：最终判定由后端 `POST /accounts` 给出，前端拦截只用于减少无效请求与提前提示。

手机号输入框 MUST 保留 `maxlength="11"`（`mobile/src/views/barber/Register.vue:11`，`:12` 为 `required`），MUST NOT 用该属性替代格式判定（该属性只拦超长输入，不判断号段合法性）。因该属性存在，含空格或短横线的写法（如 `138 0000 0000`）在移动端会被截断为 11 个字符而无法完整录入，该形态的归一化放行只由后端链路覆盖，见 `barber-account` 的「格式判定基于归一化值」。

#### Scenario: 8 位或 10 位号码被拦截
- **WHEN** 店员在移动端登记页的手机号输入框填入 `13800000`（8 位）或 `1380000000`（10 位）并点击「保存并开单」
- **THEN** 页面 MUST 提示「请输入 11 位手机号」，MUST NOT 发出 `POST /accounts` 请求，且 MUST NOT 跳转到任何后续页面

#### Scenario: 含字母的号码被拦截
- **WHEN** 店员填入 `138abc` 或 `1380000a00` 并点击「保存并开单」
- **THEN** 页面 MUST 提示「请输入 11 位手机号」，MUST NOT 发出 `POST /accounts` 请求

#### Scenario: 11 位但非大陆号段被拦截
- **WHEN** 店员填入 `12345678901`（11 位，第二位不在 3-9）并点击「保存并开单」
- **THEN** 页面 MUST 提示「请输入 11 位手机号」，MUST NOT 发出 `POST /accounts` 请求

#### Scenario: 合法号码放行并提交
- **WHEN** 店员填入 `13800000000`（合法大陆 11 位）并点击「保存并开单」
- **THEN** 页面 MUST 发出 `POST /accounts` 请求，且 MUST NOT 出现「请输入 11 位手机号」提示

#### Scenario: 非法输入的提示文案只有一种
- **WHEN** 店员分别用 8 位号码、10 位号码、含字母串、11 位非大陆号段触发前端拦截
- **THEN** 四种情形提示的文案 MUST 完全一致，均为「请输入 11 位手机号」，MUST NOT 出现「手机号格式错误」「号码不合法」等第二种表述

### Requirement: 生日只允许通过日期选择录入
移动端登记页的生日字段 MUST 通过日期选择器录入，MUST NOT 提供可自由输入的文本框。选择器 MUST 产出 `yyyy-MM-dd` 格式字符串，MUST 允许留空（不选择时提交 MUST 不携带生日或携带 `null`）。

选择器的可选上限 MUST 为今天，MUST NOT 允许选择未来日期。生日选择 MUST NOT 改变原有必填性：生日始终可选。

#### Scenario: 点开生日为日期选择器且不可手输
- **WHEN** 店员在移动端登记页点击生日一行
- **THEN** MUST 弹出日期选择器（`van-popup` + `van-date-picker`），MUST NOT 出现可直接键入日期的输入光标，键盘输入 MUST 无法改变生日值

#### Scenario: 选择后回填并在详情页保持一致
- **WHEN** 店员在选择器中选定 `1990-05-20` 并确认，随后提交登记成功进入详情页
- **THEN** 登记页生日一行 MUST 显示 `1990-05-20`，且 `POST /accounts` 请求体中的 `birthday` MUST 为 `1990-05-20`，详情页展示的生日 MUST 与选择一致

#### Scenario: 可选上限为今天
- **WHEN** 店员打开日期选择器
- **THEN** 选择器 MUST 禁止选择晚于今天的日期（明天及以后不可选或不可确认），今天 MUST 可选

#### Scenario: 生日留空可提交
- **WHEN** 店员不打开生日选择器，直接提交登记
- **THEN** 请求体的 `birthday` MUST 为 `null` 或缺失，登记 MUST 成功，详情页生日 MUST 显示为空

### Requirement: 登记成功后跳转 id 取自创建接口响应
登记成功后跳转所用的成员 id MUST 取自创建接口的响应值：新建账户分支取 `POST /accounts` 响应的 `data.member_id`，新增家庭成员分支取 `POST /members` 响应的 `data.member_id`。MUST NOT 使用本地自增、手机号反查、路由遗留参数或任何前端推算值作为跳转 id。

响应未给出 `member_id` 时，页面 MUST NOT 发起跳转，MUST 就地提示登记已成功但跳转失败并保留当前页面数据，MUST NOT 用空值或 `undefined` 作为 id 发起详情请求。

#### Scenario: 新建账户后落地 id 等于响应值
- **WHEN** 店员完成新客登记，`POST /accounts` 返回 `code` 为 `200` 且 `data.member_id` 为 `128`
- **THEN** 跳转后的落地页 URL 中 `member_id` MUST 等于 `128`，且落地页请求 `GET /members/128` MUST 返回业务码 `200`

#### Scenario: 新增家庭成员后落地 id 同样取响应值
- **WHEN** 店员在命中已有账户后选择「新增家庭成员」并提交成功，`POST /members` 返回 `data.member_id` 为 `129`
- **THEN** 跳转后的落地页 URL 中 `member_id` MUST 等于 `129`

#### Scenario: 响应缺 member_id 时不跳转
- **WHEN** 创建接口返回 `code` 为 `200` 但 `data.member_id` 缺失或为 `0`
- **THEN** 页面 MUST NOT 跳转，MUST 就地提示，且 MUST NOT 发出 `GET /members/undefined`、`GET /members/0` 一类请求

#### Scenario: 登记成功后的落地页无「客户不存在」类提示
- **WHEN** 店员完成一次新客登记并进入落地页
- **THEN** 落地页 MUST NOT 出现「客户不存在」「成员不存在」「账户不存在」任一类提示，页面 MUST 正常展示成员姓名与账户信息

### Requirement: 「不存在」类提示有唯一来源并与后端语义对齐
移动端「不存在」类提示文案 MUST 只有一处定义（`mobile/src/utils/messages.js`），页面与拦截器 MUST NOT 各自硬编码第二处措辞。

详情类请求失败时的提示 MUST 优先直接使用后端返回的 `message`；后端未给出 `message` 时 MUST 回落到该常量，常量取值 MUST 为后端现有表述「成员不存在」，MUST NOT 出现「客户不存在」这一后端并不存在的措辞。

#### Scenario: 后端给出 message 时直接展示后端文案
- **WHEN** `GET /members/:id` 返回业务码 `404`、HTTP 状态码 `200`、`message` 为「成员不存在」
- **THEN** 页面提示 MUST 为「成员不存在」，MUST NOT 被前端改写为「客户不存在」或其它措辞

#### Scenario: 全代码库只有一处「不存在」类文案定义
- **WHEN** 在 `mobile/src` 下检索「不存在」类提示文案
- **THEN** 命中 MUST 只有 `mobile/src/utils/messages.js` 一处文案定义（注释不计），页面文件与 `mobile/src/utils/request.js` MUST NOT 出现硬编码的「不存在」提示串
