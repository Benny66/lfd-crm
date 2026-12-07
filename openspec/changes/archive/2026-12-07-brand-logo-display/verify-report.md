# 验收报告：brand-logo-display

- 变更：品牌 logo 裁剪去水印 + 跨端展示适配（横向字标 + 方形标志 + 深底白 chip）
- 档位：standard / M（13 任务，13 已勾选）
- 验收日期：2026-12-07
- 结论：**通过**

## 1. 自动化验证

| 命令 | 结果 | 说明 |
|---|---|---|
| `make test` | 通过（退出码 0） | 含 `brand-config-guard` 三处护栏：四处副本同步、覆盖链完整、三端 store 消费 `logo_mark` |
| `make lint` | 通过（退出码 0） | 前端 / 移动端 / 小程序 ESLint 全绿 |
| `frontend npm run build` | 通过（退出码 0） | — |
| `mobile npm run build` | 通过（退出码 0） | — |
| `./backend/scripts/smoke.sh` | 通过（退出码 0） | 品牌资源 4 条断言全过 |

日志：`/tmp/workbuddy-brand-logo-display.log`、`/tmp/workbuddy-brand-logo-display-smoke.log`、`/tmp/wb_build_fe.log`、`/tmp/wb_build_mp2.log`

### 冒烟输出（品牌资源段）

```
==> [品牌资源] 1/3 system/info 的 logo 与 config.yaml 一致 ...
==> [品牌资源] 1.5/3 方形标志 logo_mark 已下发且可访问 ...
==> [品牌资源] 2/3 磁盘上存在该 logo 文件 ...
==> [品牌资源] 3/3 GET /static/logo-lfd-lockup.png 返回 200 且为图片 ...
✅ 品牌资源通过：logo=/static/logo-lfd-lockup.png（200，image/png），logo_mark=/static/logo-lfd-mark.png（200），favicon=/static/logo-lfd-mark.png
```

## 2. 资源裁剪结果

| 资源 | 尺寸 | 体积 | 说明 |
|---|---|---|---|
| `logo-lfd-lockup.png` | 1912×656 | 373 KB | 裁剪 `x[69,1980] y[613,1268]`，含剪刀 + LFDCRM + 标语，透明底 |
| `logo-lfd-mark.png` | 616×616 | 123 KB | 裁剪 `x[34,650] y[632,1248]`，剪刀 + 星芒居中，透明底 |
| 源图 `logo-a.png` | 2048×2048 | 2294 KB | 水印在 `x[1642,2011] y[33,141]`，按主体包围盒裁剪后完全剔除 |

上一版带水印的 `backend/static/logo-lfd.png` 已删除。

## 3. 浏览器实机走查

环境：`http://127.0.0.1:18082`（`backend/` 目录启动，临时库 `/tmp/wb_logo2.db`），admin 账号，视口 789×811（落在窄屏分支）。

| 位置 | 结论 | 证据 |
|---|---|---|
| 桌面登录页 | 通过 | `.brand-logo-chip` 存在，背景 `rgb(255,255,255)`，chip 117×44；字标 `src=/static/logo-lfd-lockup.png`，`natural 1912×656`，渲染 93×32；favicon 为 `logo-lfd-mark.png` |
| 侧边栏展开态 | 通过 | `.logo-chip` 107×38，内含 `.logo-img` 87×30，白底上字标清晰可读 |
| 侧边栏折叠态 | 通过 | aside 宽 64px；chip 变 36×36（`logo-chip--collapsed`），内含 `.logo-mark` 28×28，`src=/static/logo-lfd-mark.png`，横向字标不再渲染 |
| H5 登录页 | 通过 | `.brand-logo-chip` 156×58，字标渲染 132×46，深色品牌区上清晰 |
| H5 首页 | 通过 | navbar 图 28×28、头像位 60×60 均为 `logo-lfd-mark.png`；头像 `border-radius: 12px`（圆角方形，未裁切标志） |

截图：`/tmp/wb_logo2_login.png`、`/tmp/wb_logo2_sidebar.png`、`/tmp/wb_logo2_sidebar_collapsed.png`、`/tmp/wb_logo2_h5_login.png`、`/tmp/wb_logo2_h5_home2.png`

## 4. 过程中修正的两处

| 项 | 说明 |
|---|---|
| favicon 断言前提变了 | 原断言写死「favicon 未配置时回退 logo」，本次已显式配置 favicon，断言失效并真的报红（smoke exit 1）。改为「显式配置需 200 可访问 / 未配置回退 logo」双分支 |
| H5 头像圆形裁切 | 头像位原用 `round`，圆形会裁掉剪刀两端；改为 `:radius="12"` 圆角方形，组件实测 `border-radius: 12px` |

## 5. 待人工确认（推断口径）

以下为本次自行判定的口径，功能已按此实现并验证；如不认可可回退（`tasks.md` 第 1–4 批均为独立小改）：

1. **拆两个资源**：字标 + 方形标志，方形标志从同图裁剪刀。
2. **深底白 chip**：侧边栏与两处登录页品牌区。
3. **新增 `app.logo_mark` 字段**：而非前端拼文件名。
4. **不压缩**：保留源图分辨率，仅裁剪（总 496 KB，较原图 2294 KB 降 78%）。

## 6. 已知偏离

| 项 | 说明 |
|---|---|
| H5 主色未跟随 | H5 登录按钮仍为 Vant 默认蓝（`--van-primary-color` 未接品牌色），属既有行为，不在本变更范围 |
| 窄屏字标偏小 | <900px 时登录页字标高 32px，标语行不可辨（宽屏 52px 正常）；字号为视觉妥协 |
| 小程序端未走查 | miniapp 仅登录/首页骨架，已按护栏同步 store，未做真机/模拟器渲染验证 |
| 配置不入库 | `backend/config.yaml`、`deploy/config.yaml` 被 `.gitignore` 忽略；受版本控制的 `config.example.yaml` 已补 `logo_mark` 键与注释 |
