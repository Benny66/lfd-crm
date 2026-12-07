# barber-prediction Specification

## Purpose

TBD - created by archiving change barber-reports. Update Purpose after archive.

## Requirements

### Requirement: V1 规则预测的计算公式

预测引擎 MUST 按下列公式计算成员的下次到店预测，且同一份实现 MUST 被预测报表、客户流失统计、客户统计的「预测下次到店」列共用：

1. 个人平均到店间隔 `d_i` = 该成员相邻两次到店日期差的均值（`n_i` = 间隔样本数，按已支付订单 `paid_at` 的自然日去重后计算）
2. 项目基准间隔 `D_s` = 该成员最近一笔订单的首个项目 `category` 命中「剪发 → 45 天 / 烫染 → 90 天 / 护理 → 60 天」，未命中或项目缺失取 45 天
3. 权重 `w = min(n_i − 1, 5) / 5`（`n_i ≤ 1` 时 `w = 0`）
4. 预测间隔 `interval = w × d_i + (1 − w) × D_s`
5. 预测日期 = 最近一次到店日期 + `interval`；预测区间 = 预测日期 ± max(7 天, 0.3 × `interval`)
6. 30 天内到店概率：历史间隔中 ≤30 天的比例；无历史间隔时按 `D_s` 折算（`min(30 / D_s, 1)`），并标注依据为项目基准

输出 MUST 包含：预测日期、区间上下界、30 天概率、置信度、预测依据（`personal` / `blended` / `category`）、样本数 `n_i`。

#### Scenario: 样本充足时以个人间隔为主

- **WHEN** 某成员有 7 次到店（`n_i = 6`）、`d_i = 32` 天、项目基准 45 天
- **THEN** `w = 1`，`interval = 32`，预测日期 = 最近到店日 + 32 天，置信度为「高」

#### Scenario: 仅一次到店时依赖项目基准

- **WHEN** 某成员只有 1 次到店，最近项目为烫染
- **THEN** `w = 0`，`interval = 90`，预测依据标为 `category`，置信度为「低」

#### Scenario: 区间下限

- **WHEN** `interval = 20` 天
- **THEN** 预测区间为 ±7 天（`max(7, 6) = 7`）

#### Scenario: 无历史间隔时的概率

- **WHEN** 成员只有 1 次到店、项目基准 45 天
- **THEN** 30 天概率为 `min(30/45, 1) = 0.67`，依据标为 `category`

### Requirement: 置信度与模型版本必须展示

置信度 MUST 按样本数分级：`n_i < 3` 低、`3 ≤ n_i ≤ 5` 中、`n_i ≥ 6` 高。预测报表 MUST 返回 `model_version = "v1-rule"` 与本次计算时间。

低置信度成员在明细中 MUST 有明确标识（前端展示「低置信」标签），避免店主把基准推断当作实测结论。

#### Scenario: 低置信度标识

- **WHEN** 预测名单中某成员 `n_i = 2`
- **THEN** 明细行展示「低置信」标签，卡片不计入高置信度人数

#### Scenario: 模型版本随报表返回

- **WHEN** 请求预测报表
- **THEN** `meta.model_version` 为 `v1-rule`，`meta.generated_at` 为本次计算时间

### Requirement: 沉睡与流失判定复用预测间隔

沉睡与流失 MUST 由预测引擎给出的个人预测间隔推导，不得另写一套间隔算法：

- 沉睡 = 距上次到店天数 > max(1.5 × 预测间隔, 60) 且 ≤ max(3 × 预测间隔, 180)
- 流失 = 距上次到店天数 > max(3 × 预测间隔, 180)

从未产生已支付订单的成员 MUST 不参与沉睡/流失判定，单独计入「未到店」。

#### Scenario: 边界值归入更高的分层

- **WHEN** 某成员距上次到店恰为 max(3 × 预测间隔, 180)
- **THEN** 该成员判定为沉睡而非流失（流失要求严格大于）

#### Scenario: 未到店成员不参与判定

- **WHEN** 某成员建档后从未产生已支付订单
- **THEN** 其不计入沉睡或流失，计入「未到店」
