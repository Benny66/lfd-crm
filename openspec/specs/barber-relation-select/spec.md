# barber-relation-select Specification

## Purpose

TBD - created by archiving change barber-relation-select. Update Purpose after archive.

## Requirements

### Requirement: 账户列表检索接口

系统 SHALL 提供 `GET /api/accounts` 用于按人检索会员账户，权限码为 `accounts:view`。

接口 MUST 支持以下查询参数：

| 参数 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `keyword` | string | 空 | 同时模糊匹配账户称呼、账户手机号、该账户下成员姓名 |
| `page` | int | 1 | 页码，从 1 开始 |
| `page_size` | int | 20 | 每页条数，上限 50 |

返回项 MUST 为账户摘要，字段为 `id`、`title`、`phone_masked`（脱敏手机号）、`level`、`member_count`、`member_names`（最多 3 个姓名）、`principal_balance_cents`、`gift_balance_cents`、`points_balance`。账户手机号 MUST NOT 以明文返回。

`keyword` 为空时 MUST 按创建时间倒序返回全部账户；`keyword` 非空但无命中时 MUST 返回空列表与 `total=0`，不得报错。

#### Scenario: 按成员姓名检索账户

- **WHEN** 店员在账户选择器输入某位家庭成员的姓名片段
- **THEN** 系统返回该成员所属账户（即使账户称呼与手机号都不含该字符串），且返回项中的 `member_names` 包含该成员

#### Scenario: 按手机号检索账户

- **WHEN** 输入账户手机号的连续片段（如后四位）
- **THEN** 系统返回对应账户，`phone_masked` 按 `138****6015` 形式展示

#### Scenario: 无命中

- **WHEN** 输入一个不存在的关键词
- **THEN** 返回 `code=200`、空列表与 `total=0`，前端选择器展示「无匹配账户」而不是报错

#### Scenario: 分页上限

- **WHEN** 请求 `page_size=200`
- **THEN** 系统按上限 50 截断，返回 50 条

#### Scenario: 权限校验

- **WHEN** 没有 `accounts:view` 权限的用户请求该接口
- **THEN** 返回 403，且不返回任何账户数据

### Requirement: 关联实体必须使用可搜索选择器

业务表单中凡是引用账户或成员的字段，MUST 以可选择、可搜索的下拉控件呈现；MUST NOT 暴露「账户ID」「成员ID」这类数字输入框让员工手填主键。

选择器 MUST 满足：

- 账户选择器支持按账户称呼、手机号、成员姓名远程搜索，输入防抖不低于 300ms
- 成员选择器 MUST 依赖已选账户，只列出该账户下的成员；账户为空时禁用并提示先选账户
- 账户下仅有一个成员时，成员选择器 MUST 自动选中该成员，减少一次点击
- 搜索请求 MUST 做竞态保护：后发请求的结果不得被先发请求覆盖

#### Scenario: 购买次卡不再填 ID

- **WHEN** 店员打开「购买次卡」弹窗
- **THEN** 表单只出现账户选择器与经办成员选择器，不出现任何数字 ID 输入框；选择账户后成员下拉自动列出该账户成员

#### Scenario: 充值录入选择账户

- **WHEN** 店员打开「充值录入」并选择账户「唐家」
- **THEN** 经办成员自动加载「唐家」下的成员并默认选中本人，无需任何手填数字

#### Scenario: 积分与余额调整选择账户

- **WHEN** 店员打开「手工调整积分」或「手工调整余额」
- **THEN** 账户字段为可搜索选择器，选中后能直接看到账户称呼与脱敏手机号

#### Scenario: 新增家庭成员选择账户

- **WHEN** 店员从「新增家庭成员」入口打开表单
- **THEN** 账户字段为可搜索选择器，不再要求输入账户 ID

#### Scenario: 列表筛选按账户

- **WHEN** 店员在次卡 / 储值 / 积分列表的筛选区选择一个账户
- **THEN** 列表按该账户过滤；清空选择后恢复全部数据

#### Scenario: 唯一成员自动选中

- **WHEN** 所选账户下只有一个成员
- **THEN** 成员选择器自动填入该成员，员工无需再点一次

#### Scenario: 搜索竞态

- **WHEN** 员工快速连续输入导致两次搜索请求返回顺序颠倒
- **THEN** 界面展示最后一次输入对应的结果，不出现旧结果覆盖新结果

### Requirement: 订单列表按人检索

`GET /api/orders` MUST 支持 `keyword` 参数，同一次查询同时匹配消费者姓名、账户称呼与账户手机号；`keyword` 为空时行为与现状一致。检索 MUST 沿用 `orders:view` 权限与既有数据范围。

#### Scenario: 按成员姓名检索订单
- **WHEN** 持有 `orders:view` 的用户以 `keyword=唐糖` 请求订单列表
- **THEN** 返回该成员名下订单，条数与订单总数口径一致，HTTP 200

#### Scenario: 按账户称呼检索订单
- **WHEN** 用户以 `keyword=王家` 请求订单列表
- **THEN** 返回该账户下全部成员的订单

#### Scenario: 按手机号片段检索订单
- **WHEN** 用户以 `keyword=6001` 请求订单列表
- **THEN** 返回手机号包含该片段的账户下全部成员的订单

#### Scenario: 关键字无命中
- **WHEN** 用户以不存在的姓名请求订单列表
- **THEN** 返回空列表与 `total = 0`，HTTP 200，不报错

#### Scenario: 数据范围约束
- **WHEN** 数据范围被限定为本人（`stylist_id` 等于员工 id）的发型师使用 `keyword` 检索
- **THEN** 结果 MUST 只包含本人经手的订单

### Requirement: 列表展示账户称呼而非账户主键

成员、次卡、充值、余额流水、积分流水列表接口 MUST 返回账户称呼字段（`account_title`，为空时回落为该账户首位成员姓名）；对应表格列 MUST 展示称呼与脱敏手机号，MUST NOT 直接展示 `account_id` 数字。订单详情中的次卡支付 MUST 展示卡号与绑定项目名，MUST NOT 只展示 `card_id`。

#### Scenario: 成员列表显示账户称呼
- **WHEN** 用户打开客户档案列表
- **THEN** 「账户」列显示「王家 · 138\*\*\*\*6001」这类文案，不显示 `31`

#### Scenario: 次卡列表显示账户称呼
- **WHEN** 用户打开次卡列表
- **THEN** 「账户」列显示账户称呼与脱敏手机号

#### Scenario: 账户无称呼时的回落
- **WHEN** 账户 `title` 为空
- **THEN** 展示该账户首位成员的姓名，仍不展示主键

#### Scenario: 订单详情展示次卡信息
- **WHEN** 用户打开含次卡支付的订单详情
- **THEN** 支付拆分中展示「卡号 · 项目名」与扣减次数

#### Scenario: 前端筛选仍按账户主键传参
- **WHEN** 用户在选择器中选中某账户
- **THEN** 请求仍以 `account_id` 传参，接口契约不变
