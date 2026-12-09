## Context

两端交互盘点（`docs/理发店/交互优化盘点-2026-12-09.md`）列出 22 项问题。本次变更按「不碰后端 → 按人检索 → 报表闭环 → 移动端订单详情」四批推进，一次走完。

当前事实（读码确认）：

- `GetMemberList` 用 `MemberBrief` 出参，只有 `phone_masked`，没有账户称呼；`barber_accounts.title` 可空。
- `OrderListFilter` 只有 `MemberID` 与 `PhoneLastFour`，没有关键字，所以订单页无法按姓名搜。
- `updateConsumeOrderRemarkTx` 对 `status != pending` 的订单直接拒绝金额/项目改动，且**无论如何只更新 remark**——待支付订单改项目在后端根本没有实现路径。
- `ChurnReport` / `NewCustomerReport` / `PredictionReport` 三张名单的行里都已经有 `member_id`（602 / 1165 / 1418 行），行操作不需要新增关联字段。
- 完整手机号已有受权限控制的独立接口 `GET /members/:id/phone`（`members:phone:view`）。
- 数据库用 GORM `AutoMigrate`（`database/database.go:79`），给已有 model 加列会走 `ALTER TABLE ADD COLUMN`，SQLite 下安全。

## Goals / Non-Goals

**Goals:**

1. 两端不再出现「手输业务主键」，列表不再展示 `账户ID 31`。
2. 高频页面的触控与滚动体验达标（44px 触控目标、结算页一屏内可达支付区）。
3. 「编辑消费」的承诺与实际能力一致：待支付能改项目和折扣，已支付只能改备注且文案明说。
4. 报表名单从「看」变成「能动手」：看客户、取号、标回访。
5. 移动端订单可查明细、可退款。

**Non-Goals:**

- 不做 PC 端工作台/首页（报表首屏已承担概览职能）。
- 不做成员列表的「等级 / 余额 / 沉睡天数」筛选与排序（需要新的聚合查询，另开变更）。
- 不改理发记录「先保存再传照片」的顺序（涉及离线队列与 `form.id` 依赖，风险高于收益）。
- 不做报表的准确率回溯与可视化调参（spec 里已列为 P1）。
- 不新增第三方依赖，不改构建与部署链路。

## Decisions

### D1. 待支付可改项目、已支付锁死，而不是统一放开

用户口径是「可改项目/数量/折扣，支付锁定」。落地时按订单状态二分：

- `pending`：允许改 `items` 与 `discount_cents`，服务端重算 `receivable_cents`，`paid_cents` 保持 0。
- 已支付：维持现有拒绝分支，只改备注。

理由：资金已经进账的单子改金额，必须同步冲正支付流水（现金/微信/储值/次卡各自的账），否则日结对不上。系统已有退款能力，正确路径是「退款 → 重开」。这条也写进了 `state.md` 的推断口径，批准即视为接受。

### D2. 编辑接口不动成员、发型师与支付方式

`buildPayload(true)` 目前会把 `payments` 一起发上去，但后端编辑路径根本不处理 payments。本次显式在服务端拒绝这三个字段的变更，避免前端误以为能改、也避免半吊子写入。

### D3. 账户称呼由后端补 `account_title`，空则回落首位成员姓名

复用 `ListAccounts` 里已有的 `accountDisplayTitle` 逻辑（称呼为空取首位成员姓名）。五个列表接口（成员 / 次卡 / 充值 / 余额流水 / 积分流水）统一加这个字段，前端只换列，不自己拼。

不做「前端拿 account_id 再逐个查账户」——那是 N+1，一页 10 行就是 10 次请求。

### D4. 订单关键字用一条 SQL 多路匹配，不拆成两次查询

`keyword` 同时匹配 `barber_members.name`、`barber_accounts.title`、`barber_accounts.phone`，走 `EXISTS (SELECT 1 FROM barber_members ...)` 子查询，与 `ListAccounts` 的写法保持一致。避免「先查账户再查成员再拼 ID」的三段式。

### D5. 报表手机号按需单取，不在名单里返回明文

名单行只给 `member_id` 与 `last_follow_up_at`。点「查看手机号」时调 `GET /members/:id/phone`，由该接口校验 `members:phone:view` 与数据范围。理由：报表会被导出、会被截图，明文手机号一旦进列表响应就绕过了权限设计。

### D6. 回访标记用单列 `last_follow_up_at`，不建跟进表

只需要「最近一次联系时间」与「距今天数」，不需要跟进历史、跟进人、跟进结果。单列 + `updated_by` 足够。建表会把这次变更从 M 档推到 L 档的表结构重构，收益不匹配。

标记接口为 `POST /api/members/:id/follow-up`，幂等（重复调用只更新时间）。

### D7. 移动端订单详情做独立页面，不做弹层

Vant 的 popup 在长内容（明细 + 支付拆分 + 流水）下滚动与返回手势都不好用，且详情需要能被「从订单页进入 → 返回订单页」这一条历史链正确承载。独立页面 `OrderDetail.vue` 沿用现有的 `replace/push` 语义。

### D8. 触控目标在页面内覆盖，不改 Vant 全局主题

Vant 的 `size="small"` 默认 24px 高。全局改会波及所有按钮的视觉密度。只在结算页把支付方式按钮换成网格布局 + 自定义高度 44px，其余页面用 `size="normal"`。

## Risks / Trade-offs

| 风险 | 影响 | 处置 |
|---|---|---|
| 放开待支付编辑后，前端仍发送 payments，后端忽略 | 用户以为改了支付方式但没生效 | 前端在编辑态禁用支付区并加一行说明；后端 D2 显式拒绝 |
| 五个列表接口加字段，导出功能复用同一 filter | 导出列与列表列不一致 | 导出走 `MemberListFilter`，字段变更对导出透明；导出模板不动 |
| `last_follow_up_at` 加列在旧库上 | AutoMigrate 需要重启才生效 | 冒烟脚本先打标记接口，失败即报；文档写明需重启后端 |
| 移动端订单详情新增页面 | 路由与返回链需要与现有 replace 语义对齐 | 详情页用 push，从列表进；退款成功后就地刷新不跳转 |
| 4 批一次性交付，任务多 | 中途上下文耗尽 | `tasks.md` 分批勾选，`wbspec resume` 可续；每批结束写验收日志 |

## 别动的文件

- `backend/services/barber_order_service.go` 的退款计算（`scaleAmount`、`partialRefund` 相关）——本次只在 `OrderListFilter` 与列表查询上加 `Keyword`，退款链路零改动。
- `backend/services/barber_consume_service.go` 的积分生成与幂等键逻辑。
- `mobile/src/utils/photoQueue.js`（离线照片队列）。
- `frontend/src/components/GuideTour.vue` 与 `frontend/src/guide/flows.js`（引导流程），除新页面需要补一步外不改结构。
