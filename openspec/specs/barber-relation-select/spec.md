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
