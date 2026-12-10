# dashboard Specification

## Purpose

TBD - created by archiving change dashboard-landing. Update Purpose after archive.

## Requirements

### Requirement: 仪表盘是登录后的默认落点

系统 SHALL 在登录成功、访问根路径 `/` 时优先落到 `/dashboard`，前提是当前用户拥有 `dashboard:view`。

#### Scenario: 有仪表盘权限的账号登录
- **WHEN** 店长（具备 `dashboard:view`）登录成功
- **THEN** 直接进入 `/dashboard`，页面标题为「概览」

#### Scenario: 无仪表盘权限的账号登录
- **WHEN** 发型师（不具备 `dashboard:view`）登录成功
- **THEN** 落到菜单顺序第一个有权限的可见页面，不出现空白页或 403

#### Scenario: 一个权限都没有的账号登录
- **WHEN** 已登录用户不具备任何菜单权限
- **THEN** 落到 `/403`，提示无可用菜单，不出现重定向死循环

#### Scenario: 直接访问仪表盘但无权限
- **WHEN** 发型师在地址栏直接输入 `/dashboard`
- **THEN** 被重定向到 `/403`，接口同样返回 403

### Requirement: 仪表盘位于菜单首位

仪表盘 SHALL 作为独立分组出现在侧边栏第一个位置，分组标题为「概览」，叶子页为 `/dashboard`。

#### Scenario: 有权限的账号看到仪表盘菜单
- **WHEN** 具备 `dashboard:view` 的用户登录
- **THEN** 侧边栏第一组是「概览」，其下「仪表盘」处于选中态

#### Scenario: 无权限的账号看不到该菜单
- **WHEN** 不具备 `dashboard:view` 的用户登录
- **THEN** 侧边栏不出现「概览」分组，其余分组顺序不变

### Requirement: 仪表盘展示今日经营概览

仪表盘 SHALL 展示今日单数、今日实收、待支付单数三个指标，口径与订单页今日汇总完全一致（按支付时间统计已支付与部分退款订单，待支付按创建时间统计）。

#### Scenario: 今日指标与订单页一致
- **WHEN** 当天有 3 单已支付、实收 1200 元、1 单待支付
- **THEN** 仪表盘显示单数 3、实收 1200.00、待支付 1

#### Scenario: 当天没有任何订单
- **WHEN** 当天没有订单
- **THEN** 三个指标都显示 0，不显示空白或报错

### Requirement: 仪表盘展示近 7 日营收趋势

仪表盘 SHALL 展示近 7 天（含今天）的每日营收与单数趋势，缺失日期补 0，最后一个点必须等于「今日」卡片数据。

#### Scenario: 趋势覆盖完整 7 天
- **WHEN** 打开仪表盘
- **THEN** 趋势图有 7 个数据点，日期连续，最后一天是今天

#### Scenario: 中间某天没有营业
- **WHEN** 7 天中有两天没有任何已支付订单
- **THEN** 这两天的值显示 0，而不是缺失该点使折线断开

#### Scenario: 今日数据与趋势末点一致
- **WHEN** 今日实收为 1200 元
- **THEN** 趋势最后一个点的实收也是 1200 元，两处不打架

### Requirement: 仪表盘提供待办入口

仪表盘 SHALL 在待支付单数大于 0 时提供进入订单页的入口，点击后跳转 `/barber/order`。

#### Scenario: 有待支付订单
- **WHEN** 今日待支付单数为 1
- **THEN** 待办卡显示「1 单待支付」并可点击跳转订单页

#### Scenario: 没有待支付订单
- **WHEN** 今日待支付单数为 0
- **THEN** 待办卡显示「今日待办已清空」，不可点击

### Requirement: 概览接口受权限与数据范围约束

后端 SHALL 提供 `GET /api/dashboard/overview`，要求 `dashboard:view`，并按订单数据范围收窄统计。

#### Scenario: 有权限的请求
- **WHEN** 具备 `dashboard:view` 的用户调用该接口
- **THEN** 返回 200，包含今日汇总与 7 日趋势

#### Scenario: 无权限的请求
- **WHEN** 不具备 `dashboard:view` 的用户调用该接口
- **THEN** 返回 403，不返回任何统计数字

#### Scenario: 数据范围收窄
- **WHEN** 用户的数据范围限定到某个部门
- **THEN** 统计只覆盖范围内的订单，与订单今日汇总接口结果一致

### Requirement: 权限码与默认授权

系统 SHALL 新增权限码 `dashboard:view`，「查看仪表盘」，类型 api。
默认授权：店长（manager）、前台（receptionist）具备；发型师（stylist）不具备；超管直通。

#### Scenario: 新建库的默认角色
- **WHEN** 全新部署首次启动
- **THEN** 店长与前台角色包含 `dashboard:view`，发型师角色不包含

#### Scenario: 老库升级自动补授
- **WHEN** 已有数据库首次升级到包含本变更的版本
- **THEN** 店长与前台自动获得 `dashboard:view`，无需人工勾选

#### Scenario: 店主事后手工取消不被回补
- **WHEN** 升级后店主在角色管理里取消店长的 `dashboard:view`，然后重启服务
- **THEN** 该权限保持取消状态，不被启动逻辑重新授予

### Requirement: 接口失败时页面可用

仪表盘 SHALL 在概览接口失败时展示错误提示，不出现白屏或整页卡死。

#### Scenario: 接口 500
- **WHEN** 概览接口返回 500
- **THEN** 页面显示「加载失败，点击重试」，其余布局保持
