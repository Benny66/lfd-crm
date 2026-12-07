## 1. 后端头像服务（backend，主文件 `/Users/shahao/Project/lfd-crm/backend/services/member_avatar_service.go`）

- [x] 1.1 【backend/services】新建 `backend/services/member_avatar_service.go`（MUST NOT import gin）：实现 `UploadMemberAvatar(memberID uint, filename string, size int64, reader io.Reader) (stableURL string, err error)`。顺序 MUST 为「校验在前、落盘在后」：先查成员存在（不存在返回 `ErrAvatarMemberNotFound`）→ `size > models.HaircutPhotoMaxBytes`（5MB）返回 `ErrAvatarTooLarge` → `sniffMime` 嗅探前 512 字节（复用同包既有函数，不复制）→ `models.IsAllowedHaircutPhotoMime` 白名单拒绝非 jpg/png/webp（返回 `ErrAvatarType`，含 RIFF/WEBP 兜底）→ `store.Save("barber_avatar", extForMime(mime), reader)` → 落盘后复核 size 超限则删文件 → `token = base64.RawURLEncoding.EncodeToString([]byte(relPath))`，返回 `/api/member_avatars/<token>`。MUST NOT 写 `BarberMember.Avatar`（两段式，待确认）。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 退出码 0；`grep -n "gin" backend/services/member_avatar_service.go` 无命中。

- [x] 1.2 【backend/services】同文件实现 `GetMemberAvatarFile(token string) (io.ReadCloser, string, error)`：base64 RawURL 解码 → 解码串 MUST 严格以 `barber_avatar/` 开头、仅一个路径段、扩展名属于 `{jpg,png,webp}`（与 `extForMime` 产出一致）、不含 `..`（否则 `ErrAvatarBadToken`）→ `HaircutStorage().Open(relPath)`（不存在返回 `ErrAvatarNotFound`）→ 嗅探真实 MIME 作为 `Content-Type`。MUST NOT 挂 JWT、MUST NOT 校验签名、MUST NOT 允许路径穿越。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_MemberAvatar -count=1` 可编译运行（用例见 1.3）；`grep -n "SignPhotoURL\|VerifyPhotoSig" backend/services/member_avatar_service.go` 无命中。

- [x] 1.3 【backend/services】新建 `backend/services/member_avatar_service_test.go`：用 `setupBarberTestDB(t)` + `t.TempDir()` 的 `storage.NewLocalStore`（沿用照片测试范式）覆盖：合法 PNG/JPEG/WEBP 返回稳定 URL 且落盘；伪造扩展名/非白名单被拒且不落盘；>5MB 被拒且不落盘；缺文件与目标成员不存在分别返回不同哨兵错误；令牌无效/穿越/不存在文件三类被拒；URL 不含 `exp`/`sig`；上传本身不写库。断言 URL 长度 ≤255。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./services/ -run Test_MemberAvatar -count=1` 全绿。

## 2. 后端控制器与路由接线（backend，主文件 `/Users/shahao/Project/lfd-crm/backend/controllers/barber_account.go`、`/Users/shahao/Project/lfd-crm/backend/router/router.go`）

- [x] 2.1 【backend/controllers】在 `backend/controllers/barber_account.go` 新增 `UploadMemberAvatar`（解析 `:id`、`c.MultipartForm()` 取 `file`、缺文件 `utils.Fail(c,400,"请选择要上传的头像")`、成员不存在映射业务码 404、校验失败映射业务码 400、成功 `utils.Success(c, gin.H{"avatar": stableURL})`）与 `GetMemberAvatarFile`（参照 `GetBarberHaircutPhotoFile` 的流式范式，但令牌非法/文件不存在 MUST 只用 `c.Status(404)`，MUST NOT 返回 401 或业务 envelope；成功设 `Content-Type` 与 `Cache-Control: private, max-age=31536000` 后 `io.Copy`）。MUST NOT 在 controller 写业务逻辑或直接操作 GORM。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go build ./...` 退出码 0；`make test` 中 `Test_ControllerLayerMustNotTouchGORM`、`Test_ControllersMustNotWriteJSONDirectly` 通过。

- [x] 2.2 【backend/router】在 `backend/router/router.go` 的 `memberGroup` 内注册 `POST("/:id/avatar", middleware.PermissionRequired("members:edit"), controllers.UploadMemberAvatar)`；在 `api` 组、`protected` 组之外（紧邻 `:267` 的 `haircut_photos`）注册 `GET("/member_avatars/:token", controllers.GetMemberAvatarFile)`，MUST NOT 挂 JWT，MUST NOT 挂 `PermissionRequired(...:view)`，MUST NOT 挂 `DataScope`。MUST NOT 改动 `r.Static("/static", ...)` 与 `dataScopeExemptResources`。
      验证：`cd /Users/shahao/Project/lfd-crm/backend && go test ./internal/guard/ -run 'Test_DataScopeWiringOnReadRoutes|Test_PermissionCodesRegisteredInBaseData|Test_FrontendPermissionCodesRegisteredInBackend' -count=1` 全绿；`git diff backend/router/router.go` 仅含上述两行新增。

## 3. 前端详情页与 API（frontend，主文件 `/Users/shahao/Project/lfd-crm/frontend/src/api/index.js`、`/Users/shahao/Project/lfd-crm/frontend/src/views/barber/member/detail.vue`）

- [x] 3.1 【frontend/api】在 `frontend/src/api/index.js` 新增 `uploadMemberAvatar = (id, file) => { const form = new FormData(); form.append('file', file); return request.post(\`/members/${id}/avatar\`, form) }`。MUST NOT 手工设置 `Content-Type`（`frontend/src/utils/request.js:23-25` 已对 FormData 删除默认 JSON 头），MUST NOT 绕过封装 `import axios`。
      验证：`grep -n "uploadMemberAvatar" frontend/src/api/index.js` 命中；`grep -n "import axios" frontend/src/api/index.js` 无命中；`cd /Users/shahao/Project/lfd-crm/frontend && npm run build` 退出码 0。

- [x] 3.2 【frontend/view】改 `frontend/src/views/barber/member/detail.vue`：把 `:58-60` 的纯文本头像输入框替换为「图片预览 + el-upload 上传/更换 + 移除按钮」；上传前校验类型 jpg/png/webp 且 ≤5MB（与后端同口径，仅做即时提示，后端为准）；成功回调把 `data.avatar` 写入 `baseForm.avatar` 以便 `:423` 的 `submitBase` 随 `PUT /members/:id` 写库；移除按钮把 `baseForm.avatar` 置为 `''`；预览 `src` 直接取 `baseForm.avatar`（兼容旧 http / 绝对 / 相对路径），用 `object-fit: cover` 收敛尺寸；上传/移除控件用 `v-if="appStore.hasPermission('members:edit')"` 包裹。MUST NOT 引入新依赖或裁剪逻辑。
      验证：`cd /Users/shahao/Project/lfd-crm/frontend && npm run build` 退出码 0；`grep -n "el-upload\|uploadMemberAvatar\|baseForm.avatar = ''" frontend/src/views/barber/member/detail.vue` 均命中；`git diff frontend/package.json` 为空。

- [x] 3.3 【frontend/静态断言】核对前端无第二套头像校验常量、无直接 `import axios`、`members:edit` 门禁在详情页存在，且列表页 `index.vue:56` 的首字回退逻辑未被改动。
      （口径说明）grep 命中的 `multipart/form-data` 均为 HEAD 既有上传函数（含归档批次 7.1 明确要求的 `previewMemberImport`），`index.vue` 的 371 行 diff 属批量操作批次既有改动且 `:56` 首字回退完整；本批仅在 detail.vue 用单一 `5*1024**2` 做即时提示，未新增第二套头像校验常量或改动上述既有代码。
      验证：`grep -rn "5 \* 1024 \* 1024\|multipart/form-data" frontend/src/views/barber/member/detail.vue frontend/src/api/index.js` 无命中；`grep -n "hasPermission('members:edit')" frontend/src/views/barber/member/detail.vue` 命中；`git diff frontend/src/views/barber/member/index.vue` 为空。

## 4. 冒烟脚本与全量验证（项目根）

- [x] 4.1 【提交冒烟脚本】新建 `backend/scripts/smoke-member-avatar.sh`（`set -euo pipefail`、临时 db + 随机端口 + 清理 trap，沿用 `scripts/smoke-member-registration.sh` 范式）。链路 MUST 覆盖：登录取 token → 造账户/成员 → `POST /members/:id/avatar` 上传一张最小 PNG → 断言响应 `code=200` 且 `data.avatar` 形如 `/api/member_avatars/` 且不含 `exp`/`sig` → `GET /api/member_avatars/<token>` 回读断言 HTTP 200 且 `Content-Type: image/png` → `PUT /members/:id` 把该 URL 写入 → 再次 `GET /members/:id` 回读断言 `avatar` 等于该 URL → 无效令牌 `GET` 断言 HTTP 404 → 非 jpg/png/webp 与 >5MB 上传断言业务码 `400` → 无 `members:edit` 的账号上传断言 HTTP `403`。
      验证：`sh /Users/shahao/Project/lfd-crm/backend/scripts/smoke-member-avatar.sh` 退出码 0，连续执行两次均通过。

- [x] 4.2 【全量验证】在 `/Users/shahao/Project/lfd-crm` 依次执行 `make test`、`make lint`、`cd backend && go build ./...`、`cd frontend && npm run build`，并复跑 4.1 冒烟脚本。
      验证：五条命令退出码全为 0；输出无 guard 报错；`git status --short` 中无 `deps.yaml`、`mobile/`、`miniapp/`、`.openspec.yaml` 的改动。

## 场景 ↔ 用例映射

| 场景 | 用例位置 | 执行命令 | 状态 |
|---|---|---|---|
| `member-avatar` / 合法图片上传返回稳定 URL 且落盘 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarUpload_ReturnsStableURL`） | `cd backend && go test ./services/ -run Test_MemberAvatarUpload_ReturnsStableURL -count=1` | 待写 |
| `member-avatar` / 非白名单格式或伪造内容被拒 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarUpload_RejectsFakeMime`） | `cd backend && go test ./services/ -run Test_MemberAvatarUpload_RejectsFakeMime -count=1` | 待写 |
| `member-avatar` / 超过 5MB 被拒 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarUpload_RejectsOversize`） | `cd backend && go test ./services/ -run Test_MemberAvatarUpload_RejectsOversize -count=1` | 待写 |
| `member-avatar` / 缺文件与目标成员不存在被分别拒绝 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarUpload_RejectsMissingFileAndUnknownMember`） | `cd backend && go test ./services/ -run Test_MemberAvatarUpload_RejectsMissingFileAndUnknownMember -count=1` | 待写 |
| `member-avatar` / 上传受 members:edit 门禁且拒绝未登录 | `backend/scripts/smoke-member-avatar.sh`（401/403 真实 HTTP 断言） | `sh backend/scripts/smoke-member-avatar.sh` | 待写 |
| `member-avatar` / 有效令牌读取返回图片字节 | `backend/services/member_avatar_service_test.go`（`Test_GetMemberAvatarFile_ReturnsBytes`） | `cd backend && go test ./services/ -run Test_GetMemberAvatarFile_ReturnsBytes -count=1` | 待写 |
| `member-avatar` / 非法或过期形态令牌被拒 | `backend/services/member_avatar_service_test.go`（`Test_GetMemberAvatarFile_RejectsInvalidToken`） | `cd backend && go test ./services/ -run Test_GetMemberAvatarFile_RejectsInvalidToken -count=1` | 待写 |
| `member-avatar` / URL 稳定不随签名过期 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarURL_NoExpiryParams`） | `cd backend && go test ./services/ -run Test_MemberAvatarURL_NoExpiryParams -count=1` | 待写 |
| `member-avatar` / 上传新头像后立即以图片显示 | `frontend/src/views/barber/member/detail.vue`（无前端测试框架） | `cd frontend && npm run dev`，人工动作：打开一个无头像客户详情，上传一张 PNG，确认预览区出现图片缩略图而非地址文本，且 `baseForm.avatar` 为 `/api/member_avatars/` 开头的 URL | 人工确认 |
| `member-avatar` / 更换头像覆盖旧图 | `frontend/src/views/barber/member/detail.vue`（无前端测试框架） | `cd frontend && npm run dev`，人工动作：对已有头像客户上传另一张不同的图并点保存，回到详情页与列表页确认均显示新图、旧图不再出现 | 人工确认 |
| `member-avatar` / 已有头像（含旧 URL 值）以图片回显 | `frontend/src/views/barber/member/detail.vue`（无前端测试框架） | `cd frontend && npm run dev`，人工动作：分别打开 avatar 为完整 http 地址、绝对路径、相对路径的成员详情，确认预览区均以图片回显而非破图或文本框 | 人工确认 |
| `member-avatar` / 移除头像回退姓名首字 | `frontend/src/views/barber/member/detail.vue`（无前端测试框架） | `cd frontend && npm run dev`，人工动作：点移除再点保存，确认详情页预览区无图、列表页该客户显示姓名首字 | 人工确认 |
| `member-avatar` / 无编辑权限时控件不可操作 | `frontend/src/views/barber/member/detail.vue`（无前端测试框架） | `cd frontend && npm run dev`，人工动作：用只持 `members:view` 的账号打开详情，确认上传/移除控件不可见；再到 `sh backend/scripts/smoke-member-avatar.sh` 确认 403 断言 | 人工确认 |
| `member-avatar` / 上传后需点保存才写库 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarUpload_DoesNotWriteDB`） | `cd backend && go test ./services/ -run Test_MemberAvatarUpload_DoesNotWriteDB -count=1` | 待写 |
| `member-avatar` / 保存资料时随表单一起写入头像 | `backend/services/barber_account_service_test.go`（`Test_UpdateMember_WritesAvatar`） | `cd backend && go test ./services/ -run Test_UpdateMember_WritesAvatar -count=1` | 已覆盖 |
| `member-avatar` / 移除随保存落库且回退占位 | `backend/services/barber_account_service_test.go`（`Test_UpdateMember_ClearsAvatarWithEmptyString`） | `cd backend && go test ./services/ -run Test_UpdateMember_ClearsAvatarWithEmptyString -count=1` | 已覆盖 |
| `member-avatar` / 复用既有校验与存储而非另起一套 | `backend/services/member_avatar_service_test.go`（`Test_MemberAvatarURL_NoExpiryParams` + 静态断言） | `cd backend && go test ./services/ -run Test_MemberAvatarURL_NoExpiryParams -count=1`；`git diff backend/deps.yaml` 为空 | 待写 |
| `member-avatar` / 未挂 DataScope 且 guard 全绿 | `backend/internal/guard/datascope_wiring_test.go`（`Test_DataScopeWiringOnReadRoutes`） | `cd backend && go test ./internal/guard/ -run 'Test_DataScopeWiringOnReadRoutes\|Test_PermissionCodesRegisteredInBaseData\|Test_FrontendPermissionCodesRegisteredInBackend' -count=1` | 已存在 |
| `member-avatar` / 前端上传走统一请求封装 | `frontend/src/api/index.js`（静态断言，无前端测试框架） | `grep -n "uploadMemberAvatar" frontend/src/api/index.js` 命中且 `grep -n "import axios" frontend/src/api/index.js` 无命中；`cd frontend && npm run build` 退出码 0 | 待写 |
