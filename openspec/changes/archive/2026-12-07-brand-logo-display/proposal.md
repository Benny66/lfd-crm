## Why

上一版把源图（2048×2048 横幅、含 Flova.ai 生成水印、四周大留白）原样塞进 `app.logo`，直接暴露两类问题：

1. **内容不干净**：图上有生成平台水印（非 logo 元素），不能作为正式品牌资源；
2. **视觉不适配**：源图是 3:1 横向锁版，被塞进 28/36/52/60px 的方形槽位后字标不可辨认；且字标为深藏青，放在深色侧边栏（`#001529`）与深色登录渐变上几乎「隐身」。

## What Changes

- **资源裁剪**（不改设计）：从源图裁出
  - `backend/static/logo-lfd-lockup.png`：横向字标（剪刀 + LFDCRM + 标语），裁掉上方水印与四周留白，透明底，1912×656；
  - `backend/static/logo-lfd-mark.png`：方形标志（剪刀 + 星芒），616×616；
  - 删除上一版带水印的 `logo-lfd.png`。
- **配置**：新增 `app.logo_mark`（方形标志文件，留空回退 `logo`）；`app.logo` 指向字标；`app.favicon` 指向方形标志。
- **接口**：`GetSystemInfo` 新增返回 `logo_mark`，缺省回退 `logo`。
- **三端 store**：`frontend` / `mobile` / `miniapp` 的 `fetchSystemInfo` 解构 `logo_mark` 并持久化，新增 `logoMarkAvailable` 判断。
- **展示适配**：
  - 侧边栏：深底加白色圆角 chip；展开态显示字标，折叠态（64px）显示方形标志；
  - 桌面登录页 / H5 登录页：深色品牌区同样加白色 chip 显示字标；
  - H5 首页 navbar（28px）与头像位（60px）：改用方形标志，头像位改圆角方形避免裁掉剪刀。
- **冒烟**：`smoke.sh` 品牌资源段新增 `logo_mark` 下发与可访问断言，favicon 断言改为「显式配置需可访问，未配置回退 logo」。

## Impact

- 受影响能力：`brand-config`（新增一条需求）、`brand-config-guard`（护栏自动覆盖新字段）
- 受影响文件：`backend/config/config.go`、`backend/config/config.example.yaml`、`backend/config.yaml`、`deploy/config.yaml`、`backend/controllers/system.go`、`backend/scripts/smoke.sh`、`frontend/src/stores/app.js`、`frontend/src/layout/Layout.vue`、`frontend/src/views/Login.vue`、`mobile/src/stores/app.js`、`mobile/src/views/Login.vue`、`mobile/src/views/Home.vue`、`miniapp/src/stores/app.js`、`backend/static/*`
- 兼容性：`logo_mark` 留空时行为与之前完全一致（回退 `logo`），老配置无需改动
