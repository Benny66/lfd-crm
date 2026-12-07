## 1. 后端组合 service（主文件：/Users/shahao/Project/lfd-crm/backend/services/barber_consume_service.go，新增）

- [x] 1.1 定义 `ConsumeInput`（member/stylist/items/payments/remark，**不含**任何积分或余额字段）与 `ConsumeResult`（order + haircutID），实现 `CreateConsume`：在**单个** `database.DB.Transaction` 内依次调用 `createOrderTx` → `payOrderTx`，并在同一 `tx` 内构造 `BarberHaircutRecord{OrderID: order.ID, ...}` 后 `tx.Create`；不调用基于全局 `database.DB` 的 `validateOrderBinding`（事务内看不到未提交订单，见 design 决策 7）。验证：`cd backend && go build ./...`，且 `Test_Consume_CreateGeneratesThreeRecords` 通过。
- [x] 1.2 实现 `UpdateConsumeByOrder(orderID, in, operatorID)`：按订单 id 定位，已支付订单仅透传备注（复用 `UpdateOrderInput{Remark: ...}`，不传 Items/DiscountCents），并按 `order_id` 更新对应理发记录的可编辑档案字段；不新建订单/理发/积分，不触发支付。验证：`Test_Consume_EditInPlace` 通过。
  - 口径修正（批次 3 裁定 A）：原措辞「不传 Items/DiscountCents」会使 `updateConsumeOrderRemarkTx` 既有的已支付拒绝分支永不触发；现按 `UpdateOrder` 规则透传 `Items`/`DiscountCents`（值类型仅非零时取指针），已支付订单携带金额/项目修改即返回「已支付订单不允许修改金额与项目」，对齐 spec 场景与 `barber-order` 主规格。勾选保持不变。
- [x] 1.3 保证回滚语义：储值不足（`payOrderTx`）、积分超上限（`appendPointsLedger`）、理发记录写失败、支付拆分不等四类错误 MUST 冒泡使整个 `CreateConsume` 事务回滚，三类数据均无新增。验证：`cd backend && go test ./services -run 'Test_Consume_.*RollsBack' -count=1` 四条通过。
- [x] 1.4 保证幂等与口径：编辑/重复保存路径不重复发放积分（沿用 `source|refNo|ruleKey|memberID` 幂等键，由 `awardOrderPoints` 写入）；`CreateConsume` 成功后理发 `order_id` 指向订单、积分流水 `ref_no` 等于订单号。验证：`Test_Consume_RepeatSaveIdempotent` 与 `Test_Consume_ThreeListsConsistent` 通过。

## 2. 后端接入层（主文件：/Users/shahao/Project/lfd-crm/backend/controllers/barber_consume.go 新增；/Users/shahao/Project/lfd-crm/backend/router/router.go 修改）

- [x] 2.1 新增 controller：解析请求体为 `ConsumeInput`（结构体不含积分/余额字段，请求体夹带的 `points_earned`/`points_balance`/`principal_balance`/`gift_balance` 因无对应字段被自然忽略），调用 service；错误按 `failOrderErr` 风格映射（订单/成员/理发记录/积分流水不存在 → 业务码 `404` + HTTP `200`，其余 → 业务码 `400` + HTTP `200`），成功走 `utils.Success`。验证：`cd backend && go build ./...` 且 `make lint` 通过。
- [x] 2.2 在 `router.go` 新增 `consumeGroup := protected.Group("/consume")`：`POST ""` 与 `PUT "/:order_id"` 挂 `middleware.PermissionRequired("orders:create")`（权限码归属为**推断，待确认**，见 design 开放问题 1；复用已注册码，无需改 `initBaseData`；是否叠加 `haircut_records:create` 待原型评审）。验证：`make test`（含 guard 权限码注册测试）通过。

## 3. 后端测试（主文件：/Users/shahao/Project/lfd-crm/backend/services/barber_consume_service_test.go，新增）

- [x] 3.1 成功路径：用 `setupBarberTestDB(t)` + `enablePointsRules(t)` + `mustCreateAccount` + `mustItem`，断言一次消费后订单/理发记录/积分流水各新增 1 条、理发 `order_id` 指向订单、`ref_no` = 订单号；另断言积分 = 实收元数 × 规则值 + 首单奖励。验证：`cd backend && go test ./services -run 'Test_Consume_(CreateGeneratesThreeRecords|PointsRuleAndFirstVisit)' -count=1` 通过。
- [x] 3.2 回滚路径：分别构造储值不足、积分超上限、服务项目已下架（理发校验失败）、支付拆分合计不等四种输入，断言三类数据均无新增且账户余额/积分不变。验证：`cd backend && go test ./services -run 'Test_Consume_.*RollsBack' -count=1` 四条通过。
- [x] 3.3 编辑与幂等：断言就地更新后订单/理发数量不变、金额与项目保持原值、已支付改金额被拒；断言同一订单连续保存两次积分流水仅 1 条、订单/理发不新增；断言请求体夹带积分/余额字段被忽略。验证：`cd backend && go test ./services -run 'Test_Consume_(EditInPlace|EditPaidRejectsAmountChange|RepeatSaveIdempotent|IgnoresClientPointsFields)' -count=1` 通过。
- [x] 3.4 三列表口径：一次消费成功后分别用订单列表、理发记录列表、积分流水列表查询，断言各查到 1 条且订单号/关联字段一致；用 self 数据范围发型师查询断言三列表口径一致。验证：`cd backend && go test ./services -run Test_Consume_ThreeListsConsistent -count=1` 通过。

## 4. 前端统一入口（主文件：/Users/shahao/Project/lfd-crm/frontend/src/views/barber/consume/index.vue 新增；/Users/shahao/Project/lfd-crm/frontend/src/api/index.js；/Users/shahao/Project/lfd-crm/frontend/src/router/index.js）

- [x] 4.1 在 `api/index.js` 新增 `createConsume(data)`（`POST /consume`）与 `updateConsume(id, data)`（`PUT /consume/:id`），统一走 `utils/request.js` 封装。验证：`cd frontend && npm run build` 通过。
- [x] 4.2 新建「一次消费」页面：字段沿用移动端 Checkout（`member_id`/`stylist_id`/`order_source`/`items`/`payments`/`remark`，服务项目多选、支付方式拆分、次卡次数），**不出现**积分或余额输入项；提交调用 `createConsume`。验证：浏览器人工确认字段齐全且无积分/余额输入。
- [x] 4.3 编辑交互：从订单/理发记录列表带 `order_id` 进入，回填订单与关联理发档案字段，保存走 `updateConsume`，金额与项目只读、仅备注与理发档案可编辑。验证：浏览器人工确认编辑后三列表数量不变、无重复记录。
  - 口径说明（批次 4 裁定）：design「哪些文件不要动」列出的三个列表文件，本批仅在操作列增加一个「编辑消费」跳转按钮，严禁改查询/筛选/分页/数据范围/展示列等核心逻辑；理发列表按钮仅 `row.order_id > 0` 时显示。
- [x] 4.4 在 `router/index.js` 的 `barber/trade` 分组下新增叶子 `/barber/consume`（`name: 'BarberConsume'`，`meta.permission: 'orders:view'`，权限归属**推断，待确认**），满足 menu-grouping 两级结构。验证：`make lint`（menu-group 规则）与 `cd frontend && npm run build` 通过。

## 5. 冒烟与总验收（主文件：/Users/shahao/Project/lfd-crm/backend/scripts/smoke_consume.sh，新增）

- [x] 5.1 **提交冒烟脚本** `backend/scripts/smoke_consume.sh`：复用 `backend/scripts/smoke.sh` 的「构建 → 随机端口 + 临时 db 启动 → 登录拿 token」流程，再 ①建账户/成员/项目并启用消费与首单积分规则 ②`POST /api/consume` 一次消费 ③直连临时 db 断言订单/理发记录/积分流水各 1 条、`ref_no`=订单号、`order_id` 指向订单 ④重复调用编辑接口后断言三表仍各 1 条。命令：`sh /Users/shahao/Project/lfd-crm/backend/scripts/smoke_consume.sh`。
- [x] 5.2 全量验收：依次跑 `make test`（含 guard）、`make lint`、`cd backend && go build ./...`、`cd frontend && npm run build`，全部通过；前端交互按下方映射表「人工确认」动作由需求方在浏览器核对。验证：四条命令零报错。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| consume-workflow / 入口字段与移动端一致 | 浏览器人工确认：`frontend/src/views/barber/consume/index.vue` | 浏览器打开「一次消费」页，核对成员/发型师/服务项目/支付方式拆分/备注齐全且无积分、余额输入 | 人工确认 |
| consume-workflow / 客户端传入积分或余额字段被忽略 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_IgnoresClientPointsFields$' -count=1` | 待写 |
| consume-workflow / 无开单权限提交被拒 | 浏览器/接口人工确认：`POST /api/consume` | 以无 `orders:create` 权限账号调用 `POST /api/consume`，确认返回 HTTP 403 + 业务码 403 且三表无新增 | 人工确认 |
| consume-workflow / 一次消费成功三类数据各新增一条 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_CreateGeneratesThreeRecords$' -count=1` | 待写 |
| consume-workflow / 积分按实收元数取整发放并含首单奖励 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_PointsRuleAndFirstVisit$' -count=1` | 待写 |
| consume-workflow / 储值不足时整体回滚 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_InsufficientBalanceRollsBack$' -count=1` | 待写 |
| consume-workflow / 积分超上限时整体回滚 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_PointsCapRollsBack$' -count=1` | 待写 |
| consume-workflow / 理发记录校验失败时整体回滚 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_HaircutValidationRollsBack$' -count=1` | 待写 |
| consume-workflow / 支付拆分合计不等时整体回滚 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_SplitMismatchRollsBack$' -count=1` | 待写 |
| consume-workflow / 重复触发发放不重复加积分 | `backend/services/barber_points_service_test.go` | `cd backend && go test ./services -run '^Test_Points_IdempotentOnRepeatAward$' -count=1` | 已存在 |
| consume-workflow / 编辑就地更新不新建任何记录 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_EditInPlace$' -count=1` | 待写 |
| consume-workflow / 编辑已支付订单试图改金额或项目被拒 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_EditPaidRejectsAmountChange$' -count=1` | 待写 |
| consume-workflow / 重复保存同一订单不重复生成 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_RepeatSaveIdempotent$' -count=1` | 待写 |
| consume-workflow / 保存后三个列表均可查到本次数据 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_ThreeListsConsistent$' -count=1` | 待写 |
| consume-workflow / 发型师数据范围一致 | `backend/services/barber_consume_service_test.go` | `cd backend && go test ./services -run '^Test_Consume_ThreeListsConsistent$' -count=1` | 待写 |
| consume-workflow / 浏览器核对三列表数量一致 | 浏览器人工确认：订单/理发记录/积分流水三个列表页 | 浏览器完成一次消费后分别刷新三个列表各见 1 条且订单号一致，再对同一订单保存一次，三列表数量仍各为 1、无重复 | 人工确认 |
| consume-workflow / 既有单独新增理发记录仍可用 | `backend/services/barber_haircut_service_test.go` | `cd backend && go test ./services -run '^Test_ListHaircutRecords_TimelineDesc$' -count=1` | 已存在 |
| consume-workflow / 历史数据不被改写 | 接口/数据人工确认：升级后既有库 | 用含历史 `order_id=0` 记录的库启动服务，确认未运行任何迁移脚本，抽查历史理发记录 `order_id` 与字段保持原值 | 人工确认 |
