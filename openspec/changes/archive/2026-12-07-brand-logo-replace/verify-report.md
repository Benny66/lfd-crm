# 验收报告：brand-logo-replace

- 变更：品牌 logo 更换为 `/tmp/lfd-logo/logo-a.png`（新文件名 `logo-lfd.png` + 两处 `app.logo` 配置）
- 档位：fast / S（6 任务，6 已勾选）
- 验收日期：2026-12-07
- 结论：**通过（含待人工确认）**

## 1. 自动化验证

| 命令 | 结果 | 说明 |
|---|---|---|
| `make test` | 通过（退出码 0） | 含 guard 架构护栏；本变更未改 Go 代码 |
| `./backend/scripts/smoke.sh` | 通过（退出码 0） | 新增「品牌资源」3 段断言全部通过 |

日志：`/tmp/workbuddy-brand-logo-replace-verify.log`

### 新增冒烟断言（`backend/scripts/smoke.sh`）

| 断言 | 结果 |
|---|---|
| `/api/system/info` 的 `logo` 等于 `/static/<config.yaml 里的 app.logo>` | 通过（`/static/logo-lfd.png`） |
| `favicon` 未配置时回退 `logo` | 通过 |
| `backend/static/<app.logo>` 磁盘文件存在 | 通过 |
| `GET /static/logo-lfd.png` 返回 200 且 `Content-Type: image/*` | 通过（`image/png`，2294212 字节） |

期望文件名从 `backend/config.yaml` 读取（缺失时回退代码默认 `logo.png`），后续再换 logo 只需改配置，脚本不必跟着改。

### 必要的附带修正

`smoke.sh` 原本从仓库根目录启动服务，而 `config.yaml` 与 `r.Static("/static", "./static")` 都按**工作目录**解析——从根目录跑会拿不到品牌配置（回退默认 `logo.png`）且 `/static/*` 全部 404，品牌断言无法成立。已在启动前加 `cd "$BACKEND_DIR"` 并注明原因；`make test` 与 `smoke.sh` 复跑均退出码 0，原有登录 / 鉴权 / mp-login / 数据权限 7 段断言未受影响。

## 2. 浏览器实机走查

环境：`http://127.0.0.1:18082`（`backend/` 目录启动，临时库 `/tmp/wb_logo.db`），admin 账号。

| 位置 | 结论 | 证据 |
|---|---|---|
| 桌面登录页品牌块 | 通过 | `img.brand-logo` 的 `src=/static/logo-lfd.png`，`naturalWidth=2048`，`complete=true`；`--el-color-primary` 提取为 `#1d2e48`（深藏青），登录按钮与品牌块渐变跟随新 logo |
| 桌面侧边栏 | 通过 | `img.logo-img` 的 `src=/static/logo-lfd.png`，渲染 36×36；`favicon` 动态注入同一地址 |
| H5 首页（`/m/`） | 通过 | navbar 28×28 与头像位 60×60 两处 `van-image__img` 均为 `/static/logo-lfd.png`，主题色 `#1d2e48` |
| H5 登录页（`/m/login`） | 通过 | 从「我的信息 → 退出登录」登出后进入登录页，`van-image__img` 的 `src=/static/logo-lfd.png`，渲染 52×52 |

截图：`/tmp/wb_logo_login.png`、`/tmp/wb_logo_sidebar.png`、`/tmp/wb_logo_h5_login.png`

## 3. 待人工确认（视觉适配）

功能链路（配置 → 接口 → 三端渲染 → 主题色提取）已全部验证通过，但**图片本身不适合方形小尺寸槽位**，需你拍板是否处理：

1. **构图不匹配**：源图是 2048×2048 的**横幅版式**（黑底 + 「LFD CRM / SALON MEMBERSHIP CRM」横向字标 + 光晕），四周留白很大。缩到侧边栏 36×36、登录页 52×52 后字标不可辨认，实际观感是一个深色小方块。
2. **背景不透明**：整图是不透明黑底（PNG 带 alpha 通道但内容铺满），在浅色顶栏 / 白色登录卡片上会显示为黑块，无法与背景融合。
3. **含第三方水印**：右上角有 `Flova.ai` 生成平台水印，缩小后虽不可见，但文件里仍在，作为正式品牌资源建议去除。
4. **体积偏大**：2.29 MB，侧边栏实际显示 36px，favicon 也回退到它，首屏多加载 2.29 MB。

可选处理（都不在本次范围内，需你确认后另开变更）：裁掉留白只保留字标并做透明底、另出一版方形图标、或压缩到 512×512。`/tmp/lfd-logo/logo-b.png` 同样是黑底横幅 + 水印，不构成替代方案。

## 4. 已知偏离

| 项 | 说明 |
|---|---|
| 图片未压缩 | 按已定口径原样使用（2048×2048、2.29 MB），未做任何裁剪 / 压缩 / 去水印 |
| 旧 logo 保留 | `backend/static/logo.png` 未删除，仍作为配置缺失时的兜底与 `config.example.yaml` 的示例 |
| 部署配置同步 | `deploy/config.yaml` 的 `app.logo` 已同步为 `logo-lfd.png`；`scripts/package.sh` 打包时会把 `backend/static/` 整体复制到 `deploy/static/`，无需额外改动 |
| 未覆盖 | 小程序端（miniapp）未走查：其 `pages/` 目前只有登录与首页骨架，且同样消费 `/api/system/info` 的 `logo` 字段 |
