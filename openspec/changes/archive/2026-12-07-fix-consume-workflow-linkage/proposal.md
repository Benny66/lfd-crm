## Why

现状下 PC 管理端把「一次消费」拆成三个互不相干的入口：订单页只有「详情/导出」（`frontend/src/views/barber/order/index.vue:55,87,274-281`，无新增），理发记录页的新增抽屉只有成员/日期/发型师/项目等档案字段，没有金额与支付（`frontend/src/views/barber/haircut/index.vue:47,109-171`），积分页只有「手工调整」（`frontend/src/views/barber/points/index.vue:37-42,112`）。移动端 `Checkout.vue` 却已经能一次提交生成订单（`mobile/src/views/barber/Checkout.vue:315-330`）。

结果是同一笔到店消费在 PC 端要分多次录入，三处数据靠人工对齐：理发记录的 `order_id` 常常为 0（`backend/models/barber_haircut.go:21-22` 本就允许可空），积分流水的 `ref_no` 与订单对不上，店员无法确认「这笔消费的订单、理发记录、积分流水是不是一回事」。三张表数量与口径不一致，既无法对账也无法追溯。

用户已拍板：PC 端需要一个统一录入口，一次保存就生成三类数据，且任意一步失败不能留下半截数据。本变更解决的就是这个「录入割裂 + 数据不联动 + 无原子性」问题。

## What Changes

1. 新增 PC 管理端「一次消费」统一录入入口，字段沿用移动端 Checkout（`member` / `stylist` / `items` / `payments`），不再要求店员分三次录入。
2. 新增后端组合 service，在**单个 GORM 事务**内完成：开单 + 支付（余额流水、成员统计、积分发放）+ 理发记录写入并与订单关联。任一步失败整体回滚，三张表均无新增。
3. 编辑改为按订单 `id` / `order_no` 就地更新：不新建订单、不新建理发记录、不重复发放积分；已支付订单仅备注可改，金额与项目不可改。
4. 订单、理发记录、积分流水三类列表在保存后立即能查到本次生成的数据，数量与口径一致（理发 `order_id` 指向订单、积分流水 `ref_no` = 订单号、幂等键沿用 `source|refNo|ruleKey|memberID`）。
5. 保留既有「先记录后补单」的单独新增理发记录能力，不迁移、不清洗历史理发记录。

## Capabilities

### New Capabilities
- `consume-workflow`: PC「一次消费」统一录入、后端单事务联动生成订单/理发记录/积分流水、按订单幂等编辑、三类列表口径一致。

### Modified Capabilities
- 无。本变更只新增能力；`barber-order`（已支付订单金额/项目不可改）、`barber-haircut`（先记录后补单、`order_id` 可空）、`barber-points`（积分不接受客户端写入、按实收取整 + 首单奖励、幂等键）作为既有约束被复用，需求不改动。

## Impact

- 前端（PC）：新增「一次消费」录入页与对应 API；在「交易」菜单分组下新增叶子入口；订单/理发/积分三个列表页需能查到本次生成数据（通常只依赖后端数据，页面本身改动小）。
- 后端：新增组合 service 与 controller，新增组合路由；复用现有 `CreateOrderAndPay` / `payOrderTx` / `awardOrderPoints` / `createHaircutRecord` 的原语，不在原 service 内散落逻辑。
- 数据模型：不新增实体、不加字段。理发记录→订单仍是单向关联（`BarberHaircutRecord.OrderID`），订单模型不加反向理发 id。
- 权限：沿用现有 `orders:create` / `haircut_records:create` 权限码与数据范围（推断，待原型评审确认），不新增权限码与 RBAC 数据。
- 验证：`make test`（含 guard）、`make lint`、`cd backend && go build ./...`、`cd frontend && npm run build`；新增后端 service 单测覆盖成功、三类回滚、幂等编辑；前端交互由需求方在浏览器人工确认。
