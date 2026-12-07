## 1. 数据层与权限注册（主文件：backend/models/barber_haircut.go）

- [x] 1.1 新建 `BarberHaircutRecord`：MemberID/AccountID/OrderID/ServiceDate/StylistID/ServiceItemIDs(JSON)/StyleTags(JSON)/Formula/DurationMinutes/Satisfaction/Feedback/Remark/CoverPhotoID/PhotoCount/OperatorID/`gorm.DeletedAt`，JSON tag 全 snake_case，服务日期与发型师建索引
- [x] 1.2 新建 `BarberHaircutPhoto`：RecordID/StoragePath/MimeType/SizeBytes/Angle/SortNo/UploaderID/`gorm.DeletedAt`，RecordID 建索引
- [x] 1.3 定义角度常量（1 正面/2 左侧/3 右侧/4 背面/5 细节/6 其他）与 `ValidateHaircutAngle`、`ValidateSatisfaction`（0 或 1–5）、`ValidateDuration`（0 或 1–600）
- [x] 1.4 `backend/models/barber_models_test.go` 补两张表的 JSON tag 与默认值断言
- [x] 1.5 `backend/database/database.go` 的 AutoMigrate 注册两张新表
- [x] 1.6 `backend/database/database.go` 权限表注册 `haircut_records:view`/`create`/`update`/`delete` 四个权限码，并按现有权限树分组归入理发店业务组

## 2. 存储抽象与签名（主文件：backend/internal/storage/store.go）

- [x] 2.1 定义 `Store` 接口（`Save(recordID uint, ext string, r io.Reader) (path string, size int64, err error)`、`Open(path string) (io.ReadCloser, error)`、`Delete(path string) error`、`DeleteDir(recordID uint) error`）与 `LocalStore` 实现，根目录取 `./uploads`
- [x] 2.2 路径规则 `barber_haircut/<record_id>/<随机16位hex>.<ext>`，随机名用 `crypto/rand`，不使用原文件名
- [x] 2.3 `backend/utils/photo_sign.go`：`SignPhotoURL(photoID uint, ttl time.Duration) string` 与 `VerifyPhotoSig(photoID uint, exp int64, sig string) bool`，HMAC-SHA256，密钥取 `config.GlobalConfig.JWT.Secret`
- [x] 2.4 `LocalStore.Save` 前检查磁盘可用空间，低于 500MB 返回「存储空间不足」错误（`syscall.Statfs`）
- [x] 2.5 仓库根 `.gitignore` 增加 `backend/uploads/`，并在 `backend/uploads/.gitkeep` 保留目录

## 3. 理发记录服务（主文件：backend/services/barber_haircut_service.go）

- [x] 3.1 `CreateHaircutRecord`：校验成员存在、关联订单归属同一成员、服务项目存在且启用、发型师存在；账户由成员推导；必填缺失返回 400 业务码
- [x] 3.2 `UpdateHaircutRecord`：支持补填订单、改服务日期/项目/标签/配方/耗时/满意度/反馈/备注；订单变更同样校验归属
- [x] 3.3 `ListHaircutRecords`：分页 + 按成员/发型师/日期区间/发型标签过滤；批量查成员名、发型师名、项目名（禁止 N+1）；为封面现签 URL
- [x] 3.4 `GetHaircutRecordDetail`：记录字段 + 照片列表（含角度、签名 URL）+ 项目名 + 成员名 + 发型师名
- [x] 3.5 `DeleteHaircutRecord`：要求 `confirm == true`；同一事务软删除记录与照片；返回受影响张数
- [x] 3.6 `RestoreHaircutRecord`：仅 `deleted_at` 在 30 天内的记录可恢复，事务内恢复记录与照片
- [x] 3.7 `ListRecycleBin`（回收站分页）与 `VerifyPhotoCounts`（对齐 `photo_count` 与照片有效行数，返回修正明细）
- [x] 3.8 单测 `barber_haircut_service_test.go`：必填缺失、订单归属不符、时间轴倒序、删除后默认列表不可见、恢复成功、超 30 天不可恢复

## 4. 照片服务与清理任务（主文件：backend/services/barber_haircut_photo_service.go）

- [x] 4.1 `UploadHaircutPhotos`：一次可传多张；累计 ≤9 张；仅 jpg/jpeg/png/webp；单张 ≤5MB；先校验照片使用同意留痕，再落盘，再写库，写库失败删文件（补偿）
- [x] 4.2 上传成功后同事务更新 `photo_count`；首张自动成为封面
- [x] 4.3 `UpdatePhotoMeta`（角度、排序）与 `SetCoverPhoto`（封面唯一，旧封面自动让位）
- [x] 4.4 `DeletePhoto`：软删指定照片，若删除的是封面则把封面指向剩余第一张（无剩余则置 0），同步 `photo_count`
- [x] 4.5 `CleanupDeletedHaircutRecords`：物理删除 `deleted_at` 超过 30 天的记录与其照片行，并删除磁盘目录
- [x] 4.6 单测 `barber_haircut_photo_service_test.go`：第 10 张被拒、非图片被拒、无同意被拒、写库失败删文件（注入失败）、封面唯一、删封面后自动让位

## 5. 控制器与路由（主文件：backend/controllers/barber_haircut.go）

- [x] 5.1 记录相关 handler：列表、详情、创建、编辑、删除、恢复、回收站、一致性校验，统一 HTTP 200 + 业务码风格
- [x] 5.2 照片相关 handler：多文件上传（multipart）、改角度/排序、设封面、删照片
- [x] 5.3 公开签名读取 handler：`GET /api/haircut_photos/:id` 校验 `exp`/`sig`，返回文件流与正确 `Content-Type`/`Cache-Control: private`
- [x] 5.4 `backend/router/router.go` 接 10 条路由：记录 CRUD/恢复/回收站/校验走 `haircut_records:*` 权限码，列表与详情同行挂 `DataScope("haircut_records")`；照片读取路由不加 JWT
- [x] 5.5 `backend/main.go` 启动每日清理任务（`time.Ticker`，每天 03:10 触发一次，启动后先跑一次），日志记录清理条数
- [x] 5.6 跑 `make test` 确认 guard 通过：`Test_DataScopeWiringOnReadRoutes`、权限码注册表、模型完整性均无例外

## 6. 管理后台「理发记录」页面（主文件：frontend/src/views/barber/haircut/index.vue）

- [x] 6.1 列表页：成员搜索、发型师下拉、发型标签输入、日期区间、分页；列展示服务日期、成员、发型师、项目、耗时、满意度、照片数、封面缩略图
- [x] 6.2 新增/编辑抽屉：全部字段表单（发型标签自由多选、项目多选、满意度星标、耗时数字），提交后刷新列表
- [x] 6.3 抽屉内照片区：上传（多选）、按记录展示九宫格、改角度、设封面、删单张；封面用角标标识
- [x] 6.4 回收站抽屉：列出 30 天内已删除记录，提供「恢复」，并展示剩余可恢复天数
- [x] 6.5 `frontend/src/api/index.js` 增补记录/照片接口；`frontend/src/utils/barber.js` 增补 `PHOTO_ANGLE_OPTIONS`、`SATISFACTION_OPTIONS`
- [x] 6.6 `frontend/src/router/index.js` 在 `barber/service` 分组内插入 `haircut` 叶子（title「理发记录」、icon `Camera`、permission `haircut_records:view`），`make lint` 通过

## 7. 店员 H5 拍摄与时间轴（主文件：mobile/src/views/barber/HaircutRecord.vue）

- [x] 7.1 `mobile/src/views/barber/MemberDetail.vue` 新增「理发记录」Tab：按日期倒序时间轴，展示封面、日期、项目、发型师，底部「拍照记录」按钮
- [x] 7.2 拍摄页表单：服务项目多选、发型标签、染膏配方、耗时、满意度、反馈、备注；默认服务日期为当前时间、发型师为当前登录员工
- [x] 7.3 照片区双入口：直接调用相机（`van-uploader capture="environment"`）与从相册选择；选图后 canvas 压缩长边 ≤1920px、质量 0.85，压缩完立即上传并显示进度
- [x] 7.4 照片同意门禁：进入拍摄页先查同意留痕，无留痕时拍照/相册按钮置灰并弹出「照片使用告知」，确认后写 `consent_type=4` 留痕并解锁
- [x] 7.5 `mobile/src/utils/photoQueue.js`：上传失败（含离线）时把文件与角度写入 localStorage 队列，`online` 事件与页面 `onMounted` 时补传，5 秒后重试一次；超过 9 张或配额不足时提示并保留已成功照片
- [x] 7.6 `mobile/src/api/index.js` 增补记录与照片接口；`mobile/src/router` 注册拍摄页（`/barber/haircut/create`，需登录）

## 8. 冒烟、走查与验收

- [x] 8.1 `backend/scripts/smoke-barber.sh` 新增理发记录段：建记录、缺发型师被拒、订单归属不符被拒、上传照片、第 10 张被拒、无照片同意被拒、签名 URL 读取成功、篡改签名 401、删除需 confirm、删除后列表不可见、回收站恢复
- [x] 8.2 跑 `make test`、`make lint`、`make smoke`、`./backend/scripts/smoke-barber.sh`，全部退出码 0
- [x] 8.3 双端实机走查：后台列表筛选/抽屉/照片角度/封面/回收站；H5 拍照（Chrome 模拟移动端）、相册选图、断网暂存后恢复补传、无同意时的门禁提示
- [x] 8.4 写 `verify-report.md`：自动化验证表、走查项、已知偏离（无对比/无导出水印/无缩略图/单店无 store_id）、结论
