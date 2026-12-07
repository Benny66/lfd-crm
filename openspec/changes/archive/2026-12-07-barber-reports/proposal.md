## Why

PRD 第 8 章把「五张报表」列为 MVP 交付项，店主每天要用它回答四个问题：今天赚了多少、客户在流失还是在增长、新客从哪来、下周大概会来多少人。当前系统只有明细列表（订单、储值、积分），没有任何汇总口径接口，也没有页面——店主只能靠导出 Excel 自己透视，「客单价」「会员渗透率」「流失率」这类指标每次口径都不一样。

同时 PRD 3.9.1 的 V1 规则版预测（个人平均到店间隔与项目基准加权融合）是 P0 能力，它是「沉睡/流失」判定与「预计到店人次」的共同底座，必须先落成可复用的计算引擎，否则客户流失统计无法与附录 A 的口径对齐。

## What Changes

- 新增「统计报表」页面与 5 个报表接口：客户统计、店铺统计、新用户统计、客户流失统计、预测下次到店统计。
- 统一时间区间筛选（今日/本周/本月/上月/自定义）与门店筛选位（单店场景固定为当前门店），店铺报表与客户规模指标支持环比/同比。
- 新增 V1 规则版预测引擎：个人平均间隔、项目基准间隔、加权融合、预测区间、置信度、30 天内到店概率；供预测报表与沉睡/流失判定共用。
- 所有报表统一响应结构：`summary`（卡片指标）+ `sections`（图表数据）+ `list`（明细分页）+ `meta`（区间、对比期、生成时间、模型版本）。
- 客户、流失、预测三张报表的明细列表支持分页与筛选，口径与汇总卡片一致（可对账）。
- 前端引入 `echarts` 做饼图/折线/热力图，按需注册图表类型；在 `deps.yaml` 登记。
- 新增权限码 `reports:view`；菜单叶子落到「数据」分组。

## Capabilities

### New Capabilities

- `barber-report`: 五张统计报表的指标口径、时间区间与对比规则、统一响应结构、明细与汇总对账要求。
- `barber-prediction`: 下次到店 V1 规则预测引擎（个人间隔、项目基准、加权、区间、置信度、30 天概率）与沉睡/流失判定口径。

### Modified Capabilities

无。

## Impact

- 后端新增：`services/barber_report_service.go`（5 张报表聚合）、`services/barber_predict_service.go`（预测引擎）、`controllers/barber_report.go`；`router.go` 5 条路由 + `DataScope` 豁免登记；`database.go` 新增 `reports:view`；`models/barber_order.go` 补 `paid_at` 索引（聚合查询热点）。
- 前端新增：`frontend/src/views/barber/report/index.vue`（5 个 Tab）+ `frontend/src/components/ChartBox.vue`（echarts 封装）；`frontend/package.json` 增 `echarts`、`deps.yaml` 登记。
- H5：本期不做报表（店员用不到经营汇总），只保证接口不影响既有页面。
- 性能：单店数据量下聚合走 SQL + 60 秒进程内缓存，目标 P95 ≤ 3s（AC-3.8-05）。
- 依赖：新增 `echarts`（前端）；不新增 Go 依赖。
- 风险：SQLite 上多表聚合可能偏慢，需为 `orders.paid_at`、`orders.status`、`recharge.created_at` 等补索引并实测。
