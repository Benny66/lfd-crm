## Context

PC 端当前把「一次消费」拆成三个割裂入口：订单页只读（`frontend/src/views/barber/order/index.vue:55,87,274-281` 只有详情/导出，无新增），理发记录页的新增抽屉只有档案字段、无金额与支付（`frontend/src/views/barber/haircut/index.vue:47,109-171`），积分页只能手工调整（`frontend/src/views/barber/points/index.vue:37-42,112`）。移动端 `Checkout.vue:315-330` 却已经通过 `createBarberOrderAndPay` 一次提交生成订单。

后端已有可复用的事务原语：
- `CreateOrderAndPay`（`backend/services/barber_order_service.go:73-91`）= 单事务内 `createOrderTx` + `payOrderTx`；
- `payOrderTx`（同文件 `:240-410`）已在一个事务内完成拆分校验、储值扣减与余额流水、次卡扣次、积分发放（`awardOrderPoints`）、成员统计与订单状态置「已支付」；
- `awardOrderPoints`（`backend/services/barber_points_service.go:121-191`）按实收元数取整 + 首单奖励发放，幂等键 `source|refNo|ruleKey|memberID`（`:112-114`）；
- `appendPointsLedger`（同文件 `:42-106`）在积分将超上限时直接返回错误（`:71-73`），满足「超上限即失败、非截断」。

数据模型现状：`BarberHaircutRecord.OrderID` 可空（`:21-22`，0 表示先记录后补单），`BarberOrder` 无反向理发 id（`backend/models/barber_order.go:14-52`），故只能理发→订单单向关联。

## Goals / Non-Goals

**Goals:**
- PC 一次保存生成订单 + 理发记录 + 积分流水，三表在单事务内原子落地。
- 编辑按订单 id / order_no 就地更新，不新建任何一类记录。
- 三类列表立即可查、数量与关联字段一致。
- 积分与余额只由服务端按既有规则生成，接口不接受客户端写入。

**Non-Goals:**
- 不迁移/清洗历史理发记录，不改造「先记录后补单」单独新增能力。
- 不新增消费记录实体，不加订单→理发反向关联字段。
- 不做积分抵扣/兑换/过期，不对接支付通道。
- 不修改 `barber-order` / `barber-haircut` / `barber-points` / `barber-account` 的主规格需求。

## Decisions

### 决策 1：新建组合 service，不在三个原有 service 各写一遍
- **选择**：新增 `backend/services/barber_consume_service.go`，导出 `CreateConsume` / `UpdateConsumeByOrder` 两个入口，在一个 `database.DB.Transaction` 内复用 `createOrderTx`、`payOrderTx`（积分已含在其中）与事务内理发记录写入。
- **理由**：事务边界只能由最外层组合者持有。若把「写理发记录」塞进 `barber_order_service.go`，order service 就会反向依赖 haircut 的写逻辑，破坏「一个 service 一个业务域」的分层，且单独开单/支付接口会被迫接受无关参数。组合 service 保持三个原 service 的既有职责与公共调用方零改动。
- **否决方案**：在 controller 里手工串三次调用并各自开事务——会产生三个独立事务，任一失败留下半截数据，直接违反原子性；且 controller 写业务逻辑违反后端分层铁律（`backend/CLAUDE.md` §1）。

### 决策 2：三类数据必须同一 GORM 事务
- **选择**：订单（含明细/支付拆分/余额流水/次卡使用/成员统计/积分流水）+ 理发记录全部在同一个 `tx` 内写入，任一步返回错误即整体回滚。
- **理由**：这三份数据是「同一笔到店消费」的三个视角，列出的数据必须能对上账。拆成多事务时会出现「有订单无理发记录」「有订单无积分」「余额已扣但理发写失败」等脏状态，店员无法靠界面发现。
- **回滚语义（关键）**：
  - 储值不足：`payOrderTx:319-324` 在扣减前先校验本金+赠送金合计，不足则 `return errors.New("储值余额不足…")`，事务回滚 → 订单、理发、积分、余额流水全部无新增（对齐 `barber-order` 既有场景）。
  - 积分超上限：`appendPointsLedger:71-73` 在写流水前检查 `余额+本次发放 > 上限` 即返回错误，事务回滚 → 三表无新增。因发放发生在 `payOrderTx` 内，错误会沿 `CreateConsume` 的 `return err` 冒泡触发回滚。
  - 理发记录写失败：放在事务最后一步，失败即回滚前面已写的订单与积分。
- **否决方案**：先提交订单再补理发/积分（最终一致性 + 定时任务补偿）——本次无调度支撑，且「保存后立即三列表可查」会被补偿延迟破坏。

### 决策 3：积分不接受客户端传入
- **选择**：组合接口入参不包含任何积分数量/积分余额/账户余额字段；即使请求体夹带也被忽略，积分只由 `payOrderTx → awardOrderPoints` 生成。
- **理由**：`barber-points:12,72` 规定积分余额只能通过流水变更、必须按「来源+单号+规则键+成员」幂等发放；`barber-account:83-94` 规定余额字段不接受客户端写入。若允许客户端传积分，攻击者可绕过上限与规则任意加积分，破坏「余额恒等于流水合计」不变式。
- **否决方案**：前端算好积分传给后端落库——前端算法与规则配置会漂移，且无法防篡改。

### 决策 4：不新增消费记录实体
- **选择**：用订单作为这次消费的聚合根与幂等键；服务明细在订单明细 + 理发记录，资金在余额流水，积分在积分流水，关联字段为 `理发.order_id = 订单.id` 与 `积分流水.ref_no = 订单.order_no`。
- **理由**：三类数据各有其既有归属与查询入口，新增第四个「消费记录」实体只会复制状态、引入又一轮对账；`order_no` 已全局唯一，足以充当贯穿三表的关联键。符合非目标。
- **否决方案**：新增 `consume_records` 表统一承载——需同步三类数据、与既有列表割裂，且违反非目标。

### 决策 5：保留既有理发单独新增入口
- **选择**：现有 `POST /api/haircut_records`（`haircut_records:create`）及其「先记录后补单」行为完全保留，`order_id` 继续允许为 0。
- **理由**：这是非目标，也是 `barber-haircut:25-28` 的既有需求；历史数据与 H5/PC 现有流程都依赖它。删除或强制关联会破坏既有能力与规格。组合入口只是并列的新增路径。

### 决策 6：编辑幂等落到 order_no 与积分幂等键
- **选择**：编辑以订单 `id`（等价 `order_no`）定位：加载订单 → 因已支付只允许改备注（复用 `UpdateOrder` 的「已支付仅改备注」规则，`UpdateOrderInput` 仅传 `Remark`）→ 按 `order_id` 更新对应理发记录的可编辑档案字段。编辑路径**不调用** `createOrderTx`、`payOrderTx`、`awardOrderPoints`，因此天然不新建订单/理发/积分。积分侧再以 `source|refNo|ruleKey|memberID` 唯一索引作纵深防御：即使支付逻辑被误重入，同一订单号也只产生一条对应来源的流水。
- **理由**：`order_no` 是全局唯一且已被积分流水 `ref_no` 引用的现成幂等键，无需新键；已支付订单金额/项目不可改由 `barber-order:87-96` 强制，编辑必须遵守。
- **否决方案**：编辑时删除旧订单/理发/积分再重建——会产生新的 order_no、破坏积分 `ref_no` 关联与审计追溯，且瞬间产生三条秒删记录。

### 决策 7：事务内理发记录写入绕过全局 DB 校验
- **选择**：组合 service 在 `tx` 内直接用已校验的 member/account/stylist/itemIDs 构造 `BarberHaircutRecord{OrderID: order.ID, …}` 并 `tx.Create`，不调用基于全局 `database.DB` 的 `validateOrderBinding`（`barber_haircut_service.go:213-228`）。
- **理由**：`validateOrderBinding` 用 `database.DB.First(&order, orderID)` 查询，而新订单在同一事务中尚未提交，全局连接看不到它，会误判「订单不存在」。成员/项目/发型师合法性已由 `createOrderTx` 在同事务内校验完毕，无需重复。
- **否决方案**：先提交订单再调用 `CreateHaircutRecord` 补 `order_id`——退化为多事务，违反决策 2。

### 决策 8：权限与数据范围沿用现有码
- **推断，待确认**：新入口复用 `orders:create`（提交）+ `orders:view`（列表查看）+ `haircut_records:create` / `points_ledgers:view` 等既有权限码，不新增权限码，因此不触发 `Test_PermissionCodesRegisteredInBaseData`，也无需改 `initBaseData`。依据：复用移动端 Checkout 同款后端接口。若原型评审否决，则新增码并同步在 `database.go` 的 `【gen:permissions】` 块注册。
- 前端菜单按 `menu-grouping` 归入 `barber/trade` 分组（`frontend/src/router/index.js:95-124`），叶子带 `meta.permission`。

## Risks / Trade-offs

- **事务放大**：一次消费持锁时间比单独开单长（多了理发写入）。单店场景并发量低，可接受；缓解：事务内不做文件 IO、不做外部调用，只做纯 DB 写入。
- **`validateOrderBinding` 陷阱**：见决策 7，组合路径必须走事务内直写；若实现者误用 `CreateHaircutRecord` 会拿到「订单不存在」。缓解：在任务中显式写明并加单测覆盖成功路径。
- **积分发放顺序**：首单奖励依赖 `member.VisitCount == 0`，`payOrderTx` 在更新统计前读取成员（`:262-265, 386-394`）。组合 service 必须复用 `payOrderTx` 原语而非自行重排顺序，否则首单判定会错。
- **权限归属未定**：见开放问题；按推断落地不阻塞规格，评审若改动只影响路由/菜单配置，不影响事务逻辑。
- **无新增依赖**：不引入任何新库，`deps.yaml` 与 `internal/guard/deps_test.go` 不受影响。

## 哪些文件不要动

- `backend/services/barber_order_service.go`：`createOrderTx` / `payOrderTx` / `awardOrderPoints` 调用链语义保持；只被组合 service 复用，不改其代码。
- `backend/services/barber_points_service.go`、`backend/services/barber_haircut_service.go`：积分与理发既有函数不改；组合 service 在自己的文件里写事务内理发记录。
- `backend/models/` 全部：不新增实体、不新增字段（尤其 `BarberOrder` 不加反向理发 id，`BarberHaircutRecord` 不动）。
- 历史理发记录数据：不迁移、不清洗、不批量补单。
- `openspec/specs/barber-{order,haircut,points,account}/spec.md`：主规格不改，本次只新增 `consume-workflow`。
- `frontend/src/views/barber/{order,haircut,points}/index.vue`：三类列表核心逻辑不改，只依赖后端新写入的数据即可查到。
- `backend/router/router.go` 既有路由：不删不改，只新增组合路由。
- `deps.yaml` 与 `internal/guard/`：不新增依赖、不改护栏。

## 测试布局（已确认）

- 后端用例落 `backend/services/*_test.go`，沿用 `setupBarberTestDB(t)`（SQLite 临时库，`barber_account_service_test.go:19`）与既有 helper（`enablePointsRules`、`mustItem`、`mustCreateAccount`、`orderInput` 见 `barber_order_service_test.go:13-50`）。执行：`cd backend && go test ./services -run '<用例名>'`。
- 前端无测试框架（`config.yaml` 仅列后端测试命令），交互走浏览器人工确认。
- 冒烟脚本落项目内 `backend/scripts/smoke_consume.sh`，一条命令可重复执行。

## 开放问题

1. **新入口菜单位置与权限码归属**（推断，待确认）：按复用 `orders:create` + `haircut_records:create` 落地，放 `barber/trade` 分组；原型评审确认是否需独立权限码/菜单。否决才需新增 RBAC 数据，不影响事务规格。
2. **支付方式与拆分校验口径**（推断，待确认）：组合入口沿用 `payOrderTx` 既有规则（各拆分合计 = 实收，储值按门店配置顺序扣减，次卡整行核销）。若评审要求不同口径须另定。
3. **浏览器人工确认的执行窗口**：前端交互无自动化用例，由需求方在验收时按任务清单动作确认，需指定执行人与时间（不影响业务规格）。
