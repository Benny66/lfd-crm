## Context

`backend/models/` 下已有 `barber_member.go`（成员、偏好、同意留痕）、`barber_order.go`（订单，含 `stylist_id`/`member_id`/`account_id`）、`barber_catalog.go`（服务项目、门店配置）。`BarberConsentLog` 的 `ConsentTypePhoto = 4` 已定义但注释写明「预留，本次 MUST NOT 产生」。

`backend/router/router.go` 只有 `r.Static("/static", "./static")`（品牌图），没有任何上传目录。项目有 `internal/guard/` 的护栏测试，其中 `Test_DataScopeWiringOnReadRoutes` 要求所有 `:view` 读路由同行挂 `DataScope`。前端 `frontend/src/utils/request.js` 已修好 FormData 上传不覆盖 `Content-Type`。H5 是 Vant，`van-uploader` 支持 `capture`。

菜单已有「服务」分组（`barber-menu-regroup` 建立的 `barber/service` 容器，当前只有服务项目一个叶子），理发记录页作为第二个叶子插入。

## Goals / Non-Goals

**Goals:**

- 一次理发服务从「记录字段」到「照片存档」到「时间轴查看/检索」的闭环，且照片链接不可裸奔。
- 拍照前必须有照片使用同意留痕，无留痕时入口不可用并给出可读原因（AC-3.3-04）。
- 删除可回溯：软删除 30 天内店主可恢复，30 天后物理清除文件与记录（AC-3.3-05）。
- 弱网不打断服务节奏：拍完先落本地队列，后台补传，成功后替换缩略图（AC-3.3-01）。

**Non-Goals:**

- 不做两次记录照片并排对比（PRD 3.3.2 标注 P1）。
- 不做导出叠水印（P1）。
- 不做 AI 照片标签提取（P2）。
- 不做对象存储/CDN 的真实接入，只留 `Store` 接口位。
- 不做照片「撤销授权」与二次告知。

## Decisions

1. **两张表：记录 + 照片分离。** `barber_haircut_records` 存业务字段与 `cover_photo_id`、`photo_count`；`barber_haircut_photos` 存 `record_id`、`storage_path`、`angle`、`sort_no`、`size_bytes`、`mime_type`。理由：单条 9 张封顶，但照片是独立生命周期（可单张删除、可改角度、可换封面），塞进记录表的 JSON 字段会让「换封面」「单张删除」变成整表重写，也让签名 URL 没法按 photo_id 生成。
2. **先落盘、后写库，失败即删文件。** 上传流程：校验成员同意 → 校验数量/大小/类型 → 生成 uuid 文件名写入 `backend/uploads/barber_haircut/<record_id>/` → 写 `barber_haircut_photos` 行 → 更新 `photo_count`。写库失败时 MUST 删除已落盘文件（补偿），避免孤儿文件堆积。理由：文件系统没有事务，唯一可靠的做法是「文件先写、库失败回滚文件」。
3. **签名 URL 而非无鉴权静态目录。** `GET /api/haircut_photos/:id?exp=<unix>&sig=<hmac>`，`sig = HMAC-SHA256(photo_id + exp, secret)`，secret 取自 `config.GlobalConfig.JWT.Secret`（已有配置，不新增密钥项）。该路由**不加 JWT 中间件**（`<img>` 无法带 header），只校验签名与过期；列表/详情接口返回的 `url` 字段由服务端现签，TTL 30 分钟。理由：满足 PRD「访问链接带时效签名」，且换成对象存储时只需把 `Store.Open` 换成预签名 URL 生成，控制器不变。
4. **照片同意用「存在性」判定，不做状态机。** `BarberConsentLog` 是追加式留痕（无 status 字段），判定为「该成员存在至少一条 `consent_type = 4` 的留痕」。上传接口在服务端再校验一次（不能只靠前端隐藏按钮），未通过返回业务码 `400` + message「需先取得照片使用同意」。理由：与既有 info/sensitive 的判定方式保持一致，避免为照片单独造一套授权模型。
5. **弱网队列落在 localStorage，不在 IndexedDB。** 队列项只需 `{recordId, fileBlob→base64, angle, tempId}`，单条记录 ≤9 张、压缩后单张 ≤2MB，localStorage 5MB 的配额够一轮服务使用；用 IndexedDB 会引入异步复杂度，收益不明显。补传触发点：`online` 事件、页面 `onMounted`、上传失败后 5 秒重试一次。超过 9 张或配额写满时 MUST 提示用户并保留已成功的照片。
6. **删除分两级：记录软删除 + 照片跟着软删除；物理清理交给每日任务。** `gorm.DeletedAt` 挂在两张表上，列表默认过滤；回收站列表用 `Unscoped` 查 `deleted_at` 在 30 天内的记录。每日 03:10 的清理任务（`time.Ticker`，不引入 cron 依赖）物理删除 `deleted_at < now-30d` 的记录及其照片文件。理由：AC-3.3-05 只要求 30 天保留，不要求回收站 UI 之外的能力；`time.Ticker` 足够，且避免在积分生命周期变更之前先引入 cron 依赖造成两套调度。
7. **权限码 4 个 + 数据范围。** `haircut_records:view`/`create`/`update`/`delete`。列表与详情挂 `DataScope("haircut_records")`，数据范围按 `stylist_id` 过滤（与订单的 `DataScope("orders")` 同一套机制）；店主/店长/前台看全部，发型师只看自己的。理由：护栏 `Test_DataScopeWiringOnReadRoutes` 强制读路由挂 DataScope，且发型师互相看记录没有业务必要。
8. **满意度与耗时只做记录不做校验耦合。** `satisfaction` 取 0（未评）或 1–5；`duration_minutes` 取 0（未填）或 1–600。理由：门店实际录入常常跳填，强制必填会让店员绕过系统。

## Risks / Trade-offs

- **风险：磁盘写满导致上传失败，服务中断** → 上传前检查可用空间（`syscall.Statfs`），低于 500MB 直接返回「存储空间不足，请联系管理员」；同时把 `uploads/` 排除在 git 之外。
- **风险：签名 URL 被截图/转发后 30 分钟内可访问** → 与 PRD「时效签名」一致，属可接受；如需更严，后续把 TTL 降到 5 分钟并加 referer 校验（记录为后续项）。
- **风险：`photo_count` 冗余字段与照片表不一致** → 所有增删都走同一个 service 方法并在同一事务内更新 `photo_count`；另提供 `GET /haircut_records/verify` 一致性校验接口（店主）作为兜底。
- **风险：H5 压缩把 5MB 图压到 2MB 以下可能损失细节** → 长边 1920 + 质量 0.85，符合 PRD 要求；时间轴只加载每条记录的封面，列表分页 20 条，单页流量可控。
- **取舍：不做缩略图与照片水印** → 缩略图在单店局域网场景不是瓶颈，先不做；水印属 P1，导出时才需要。
