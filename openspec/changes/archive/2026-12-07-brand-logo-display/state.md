# 变更状态

mode: standard
档位: M
形态: 品牌资源裁剪 + 跨端展示适配（backend 配置字段/接口 + frontend + mobile + miniapp）
技术栈: 不新增依赖；复用 `brand-config` 的 `/static` 托管与 `GetSystemInfo`，复用 `brand-config-guard` 的四处副本与三端 store 同步护栏
验收方式: `make test`（含 brand-config-guard 三处护栏）+ `make lint` + 前端/H5 `npm run build` + `./backend/scripts/smoke.sh`（品牌资源 4 条断言）+ 浏览器实机走查（登录页 / 侧边栏展开态 / 折叠态 / H5 登录 / H5 首页）
更新: 2026-12-07

## 规模说明

目标文件 9 个（config.go、system.go、三端 store、Layout/Login/mobile Login/mobile Home），跨 3 端，故不得走 `fast`。任务 13 条、需求 1 条，未超 M 档参考上限（任务 24），定 M 档；实现按「资源与后端字段 / 三端 store / 展示样式 / 冒烟与验收」4 批推进。

## 口径来源

### 已定口径（用户明确说过）

1. 视觉不适配要处理，方式是「代码适配这个 logo」，不是重做设计（2026-12-07）
2. 图片需要裁剪，必须去掉图上的非 logo 的 AI 标识（Flova.ai 水印）（2026-12-07）
3. 上一轮已定：用新文件名避免品牌色缓存不失效、旧 logo 保留兜底（2026-12-07）

### 推断口径（待确认）

1. **拆成「横向字标 + 方形标志」两个资源**：源图是 3:1 横向锁版（剪刀 + LFDCRM + 标语），塞进 28/36/60px 方形槽位必然缩成一条。方形标志直接从同图裁剪刀部分，不重绘。若否决，回退为单资源 + 全部槽位 contain（小尺寸不可辨）
2. **深色底上加白色圆角 chip**：字标是深藏青（#1d2e48）+ 红，放在 `#001529` 侧边栏与深色登录渐变上会「隐身」。若否决，改为深底态整体隐藏 logo 只留文字
3. **新增 `app.logo_mark` 配置字段而非前端拼文件名**：与 `favicon` 同级语义（方形图标），留空回退 `logo`；代价是需同步 config.go 四处副本 + 三端 store（护栏强制）。若否决，改为前端按约定 `-mark` 后缀拼 URL（隐式约定，换文件名即失效）
4. **保留源图原分辨率不缩放**：字标 1912×656（373KB）、标志 616×616（123KB），体积远小于原图 2.29MB，未做有损压缩。若否决，等比缩到宽 600 / 256

## 未纳入本变更

- `app.name` / `subtitle` / `footer` 文案仍为基座默认
- H5 登录按钮仍是 Vant 默认蓝（`--van-primary-color` 未跟品牌色，属既有行为）
- 登录背景图 `login_bg` 未启用
