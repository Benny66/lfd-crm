# member-avatar Specification

## Purpose

TBD - created by archiving change add-member-avatar-upload. Update Purpose after archive.

## Requirements

### Requirement: 成员头像专用上传接口 MUST 校验文件并返回稳定 URL

系统 MUST 提供成员头像专用上传接口 `POST /api/members/:id/avatar`，以 multipart 单文件字段 `file` 接收一张图片。该接口 MUST 落盘到现有 LocalStore，并 MUST 返回一条**稳定**的头像 URL；该 URL MUST NOT 带过期时间参数、MUST NOT 带签名参数，且在上传完成后可长期反复读取。

上传接口 MUST 复用既有照片校验能力，MUST NOT 另写第二套判定：单张上限 MUST 为 `models.HaircutPhotoMaxBytes`（5MB）；真实类型 MUST 由 `sniffMime` 嗅探前 512 字节判定，MUST NOT 只信客户端声明的 `Content-Type` 或文件扩展名；落盘扩展名 MUST 由 `extForMime` 得出；允许类型 MUST 仅为 jpg/png/webp（`models.IsAllowedHaircutPhotoMime`）。嗅探结果 MUST 同时用于限制存储扩展名，防止「合法扩展名 + 伪造内容」绕过。

上传接口 MUST 挂在 `members:edit` 权限码之下，MUST NOT 新增权限码，MUST NOT 挂 `middleware.DataScope`（`members` 已在 dataScope 豁免清单中）。写入 MUST 只产生头像文件与返回给表单的 URL；本接口 MUST NOT 直接改写 `BarberMember.Avatar`（写库路径见「两段式保存」需求）。

错误响应 MUST 区分 HTTP 状态码与业务码：参数/文件校验失败 MUST 返回 HTTP 状态码 `200`、业务码 `400`；目标成员不存在 MUST 返回 HTTP 状态码 `200`、业务码 `404`；未登录 MUST 返回 HTTP 状态码 `401`、业务码 `401`；缺少 `members:edit` MUST 返回 HTTP 状态码 `403`、业务码 `403`。MUST NOT 把业务码写成 HTTP 状态码，反之亦然。错误时 MUST NOT 留下已落盘的孤儿文件（校验在落盘前完成；落盘后失败 MUST 删除已写文件）。

#### Scenario: 合法图片上传返回稳定 URL 且落盘

- **WHEN** 持有 `members:edit` 的用户对存在的成员上传一张 ≤5MB 的真实 PNG/JPEG/WEBP 文件
- **THEN** 接口 MUST 返回 HTTP 状态码 `200`、业务码 `200`，`data.avatar` 为一条形如 `/api/member_avatars/<token>` 且不含 `exp` / `sig` 查询参数的稳定 URL；文件 MUST 落入 LocalStore 的 `barber_avatar/` 目录，且该 URL MUST 能立即被读取路由回读出图片字节

#### Scenario: 非白名单格式或伪造内容被拒

- **WHEN** 上传一份真实类型为 `application/pdf` 的文件（即使文件名为 `avatar.png` 或声明 `Content-Type: image/png`），或上传一份 webp 之外的其他图片类型
- **THEN** 接口 MUST 返回 HTTP 状态码 `200`、业务码 `400`，message 说明仅支持 jpg/png/webp；MUST NOT 落盘，MUST NOT 改写 `BarberMember.Avatar`

#### Scenario: 超过 5MB 被拒

- **WHEN** 上传一张真实字节数超过 `models.HaircutPhotoMaxBytes`（5MB）的图片
- **THEN** 接口 MUST 返回 HTTP 状态码 `200`、业务码 `400`，message 说明头像不得超过 5MB；MUST NOT 落盘；若落盘后复核才发现超限则 MUST 删除已写文件

#### Scenario: 缺文件与目标成员不存在被分别拒绝

- **WHEN** 请求未携带 `file` 字段（或字段为空），或对不存在的成员 id 发起上传
- **THEN** 前者 MUST 返回 HTTP 状态码 `200`、业务码 `400`（「请选择要上传的头像」）；后者 MUST 返回 HTTP 状态码 `200`、业务码 `404`（「成员不存在」）；两者 MUST NOT 落盘

#### Scenario: 上传受 members:edit 门禁且拒绝未登录

- **WHEN** 未登录用户发起上传，或已登录但不持有 `members:edit` 的用户发起上传
- **THEN** 前者 MUST 返回 HTTP 状态码 `401`、业务码 `401`；后者 MUST 返回 HTTP 状态码 `403`、业务码 `403`；两者 MUST NOT 落盘、MUST NOT 改写库

### Requirement: 稳定 URL MUST 通过专用受控读取路由鉴权访问

系统 MUST 提供专用读取路由 `GET /api/member_avatars/:token`，使头像 URL 能作为 `<img>` / `el-avatar` 的 `src` 直接使用。该路由 MUST 进行服务端校验后方可返回文件内容：令牌 MUST 可解码为一条位于 `barber_avatar/` 目录内、扩展名在白名单内、且不含路径穿越的相对路径；校验失败或文件不存在 MUST 返回 HTTP 状态码 `404`，MUST NOT 返回文件字节。

该路由 MUST NOT 挂在 JWT 中间件之下（`<img>` 无法携带 `Authorization` 头，挂上会导致全部头像 401），但 MUST NOT 通过公开 `/static` 目录提供头像文件——访问凭证 MUST 是 URL 中不可猜的令牌，读取 MUST 经过控制器受控校验。系统 MUST NOT 为头像复用 30 分钟过期签名（`utils.SignPhotoURL`）：签名带 `exp` 会让存库后的头像在半小时后集体失效，直接破坏「已有头像回显」。

成功响应 MUST 设置正确的图片 `Content-Type` 与可长期缓存的 `Cache-Control`（因 URL 稳定不变）；该读取路由返回的是文件字节流而非 `{code,message,data}`  envelope，其成功/失败以 HTTP 状态码 `200` / `404` 表达，MUST NOT 套用统一业务响应协议。

#### Scenario: 有效令牌读取返回图片字节

- **WHEN** 浏览器用上传返回的稳定 URL 请求 `GET /api/member_avatars/:token`，且令牌解码后指向 `barber_avatar/` 下存在的图片
- **THEN** 路由 MUST 返回 HTTP 状态码 `200`、图片 `Content-Type` 与可长期缓存的 `Cache-Control`，响应体 MUST 为该文件字节；请求 MUST NOT 要求 `Authorization` 头

#### Scenario: 非法或过期形态令牌被拒

- **WHEN** 请求携带无法解码、解码后不在 `barber_avatar/` 目录内、含 `..` 穿越、扩展名不在白名单，或指向不存在文件的令牌
- **THEN** 路由 MUST 返回 HTTP 状态码 `404`，MUST NOT 返回任何文件字节；MUST NOT 触发服务端 500

#### Scenario: URL 稳定不随签名过期

- **WHEN** 同一条头像 URL 在上传完成后的任意时刻被再次请求（含跨过 30 分钟之后），且文件仍存在
- **THEN** 该 URL MUST 保持完全相同且仍可读取；URL MUST NOT 含 `exp` / `sig` 等时效参数；系统 MUST NOT 因时间流逝拒绝对它的读取

### Requirement: 详情页 MUST 支持上传、更换、图片回显与移除

客户详情页「基本信息」Tab 的头像栏 MUST 由纯文本框改为上传控件：MUST 以图片预览展示当前头像，MUST 提供上传/更换入口，MUST 提供移除按钮。控件 MUST 仅在用户持有 `members:edit` 时可操作，前端隐藏 MUST NOT 替代后端门禁。

已有头像 MUST 以图片回显，兼容存量 `avatar` 值的三种形态：完整 `http(s)://` 地址、以 `/` 开头的绝对路径、相对路径——三者 MUST 直接作为 `img src` 使用，MUST NOT 因不是本能力生成的稳定 URL 而显示破图或被改写。本能力生成的稳定 URL MUST 同样直接作为 `img src` 使用。

前端 MUST NOT 引入裁剪能力或新依赖：上传原图，预览 MUST 使用 `object-fit` 收敛显示尺寸。移除动作 MUST 把表单中的 `avatar` 置为空字符串，使列表页 `el-avatar`（`frontend/src/views/barber/member/index.vue:56`）按 `(row.name || '?').slice(0, 1)` 回退到姓名首字占位。

#### Scenario: 上传新头像后立即以图片显示

- **WHEN** 店员在详情页对一个当前无头像的成员上传一张合法图片
- **THEN** 上传成功后预览区 MUST 显示该图片的缩略图（而非图片地址文本），且表单中的头像值 MUST 变为接口返回的稳定 URL

#### Scenario: 更换头像覆盖旧图

- **WHEN** 店员对一个已有头像的成员再次上传一张不同的合法图片并保存资料
- **THEN** 详情页与列表页 MUST 展示新头像，不再展示旧图；库中的 `avatar` MUST 保存为新的稳定 URL

#### Scenario: 已有头像（含旧 URL 值）以图片回显

- **WHEN** 打开一个 avatar 值为完整 http 地址、绝对路径、相对路径或本能力稳定 URL 的成员详情
- **THEN** 预览区 MUST 以图片形式回显该地址，MUST NOT 退化为显示地址文本的纯输入框

#### Scenario: 移除头像回退姓名首字

- **WHEN** 店员点击移除按钮把头像置空并保存资料
- **THEN** 库中 `avatar` MUST 为空字符串；详情页预览区 MUST 不再显示图片，列表页该成员 MUST 显示姓名首字占位

#### Scenario: 无编辑权限时控件不可操作

- **WHEN** 只持有 `members:view` 的用户打开客户详情页
- **THEN** 上传/更换与移除控件 MUST 隐藏或禁用；即使绕过前端直接调用上传接口，后端 MUST 按 `members:edit` 门禁返回 HTTP 状态码 `403`、业务码 `403`

### Requirement: 头像保存 MUST 采用两段式（推断，待确认）

**本条为推断口径，待用户在闸门确认。** 依据 `detail.vue:423` 的 `submitBase` 整体提交表单这一现状，系统 MUST 按两段式工作：上传接口 MUST 只落盘并**返回稳定 URL 填入表单**，MUST NOT 立即写库；用户点击「保存资料」时，该 URL MUST 随既有 `PUT /members/:id` 请求一起提交，由 `services.UpdateMember` 写入 `BarberMember.Avatar`。

若用户否决该口径改为「上传即写库」，则上传接口边界 MUST 改为直接调用 `UpdateMember` 写库，详情页「保存资料」按钮语义与前端状态同步逻辑 MUST 随之调整；该变更 MUST 作为范围变更重新走闸门，MUST NOT 在实现中静默混用两种模式。

移除 MUST 复用同一路径：`PUT /members/:id` 提交 `avatar: ""`，由 `UpdateMember` 把字段置空（现有实现 `backend/services/barber_account_service.go:469-470` 已支持写入空串，MUST NOT 另建移除接口）。

#### Scenario: 上传后需点保存才写库

- **WHEN** 店员上传一张新头像但**未**点击「保存资料」就离开页面
- **THEN** 库中该成员的 `avatar` MUST 保持原值不变；新文件可留在存储中成为待清理文件，但 MUST NOT 已被资料接口写入

#### Scenario: 保存资料时随表单一起写入头像

- **WHEN** 店员上传新头像后点击「保存资料」
- **THEN** `PUT /members/:id` 请求体 MUST 携带 `avatar` 为上传返回的稳定 URL，`UpdateMember` MUST 把该值写入 `BarberMember.Avatar`，接口 MUST 返回业务码 `200`、HTTP 状态码 `200`

#### Scenario: 移除随保存落库且回退占位

- **WHEN** 店员点击移除后点击「保存资料」
- **THEN** `PUT /members/:id` 请求体 MUST 携带 `avatar: ""`，`UpdateMember` MUST 把字段置空，列表页 MUST 回退到姓名首字占位

### Requirement: 能力与既有边界 MUST 保持一致

本能力 MUST NOT 新增依赖（不改动 `deps.yaml`）、MUST NOT 新增权限码、MUST NOT 改造通用上传基座、MUST NOT 引入裁剪库、MUST NOT 实现批量头像、MUST NOT 改动移动端与小程序。头像文件校验与落盘 MUST 复用 `sniffMime` / `extForMime` / `LocalStore` / `models.HaircutPhotoMaxBytes` / `models.IsAllowedHaircutPhotoMime`，MUST NOT 复制出第二套实现。

本能力 MUST NOT 在 `members` 资源上挂 `middleware.DataScope`（会触发 guard 断言失败且让发型师看不到客户），MUST NOT 修改 `internal/guard/datascope_wiring_test.go` 的豁免清单来为头像开特例。前端上传 MUST 走 `utils/request.js` 封装（该封装已对 `FormData` 自动删除 `Content-Type`，由浏览器生成 multipart boundary），MUST NOT 绕过封装直接 `import axios`。

#### Scenario: 复用既有校验与存储而非另起一套

- **WHEN** 审查头像上传实现
- **THEN** 格式嗅探、扩展名映射、大小上限、落盘 MUST 分别指向 `sniffMime`、`extForMime`、`models.HaircutPhotoMaxBytes`、`LocalStore`，MUST NOT 出现同名或同义的第二份常量与函数；`deps.yaml` MUST 无变化

#### Scenario: 未挂 DataScope 且 guard 全绿

- **WHEN** 执行 `make test`（含 `internal/guard`）
- **THEN** `Test_DataScopeWiringOnReadRoutes`、`Test_FrontendPermissionCodesRegisteredInBackend`、`Test_UnregisteredDependency` MUST 全部通过；头像上传路由 MUST NOT 出现在带 `:view` 权限码的 GET 路由集合中，头像读取路由 MUST NOT 携带 `:view` 权限码

#### Scenario: 前端上传走统一请求封装

- **WHEN** 审查前端头像上传 API 定义
- **THEN** 上传 MUST 通过 `utils/request.js` 的 axios 实例发出 `FormData`，MUST NOT 直接 `import axios`；`Content-Type` MUST 由拦截器删除而非手工指定 `multipart/form-data` 边界
