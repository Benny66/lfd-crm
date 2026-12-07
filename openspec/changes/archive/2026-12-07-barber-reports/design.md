## Context

现有数据源：`barber_accounts`（手机号、会员标记）、`barber_members`（成员、生命周期状态、来源渠道、创建时间）、`barber_orders`（`member_id`/`account_id`/`stylist_id`/`paid_cents`/`status`/`paid_at`）、`barber_order_items`（项目、金额）、`barber_recharges` + `barber_balance_ledgers`（储值充值/消耗）、`barber_points_ledgers`（积分）、`barber_cards`（次卡）、`barber_service_items`（项目、`category` 文本如「剪发」「烫染」「护理」）。没有预约表、没有触达表——PRD 3.8 里「预约到店率/爽约率」「唤醒率」这类指标因此暂无数据源。

`backend/services/` 已有 `barber_order_service.go`（含 `scaleAmount`、金额区间筛选）、`barber_recharge_service.go`、`barber_points_service.go`，报表可直接复用这些数据访问习惯。护栏 `Test_DataScopeWiringOnReadRoutes` 要求 `:view` 读路由挂 `DataScope`，`dataScopeExemptResources` 已有 `stylists` 的豁免先例。

前端没有图表库，`frontend/package.json` 只有 element-plus 与 axios。`deps.yaml` 已登记 `github.com/xuri/excelize/v2` 等通用依赖，登记制由 `internal/guard` 双向校验。

## Goals / Non-Goals

**Goals:**

- 店主在一屏内看到 5 张报表，卡片指标、图表、明细三部分对得上账。
- 指标口径逐条对齐 PRD 附录 A，任何口径含糊处都在 spec 里写明公式。
- 预测引擎可被「预测报表」「客户流失统计」「客户统计的预测下次到店列」三处复用，只有一份实现。
- 单店数据量（万级订单）下 P95 ≤ 3s。

**Non-Goals:**

- 不做报表导出 Excel/CSV（P1）。
- 不做预约相关指标（预约模块尚未实现，卡片显式标注「暂无数据」而不是编 0）。
- 不做唤醒触达指标（触达模块未实现，同上）。
- 不做 V2 BG/NBD 概率模型（P1）。
- 不做多店切换（单店部署，门店筛选位保留但固定）。
- 不做 H5 报表。

## Decisions

1. **五个独立接口，不做一个巨型 `/reports`。** 前端按 Tab 懒加载，单张报表超时不影响其他；也便于各自加缓存与压测 P95。路径：`/api/reports/customers|store|new-customers|churn|predictions`。
2. **统一响应信封**：`{summary: [], sections: {}, list: {items, total, page}, meta: {range, from, to, compare, generated_at, model_version}}`。`summary` 是卡片数组（`{key,label,value,unit,compare_rate,definition}`），`definition` 直接放口径短句，前端 tooltip 展示——避免店主与研发对口径扯皮。理由：AC-3.8-01 要求「口径与附录 A 一致」，把口径随数据一起返回是最省事的自证方式。
3. **预测引擎纯函数化**：`barber_predict_service.go` 暴露 `PredictForMember(memberID, visits []time.Time, categoryDefault int) Prediction`，不做数据库访问；调用方负责取「该成员已支付订单的 paid_at 倒序列表」。理由：三处复用、单测不用起库；也方便后续 V2 替换时保持签名不变。
4. **V1 算法严格照 3.9.1**：`d_i` = 相邻到店日期间隔均值（`n_i` = 间隔样本数）；`D_s` = 成员最近一次订单项目 `category` 命中「剪发→45 / 烫染→90 / 护理→60」，未命中取 45；`w = min(n_i-1, 5) / 5`（`n_i ≤ 1` 时 `w = 0`）；`interval = w·d_i + (1-w)·D_s`；`predict_date = last_visit + interval`；`区间 = ±max(7, 0.3·interval)`；置信度 `n_i <3 低 / 3–5 中 / ≥6 高`；30 天概率 = 历史间隔中 ≤30 天的比例，无历史取同类别基准（45 天 → 概率按 30/45 折算上限 1.0，并标注 `basis=category`）。理由：PRD 已给公式，逐条落地并在 `meta.model_version = "v1-rule"` 中标明，方便 AC-3.8-04 展示。
5. **沉睡/流失直接用预测间隔**（附录 A）：沉睡 = 距上次到店 > max(1.5×interval, 60) 且 ≤ max(3×interval, 180)；流失 = 距上次到店 > max(3×interval, 180)。无订单成员不参与判定（`last_visit` 缺失），单独计入「未到店」。
6. **聚合走 SQL + 60 秒进程内缓存。** 缓存键 = `report + range + from + to + compare`，用 `sync.Map` + 过期时间；写操作（订单/充值/退款）不做主动失效，靠 60 秒窗口。理由：报表不是实时对账场景，60 秒延迟可接受，且实现成本远低于事件驱动失效。
7. **对账口径统一到「已支付订单」**：`status ∈ {已支付, 部分退款}` 计营收（实收减已退）；`已退款` 不计。所有报表的「到店」都以订单 `paid_at` 落在区间为准，不看到店时间字段（系统没有）。理由：唯一可信的时间锚点就是 `paid_at`，避免同一成员同一天两单被算两次到店——`到店人次` 用订单数，`到店人数` 用去重 `member_id`，两个指标并列展示。
8. **明细与汇总同源**：明细列表的筛选条件与卡片聚合共用同一个 `reportFilter` 结构，明细 `total` 必须等于卡片对应的「人数/单数」指标，作为 AC-3.8-02 的自检点，并在冒烟脚本里断言。
9. **图表用 echarts 按需注册**：只注册 `PieChart`、`LineChart`、`BarChart`、`HeatmapChart` 与必要组件，封装成 `ChartBox.vue`（props: `option`），避免整包引入。`deps.yaml` 登记理由写「报表图表（通用可复用）」。
10. **`reports:view` 豁免 DataScope 并在护栏白名单登记原因**：报表是门店级汇总，行级范围会让「营业额」失去意义；同时该权限只授予店主/店长。若后续要支持发型师看自己业绩，另开 `reports:stylist` 走 `DataScope`。

## Risks / Trade-offs

- **风险：SQLite 上多表聚合慢** → 为 `orders(paid_at)`、`orders(status, paid_at)`、`balance_ledgers(created_at)`、`recharges(created_at)` 补索引；实测 1 万订单下单表 P95 目标 ≤1.5s，超时则降级为「先返回卡片、图表异步」。
- **风险：预测口径与店主直觉不符（例如只来过 1 次的客户被预测成 45 天后）** → 低置信度成员在明细里显式标注「按项目基准」，并在 `meta.model_version` 与页面说明里写清「样本不足时以项目基准为准」。
- **风险：预约/触达指标无数据源，报表出现空白块** → 卡片显式返回 `value: null, note: "预约模块未上线"`，前端渲染为「暂不可用」，不编造 0。
- **风险：60 秒缓存导致刚开的单看不到** → 报表页提供「刷新」按钮，按钮点击带 `?refresh=1` 绕过缓存。
- **取舍：不做导出** → 属 P1，本轮明确不做；店主需要时先用浏览器打印。
