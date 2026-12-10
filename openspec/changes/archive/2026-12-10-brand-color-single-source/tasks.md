# 任务：brand-color-single-source

## 批 1：后端

- [x] 1.1 `services/brand_color.go`：`PrimaryColor()` 从 `static/<app.logo>` 采样主色（64×64、跳过透明与灰白黑、10° 色相分桶、明度钳到 0.5），PNG/JPEG 以外的格式与文件缺失回退 `#1f6feb`；`DangerColor` 常量 `#d64545`；结果按 logo 路径进程内缓存
- [x] 1.2 `controllers/system.go`：`GetSystemInfo` 下发 `primary_color` / `danger_color`（新增字段需同步 `brand-config` 护栏要求的消费方，见 2.1）
- [x] 1.3 `services/brand_color_test.go`：纯色 PNG 提取、logo 缺失、SVG 回退、缓存只解码一次、亮色被钳制
- [x] 1.4 `backend/scripts/smoke-brand.sh` + `Makefile` 的 `smoke-brand`：`system/info` 含两字段、值形如 `#rrggbb`、连续两次请求同值、临时库无 logo 时为默认色

## 批 2：H5 + PC

- [x] 2.1 `mobile/src/utils/colorExtract.js` + `mobile/src/stores/app.js`：`deriveThemeVars` 增加 `--van-primary-color` / `--van-danger-color`；`fetchSystemInfo` 优先消费后端 `primary_color`，缺失才本地提取
- [x] 2.2 `mobile` 清理硬编码主题色：`Login.vue`、`TabBar.vue`、`Home.vue`、`Mine.vue`、`barber/MemberSearch.vue`、`barber/Orders.vue`（按 design D7 表逐项改）
- [x] 2.3 `mobile/scripts/smoke-theme.mjs` + `package.json` 的 `smoke:theme`：禁止硬编码色值、断言 Vant 变量被注入、断言退出登录仍是 `type="danger"`
- [x] 2.4 `frontend/src/utils` + `stores/app.js`：`applyBrandTheme` 优先用后端 `primary_color`，缺失才本地提取；不改变 PC 现有视觉
- [x] 2.5 `frontend/scripts/smoke-theme.mjs` + `package.json` 的 `smoke:theme`：断言消费后端字段、断言本地提取仍在兜底路径

## 批 3：小程序 + 验收

- [x] 3.1 `miniapp/src/stores/app.js` + `pages/login/index.vue`：消费 `primary_color` / `danger_color` 并持久化，登录按钮用 `:style` 绑定品牌色
- [x] 3.2 `docs/配置体系.md`：品牌章节补「主色由后端从 logo 采样、只支持 PNG/JPEG、换 logo 需重启」
- [x] 3.3 `go test ./...` + `make lint` + `make smoke` + `make smoke-brand` + 三端构建 + 两端 `npm run smoke:theme`
- [x] 3.4 实机：H5 登录页 / 结算页 / 我的页 / 首页截图，PC 登录后对比按钮色不回归；临时把 logo 换成纯红图片验证三端跟随（验完还原）

**实现期补充（比规格多做的两处，均有冒烟断言守住）**

- [x] 3.5 H5 品牌信息拉取上提到 `App.vue`：原先只有登录页与首页 `fetchSystemInfo`，从分享链接或刷新直达 `/mine`、`/barber/orders` 时主题变量从未注入，按钮回落 Vant 默认蓝红——这是「风格割裂」的第二个来源
- [x] 3.6 PC `applyBrandTheme` 同时消费 `danger_color` 并注入 `--el-color-danger`，两端 `colorExtract.js` 保持同一份实现（guard 测试 `Test_ColorExtractExportsMatchAcrossEnds` 强制）
