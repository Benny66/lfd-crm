# barber-core 验收报告

变更：`openspec/changes/barber-core`（模式 standard / 档位 L）
证据日志：`/tmp/workbuddy-barber-core-verify.log`

## 验收结论

**通过（含待人工确认）**

- 构建、逻辑、交互三层均有自动化命令且退出码 0；视觉层已由双端浏览器实机走查覆盖。
- 待人工确认项见第五节（共 3 条：走查视口单一、state.md 8 条推断口径、在途变更未收尾）。
- 已知偏离 PRD 3.11：发型师数据范围保持全员可见（用户 2026-12-07 拍板，单店共享优先）。

## 一、四层覆盖

| 层 | 验证手段 | 结果 |
|---|---|---|
| 构建 | `go build ./...`、`frontend npm run build`、`mobile npm run build` | 全部通过 |
| 逻辑 | `go test ./services/...`（含 18 个导入用例、退款原路退回等）、`make test` | **全部通过**，`make test` 退出码 0 |
| 交互 | `make lint`（含 menu-group 规则）、前端与 mobile 页面路由可达、接口字段与后端契约逐一对齐 | 通过 |
| 视觉 | 双端浏览器实机走查（管理后台 9 页 + H5 8 页，646×811 视口，含真实下单/充值/购卡/补登记） | 通过；走查中发现并修复 9 个缺陷（含 2 个后端），见第三节 |

## 二、端到端证据（`backend/scripts/smoke-barber.sh`，连续两次退出码 0）

1. 建服务项目 → 2. 登记新客 → 3. 储值充值（本金 1000 + 赠送 100）
4. 开单结算（储值 100 + 现金 28，应收 128）→ 5. 校验余额与积分（赠送金全额抵扣、积分 128+50=178）
6. 购买次卡 5 次 → 7. 次卡扣次开单（剩 3 次）→ 8. 整单退款（余额恢复、该订单积分扣回）
9. 导入模板下载 → 上传预览（预览态查不到账户）→ 确认导入（余额与积分到位）→ 10. 回滚（余额归零）

`make smoke`（基座冒烟 + 数据权限 7 条断言）退出码 0。

## 三、修复的缺陷

### 3.1 冒烟暴露

**储值退款未原路退回**：消费时系统按门店配置把一笔储值支付拆成「赠送金 + 本金」各写一条流水，但支付行只登记一笔 `method=4`；原退款实现按支付行全额退回本金，导致客户用赠送金消费后赠送金被「换成」本金（资产凭空增值）。
修复：退款从该订单的消费流水还原实际扣减的赠送金/本金金额原路退回；流水缺失或金额对不上时回退为全额退本金。新增单测 `Test_RefundOrder_StoreValueReturnedOriginalWay`，冒烟断言同步收紧。

### 3.2 双端浏览器实机走查暴露（全部已修 + 补单测）

走查环境：后端 release 模式起在 `127.0.0.1:18080`（临时库），`backend/dist` → `frontend/dist`、`backend/dist-mobile` → `mobile/dist` 软链托管双端；浏览器按 `browser-use` 规则由用户接管完成一次登录，`/m/` 同 origin 复用 token。

| # | 缺陷 | 影响 | 修复 |
|---|---|---|---|
| 1 | 成员详情「偏好与禁忌」整块空白：后端偏好标签出参是 JSON 字符串，前端按数组 `.join()` 崩溃 | 双端详情页不可用 | 新增 `services.PreferenceView`（标签为 `[]string`）+ `parseTags`/`toPreferenceView`，`GetMemberDetail` 返回视图；双端各加 `toArray()` 兜底。单测 `Test_GetMemberDetail_PreferenceTagsAreArrays` |
| 2 | 成员列表接口不支持 `account_id` 过滤 | H5 选经办成员时**跨账户串号**（账户 1 的成员列表里出现账户 2 的成员），可能把充值/购卡记到别人头上 | `MemberListFilter` 加 `AccountID`，service 加过滤、controller 读 `account_id`；单测 `Test_GetMemberList_MasksPhoneAndFilters` 补账户过滤断言 |
| 3 | H5 充值/购卡提交被后端拒（`MemberID required`）：页面只有裸「账户ID」输入，没有经办成员选择器 | spec 要求「充值记录 MUST 含经办成员」，H5 根本无法成功提交 | 两页改为账户只读展示 + 经办成员单选（取该账户成员，默认本人），查档跳转带上 `member_id`；提交前前端校验 |
| 4 | 首页「储值充值/购买次卡/余额流水」入口无账户，进去只能手输账户 ID | 真实门店不可用 | 三入口改为先进「选择客户 · 动作」列表（`/barber/members?redirect=`），选中后带 `account_id`/`member_id` 跳转；三页在无账户时显示「请先选择客户」引导 |
| 5 | 充值流水「已当面告知客户」恒为 false：店员当场勾了共享告知，流水仍显示未告知 | 合规留痕失真，且 H5 缺补登记入口 | `appendBalanceLedger` 增加可选 `notified` 参数，充值时随 `share_notified` 留痕；H5 余额流水补「补登记告知」按钮（后台已有）。单测 `Test_CreateRecharge_LedgerKeepsShareNotice`；`Test_MarkLedgerNotified_DoesNotChangeBalance` 改用手工调整流水验证 |
| 6 | 时间字段直接展示 RFC3339 原始串（`2026-12-07T14:19:35.408483+08:00`） | 双端可读性差 | 双端各加 `fmtTime`，覆盖成员最近到店、余额/积分流水、订单支付时间、次卡购买时间、充值时间 |
| 7 | 开单结算「储值不足」提示判定写反（写成「储值支付额 > 余额」），且差额补齐后提示不消失 | spec 场景「储值不足时提示差额」不生效；补齐后像报错 | 改为「选了储值且余额覆盖不了应收」时提示还差多少，差额补齐后自动消失；提交判定改用独立的 `storeOverdraft`（储值行不得超过余额），不再被提示阻断 |
| 8 | 后台抽屉固定 `720px/640px` 在窄屏溢出、左侧被裁（`custom-class` 在当前 Element Plus 版本不生效） | 平板竖屏/小窗看不全订单与导入明细 | 改为响应式 `:size`，取 `min(基准宽, 94vw)` 并监听 resize |
| 9 | 后台储值/积分/次卡「账户ID」筛选默认显示 `0` | 易误解为「查账户 0」 | 改为可空 + placeholder「全部」，`min=1`；后端 `0` 仍表示不限 |

走查覆盖页面：管理后台 客户档案 / 成员详情 / 订单 + 详情抽屉 / 服务项目 / 储值与次卡充值 / 积分 / 次卡 / 存量导入 / 门店配置；H5 首页 / 成员查档 / 成员详情 / 开单结算 / 储值充值 / 购买次卡 / 余额流水 / 新客登记。
走查中实际产生的业务数据：开单结算 1 单（储值 100 + 现金 298，储值不足差额提示 → 补齐 → 提交成功）、H5 充值 2 笔、购卡 1 张、流水补登记告知 1 次，账务结果与接口返回逐项核对一致。

### 3.3 仍存在的已知小问题（未修）

- 窄视口（<700px）下后台表格固定操作列会遮挡相邻列；桌面宽屏正常。
- 余额流水中「次卡购买」流水变动恒为 0（次卡不消耗储值），属留痕设计，但店员可能误读。

## 四、基线假阳性的处理（已闭环）

`Test_FrontendPermissionCodesRegisteredInBackend` 曾报前端权限码 `group:users`（`frontend/src/utils/permissionTree.js` 注释）与 `group:xxx`（`frontend/src/views/system/role/index.vue` 两处注释）未在后端注册。三处均为**注释里的示例字符串**，由在途变更 `add-permission-tree-grouping` 引入，护栏正则 `['\"`]([a-z_][a-z0-9_]*:[a-z_][a-z0-9_]*)[\"'`]` 会抓注释中的引号包裹字符串。

按 design「不改护栏判定逻辑」的约束，采用**改写注释措辞**方案：把三处示例改写为不带引号包裹的 `group:<模块名>`，语义不变、行为零影响，护栏不再误抓。改写后 `make test` 退出码 0，四项护栏（`Test_DataScopeWiringOnReadRoutes`、`Test_PermissionCodesRegisteredInBaseData`、`Test_AllModelsRegisteredInAutoMigrate`、`Test_FrontendPermissionCodesRegisteredInBackend`）全部 PASS。

## 五、待人工确认

1. **视觉层已覆盖（双端实机走查）**，但仅在 646×811 单一视口 + Chrome 内核下验证；未覆盖真实手机浏览器、Safari 与宽屏多分辨率。
2. **state.md 中 8 条推断口径仍未确认**：店主判定、导出二次验证方式、不做定时调度、退款全额扣回积分、导入回滚无消费判定、充值本金必须 >0、退款扣回积分允许为负、导入「覆盖」按累加期初流水实现。
3. **在途变更未收尾**：`fix-mobile-deploy-runtime`（12/13）、`dict-management-split`（27/29）与本次共用 `router.go` / `database.go` / 前端路由，合并时需留意冲突。
