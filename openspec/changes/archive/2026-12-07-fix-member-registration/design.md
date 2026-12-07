## Context

移动端新客登记（`mobile/src/views/barber/Register.vue` → `POST /api/accounts`）是门店录入客户的唯一入口。当前实现有三处会让录入结果不可信，且都是既有代码的真实状态，不是猜测：

1. **后端格式校验有洞。** `backend/controllers/barber_account.go:79-82` 的判定是 `!utils.IsMainlandPhone(utils.NormalizePhone(req.Phone)) && len(req.Phone) == 11`。第二个条件把「原始串长度」当成了进入格式判定的前置条件：原始串长度不为 11 时整个 `&&` 表达式为 false，请求直接放行入库。于是 `13800000`（8 位纯数字）、`1380000000`（10 位纯数字）、`138abc`（含字母）都能穿过校验落库，账户唯一标识失去可信基础。`utils.IsMainlandPhone` 本身的正则是对的，问题在调用点的附加条件。
2. **移动端只校验长度。** `Register.vue:108-109` 的 `handleSubmit` 判定 `form.phone.trim().length !== 11`，不判断号段；`:92-93` 的 `handlePhoneBlur` 同样以长度 11 作为发起查重的前提。故 `12345678901` 这类 11 位非大陆号在前端放行、在后端才被打回。输入框 `maxlength="11"` 在 `:11`（`:12` 为 `required`）。
3. **生日是自由文本。** `Register.vue` 生日字段为普通 `van-field`，无 `type="date"`、无选择器，需手输 `yyyy-MM-dd`；输错只能在提交后被后端 `parseDatePtr` 打回「生日格式错误」。项目内移动端与 PC 端均无现成日期选择器可复用（`frontend/src/views/barber/member/detail.vue` 用的是 Element Plus `el-date-picker`，移动端不能复用）。
4. **登记后落地提示「客户不存在」。** 移动端代码库中不存在「客户不存在」这一字面量（`mobile/src` 全量检索「不存在」只命中一处无关注释），提示经 `mobile/src/utils/request.js` 拦截器以 `showToast(res.message)` 呈现，即文案来自后端。`GET /members/:id` 不存在时后端返回业务码 `404`、message「成员不存在」。生产环境出现该提示的根因未确认。

## Goals / Non-Goals

**Goals:**

- `POST /accounts` 对任何非大陆 11 位手机号一律拒绝，判定基于 `NormalizePhone` 后的值，不受原始串长度影响。
- 移动端登记页用与后端同口径的判定提前拦截，减少无效请求。
- 生日在移动端只能通过日期选择器录入，产出 `yyyy-MM-dd`，上限今天，可留空。
- 登记成功后跳转 id 一律取创建接口响应的 `member_id`；响应缺该字段时不跳转。
- 「不存在」类提示在移动端只有一处文案定义，措辞与后端语义对齐。
- 存量非 11 位账户完全不受影响。

**Non-Goals:**

- 不改账户-成员模型，不改「同号新增家庭成员」流程。
- 不支持非大陆号、短号新增录入。
- 不做存量数据清洗或迁移。
- 不改 PC 端交互，不改 `GET /members/:id` 的查询逻辑。
- 不猜测、不声明缺陷 3 的根因；不做无法复现的「修复」。

## Decisions

### D1 先删除 `len(req.Phone) == 11` 守卫，再把判定收敛为一处

**做法**：分两步，顺序不可颠倒。

1. **删除守卫**：`controllers.CreateBarberAccount` 中 `:79-82` 的 `!IsMainlandPhone(NormalizePhone(req.Phone)) && len(req.Phone) == 11` 整段移除，不保留任何以原始串长度作为短路条件的写法。
2. **收敛判定**：在 `services.CreateAccountWithMember` 开头加唯一一处判定——`NormalizePhone` 后长度必须为 11 且 `IsMainlandPhone` 为真，否则返回 `errors.New("请输入 11 位手机号")`；controller 只保留 `binding:"required"` 与 `utils.Fail(c, 400, err.Error())`。

**理由**：
- **只加正则、保留旧守卫是无效修复。** 旧守卫的结构是「不合法 && 原始串长度 11」，长度不为 11 时短路为 false 即放行。10 位纯数字（如 `1353535333`）归一化后仍是 10 位，若守卫还在，它依然走放行分支入库，验收①里「10 位号必须 400」会被看起来正确地绕过。因此删除守卫是本变更的第一条硬约束，规格中以独立场景锁定该输入形态。
- 现有 `controllers/` 目录没有测试文件，`backend/internal/guard/guard_test.go` 对 controllers 有「禁止手写 c.JSON」等静态检查；把规则放在 controller 意味着要么新增一层 controller 测试基础设施（`httptest` + gin 引擎装配），要么这条规则只能靠人工验。放 service 后可直接用 `backend/services/barber_account_service_test.go` 既有的 `setupBarberAccountTestDB` 覆盖 8 位 / 10 位纯数字 / 含字母 / 11 位非大陆 / 归一化放行五类输入，且能断言「不写库」。
- `backend/CLAUDE.md` 的分层表允许 controller 做「参数校验」，但格式合法性属于业务规则（它决定了账户唯一标识是否可信），与已在该文件内的姓名长度、生日上限校验同级，放 service 更一致。
- 规则放在 service 后，未来任何新增的建账户调用点自动受约束，不会重演「换个入口就漏校验」。

**备选与否决**：
- 保留守卫、只在 `len == 11` 分支内加正则：否决——见上，10 位纯数字仍会入库。
- 只改 controller 的条件（最小改动）：否决——不可单测，且规则仍是「调用点义务」，下次新增入口会再漏。
- 新增 `backend/controllers/barber_account_test.go` 用 `httptest` 覆盖 HTTP 层：否决——项目无 controller 测试先例，需自建 gin 引擎与中间件装配（`PermissionRequired` 需要 JWT 上下文），成本高于收益；HTTP 层的「业务码 400 + 文案」由冒烟脚本覆盖更真实。

### D2 唯一性继续由数据库唯一索引兜底，不加应用层锁

**理由**：`services.CreateAccountWithMember` 已在事务内 `Create` 账户，撞唯一索引时经 `isUniqueViolation` 转成「该手机号已存在账户」（跨 SQLite/MySQL 文本匹配，两种驱动串稳定）。唯一索引是唯一不会因为并发、绕过 service、直接写库而失效的保证；应用层「先查后写」在并发下必然有竞态窗口，加锁（进程内 mutex 或 Redis 锁）只在单实例内有效，多实例部署即失效，还会引入新的失败模式（锁超时、锁泄漏）。

**备选与否决**：
- 事务内 `SELECT ... FOR UPDATE` 再插入：否决——SQLite 不支持行级锁语义，开发库与生产库行为分叉；且唯一索引已能给出同等保证。
- 应用层「先 Count 再 Create」给友好提示：否决——会掩盖并发窗口，让人误以为应用层已保证唯一性；当前「撞索引转业务错误」的路径已足够友好。

### D3 不做存量清洗，强制只作用于新增

**存量短号的唯一成因**：后端把 `len(req.Phone) == 11` 当成归一化后的守卫条件（`controllers/barber_account.go:79-82`）。长度非 11 时整个 `&&` 为 false，请求直接放行入库。开发库 `barber_accounts` id=1 实测为 10 位**纯数字**（不含任何非数字字符），命中的正是这条路径。**不要**把成因写成「前端 `maxlength` 截断导致脏数据」——粘贴 `138 0000 0000` 会被 `maxlength="11"`（`Register.vue:11`）截断成 11 个字符（含分隔符），此时 `len(req.Phone) == 11` 成立、归一化后不足 11 位，反而**被拦下，不产生脏数据**。把这两条路径分清很重要：前者要修，后者是现有守卫的副作用而非缺陷来源。

**理由**：生产库可能存在 7–10 位短号账户（开发库已实测一例）。清洗存量会：改动生产数据（不可回滚风险）、需要处理「清洗后撞号」的合并策略（属于账户合并，是独立变更）、影响历史订单与流水的关联。而格式强制的目的是「新录入不再产生坏数据」，存量坏数据的危害是「不可作为唯一标识用于新增」，这一点由「新增时强制」即可阻断——存量账户仍可查档、开单、导出，其成员的姓名/关系/头像/微信/生日/渠道/备注仍可通过既有 `PUT /members/:id` 更新。注意：系统没有更新账户手机号的接口，本变更 MUST NOT 新增改号入口，也不把「更新成员其它字段」理解为「可更新存量账户档案」。

**备选与否决**：
- 一次性迁移脚本补全短号：否决——短号无法可靠推断缺失位（可能是内部编号），补全即伪造数据。
- 存量账户标记 `legacy` 并在 UI 提示：否决——本变更不动 PC 端与详情接口，标记字段也无消费方，属于超范围。

### D4 缺陷 3 只做两条可验证加固，不猜根因

**做法**：只做（a）跳转 id 一律取创建接口响应的 `member_id`，响应缺该字段时不跳转；（b）「不存在」类文案收拢为一处常量并与后端语义对齐。

**理由**：现有 `Register.vue` 已写作 `goCheckout(res.data.member_id)`，`Checkout.vue` 也按 `route.query.member_id` 取数——从代码看链路是对的，因此「客户不存在」在生产出现更可能是**生产运行的是旧构建**、或**登记与详情请求之间存在未观察到的时序/参数问题**，而这两点都无法在没有生产证据时判定。任何声称「已修复根因」的改动都是猜测，会在验收时无法证明。反过来，两条加固本身是可判定的：id 必须来自响应（可观察 URL 与响应比对）、文案必须唯一（可 grep 校验）。若加固后问题仍复现，说明根因不在前端取数，届时凭证据另开变更。

**备选与否决**：
- 在前端加「详情 404 时自动重试」：否决——掩盖问题，且重试会放大服务端压力。
- 改为跳转前先 `GET /members/:id` 校验存在性：否决——多一次往返，且校验通过后详情请求仍可能失败，不解决问题。
- 直接改后端详情查询逻辑：否决——用户已明确不改详情接口查询逻辑，且无证据指向它。

### D5 前端判定是后端规则的镜像，且只存在一处

**理由**：前端无法 import Go 代码，必须本地实现一次。为防「前端一份、后端一份、页面再内联一份」的三份漂移，约定：正则与归一化步骤只写在 `mobile/src/utils/barber.js`（导出 `normalizePhone` / `isValidMainlandPhone`），`Register.vue` 只调用不内联；规格中以「与 `barber-account` 同口径」表述而非重述规则，避免两处定义互相漂移。

**备选与否决**：
- 前端不做校验，全靠后端：否决——移动端弱网下每次非法输入都要一次往返才提示，店员体验差；且 `maxlength=11` 已在，去掉前端判定会让 10 位号码静默提交后被打回。
- 前端判定完全复述规格中的正则：否决——两处独立定义必然漂移，且规格改动要同步两处。

### D6 与 `barber-account` 既有规格的边界

- `barber-account` 拥有**后端判定与唯一性**：「账户以手机号唯一标识」一条以 MODIFIED 方式收紧格式判定（无条件、基于归一化值），并补「存量非 11 位账户不受影响」边界场景。该需求块的其余内容（账户承载字段、金额以分存储、渠道/关系/状态取值）**原样保留**，不改变语义。
- 新能力 `member-registration` 拥有**移动端登记页的录入与落地**：前端拦截、生日选择器、跳转 id、文案唯一来源。它不重述 `^1[3-9]\d{9}$` 的判定真值，只声明「与 `barber-account` 同口径」。
- 合并影响：`barber-account` 中原有的「手机号格式非法时拒绝提交」场景，示例由单一的 `12345678901` 扩展为 7 位 / 10 位 / 含字母 / 11 位非大陆四类，其余断言（业务码 `400`、HTTP `200`、文案、不写库）不变；「同一手机号再次登记不新建账户」与「并发提交同一手机号只产生一个账户」两条场景原文保留。归档时该需求块原地替换，块位置与其余需求顺序不变。

## Risks / Trade-offs

| 风险 | 影响 | 缓解 |
|---|---|---|
| 存量账户含 7–10 位短号，若某处链路复用 `IsMainlandPhone` 做门禁，收紧后可能误伤 | 存量客户查档/开单失败 | 格式强制只在 `CreateAccountWithMember` 内生效；`POST /members` 不接收手机号，天然不受影响；新增单测显式覆盖「10 位短号存量账户可查详情、可加成员」 |
| 前端判定与后端正则漂移 | 前端放行后端拒绝，店员看到两种提示 | 前端正则只在 `mobile/src/utils/barber.js` 一处；规格只写「同口径」不重述；验收含「提示文案只有一种」场景 |
| 业务码 `400` 配 HTTP `200` 容易被误写成 HTTP 400 | 契约与 `backend/CLAUDE.md` 响应协议冲突，移动端拦截器走错分支（`error.response` 分支而非 `res.code` 分支） | 规格每条错误场景同时写清两层；实现 MUST 用 `utils.Fail`（内部固定 `c.JSON(http.StatusOK, ...)`），MUST NOT 用 `FailWithStatus` |
| Vant `DatePicker` 首次引入，`mobile/components.d.ts` 会被 `unplugin-vue-components` 自动重写 | 工作区出现非预期 diff | 属构建副产物，允许随实现提交；MUST NOT 手工编辑该文件 |
| 缺陷 3 加固后生产仍复现 | 验收标准 4 无法闭环 | design 开放问题已记录需补的证据（登记成功后 `GET /members/:id` 的 URL 与响应、后端日志），复现时另开变更，不在本变更内猜 |
| 生日上限今天在前端限制，后端已有「生日不能晚于今天」校验 | 双重校验，可能出现两端提示措辞不同 | 前端限制可选范围即不产生非法值；后端校验保留作兜底，措辞不进入本变更验收 |

## 不要改动的文件

- `backend/utils/barber_phone.go`：`NormalizePhone` / `IsMainlandPhone` / `MaskPhone` 只复用，MUST NOT 修改其行为或正则（改动会影响脱敏与列表检索）。
- `backend/services/barber_account_service.go` 中除 `CreateAccountWithMember` 开头校验以外的部分：尤其 `CreateMember`（家庭成员流程）、`GetMemberDetail`（详情查询逻辑）、`isUniqueViolation`。
- `backend/controllers/barber_account.go` 中除 `CreateBarberAccount` 以外的 handler。
- `backend/router/router.go`：不新增路由、不改权限码。
- `backend/models/barber_account.go`：不改模型、不改唯一索引定义。
- `frontend/` 下全部文件：PC 端交互不在范围。
- `openspec/specs/` 下任何主规格：本变更只写 delta，主规格由归档流程合并。
- `mobile/src/views/barber/Checkout.vue` 的开单逻辑与 `mobile/src/views/barber/MemberDetail.vue` 的展示逻辑：只允许在「不存在」文案收拢时改错误呈现分支，MUST NOT 改取数参数与业务计算。

## 开放问题

1. **【推断，待确认】「不存在」类文案的取值。** 用户已拍板「文案收拢为一处并与后端语义对齐」，但未指定具体措辞。本规格推断采用后端现有表述「成员不存在」（`services.GetMemberDetail` 的 `errors.New("成员不存在")`）。若用户希望改为「客户不存在」或其它措辞，需同时改后端 message 与移动端常量，属本变更范围内的措辞调整，不改判定逻辑。
2. **【待补证据】缺陷 3 的根因。** 需要用户在生产复现一次并提供三样东西：登记成功后落地页 URL 的完整 `member_id` 值、该次 `GET /members/:id` 的响应体（`code` / `message`）与 HTTP 状态码、同时间窗口的后端日志。三者齐全前，本变更只做 D4 的两条加固，不声明已定位根因。
3. **【待确认】生产构建版本。** 现有代码的 `Register.vue` 已使用 `res.data.member_id` 跳转。若生产出现「客户不存在」，一种可能是生产运行的是旧构建。需确认生产前端构建的提交号；若确为旧构建，加固（a）的实际价值是「防回归」而非「修 bug」，验收标准 4 的判定口径需相应改为「本次构建下无该提示」。
