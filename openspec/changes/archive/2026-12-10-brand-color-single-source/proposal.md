## Why

移动端（H5 与小程序）的按钮颜色和品牌主题色不是同一个颜色，页面之间还会互相打架：

- 登录页「登录」、预约页「创建预约」、结算页「确认收款」都是 Vant 默认蓝 `#1989fa`，而不是从 logo 提取出来的品牌主色。
- 「我的」页「退出登录」是 Vant 默认红，与品牌没有关系。
- 少数地方还混进了 Element Plus 的蓝 `#409eff`（客户搜索页）与写死的渐变第二色 `#3f9bff`（首页顶部）。

根因不是「某个按钮写错了颜色」，而是**主色从来没有被写进 Vant 的主题变量**：`colorExtract.js` 只派生了 `--el-color-primary` 系列（Element Plus 用），H5 实际使用的 Vant 只认 `--van-primary-color`，它一直没被赋值，于是回落到 Vant 默认蓝。同时小程序端完全没有取色能力（无 DOM），只能在代码里写死颜色。

## What Changes

- 后端 `GET /api/system/info` 新增两个字段：`primary_color`（品牌主色）与 `danger_color`（品牌危险色）。主色由后端从 `static/` 下的 logo 采样得出，进程内缓存，logo 缺失或格式不支持时回退 `#1f6feb`。
- H5：把 `primary_color` / `danger_color` 写进 `--van-primary-color` / `--van-danger-color`，所有 Vant primary / danger 组件（按钮、TabBar 选中态、标签）随主题变化；清理代码里散落的 `#1989fa`、`#409eff`、`#3f9bff` 字面值。
- 小程序：登录按钮改为跟随下发的 `primary_color`，不再使用微信/uni 原生按钮默认色。
- PC：`applyBrandTheme` 优先采用后端下发的 `primary_color`，无该字段时才走现有本地提取（兜底老后端）。
- 新增静态冒烟：`frontend` 与 `mobile` 各一条 `smoke:theme`，守住「主题色只有一个来源」与「不许出现硬编码主题色」；后端新增 `make smoke-brand` 校验 `system/info` 字段与缓存。

## Capabilities

### New Capabilities

- `brand-color`: 品牌色的唯一来源（后端派生与下发）、三端消费规则、危险色的独立语义、降级与缓存行为。

### Modified Capabilities

- 无。现有 `brand-color-extract` 规格描述的是「前端从 logo 提取」，本变更把它降级为兜底路径，属于实现层替换，不改既有需求条文。

## Impact

- 后端：`services/brand_color.go`（新增）、`controllers/system.go`（下发字段）、`scripts/smoke-brand.sh` + `Makefile`。
- H5：`utils/colorExtract.js`（派生 Vant 变量、优先消费后端值）、`Login.vue`、`Mine.vue`、`Home.vue`、`barber/Checkout.vue`、`barber/MemberSearch.vue`、`barber/Orders.vue`、`components/TabBar.vue`、新增 `scripts/smoke-theme.mjs`。
- 小程序：`stores/app.js`、`pages/login/index.vue`、`App.vue`。
- PC：`stores/app.js` 的 `applyBrandTheme`、`utils` 中的取色调用点。
- 不改：`config.yaml` 结构（不新增颜色配置项）、数据库表结构、权限模型。
