# consume-workflow Specification

## Purpose

TBD - created by archiving change fix-consume-workflow-linkage. Update Purpose after archive.

## Requirements

### Requirement: PC 一次消费统一录入入口
系统 MUST 在 PC 管理端提供一个「一次消费」统一录入入口，字段沿用移动端 Checkout（`member_id`、`stylist_id`、`order_source`、`items`、`payments`、`remark`），其中 `items` 为服务项目与数量/折扣，`payments` 为支付方式拆分（含次卡的 `card_id` / `card_times`）。该入口 MUST NOT 提供积分数、积分余额或账户余额的输入项。

该入口 MUST 复用既有权限码，MUST NOT 新增权限码：提交动作挂 `orders:create`，既有单独新增理发记录入口继续挂 `haircut_records:create`，列表沿用各自 `:view` 权限与数据范围（**推断，待确认**：新路由是否同时叠加 `haircut_records:create` 依据为复用移动端 Checkout 同款后端接口，待原型评审；若否决需新增权限码、菜单与 RBAC 数据，并另定支付校验口径）。

#### Scenario: 入口字段与移动端一致
- **WHEN** 店员在 PC 打开「一次消费」入口
- **THEN** 表单 MUST 提供成员、发型师、服务项目、支付方式拆分与备注字段，字段口径与移动端 Checkout 一致，且 MUST NOT 出现积分数或余额输入项

#### Scenario: 客户端传入积分或余额字段被忽略
- **WHEN** 客户端在请求体中额外携带 `points_earned`、`points_balance`、`principal_balance`、`gift_balance` 等字段
- **THEN** 服务端 MUST 忽略这些字段，积分与余额仍按既有规则生成，接口返回 HTTP 200 + 业务码 `200`

#### Scenario: 无开单权限提交被拒
- **WHEN** 不具备 `orders:create` 权限的用户提交一次消费
- **THEN** 接口返回 HTTP 403 + 业务码 `403`，message 为「您没有权限执行此操作」，MUST NOT 生成任何数据

### Requirement: 单事务原子生成订单、理发记录与积分流水
系统 MUST 在**单个 GORM 事务**内完成一次消费的全部写入：开单 + 支付（余额流水、成员统计、积分发放）+ 理发记录写入并关联订单。任一步失败 MUST 整体回滚，订单、订单明细/支付/余额流水、理发记录、积分流水与成员统计 MUST 全部无新增或变动。

生成结果 MUST 满足：订单为「已支付」；理发记录的 `order_id` MUST 指向该订单；积分流水的 `ref_no` MUST 等于该订单的 `order_no`。

#### Scenario: 一次消费成功三类数据各新增一条
- **WHEN** 店员提交合法的成员、发型师、服务项目与支付方式拆分
- **THEN** 订单表新增 1 条已支付订单、理发记录表新增 1 条且 `order_id` 指向该订单、积分流水新增对应记录且 `ref_no` 等于订单号；事务返回 HTTP 200 + 业务码 `200`

#### Scenario: 积分按实收元数取整发放并含首单奖励
- **WHEN** 实收 12800 分、消费规则为 1 元 = 1 积分、该成员为首单且首单奖励 50 积分启用
- **THEN** 积分流水新增来源 `消费` 的 128 积分与来源 `首单` 的 50 积分两条记录，订单 `points_earned` MUST 为 178，均关联该订单号

#### Scenario: 储值不足时整体回滚
- **WHEN** 支付拆分所需储值金额超过账户本金与赠送金可用合计
- **THEN** 接口返回 HTTP 200 + 业务码 `400`，message 为「储值余额不足，差额 X 元」；订单、理发记录、积分流水、余额流水 MUST 全部无新增，账户余额 MUST NOT 变动

#### Scenario: 积分超上限时整体回滚
- **WHEN** 按规则发放后账户积分余额将超过积分上限
- **THEN** 接口返回 HTTP 200 + 业务码 `400`，message 为「账户积分余额将超过上限 N」；订单、理发记录、积分流水、余额流水 MUST 全部无新增，账户积分余额 MUST NOT 变动

#### Scenario: 理发记录校验失败时整体回滚
- **WHEN** 服务项目已下架、发型师停用或理发记录其他必填校验失败
- **THEN** 接口返回 HTTP 200 + 业务码 `400`，MUST NOT 产生订单、余额流水、积分流水或理发记录；任何已写入的成员统计 MUST 回滚

#### Scenario: 支付拆分合计不等时整体回滚
- **WHEN** 各支付方式金额合计不等于订单实收金额
- **THEN** 接口返回 HTTP 200 + 业务码 `400`，message 指明支付合计与实收不一致；三类数据 MUST 全部无新增

### Requirement: 积分由服务端按既有规则生成且幂等
积分 MUST 由服务端按 `barber-points` 既有规则生成（实收金额取整 + 首单奖励），接口 MUST NOT 接受客户端传入的积分数或积分余额作为写入值。发放幂等键 MUST 沿用 `source|refNo|ruleKey|memberID`。

#### Scenario: 重复触发发放不重复加积分
- **WHEN** 同一订单号的积分发放逻辑被重复执行
- **THEN** 账户积分余额 MUST 只增加一次，积分流水 MUST 只有对应来源的记录各一条，幂等键相同不产生第二条

### Requirement: 编辑按订单幂等就地更新

系统 MUST 支持以订单 `id`（或 `order_no`）为消费幂等键进行编辑：编辑 MUST 就地更新已有订单与关联理发记录，MUST NOT 新建订单、新建理发记录或重复发放积分。待支付订单（`status = pending`）MUST 允许修改服务项目、数量与折扣，服务端 MUST 重算应收金额并保持实收为 0。已支付订单 MUST 仅允许修改备注，金额与订单明细 MUST NOT 被修改。成员、发型师与支付方式在任何状态下 MUST NOT 通过编辑接口变更。

#### Scenario: 编辑就地更新不新建任何记录
- **WHEN** 店员以已有订单 id 提交一次消费编辑，仅修改备注与理发档案字段
- **THEN** 订单、理发记录、积分流水数量 MUST 不变，积分流水 MUST NOT 新增；订单备注与理发档案字段 MUST 更新，金额与项目 MUST 保持原值

#### Scenario: 待支付订单修改项目与折扣
- **WHEN** 店员对待支付订单提交编辑，把「男士精剪 ×1」改为「男士精剪 ×2」并把折扣改为 8 元
- **THEN** 订单明细与应收按新输入重算，`paid_cents` 仍为 0，订单与理发记录各仍为 1 条，积分流水不新增

#### Scenario: 待支付订单改动后金额可对账
- **WHEN** 待支付订单编辑保存后再去结算
- **THEN** 结算页应收等于编辑后的重算金额，支付拆分合计必须能与之配平

#### Scenario: 编辑已支付订单试图改金额或项目被拒
- **WHEN** 店员以已支付订单 id 提交编辑并携带金额或项目修改
- **THEN** 接口返回 HTTP 200 + 业务码 `400`，message 为「已支付订单不允许修改金额与项目」，订单与理发记录数据 MUST NOT 变更

#### Scenario: 编辑不得变更成员与支付方式
- **WHEN** 店员提交编辑并携带不同的 `member_id`、`stylist_id` 或支付方式
- **THEN** 这些字段 MUST NOT 生效，订单归属与支付记录保持原值

#### Scenario: 重复保存同一订单不重复生成
- **WHEN** 店员对同一 order_no 连续保存两次
- **THEN** 订单表与理发记录表各 MUST 只有一条，积分流水幂等键相同 MUST 只产生一条，三类列表数量 MUST 保持一致

### Requirement: 三类列表立即可查且口径一致
一次消费成功后，订单、理发记录、积分流水三类列表 MUST 能立即查到本次生成的数据，数量与关联字段 MUST 一致：理发记录 `order_id` 指向该订单，积分流水 `ref_no` 等于该订单号。列表 MUST 沿用各模块既有数据范围配置。

#### Scenario: 保存后三个列表均可查到本次数据
- **WHEN** 一次消费成功后分别打开订单列表、理发记录列表与积分流水列表
- **THEN** 三个列表 MUST 各能查到本次生成的数据且数量各为 1，订单号在订单、理发记录（`order_id` 对应订单）与积分流水（`ref_no`）之间一致

#### Scenario: 发型师数据范围一致
- **WHEN** 仅具备发型师角色（数据范围 self）的账号查询三类列表
- **THEN** 三个列表 MUST 只返回 `stylist_id` 等于本人的记录，数量口径一致

#### Scenario: 浏览器核对三列表数量一致
- **WHEN** 需求方在浏览器完成一次消费保存后，分别刷新订单、理发记录、积分流水三个列表，并对该订单再次保存一次
- **THEN** 三个列表 MUST 各显示本次数据 1 条且订单号一致，再次保存后各列表数量 MUST 不变，不得出现重复记录

### Requirement: 保留既有单独新增理发记录能力且不迁移历史数据
系统 MUST 保留既有「先记录后补单」的单独新增理发记录能力，其 `order_id` MUST 继续允许为 0。系统 MUST NOT 迁移或清洗历史理发记录，也 MUST NOT 修改订单模型以增加反向理发 id（理发→订单仍为单向关联）。

#### Scenario: 既有单独新增理发记录仍可用
- **WHEN** 店员通过原理发记录新增入口保存一条不关联订单的记录
- **THEN** 记录 MUST 保存成功且 `order_id` 为 0，后续编辑可补填订单，行为与本次变更前一致

#### Scenario: 历史数据不被改写
- **WHEN** 本次变更上线后查询既有的理发记录
- **THEN** 历史记录的 `order_id` 与字段 MUST 保持原值，MUST NOT 被批量补单或清洗
