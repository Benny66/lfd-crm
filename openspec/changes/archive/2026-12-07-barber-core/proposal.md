## Why

基座（lfd-crm）目前只提供 RBAC、部门、字典、日志、数据范围等通用能力，没有任何业务模块。理发店 PRD（`docs/理发店/PRD-理发店AI客户关系管理系统.md` v1.2）定义了 11 个模块的完整 MVP，但一次性实现全部模块风险过大、返工成本高。

本次只做**首个垂直切片**：把「客户档案 → 开单结算 → 储值/次卡/积分变动 → 存量余额导入」这条主干打通，并跑通基座的 `make gen / test / lint / smoke` 全链路。目的是让业务数据先能跑起来，同时验证基座承载业务模块的能力，为后续模块（理发记录、预约、报表、预测）提供可复制的范式。

选择这条主干的原因：账户与成员双层结构是 PRD 全部模块的数据地基（资产在账户层、行为在成员层），订单结算是储值/积分/次卡唯一的发生入口，存量导入是门店上线第一天就必须完成的动作（否则账实不符）。这四块做完，后续模块都是往上挂行为数据。

## What Changes

**新增业务模块（后端 + 双端页面）**

- 账户（手机号唯一）与成员（实际到店的人）双层档案，含理发偏好、同意留痕
- 服务项目与门店配置（门店主体类型、储值消耗顺序、积分规则、成员数上限）
- 订单开单与结算：支付方式由店员手工登记，支持储值本金/赠送金/次卡/组合支付
- 储值充值、余额变动流水、次卡（按项目计次、扣减次数）
- 积分规则、积分发放与积分流水
- 存量储值余额导入（Excel/CSV）：模板下载、逐行校验、预览确认、期初流水、幂等、24 小时整批回滚

**明确不做（留给后续变更）**

- 理发记录与照片存档（含对象存储）
- 预约管理与提醒
- 五张统计报表、预测与流失评分、唤醒名单
- 积分兑换商品与核销
- 成员迁出、账户换号、账户合并与注销
- 多店隔离（本次单店，业务表不带 `store_id`）
- 手机号字段级加密（本次只做展示脱敏）

## Capabilities

### New Capabilities
- `barber-account`: 账户（手机号唯一）与成员档案双层结构、成员偏好、同意留痕、手机号查重与脱敏展示
- `barber-catalog`: 服务项目与门店配置（主体类型、储值消耗顺序、积分规则、成员数上限）
- `barber-order`: 订单开单、手工支付登记、组合支付、退款与回滚
- `barber-stored-value`: 储值充值、余额变动流水、次卡购买与扣次
- `barber-points`: 积分规则、积分发放、积分流水与余额一致性校验
- `barber-import`: 存量储值余额导入（模板、校验、预览、期初流水、幂等、回滚）

### Modified Capabilities

无。本次不修改基座已有能力的需求，仅在 `database.go` 的 AutoMigrate 与权限声明块追加新模块条目。

## Impact

**后端（backend/）**

- 新增 models：`BarberAccount`、`BarberMember`、`BarberMemberPreference`、`BarberConsentLog`、`BarberServiceItem`、`BarberStoreConfig`、`BarberOrder`、`BarberOrderItem`、`BarberOrderPayment`、`BarberRecharge`、`BarberBalanceLedger`、`BarberPointsLedger`、`BarberPointsRule`、`BarberCard`、`BarberCardUsage`、`BarberImportBatch`、`BarberImportRow`
- 新增 controllers / services / router 分组，权限码注册进 `initBaseData`
- 新增 `utils` 工具：手机号脱敏、金额分（整数）换算、单据号生成
- 新增定时校验任务：积分余额与流水一致性（复用基座无框架，手写 goroutine + ticker 或后续接入）

**前端（frontend/，Element Plus 管理后台）**

- 新增 `views/barber/` 下的账户与成员、订单、储值、积分、导入、配置页面
- 路由按 menu-grouping 归入「理发店」分组

**移动端（mobile/，Vant 店员 H5）**

- 新增 `views/barber/` 下的新客登记、查档、开单、充值页面

**依赖**

- 不新增依赖。Excel 导入导出复用已登记的 `github.com/xuri/excelize/v2`；手机号脱敏与金额换算用标准库。

**验证**

- `make test`（含 guard 护栏）、`make lint`、`make smoke` 必须全绿
- 新增冒烟脚本覆盖：登记 → 开单 → 储值扣减 → 积分发放 → 导入回滚
