## Why

登录背景图的通道（`app.login_bg` / `app.login_bg_mobile` → `system/info` → PC 与 H5 均已渲染，PC 还带压暗遮罩）早在 brand-config 里就做完了，但 `config.yaml` 里两个字段一直是空字符串，所以登录页停在「一块深藏青渐变」的状态。同时全站 6 处 `van-empty` 用的都是 Vant 自带的灰色建筑插画，与刚统一的深藏青主题色不在一个视觉语言里。

结果就是：系统功能不缺，但每次打开的第一屏（登录页）和每个空列表都在削弱「这是个做过的产品」的观感。本次只补视觉素材，不动任何业务逻辑。

## What Changes

- 产出并落盘 6 张素材到 `backend/static/`：桌面登录背景（1200×1200）、移动登录背景（750×1500）、4 张空状态插画（480×480 透明 PNG）。
- `config.yaml` 填上 `app.login_bg` / `app.login_bg_mobile`，登录页立即从纯渐变变成「门店照片 + 压暗 + 白字」。
- H5 六处 `van-empty` 换成品牌插画（空预约/空订单、空客户、空流水、无权限/404），统一走一个 `EmptyState.vue` 封装。
- PC 客户档案与订单列表的表格空态，从裸文字换成插画 + 引导文案。
- `docs/配置体系.md` 补「视觉素材」一节：尺寸、体积上限、命名、替换流程，让门店自己会换图。

## Capabilities

### New Capabilities
- `brand-visual-assets`: 视觉素材的存放位置、尺寸与体积约束、三端消费方式，以及登录背景图与空状态插画的渲染规则。

### Modified Capabilities
（无。本次不改任何已有 capability 的 spec 级行为，登录背景图与 `van-empty` 的渲染通道都已存在。）

## Impact

- 新增文件：`backend/static/login-bg-desktop.jpg`、`login-bg-mobile.jpg`、`empty-appointment.png`、`empty-member.png`、`empty-ledger.png`、`empty-forbidden.png`；`mobile/src/components/EmptyState.vue`；`frontend/src/components/EmptyBlock.vue`；`backend/scripts/smoke-visual.sh`。
- 改动：`backend/config.yaml`（两个字段）、`mobile/src/views/barber/*.vue`（6 处空状态）、`frontend/src/views/barber/*.vue`（2 处表格空态）、`Makefile`（smoke-visual 目标）、`docs/配置体系.md`。
- 不动：品牌色采样链路、主题变量、任何接口契约。`system/info` 早已下发 `login_bg` / `login_bg_mobile`，后端只是读不到图时返回空串。
