## Why

客户详情页当前把「头像」做成一个纯文本输入框（`frontend/src/views/barber/member/detail.vue:58-60`），店员只能手填一个图片地址；列表页虽有 `el-avatar`（`frontend/src/views/barber/member/index.vue:56`），却没有任何上传入口。结果是：录入一张头像需要店员自己找图床或拼 URL，绝大多数客户档案没有头像，列表只能显示姓名首字占位。

本次变更要补齐这条链路：让店员在客户详情页直接上传、更换、移除头像，已有头像以图片正常回显。上传/更换/移除三种动作都真实生效即达成目标。

## What Changes

- **后端**：新增成员头像专用上传接口，接收单个图片文件，落盘到 LocalStore，返回一条**稳定、不随签名过期**的头像 URL；新增配套的**受控读取路由**，让 `<img>` / `el-avatar` 能直接展示该 URL（不挂 JWT，以不可猜令牌鉴权，非公开 `/static`）。
- **前端**：详情页「头像」输入框改为 `el-upload` 上传/更换控件 + 图片预览 + 移除按钮；保留对旧头像值（完整 http / 绝对路径 / 相对路径）的图片回显能力。
- **写库路径不变**：头像字段仍随「保存资料」通过既有 `PUT /members/:id` → `services.UpdateMember` 落库（`backend/models/barber_account.go:67` 的 `Avatar` 字段，size:255）。
- **鉴权不变**：上传沿用 `members:edit` 权限码；`members` 已在 `internal/guard/datascope_wiring_test.go` 的 dataScope 豁免清单中，不新增权限码、不挂 DataScope。

## Capabilities

### New Capabilities

- `member-avatar`: 成员头像的上传、稳定 URL 受控读取、图片回显与移除（置空回退姓名首字）。与既有 `barber-account` 的成员资料能力边界清晰：`barber-account` 负责资料字段的读写语义，本能力只负责头像文件的落盘、稳定访问地址与前端交互。

### Modified Capabilities

无。既有 `barber-account` 的需求不变：`PUT /members/:id` 已支持 `avatar` 字段写入（`backend/services/barber_account_service.go:469-470`），本次只是给它增加一个文件来源，不修改其需求文本。

## Impact

- **代码**：新增后端 `services` / `controllers` / `router` 接线与前端 `api/index.js`、详情页组件改动；数据在 `BarberMember.Avatar`（size:255）中存一条稳定 URL 字符串，不加列、不加表。
- **API**：新增 `POST /api/members/:id/avatar`（multipart，成员头像专用）与 `GET /api/member_avatars/:token`（受控读取）；既有 `PUT /members/:id` 行为不变。
- **依赖**：不引入任何新依赖（图片校验与落盘复用现有 `sniffMime` / `extForMime` / `LocalStore` / 标准库 `crypto/rand`），`deps.yaml` 不变。
- **能力边界**：不改造通用上传基座、不新增权限码、不引入裁剪库、不做批量头像、不动移动端与小程序。
- **验证**：`make test`（含 guard）、`make lint`、`cd frontend && npm run build` 全绿；上传/更换/回显/移除与文件校验提示需浏览器人工确认。
