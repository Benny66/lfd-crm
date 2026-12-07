## Why

PRD 3.3 把「理发记录与发型档案」定义为理发店的核心资产：店主靠它判断「这个客户上次剪成什么样」，发型师靠它复刻上次的烫染配方，运营靠它算「照片覆盖率」这个 MVP 验收指标（PRD 第 8 章要求 ≥60%）。当前代码里没有这张表、没有接口、没有页面，照片覆盖率为 0，导致：

- 成员详情只能看到消费流水，看不到「剪过什么发型」；
- 烫染配方只存在发型师手机相册与记忆里，人一走就断档；
- 本轮要做的统计报表里，「平均服务耗时」「平均满意度」「发型师复购率」缺少数据源。

模型里 `ConsentTypePhoto = 4` 已预留但从未产生，PRD AC-3.3-04「未获同意的成员拍照入口不可用」因此无法落实。

## What Changes

- 新增理发记录实体：成员、订单（可空）、服务日期、发型师、服务项目（多选）、本次发型标签（多选）、染膏配方、服务耗时、满意度 1–5 星、客户反馈、备注。
- 新增照片存档：单条记录最多 9 张，角度标签（正面/左侧/右侧/背面/细节/其他），可指定 1 张封面；jpg/png/webp、单张 ≤5MB。
- 新增照片存储抽象：`internal/storage` 的 `Store` 接口 + 本地磁盘实现（`backend/uploads/barber_haircut/<record_id>/`），访问走**带时效的签名 URL**（HMAC + 过期时间），后续换对象存储只替换实现。
- 启用照片使用同意：拍照前必须有 `ConsentTypePhoto` 留痕，否则拍照入口不可用并提示原因；H5 提供「告知 → 同意 → 拍照」三步。
- 新增管理后台「理发记录」页面：列表（按发型标签、发型师、日期区间检索）、新增/编辑抽屉、照片管理（上传、角度、设封面、删除）、回收站（30 天内可恢复）。
- 新增 H5 拍摄入口：成员详情新增「理发记录」Tab（时间轴，按日期倒序展示封面），提供「直接拍照」与「从相册选择」两个入口，前端压缩到长边 1920px，3 秒内自动上传，弱网暂存本地并在恢复联网后补传。
- 删除走回收站：软删除，30 天后由每日任务物理删除记录与照片文件。
- 新增权限码 `haircut_records:view` / `haircut_records:create` / `haircut_records:update` / `haircut_records:delete`，读路由挂 `DataScope("haircut_records")`（发型师只看自己的记录）。
- 菜单：新增叶子落到已存在的「服务」分组（由 `barber-menu-regroup` 建立的 `barber/service` 容器）。

## Capabilities

### New Capabilities

- `barber-haircut`: 理发记录（字段、检索、时间轴、回收站）与照片存档（数量/角度/封面/格式大小/签名访问）的完整能力，含照片同意的门禁规则。

### Modified Capabilities

- `barber-account`: 「首次登记写入告知与同意留痕」中，同意类型从 3 类扩为 4 类（新增照片使用同意），并补充拍照前的门禁要求。

## Impact

- 后端新增：`models/barber_haircut.go`（2 张表）、`internal/storage/store.go` + `local.go`、`services/barber_haircut_service.go`、`services/barber_haircut_photo_service.go`、`utils/photo_sign.go`、`controllers/barber_haircut.go`；`database.go` 注册表与 4 个权限码；`router.go` 新增 10 条路由与静态上传目录；`main.go` 启动每日清理任务。
- 前端新增：`frontend/src/views/barber/haircut/index.vue`（列表 + 抽屉 + 回收站）；`frontend/src/api/index.js`、`frontend/src/utils/barber.js` 增加角度/满意度字典。
- H5 新增：`mobile/src/views/barber/HaircutRecord.vue`（拍摄与表单）、`mobile/src/utils/photoQueue.js`（弱网暂存补传）、`MemberDetail.vue` 增加「理发记录」Tab。
- 数据：`barber_haircut_records`、`barber_haircut_photos` 两张新表；磁盘新增 `backend/uploads/`（已加入 `.gitignore`）。
- 依赖：不新增 Go/npm 依赖（压缩用浏览器 canvas，签名用标准库 crypto/hmac，定时复用标准库 `time.Ticker`）。
- 风险：`backend/uploads/` 需要写权限与备份策略；单机磁盘容量需在门店配置中给出上限告警。
