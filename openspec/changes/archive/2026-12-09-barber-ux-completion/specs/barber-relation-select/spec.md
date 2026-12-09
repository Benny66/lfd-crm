## ADDED Requirements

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
