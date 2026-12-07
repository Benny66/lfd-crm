## 1. 预测引擎（主文件：backend/services/barber_predict_service.go）

- [x] 1.1 定义 `Prediction` 结构与 `PredictForMember(visits []time.Time, categoryDefault int) Prediction`：按自然日去重计算 `d_i`/`n_i`、权重、融合间隔、预测日期与区间
- [x] 1.2 实现 `D_s` 归类（剪发 45 / 烫染 90 / 护理 60 / 默认 45）与 `satisfaction`→不参与预测的说明注释
- [x] 1.3 实现置信度分级、30 天概率（含无历史时按 `D_s` 折算）与 `basis` 字段
- [x] 1.4 实现 `ClassifyLifecycle(daysSinceLast, interval) (沉睡|流失|正常)` 与「未到店」分支
- [x] 1.5 单测 `barber_predict_service_test.go`：n=0/1/2/6/7 五档、区间下限、30 天概率两种依据、沉睡/流失边界值

## 2. 报表公共层（主文件：backend/services/barber_report_service.go）

- [x] 2.1 定义 `ReportFilter`（range/from/to/compare/refresh）与解析函数：today/week（周一起）/month/last_month/custom，返回含首尾的自然日边界
- [x] 2.2 定义统一信封结构与卡片构造器（key/label/value/unit/compare_rate/definition/note），实现 `null` 值 + `note` 的「暂不可用」表达
- [x] 2.3 实现「已支付口径」公共查询：营业额 = Σ已支付实收 − Σ已退款；订单数、客单价、到店人次（订单数）与到店人数（去重成员）分别计算
- [x] 2.4 实现 60 秒进程内缓存（键含报表/区间/对比/refresh，`refresh=1` 绕过）
- [x] 2.5 `backend/models/barber_order.go` 与相关模型补聚合热点索引（`paid_at`、`status+paid_at`、`recharges.created_at`、`balance_ledgers.created_at`），并在 `database.go` 的迁移里生效

## 3. 客户统计与新用户统计（主文件：backend/services/barber_report_service.go）

- [x] 3.1 `CustomerReport`：规模 6 项（累计客户/账户、新增成员、活跃成员、会员账户数、双口径会员渗透率）
- [x] 3.2 `CustomerReport` 结构与价值：生命周期分布、RFM 分层、来源渠道、会员等级、家庭账户分布、客单价/客均消费/客均频次/Top20 占比/储值与积分沉淀
- [x] 3.3 `CustomerReport` 行为与明细：平均到店间隔、时段分布、星期分布、偏好项目 Top10、成员明细分页（含预测下次到店列，调用预测引擎）
- [x] 3.4 `NewCustomerReport`：新增成员/账户/家庭成员趋势、新客占比、渠道来源与首单客单价、首访→二访与 30/60/90 留存、转会员率、首单项目/客单价/时段分布、新客名单（标注首访后未二访）

## 4. 店铺统计与流失统计（主文件：backend/services/barber_report_service.go）

- [x] 4.1 `StoreReport` 营收与结构：营业额、订单数、客单价、充值额、消耗额、消耗率、项目结构占比与环比、支付方式结构、会员消费占比、现金类与储值类占比
- [x] 4.2 `StoreReport` 业绩与效率：发型师排行（营业额/订单/客单价/复购率/平均满意度）、平均服务耗时（取理发记录）、预约类指标返回 null + note
- [x] 4.3 `StoreReport` 时段与对比：按日/周/月趋势、星期与时段营收分布、营业额/订单数/客单价/活跃客户数的环比与同比
- [x] 4.4 `ChurnReport`：期初活跃、新增流失、流失率、累计流失、账户级流失、流失成员价值与预估年化损失
- [x] 4.5 `ChurnReport` 特征与名单：流失前项目/满意度/渠道/会员占比分布、沉睡与流失分层计数、唤醒类指标 null + note、预警名单（按账户去重、按风险等级排序）

## 5. 预测报表与控制器路由（主文件：backend/controllers/barber_report.go）

- [x] 5.1 `PredictionReport`：成员级预测（日期/区间/概率/置信度/依据）、未来 7/14/30 天预计到店人次与账户数、预计营业额、按发型师与项目分布、预测名单
- [x] 5.2 5 个 handler：解析 filter → 调 service → 返回统一信封；错误统一 HTTP 200 + 业务码
- [x] 5.3 `router.go` 接 5 条路由，全部挂 `reports:view`；在 `internal/guard/datascope_wiring_test.go` 的 `dataScopeExemptResources` 登记 `reports` 豁免理由（经营汇总视图，仅店主/店长）
- [x] 5.4 `database.go` 注册 `reports:view` 权限码并归入理发店业务权限组
- [x] 5.5 单测 `barber_report_service_test.go`：造 3 成员/2 账户/5 订单样本，断言客单价、会员渗透率、活跃成员与明细 total 一致、营业额扣除退款、沉睡/流失计数

## 6. 管理后台报表页（主文件：frontend/src/views/barber/report/index.vue）

- [x] 6.1 `frontend/src/components/ChartBox.vue`：echarts 按需注册（Pie/Line/Bar/Heatmap + 必要组件），props 传 option，自适应容器尺寸
- [x] 6.2 报表页骨架：5 个 Tab + 统一筛选条（区间快捷项、自定义日期范围、对比开关、刷新按钮）
- [x] 6.3 客户统计 Tab：卡片区 + 结构饼图 + 价值指标 + 行为图 + 成员明细表（含预测下次到店列与低置信标签）
- [x] 6.4 店铺统计 Tab：营收卡片 + 趋势折线 + 项目结构 + 发型师排行表 + 时段热力（预约类卡片显示「暂不可用」及原因）
- [x] 6.5 新用户统计 Tab：新增趋势 + 渠道分布 + 转化率卡片 + 新客名单（标注首访后未二访）
- [x] 6.6 流失统计 Tab：流失规模卡片 + 细分层计数 + 预警名单（按账户去重展示成员姓名）
- [x] 6.7 预测统计 Tab：成员级预测表（区间/概率/置信度/依据）+ 未来 7/14/30 天汇总 + 发型师与项目分布 + 模型版本说明
- [x] 6.8 `frontend/src/api/index.js` 增补 5 个报表接口；`router/index.js` 在 `barber/data` 分组插入 `report` 叶子（title「统计报表」、icon `DataAnalysis`、permission `reports:view`），`make lint` 通过
- [x] 6.9 `frontend/package.json` 加 `echarts`，`deps.yaml` 登记并写理由；`npm install` 后 `npm run build` 通过

## 7. 冒烟、对账与验收

- [x] 7.1 `backend/scripts/smoke-barber.sh` 新增报表段：造 2 账户 3 成员 3 订单 1 充值后，断言 5 个接口 200、客单价与手算一致、活跃成员数等于明细 total、营业额扣除退款、预测返回 `model_version=v1-rule`、`refresh=1` 改变 `generated_at`
- [x] 7.2 跑 `make test`、`make lint`、`make smoke`、`./backend/scripts/smoke-barber.sh`，全部退出码 0
- [x] 7.3 浏览器实机走查 5 个 Tab：图表渲染、筛选切换、卡片口径 tooltip、明细对账、预约/触达卡片显示「暂不可用」
- [x] 7.4 写 `verify-report.md`：自动化验证表、5 张报表口径自检、走查项、已知偏离（无导出、预约/触达指标不可用、单店无门店切换）、结论
