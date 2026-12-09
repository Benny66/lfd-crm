# mobile-workbench Specification

## Purpose

TBD - created by archiving change mobile-staff-workbench. Update Purpose after archive.

## Requirements

### Requirement: 首页为今日工作台

H5 店员端登录后的首页 MUST 为工作台形态，自上而下依次是问候区、今日概览、快捷入口宫格、今日订单流；MUST NOT 再以纯入口列表作为首页主体。快捷入口宫格 MUST 渲染当前用户有权进入的全部入口（最多 6 个），MUST NOT 按固定条数截断。

#### Scenario: 店长登录后进入工作台
- **WHEN** 持有 `reports:view` 与 `orders:view` 的店长登录 H5 端并进入 `/`
- **THEN** 首页显示问候区（店名与当前用户名）、三项今日指标、全部有权限的快捷入口、今日最近订单卡片

#### Scenario: 高权限账号看到全部入口
- **WHEN** 持有 `orders:create`、`members:view`、`members:create`、`recharges:create`、`haircut_records:create`、`orders:view` 的超管打开首页
- **THEN** 宫格展示「开单」「客户查档」「新客登记」「储值充值」「记一笔」「全部订单」六个入口，不得有入口被静默截断

#### Scenario: 今日无订单
- **WHEN** 今日尚无任何已支付订单
- **THEN** 概览三项显示为 0 与 ¥0.00，今日订单区域显示「今天还没有开单」并给出开单按钮

#### Scenario: 概览接口失败
- **WHEN** 今日概览接口返回非 200 或网络失败
- **THEN** 三个指标显示「—」，页面其余部分正常渲染，不弹出阻断性错误

#### Scenario: 今日订单流数量上限
- **WHEN** 今日订单多于 5 笔
- **THEN** 首页只展示最近 5 笔，并提供「查看全部」跳转到订单页

### Requirement: 今日概览接口

后端 MUST 提供 `GET /api/orders/today-summary`，返回今日的订单数、实收金额（分）、待支付单数；该接口 MUST 沿用 `orders:view` 权限码与订单数据范围过滤。

#### Scenario: 有权限的用户读取今日概览
- **WHEN** 持有 `orders:view` 的用户携带有效 token 请求该接口
- **THEN** 返回 `{ order_count, paid_cents, pending_count }`，HTTP 200，业务码 200

#### Scenario: 发型师只统计自己经手的订单
- **WHEN** 数据范围被限定为本人（`stylist_id` 等于其员工 id）的发型师请求该接口
- **THEN** 三个数字只包含本人经手的订单

#### Scenario: 无权限访问
- **WHEN** 不持有 `orders:view` 的用户请求该接口
- **THEN** 返回 HTTP 403，业务码 403

#### Scenario: 未登录访问
- **WHEN** 请求未携带 token
- **THEN** 返回 HTTP 401，业务码 401

### Requirement: 底部五格导航

H5 端 MUST 在五个根页面（首页、客户、开单、订单、我的）底部展示五格导航，中间一格为凸起圆形开单按钮；二级页面 MUST NOT 展示该导航。

#### Scenario: 根页面展示导航
- **WHEN** 用户位于 `/`、`/barber/members`、`/barber/orders`、`/mine` 任一页面
- **THEN** 底部导航可见，当前页对应的格子为选中态

#### Scenario: 二级页面隐藏导航
- **WHEN** 用户进入客户详情、开单结算、理发记录等二级页面
- **THEN** 底部导航不渲染，页面底部无空白占位

#### Scenario: 点击中间开单按钮
- **WHEN** 持有 `orders:create` 的用户点击中间凸起按钮
- **THEN** 进入客户选择页，选中客户后进入开单结算

#### Scenario: 无开单权限时的中间按钮
- **WHEN** 不持有 `orders:create` 的用户（如发型师）查看底部导航
- **THEN** 中间按钮文案为「记一笔」，点击进入客户选择，选中客户后进入理发记录表单

### Requirement: 订单页

H5 端 MUST 提供订单页，支持「今日」与「近 7 天」两个区间切换，以卡片形式列出订单的时间、客户、发型师、金额与状态，点击卡片 MUST 进入该笔订单的详情页。订单页 MUST 支持按状态筛选，且筛选条件 MUST 与区间同时生效。

#### Scenario: 默认展示今日订单
- **WHEN** 用户首次打开订单页
- **THEN** 默认选中「今日」，列出今日订单，按时间倒序

#### Scenario: 切换到近 7 天
- **WHEN** 用户点击「近 7 天」
- **THEN** 列表刷新为最近 7 天订单，保留同样的卡片结构

#### Scenario: 点击订单卡片
- **WHEN** 用户点击某笔订单卡片
- **THEN** 进入该笔订单的详情页，可看到本单项目明细、支付拆分与状态

#### Scenario: 只看待支付订单
- **WHEN** 用户将状态筛选切到「待支付」
- **THEN** 列表只返回待支付订单，条数与后端 total 一致

#### Scenario: 空列表
- **WHEN** 所选区间与状态下没有订单
- **THEN** 展示空状态文案，不显示分页加载器

### Requirement: 开单链路的返回语义

开单流程中的客户选择页、客户详情页、开单结算页 MUST 以替换方式互相跳转，使三者最多只占一个历史位置；结算成功后 MUST 落到客户详情，此后任意返回 MUST 回到来源 tab（通常为首页）。

#### Scenario: 从中间按钮开单后返回
- **WHEN** 用户从首页点中间开单、选客户、完成结算，再在客户详情点返回
- **THEN** 回到首页，而不是回到开单页或客户选择页

#### Scenario: 结算成功落点
- **WHEN** 结算接口返回成功
- **THEN** 页面替换为当前客户详情，浏览器返回键与导航返回都指向首页

#### Scenario: 结算失败
- **WHEN** 结算接口返回业务错误
- **THEN** 停留在开单页并展示错误提示，历史栈不变

#### Scenario: 从客户 tab 开单后返回
- **WHEN** 用户从客户 tab 搜到客户、进详情、开单结算成功后返回
- **THEN** 回到客户 tab，而不是回到结算页

### Requirement: 快捷入口与权限一致

首页四宫格与底部导航的每个入口 MUST 按当前用户权限决定是否可用；无权限的入口 MUST 不展示或置为不可点击，MUST NOT 让用户点进去后看到 403 页面。

#### Scenario: 发型师查看首页宫格
- **WHEN** 只持有 `members:view`、`orders:view`、`service_items:view`、`haircut_records:*` 的发型师查看首页
- **THEN** 宫格只展示「客户查档」「记一笔」「我的记录」等其有权进入的入口

#### Scenario: 前台查看首页宫格
- **WHEN** 持有 `orders:create`、`members:create` 的前台查看首页
- **THEN** 宫格展示「开单」「新客登记」「客户查档」「储值充值」四个入口

### Requirement: 移动端禁止手输主键

H5 端所有需要指向账户、成员、订单等业务实体的输入 MUST NOT 要求用户手输数据库主键（数字 ID）。没有携带上下文的入口 MUST 先进入「选客户」流程，选中后带 `account_id` / `member_id` 进入目标页。

#### Scenario: 余额流水页没有客户
- **WHEN** 用户直接进入余额流水页且 URL 未带 `account_id`
- **THEN** 页面显示「请先选择客户」并提供选择入口，不得出现「输入账户ID」输入框

#### Scenario: 从成员详情进入流水
- **WHEN** 用户从成员详情进入余额流水
- **THEN** 页面顶部显示当前客户称呼与脱敏手机号，流水直接按该账户加载

#### Scenario: 列表不展示账户主键
- **WHEN** 成员查档列表返回数据
- **THEN** 列表项 MUST 展示账户称呼或脱敏手机号，MUST NOT 展示「账户 31」这类主键数字

### Requirement: 移动端触控目标与表单复用

H5 端可点击控件的视觉高度 MUST 不小于 44px，同一行内的可点击控件数量 MUST 不超过 3 个；账户与成员的选择 MUST 复用统一组件，MUST NOT 在各页面重复实现成员下拉与防抖逻辑。

#### Scenario: 结算页选择支付方式
- **WHEN** 用户在开单结算页添加支付方式
- **THEN** 每个支付方式按钮高度不小于 44px，5 种方式以网格或弹层呈现，不挤在单行内

#### Scenario: 结算页服务项目过多
- **WHEN** 上架服务项目超过 8 个
- **THEN** 项目区以限高容器内部滚动，并提供关键字过滤，用户不必滚动整页才能到达支付区

#### Scenario: 新增页面需要选成员
- **WHEN** 任意 H5 页面需要用户选择成员
- **THEN** 该页面 MUST 复用统一的成员选择逻辑，不得自行写一套拉取与防抖

### Requirement: 移动端订单详情

H5 端 MUST 提供订单详情页，展示订单号、客户、发型师、状态、项目明细、支付拆分与关联流水；持有 `orders:refund` 权限的用户 MUST 能在该页发起整单退款。

#### Scenario: 从订单页进入详情
- **WHEN** 用户在订单页点击某笔订单
- **THEN** 进入订单详情页，展示本单项目明细与支付拆分，返回回到订单页

#### Scenario: 有退款权限
- **WHEN** 持有 `orders:refund` 的用户打开已支付订单详情
- **THEN** 页面提供「整单退款」入口，二次确认后提交并刷新状态

#### Scenario: 无退款权限
- **WHEN** 不持有 `orders:refund` 的用户打开已支付订单详情
- **THEN** 页面不渲染退款入口

#### Scenario: 从详情看客户档案
- **WHEN** 用户在订单详情点击「查看客户」
- **THEN** 进入该成员详情页，返回回到订单详情
