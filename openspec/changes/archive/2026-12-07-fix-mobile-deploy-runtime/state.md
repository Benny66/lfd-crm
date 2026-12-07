# 变更状态

mode: standard
档位: M
形态: 移动端 H5（mobile/，Vue 3 + Vant + Vite）+ 后端静态托管（backend/router/serve.go）+ 打包脚本（scripts/package.sh）+ 两份既有 spec 契约收紧
技术栈: Go + Gin（静态托管与 SPA 回退）、Vite（`base: '/m/'` 生产构建）、Vue Router 4（`createWebHistory(import.meta.env.BASE_URL)`）；不新增依赖
验收方式: `make test` + `make lint` + `make smoke` + `make package` 后在 `deploy/` 下 `curl` 断言（4.1–4.4）+ 浏览器手机视口实测（4.5）
更新: 2026-12-07

## 规模说明

任务 13 条、场景在 M 档参考上限内（≤24 / ≤40）。变更跨移动端构建、后端路由、打包脚本与两份 spec，属跨端跨模块，但无数据结构变更、无不可逆操作，故定 M 档。

## 口径来源

### 已定口径（用户明确说过）

1. 移动端 H5 部署在 `/m/` 子路径，产物资源引用必须带 `/m/` 前缀（生产构建 `base: '/m/'`，dev 保持 `/` 不影响开发体验）
2. 后端 `/m/` 必须提供与桌面端对称的 SPA 子路由回退（文件存在则服务文件，否则回退 `dist-mobile/index.html`）
3. 部署包必须包含 `backend/static/` 品牌资源

### 推断口径（待确认）

1. `/m/*filepath` 处理器在 `path.Clean` 后拒绝目录穿越（`..`/绝对路径）；若否决，需改为依赖 Gin 路由层的默认防护
2. 桌面 NoRoute 继续排除 `/m/`、`/api/`、`/static/` 前缀（防 HTML 泄漏给未注册资源请求）；若否决，未注册资源请求会拿到桌面 index.html

## 收尾记录

- 2026-12-07：4.5 浏览器实测完成并勾选，13/13 全部完成。
