# fix-mobile-deploy-runtime 验收报告

变更：`openspec/changes/fix-mobile-deploy-runtime`（模式 standard / 档位 M）
证据日志：`/tmp/wb_lint.log`、`/tmp/wb_test.log`、`/tmp/wb_smoke.log`（本轮重跑），部署态断言见本文件第二节

## 验收结论

**通过（含待人工确认）**

- 构建、逻辑、交互三层均有自动化命令且退出码 0；部署态由 `make package` 产物 + `curl` 断言 + 浏览器手机视口实测覆盖。
- 待人工确认项见第四节（共 3 条）。

## 一、四层覆盖

| 层 | 验证手段 | 结果 |
|---|---|---|
| 构建 | `make lint`、`mobile npm run build`（断言 `dist/index.html` 资源引用以 `/m/assets/` 开头）、`make package` | 通过 |
| 逻辑 | `make test`、`make smoke`、`go vet ./...` | 退出码 0 |
| 交互 | `deploy/` 下 `./start.sh` 启动后 `curl` 断言（4.1–4.4）+ 浏览器手机视口实测（4.5） | 通过 |
| 视觉 | 浏览器实测登录页渲染、登录后页面跳转与返回；console 无报错 | 通过（单视口） |

## 二、部署态证据

1. `curl -i /m/` → 200，移动端 HTML。
2. `deploy/dist-mobile/index.html` 中取 `/m/assets/*.js`、`*.css` → 200，content-type 为 `text/javascript` / `text/css`（非桌面 HTML）。
3. `curl -i /m/login` → 200 + `dist-mobile/index.html`（history 子路由回退）。
4. `curl -i /static/logo.png` → 200；回归桌面 `/` 与 `POST /api/auth/login` 不受影响。
5. 浏览器实测（2026-12-07，走查环境 `backend/dist-mobile` → `mobile/dist` 软链，127.0.0.1:18080）：清 localStorage 后访问 `/m/` 自动跳 `/m/login`、登录页表单完整、console 无报错；由用户接管完成登录；登录后 `/m/mine`（我的信息）与 `/barber/members`（成员查档，空库显示「未检索到成员」）跳转与返回均正常。

## 三、修复的缺陷

本变更本身即为缺陷修复（移动端部署后白屏、品牌资源 404），无验收阶段新增缺陷。

## 四、待人工确认

1. **走查视口单一**：4.5 在单一手机视口下完成，未覆盖多种机型宽度与横屏。
2. **品牌资源仅做了 HTTP 断言**：`/static/logo.png` 等资源 `curl` 返回 200，但未在浏览器内逐一截图核对 logo / favicon / 登录背景的实际渲染效果。
3. **移动端 dev 模式未回归实测**：`base: '/'` 仅影响 dev，构建配置已按 `command` 区分，但未在 dev server 下实跑一遍确认开发体验未受影响。
