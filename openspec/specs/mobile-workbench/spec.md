# mobile-workbench Specification

## Purpose

TBD - created by archiving change mobile-staff-workbench. Update Purpose after archive.

## Requirements

### Requirement: 首页为今日工作台

H5 店员端登录后的首页 MUST 为工作台形态，自上而下依次是问候区、今日概览、四宫格快捷入口、今日订单流；MUST NOT 再以纯入口列表作为首页主体。

#### Scenario: 店长登录后进入工作台
- **WHEN** 持有 `reports:view` 与 `orders:view` 的店长登录 H5 端并进入 `/`
- **THEN** 首页显示问候区（店名与当前用户名）、三项今日指标、四个快捷入口、今日最近订单卡片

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

H5 端 MUST 提供订单页，支持「今日」与「近 7 天」两个区间切换，以卡片形式列出订单的时间、客户、发型师、金额与状态，点击卡片进入该客户的详情页。

#### Scenario: 默认展示今日订单
- **WHEN** 用户首次打开订单页
- **THEN** 默认选中「今日」，列出今日订单，按时间倒序

#### Scenario: 切换到近 7 天
- **WHEN** 用户点击「近 7 天」
- **THEN** 列表刷新为最近 7 天订单，保留同样的卡片结构

#### Scenario: 点击订单卡片
- **WHEN** 用户点击某笔订单卡片
- **THEN** 进入该订单所属客户的详情页

#### Scenario: 空列表
- **WHEN** 所选区间没有订单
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
