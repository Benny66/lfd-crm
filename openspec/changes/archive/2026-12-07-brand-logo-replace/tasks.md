# Tasks: brand-logo-replace

> 验证方式统一：`make test` + `./backend/scripts/smoke.sh`（退出码 0）+ 浏览器实机走查。

## 1. 品牌资源与配置

- [x] 1.1 把 `/tmp/lfd-logo/logo-a.png` 复制为 `backend/static/logo-lfd.png`（保留原 `backend/static/logo.png` 不删）
- [x] 1.2 `backend/config.yaml` 的 `app.logo` 改为 `"logo-lfd.png"`
- [x] 1.3 `deploy/config.yaml` 的 `app.logo` 改为 `"logo-lfd.png"`

## 2. 冒烟与验收

- [x] 2.1 `backend/scripts/smoke.sh` 增加品牌 logo 断言：`/api/system/info` 的 `logo` 等于 `/static/logo-lfd.png`，且 `GET` 该路径返回 200、`Content-Type` 为 `image/*`
- [x] 2.2 跑 `make test` 与 `./backend/scripts/smoke.sh`，两者退出码均为 0，日志写入 `/tmp/workbuddy-brand-logo-replace-verify.log`
- [x] 2.3 浏览器实机走查：桌面登录页品牌块、侧边栏 logo、H5 登录页与首页 logo 均显示新图，主题色跟随新 logo
