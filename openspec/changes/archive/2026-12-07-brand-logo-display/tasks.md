# Tasks: brand-logo-display

> 验证方式统一：`make test`（含 brand-config-guard）+ `make lint` + 前端/H5 `npm run build` + `./backend/scripts/smoke.sh` 退出码 0 + 浏览器实机走查。

## 1. 资源裁剪与配置

- [x] 1.1 从源图裁出 `backend/static/logo-lfd-lockup.png`（x[69,1980] y[613,1268]，1912×656），剔除水印与留白，透明底
- [x] 1.2 从同图裁出 `backend/static/logo-lfd-mark.png`（x[34,650] y[632,1248]，616×616），方形标志
- [x] 1.3 删除上一版带水印的 `backend/static/logo-lfd.png`
- [x] 1.4 `backend/config.yaml`、`deploy/config.yaml`：`logo` → 字标、新增 `logo_mark` → 方形标志、`favicon` → 方形标志
- [x] 1.5 `backend/config/config.example.yaml`（受版本控制）补 `logo_mark` 键与注释

## 2. 后端字段与接口

- [x] 2.1 `backend/config/config.go` 四处副本同步新增 `LogoMark` / `logo_mark`（AppConfig、init 默认值、yamlFile 影子结构、覆盖链）
- [x] 2.2 `backend/controllers/system.go` 的 `GetSystemInfo` 返回 `logo_mark`，留空回退 `logo`

## 3. 三端 store

- [x] 3.1 `frontend/src/stores/app.js`：state `logoMark` + `setLogoMark` + getter `logoMarkAvailable` + 解构持久化 `logo_mark`
- [x] 3.2 `mobile/src/stores/app.js`：同上
- [x] 3.3 `miniapp/src/stores/app.js`：同上（uni storage）

## 4. 展示适配

- [x] 4.1 `frontend/src/layout/Layout.vue`：白色圆角 chip；展开态字标（高 30）、折叠态方形标志（28×28）
- [x] 4.2 `frontend/src/views/Login.vue`：品牌块加白色 chip + 字标（桌面 52px，窄屏 32px）
- [x] 4.3 `mobile/src/views/Login.vue`：品牌区加白色 chip + 字标（132×46）
- [x] 4.4 `mobile/src/views/Home.vue`：navbar（28×28）与头像位（60×60，圆角方形）改用方形标志

## 5. 冒烟与验收

- [x] 5.1 `backend/scripts/smoke.sh` 品牌资源段新增 `logo_mark` 下发与可访问断言；favicon 断言改为「显式配置需可访问 / 未配置回退 logo」
- [x] 5.2 `make test`、`make lint` 退出码 0，日志写 `/tmp/workbuddy-brand-logo-display.log`
- [x] 5.3 前端与 H5 `npm run build` 退出码 0
- [x] 5.4 `./backend/scripts/smoke.sh` 退出码 0，日志写 `/tmp/workbuddy-brand-logo-display-smoke.log`
- [x] 5.5 浏览器实机走查：桌面登录页 chip+字标、展开态侧边栏字标、折叠态方形标志、H5 登录页 chip+字标、H5 首页 navbar 与头像位方形标志
