## 1. 后端数据层（主文件：backend/database/database.go）

- [x] 1.1 新增 `backend/utils/barber_money.go`：分与元换算、金额非负整数校验；验证：`go vet ./...` 通过并有单测覆盖负数与小数
- [x] 1.2 新增 `backend/utils/barber_phone.go`：大陆 11 位格式校验、脱敏函数（保留前 3 后 4）；验证：单测覆盖 `12345`、`13800000000`、非大陆号
- [x] 1.3 新增 `backend/utils/barber_serial.go`：单据号生成（前缀 + 日期 + 6 位当日序列）；验证：单测覆盖同日递增与跨日重置
- [x] 1.4 新增 `backend/models/barber_account.go`：`BarberAccount`（手机号唯一索引、余额与积分字段、会员等级、状态）；验证：`Test_AllModelsRegisteredInAutoMigrate` 不报缺
- [x] 1.5 新增 `backend/models/barber_member.go`：`BarberMember`、`BarberMemberPreference`、`BarberConsentLog`；验证：JSON tag 全为 snake_case
- [x] 1.6 新增 `backend/models/barber_catalog.go`：`BarberServiceItem`、`BarberStoreConfig`、`BarberPointsRule`；验证：金额字段均为 int64
- [x] 1.7 新增 `backend/models/barber_order.go`：`BarberOrder`、`BarberOrderItem`、`BarberOrderPayment`；验证：订单号唯一索引存在
- [x] 1.8 新增 `backend/models/barber_asset.go`：`BarberRecharge`、`BarberBalanceLedger`、`BarberPointsLedger`、`BarberCard`、`BarberCardUsage`；验证：积分流水幂等唯一索引与次卡次数字段存在
- [x] 1.9 新增 `backend/models/barber_import.go`：`BarberImportBatch`（文件哈希唯一索引）、`BarberImportRow`（批次号+手机号唯一索引）；验证：唯一索引在 SQLite 下生效
- [x] 1.10 `database.go` 的 `【gen:migrate】` 锚点后注册全部 18 个新模型到 `AutoMigrate`；验证：`make test` 的模型完整性护栏通过
- [x] 1.11 `database.go` 的 `【gen:permissions】` 块追加 design 第四节列出的全部权限码；验证：`Test_PermissionCodesRegisteredInBaseData` 通过
- [x] 1.12 为新模型写单元测试：唯一索引冲突、默认值、JSON tag；验证：`cd backend && go test ./models/... ./utils/...` 退出码 0

## 2. barber-account 后端（主文件：backend/services/barber_account_service.go）

- [x] 2.1 决策：本次不用 `make gen`（会产出语义重复的无前缀模型与僵尸表、固定注入含 DELETE 的 CRUD 路由与 4 个权限码），改按 `backend/_example/` 范例手写三层；验证：理由已记入 design 第五节
- [x] 2.2 按范例手写 account/member 的 service 与 controller 三层骨架；验证：`go build ./...` 通过且分层护栏不红
- [x] 2.3 实现账户创建与手机号唯一性处理（撞唯一索引转业务码 400）；验证：并发提交同一手机号只产生一条账户
- [x] 2.4 实现手机号查重接口，返回账户下全部成员与两个可选动作标识；验证：命中与未命中两种返回结构正确
- [x] 2.5 实现成员创建：仅姓名必填、同名提示、成员数上限校验、首次到店时间写入；验证：超上限返回 400 且不写库
- [x] 2.6 实现成员列表检索与筛选（姓名、手机号后四位、关系、来源渠道、状态）与分页；验证：返回 `{list,total,page,page_size}`
- [x] 2.7 实现成员详情：账户余额、偏好、同意留痕、余额与积分流水；验证：手机号字段为脱敏形式
- [x] 2.8 实现成员编辑与偏好保存（含敏感信息同意前置校验、偏好发型师有效性、备注 300 字上限）；验证：未同意时保存健康类禁忌返回 400
- [x] 2.9 实现同意留痕写入（类型、告知版本、确认方式、操作店员、时间）；验证：登记后留痕表有对应记录
- [x] 2.10 实现查看完整手机号接口（权限码 `members:phone:view`，写审计日志）；验证：无权限角色返回 403 且不返回完整号码
- [x] 2.11 `router.go` 注册账户与成员路由，GET 列表路由按 design 第四节挂权限码；验证：`Test_DataScopeWiringOnReadRoutes` 与 `Test_PermissionCodesRegisteredInBaseData` 通过
- [x] 2.12 写服务层单元测试覆盖本批全部场景；验证：`cd backend && go test ./services/...` 退出码 0

## 3. barber-catalog 后端（主文件：backend/services/barber_catalog_service.go）

- [x] 3.1 决策：同批次 2，不用 `make gen`（权限码已预注册会冲突，且会产出僵尸模型与多余路由），按 `backend/_example/` 范例手写三层；验证：`go build ./...` 通过且分层护栏不红
- [x] 3.2 实现服务项目 CRUD 与上架状态（下架项目不出现在开单列表、历史订单仍可展示）；验证：单测覆盖下架后查询
- [x] 3.3 实现门店配置读取与更新（单例、仅店主可改、写审计日志）；验证：单测覆盖审计日志记录变更前后值；「仅店主」由路由权限码 `store_config:edit` 保证，护栏校验该码已注册
- [x] 3.4 实现储值扣减顺序配置读取，供订单支付使用；验证：默认值「先扣赠送金」
- [x] 3.5 实现积分规则 CRUD（规则键、积分值、启用状态、非负校验）；验证：停用规则后不再发放
- [x] 3.6 实现会员等级阈值配置（逐级递增校验）；验证：阈值倒挂返回 400
- [x] 3.7 实现单账户成员数上限配置（1–20）；验证：越界返回 400 且不影响存量成员
- [x] 3.8 `router.go` 注册服务项目与门店配置路由；验证：护栏测试通过，豁免资源已登记进 `dataScopeExemptResources`
- [x] 3.9 写服务层单元测试覆盖本批全部场景；验证：`go test ./services/...` 退出码 0

## 4. barber-stored-value 后端（主文件：backend/services/barber_recharge_service.go）

- [x] 4.1 决策：同批次 2，不用 `make gen`，按 `backend/_example/` 范例手写三层；验证：`go build ./...` 通过且分层护栏不红
- [x] 4.2 决策：同上（次卡并入同一主文件 `barber_recharge_service.go`，不单独建模块）；验证：同上
- [x] 4.3 实现充值：主体类型驱动购卡人必填、共享告知必勾、本金与赠送金分账、写余额流水、置会员标识；验证：企业法人缺购卡人信息返回 400 且余额不变
- [x] 4.4 实现会员等级按累计充值本金自动升级（只升不降）；验证：消费至余额为 0 后等级不变
- [x] 4.5 实现余额流水查询（按账户、成员、时间区间，倒序）；验证：返回分页结构且余额等于流水合计
- [x] 4.6 实现余额手工调整（必填原因、不可为负、写流水与审计、不改累计充值本金）；验证：单测覆盖三项校验与留痕；「仅店主」由路由权限码 `recharges:adjust` 保证
- [x] 4.7 实现余额流水「是否已当面告知客户」补登记；验证：登记后余额不变
- [x] 4.8 实现次卡购买（绑定上架项目、总次数与售价校验、写 `次卡购买` 流水、不计入储值余额）；验证：购买后储值余额不变
- [x] 4.9 实现次卡列表与剩余次数查询（按账户）；验证：返回项目名称、总次数、剩余次数、状态
- [x] 4.10 实现余额与流水导出（二次验证 + 审计日志，CSV，密码走请求头避免落日志）；验证：单测覆盖密码校验与审计留痕，导出内容不含明文手机号
- [x] 4.11 `router.go` 注册充值、次卡、余额流水路由并按 design 第四节挂 `DataScope`；验证：护栏测试通过
- [x] 4.12 写服务层单元测试覆盖本批全部场景；验证：`go test ./services/...` 退出码 0

## 5. barber-order 后端（主文件：backend/services/barber_order_service.go）

- [x] 5.1 决策：同批次 2，不用 `make gen`，按 `backend/_example/` 范例手写三层；验证：`go build ./...` 通过且分层护栏不红
- [x] 5.2 实现开单：明细非空校验、应收金额计算、单据号生成、成员存在性校验；验证：空明细返回 400
- [x] 5.3 实现支付：组合支付拆分合计校验、储值按配置顺序扣减、次卡项目匹配与扣次、单事务；验证：拆分合计不等返回 400 且无任何余额变动
- [x] 5.4 实现支付后成员统计更新（累计消费、到店次数、最近到店时间）；验证：三项同步变更
- [x] 5.5 实现订单列表筛选（成员、账户手机号、发型师、日期区间、支付方式、状态）与分页；验证：返回分页结构
- [x] 5.6 实现订单详情（明细、支付拆分、积分流水、余额流水）；验证：组合支付订单可看到拆分与流水
- [x] 5.7 实现已支付订单禁止修改金额与项目；验证：改金额返回 400 且数据不变
- [x] 5.8 实现已支付订单备注修改；验证：备注更新且金额与明细不变
- [x] 5.9 实现整单退款（回滚储值、次卡次数、积分、成员统计、单事务、必填原因、写审计）；验证：重复退款返回 400 且无余额变动
- [x] 5.10 `router.go` 注册订单路由并挂 `DataScope("orders")`；验证：护栏测试通过
- [x] 5.11 写服务层单元测试覆盖本批全部场景；验证：`cd backend && go test ./services/...` 退出码 0
- [x] 5.12 写事务回滚测试：支付中途失败时账户余额、积分、次卡次数、成员统计全部回到原值；验证：测试退出码 0

## 6. barber-points 后端（主文件：backend/services/barber_points_service.go）

- [x] 6.1 实现消费积分按实收金额取整发放（实收为 0 不发放）；验证：12850 分发放 128 积分
- [x] 6.2 实现首次到店奖励发放（同一成员仅一次、规则停用不发放）；验证：第二单不再发放
- [x] 6.3 实现积分流水写入与余额更新（与订单支付同事务、余额等于流水合计）；验证：流水合计与余额一致
- [x] 6.4 实现积分流水查询（按账户、成员、时间区间，倒序）；验证：返回分页结构
- [x] 6.5 实现积分手工调整（必填原因、不可为负、写流水与审计）；验证：单测覆盖三项校验与留痕；「仅店主」由路由权限码 `points_ledgers:adjust` 保证
- [x] 6.6 实现积分余额上限风控（默认 100000、可配置）；验证：超上限拒绝发放且余额不变
- [x] 6.7 实现积分一致性校验接口（权限码 `points_ledgers:verify`，返回不一致清单）；验证：构造不一致数据能被检出
- [x] 6.8 `router.go` 注册积分流水路由并挂 `DataScope("points_ledgers")`；验证：护栏测试通过
- [x] 6.9 写服务层单元测试（含发放幂等与上限）；验证：重复触发发放只加一次积分

## 7. barber-import 后端（主文件：backend/services/barber_import_service.go）

- [x] 7.1 决策：同批次 2，不用 `make gen`，按 `backend/_example/` 范例手写三层（主文件 `barber_import_service.go`）；验证：`go build ./...` 通过且分层护栏不红
- [x] 7.2 实现模板下载（含表头、字段说明与示例行）；验证：返回可下载文件且非授权角色返回 403
- [x] 7.3 实现文件上传与解析（Excel 走 excelize、CSV 走标准库、1000 行上限、格式校验、内存解析不落盘）；验证：超 1000 行返回 400
- [x] 7.4 实现逐行校验与错误明细（手机号格式与唯一性、金额非负整数、积分非负整数），预览态不触碰账户与余额；验证：预览后账户余额与流水均无变化
- [x] 7.5 实现文件内手机号重复处理（提示并取最后一行）；验证：重复行标记为跳过且只采用最后一行
- [x] 7.6 实现确认导入（覆盖/跳过、创建账户与首位成员「待补充」、期初余额流水与积分流水、幂等、单事务）；验证：重复确认同一批次不重复加余额
- [x] 7.7 实现批次列表与详情查询（成功/失败/跳过行数、逐行结果、状态）；验证：按时间倒序返回
- [x] 7.8 实现整批回滚（24 小时限制、期间无消费判定、反向流水、单事务、已回滚不可重复）；验证：存在已消费账户时拒绝回滚
- [x] 7.9 `router.go` 注册导入路由并挂 `DataScope("import_batches")`；验证：护栏测试通过
- [x] 7.10 写服务层单元测试（含幂等、文件哈希识别、回滚）；验证：`go test ./services/...` 退出码 0

## 8. 管理后台页面（主文件：frontend/src/views/barber/）

- [x] 8.1 账户与成员列表页（检索、筛选、分页、脱敏手机号、关系与头像）；验证：`npm run build` 通过
- [x] 8.2 成员详情页（账户条、成员切换、偏好、余额与积分流水 tab、查看完整手机号入口）；验证：页面可渲染且数据与接口一致
- [x] 8.3 订单列表与详情页（筛选、支付拆分、关联流水）；验证：组合支付订单可看到拆分
- [x] 8.4 服务项目管理页（CRUD 与上下架）；验证：下架后开单列表不再出现
- [x] 8.5 门店配置页（主体类型、扣减顺序、积分规则、等级阈值、成员数上限）；验证：非店主进入为只读
- [x] 8.6 充值与余额流水页（充值录入、手工调整入口仅店主可见、流水告知状态补登记）；验证：非店主看不到手工调整入口
- [x] 8.7 积分流水与一致性校验页（流水查询、触发校验、展示不一致清单）；验证：校验结果可展示
- [x] 8.8 次卡管理页（购买、列表、剩余次数）；验证：购买后列表更新
- [x] 8.9 导入页（模板下载、上传预览、逐行明细、确认导入、批次列表、回滚）；验证：预览态不产生余额变动
- [x] 8.10 `frontend/src/api/index.js` 追加全部理发店接口定义；验证：接口路径与后端路由一致
- [x] 8.11 `frontend/src/router/index.js` 将全部页面归入「理发店」分组；验证：`make lint` 的 menu-group 规则通过
- [x] 8.12 跑 `cd frontend && npm run lint && npm run build`；验证：两条命令退出码均为 0

## 9. 店员 H5 页面（主文件：mobile/src/views/barber/）

- [x] 9.1 新客登记页（手机号失焦查重、选择已有成员/新增家庭成员、保存并直接开单）；验证：命中已有手机号时展示成员列表
- [x] 9.2 成员查档页（姓名与手机号后四位检索、列表展示关系与头像）；验证：检索命中正确
- [x] 9.3 成员详情页（账户余额、偏好、禁忌红色强提示、余额与积分流水）；验证：禁忌标签在顶部高亮
- [x] 9.4 开单结算页（项目选择、支付方式、组合支付拆分、储值不足置灰显示差额、次卡选择）；验证：储值不足时显示差额且提交被拒
- [x] 9.5 充值页（本金与赠送金、共享告知勾选、购卡人信息按主体类型必填）；验证：企业法人缺购卡人信息无法提交
- [x] 9.6 购买次卡页（选择上架项目、总次数与售价）；验证：下架项目不可选
- [x] 9.7 余额流水页（按账户查看变动与告知状态）；验证：流水按时间倒序
- [x] 9.8 `mobile/src/api/` 追加理发店接口定义；验证：接口路径与后端路由一致
- [x] 9.9 `mobile/src/router/` 注册店员端路由；验证：路由可访问且受登录保护
- [x] 9.10 跑 `cd mobile && npm run lint && npm run build`；验证：两条命令退出码均为 0

## 10. 冒烟脚本与全链路验证（主文件：backend/scripts/smoke-barber.sh）

- [x] 10.1 写冒烟脚本：登记新客 → 开单（储值+现金组合） → 校验余额与积分变动 → 次卡购买与扣次 → 整单退款 → 导入预览 → 确认导入 → 回滚；验证：脚本可执行且每步有断言
- [x] 10.2 冒烟脚本可由一条命令重复执行（`backend/scripts/smoke-barber.sh`），且每次运行前清理自身产生的数据；验证：连续执行两次均退出码 0
- [x] 10.3 跑 `make test`；验证：退出码 0，含 guard 全部护栏
- [x] 10.4 跑 `make lint`；验证：退出码 0，含 menu-group 规则
- [x] 10.5 跑 `make smoke`；验证：退出码 0，登录与受保护路由断言通过
- [x] 10.6 跑 `backend/scripts/smoke-barber.sh`；验证：退出码 0
- [x] 10.7 跑 `cd frontend && npm run build`；验证：退出码 0
- [x] 10.8 跑 `cd mobile && npm run build`；验证：退出码 0
- [x] 10.9 核对 `Test_DataScopeWiringOnReadRoutes`、`Test_PermissionCodesRegisteredInBaseData`、`Test_AllModelsRegisteredInAutoMigrate`、`Test_FrontendPermissionCodesRegisteredInBackend` 全部通过；验证：无红灯
- [x] 10.10 写验收报告：四层覆盖（构建/逻辑/交互/视觉）、结论、待人工确认项，证据写入 `/tmp/workbuddy-barber-core-verify.log`；验证：报告与日志路径可引用
