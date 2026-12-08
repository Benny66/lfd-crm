## Why

H5 店员端登录后的首页只有两组 `van-cell` 列表（理发店 5 项 + 常用功能 2 项），既看不出今天的经营情况，也没有一个随手可达的开单入口。店员每次开单都要「成员查档 → 搜手机号 → 进详情 → 找开单」，而且开单页与中间的客户页都留在路由栈里，结算完成返回时会一层层往回退，下一位客人只能从头点一遍。

## What Changes

- 首页从「入口列表」改为「今日工作台」：顶部问候、今日三个指标（单数 / 实收 / 待支付）、四宫格快捷入口、今日最近 5 单。
- 新增底部五格导航（首页 / 客户 / 开单 / 订单 / 我的），中间一格为凸起的开单按钮。
- 新增订单页：今日与近 7 天两个区间，卡片式列表，点单进入对应客户详情。
- 开单链路改为替换式跳转：选客户 → 客户详情 → 开单结算三段互相 `replace`，结算成功后落到客户详情，此时栈里只剩「首页 + 客户详情」，任意返回都回到首页。
- 后端新增 `GET /api/orders/today-summary`，一条聚合查询返回今日单数、实收、待支付单数，沿用 `orders:view` 与订单数据范围（发型师只统计自己经手的单）。

## Capabilities

### New Capabilities

- `mobile-workbench`: H5 店员端的今日工作台首页、底部五格导航、订单页与开单流程的返回语义。

### Modified Capabilities

无。后端只新增一个只读聚合接口，不改任何既有接口的请求或响应语义。

## Impact

- 后端：`router/router.go`、`controllers/barber_order.go`、`services/barber_order_service.go`。
- 移动端：`mobile/src/views/Home.vue`、`mobile/src/router/index.js`、`mobile/src/components/`、`mobile/src/api/index.js`、`mobile/src/views/barber/{Checkout,MemberSearch,MemberDetail,Register}.vue`、新增 `mobile/src/views/barber/Orders.vue`。
- 不影响 PC 前端（`frontend/`）与既有权限码集合（`orders:view` 已注册）。
- 发型师没有 `orders:create`，中间按钮对其显示为「记一笔」，进入客户选择后落到理发记录表单。
