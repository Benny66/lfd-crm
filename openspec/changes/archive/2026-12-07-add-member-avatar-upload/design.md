## Context

客户详情页当前是纯文本头像输入框（`frontend/src/views/barber/member/detail.vue:58-60`），列表页虽有 `el-avatar`（`frontend/src/views/barber/member/index.vue:56`）但无上传入口。后端已有可复用的照片手法：`sniffMime` / `extForMime` / `models.HaircutPhotoMaxBytes`（5MB）/ `LocalStore`（`backend/services/barber_haircut_photo_service.go:30-31,77-103,151-173`），但头像 **MUST NOT** 复用它的 30 分钟签名 URL（`backend/utils/photo_sign.go:20,35`）——签名会过期，头像存库后需要长期稳定回显。

已核实的事实：`BarberMember.Avatar` 为 `size:255` 字符串（`backend/models/barber_account.go:67`）；`UpdateMember` 已支持把 avatar 写入空串（`backend/services/barber_account_service.go:469-470`）；`submitBase` 整体提交表单（`detail.vue:423`）；422/403 门禁复用 `members:edit`，`members` 在 dataScope 豁免清单（`backend/internal/guard/datascope_wiring_test.go:50`）；`utils/request.js:23-25` 对 `FormData` 自动删除 `Content-Type`。

## Goals / Non-Goals

**Goals:**

- 店员能在详情页上传、更换、移除头像，三种动作真实生效。
- 已有头像（含旧 URL 值）以图片正常回显，移除后回退姓名首字。
- 头像 URL 稳定且受控访问：不走 30 分钟签名，不暴露公开 `/static` 目录。
- 单店无多租户隔离、不引入新依赖、不新增权限码。

**Non-Goals:**

- 不改造通用上传基座、不抽象新的文件服务层。
- 不引入图片裁剪库、不做多图/批量头像。
- 不动移动端与小程序。
- 不清洗或迁移存量非本能力生成的 avatar 值。

## Decisions

### 决策一：为何新建成员头像专用上传接口，而不改造通用上传基座

**选择**：新建 `POST /api/members/:id/avatar` 专用接口与 `services` 中的头像服务函数。

**理由**：仓库没有通用上传接口可复用；`sniffMime` / `extForMime` 虽在 `services` 包内可复用，但它们服务于「理发记录照片 + 同意留痕 + 每条 9 张 + 回收站 + 签名读取」这套语义（需 `consent_type`、需 `record_id`、多文件）。头像语义完全不同：单张、无同意门禁、无回收站、URL 稳定且不签名。把两者合并成一个「通用基座」会引入大量条件分支，违反「业务专属逻辑不进基座」的依赖登记判据，也会扩大 guard 测试面。

**否决方案**：① 扩展 `POST /haircut_records/:id/photos` 让头像借用——会错误带上照片同意门禁与 5MB 多图语义，且签名 URL 会过期，直接否决；② 抽象通用 `UploadService` 统一两者——属于超出 M 档位的基座改造，无第二消费者，YAGNI，否决。

**取舍**：接受与照片服务在校验环节少量代码同构（共享函数而非共享流程），换取两条链路互不牵连。

### 决策二：稳定 URL 与鉴权读取的具体方案（已定稿）

**选择**：**带不可猜令牌的专用受控读取路由**，令牌由存储相对路径编码而来，不含过期时间与签名。

具体形态与流程：

1. `service` 校验通过后调用 `store.Save("barber_avatar", extForMime(mime), reader)`。`LocalStore.Save` 用 `crypto/rand` 生成随机文件名（当前为 8 字节 hex，64 bit 熵）并返回相对路径，形如 `barber_avatar/3f9a....jpg`。
2. `token = base64.RawURLEncoding.EncodeToString([]byte(relPath))`（URL 安全字符集，无 `/`、无 `=`）。稳定 URL 为 `/api/member_avatars/<token>`，长度约 70 字符，远小于 255。
3. 读取路由 `GET /api/member_avatars/:token` 挂在 `api` 组但**不**进 `protected` 组（与 `backend/router/router.go:267` 的 `haircut_photos` 同位置策略）：base64 解码 → 校验解码串严格以 `barber_avatar/` 开头、仅单段文件名、扩展名在 `{jpg,png,webp}` 内（与 `extForMime` 产出一致）、不含 `..` → `store.Open(relPath)` → 嗅探 `Content-Type` → 以 `io.Copy` 流式返回字节并设置 `Cache-Control: private, max-age=31536000`。校验或打开失败返回 HTTP 404（`c.Status(404)`），不返回业务 envelope。
4. 访问凭证即令牌本身：不可猜 + 只能落在 `barber_avatar/` 内 + `LocalStore.abs` 有路径穿越防护。这是**capability URL** 鉴权，控制器逐个请求校验，与「把 `./uploads` 挂成公开目录」有本质区别。

**否决方案**：

- **挂 JWTAuth 的读取路由**：`<img>` / `el-avatar` 无法携带 `Authorization` 头，全部头像会 401（`backend/utils/photo_sign.go:16` 与 `router.go:266` 已明确记录该约束）。除非改 cookie 会话或前端逐图 blob 拉取，均超范围，否决。
- **公开 `/static` 映射**：`r.Static("/static", "./static")` 在鉴权组外（`router.go:13`），无任何校验、可被枚举，违反「读取 MUST 走鉴权路由」的硬约束，否决。
- **URL query 带 JWT**：JWT 会过期，URL 不稳定且令牌进入日志/Referer，否决。
- **前端 axios 拉 blob 再 `URL.createObjectURL`**：`el-avatar` 不直接支持且列表页会产生 N+1 请求，改动面远大于 M 档位，否决。

### 决策三：为何禁止签名 URL

`utils.SignPhotoURL` 生成 `/api/haircut_photos/:id?exp=...&sig=...`，有效期 30 分钟。头像 URL 会被长期存进 `BarberMember.Avatar`，浏览器缓存、列表页、详情页都会复用它。若使用签名：30 分钟后所有存量头像同时失效变破图，直接违背验收项「已有头像回显」；且 URL 随 `exp` 变化，不满足「稳定」。头像也不具备理发照片那种时效隐私诉求。因此以**不设过期的不可猜令牌**替代时效签名。

### 决策四：旧头像值兼容策略

不做数据迁移、不清洗历史值。`avatar` 字段保持字符串语义：存量完整 http 地址、绝对路径、相对路径直接作为 `img src` 交给浏览器解析；新上传写入本能力的 `/api/member_avatars/<token>`。两者在同一字段共存，`el-avatar` 与详情页预览都按「有值即作为图片 src」处理。空字符串仍按首字占位处理（`detail.vue:322` 的 `m.avatar || ''`、`index.vue:56` 的 `slice(0,1)`）。

### 决策五：两段式保存 vs 上传即写库（推断，待确认）

**规格基线采用两段式**：上传接口只落盘并返回 URL 填入表单；用户点「保存资料」时随 `PUT /members/:id` 由 `UpdateMember` 写库。

**理由**：`detail.vue:423` 现状就是 `submitBase` 整体提交 `baseForm`，头像只是其中一个字段。沿用该路径可保持「保存资料」按钮语义不变、不新增写库入口、与既有 `UpdateMember` 的空串移除能力天然兼容，改动最小。

**否决方案（上传即写库）**：会让上传动作产生副作用（点完上传即改库，即便用户不点保存），改变保存按钮语义，且移除仍需另走 `PUT`——两种写库路径并存反而更复杂。但**该口径是依据代码现状推断，非用户明确拍板**，须在闸门单列请用户确认；若被否决，MUST 按 spec 中「两段式保存」需求的约定走范围变更，不得静默混用。

**两段式带来的取舍**：上传后未保存就离开会留下未被任何成员引用的文件。本期不做孤儿清理，读取路由也**不**校验「库中是否仍引用该令牌」——因为两段式下上传后需立即可预览，若要求库已引用则预览必然 404。代价是移除/替换后旧文件仍可通过旧令牌访问；令牌不可猜且 UI 不再暴露它，风险可接受。清理策略列入开放问题。

### 不改动的文件（明确边界）

- `backend/utils/photo_sign.go`：签名机制保持原样，头像不调用它。
- `backend/internal/storage/*`：`LocalStore` / `Save` / `randomName` / `abs` 路径防护均复用，不修改。
- `backend/internal/guard/datascope_wiring_test.go` 的 `dataScopeExemptResources`：不改豁免清单，不给头像开特例。
- `backend/router/router.go:13` 的 `r.Static("/static", ...)`：不改公开静态目录。
- `frontend/src/utils/request.js`：FormData 自动删 `Content-Type` 的逻辑已满足需求，不改。
- `deps.yaml`：无新依赖，不改。
- `mobile/`、`miniapp/`：本期不动。
- 通用上传基座与 `services/barber_haircut_photo_service.go` 的流程：只复用其校验函数，不改其代码。

## Risks / Trade-offs

- **两段式留孤儿文件**：未保存的上传、替换/移除后的旧文件会滞留在 `uploads/barber_avatar/`。缓解：本期接受；开放问题中登记清理策略。
- **旧令牌仍可读**：移除后旧 URL 未失效。缓解：令牌 64 bit 随机且 UI 不再暴露；头像非敏感隐私内容。若后续要求移除即吊销，需在读取路由增加「库中仍引用该 URL」校验，但会破坏两段式预览——须同时改保存策略，属范围变更。
- **缓存长期化**：`max-age` 设一年依赖「URL 随内容变化」不变式；若未来允许原地覆盖同一令牌的文件，会出现缓存脏图。缓解：本期每次上传都生成新随机文件名，绝不覆盖。
- **64 bit 令牌熵**：对内部系统头像足够；若将来暴露到公网，应提升到 16 字节以上。
- **guard 护栏**：新增 GET 读取路由不得带 `:view` 权限码，否则 `Test_DataScopeWiringOnReadRoutes` 会要求挂 DataScope；新增 POST 上传路由不得引入未注册权限码，否则 `Test_PermissionCodesRegisteredInBaseData` 变红。

## 开放问题

1. **稳定 URL 方案（本设计已选：专用受控读取路由 + 不设过期的不可猜令牌）**——请在闸门确认是否接受「读取路由不挂 JWT、以 capability 令牌鉴权」这一前提（理由：`<img>` 无法携带请求头，且必须避开 30 分钟签名与公开 `/static`）。
2. **两段式保存口径（推断，待确认）**——是否同意「上传只返回 URL、点保存才写库」；若否，改为上传即写库，保存按钮语义与接口边界须重做。
3. **孤儿文件清理策略**——本期是否接受不清理；若不接受，需追加定时任务或写入时删除旧文件（会与两段式预览冲突，须同期调整）。
