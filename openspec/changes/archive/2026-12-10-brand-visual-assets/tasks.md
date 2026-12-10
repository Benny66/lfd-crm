## 1. 素材落盘与配置（后端）

- [x] 1.1 6 张素材按 spec 尺寸/体积门槛压好并落到 `backend/static/`：`login-bg-desktop.jpg`（1200×1200 ≤300KB）、`login-bg-mobile.jpg`（750×1500 ≤200KB）、`empty-appointment.png` / `empty-member.png` / `empty-ledger.png` / `empty-forbidden.png`（480×480 透明 ≤100KB）
- [x] 1.2 `backend/config.yaml` 填入 `app.login_bg: "login-bg-desktop.jpg"`、`app.login_bg_mobile: "login-bg-mobile.jpg"`，保留注释里的尺寸说明
- [x] 1.3 新增 `backend/scripts/smoke-visual.sh`：断言 `system/info` 下发两字段、`/static/` 两张图返回 200 且 Content-Type 为 image、把 logo 文件名改错时静默回退不 500；`Makefile` 加 `smoke-visual` 目标
- [x] 1.4 重启后端，用 curl 确认 `login_bg` / `login_bg_mobile` 指向正确路径且资源可取

## 2. 空状态接入（H5 + PC）

- [x] 2.1 新建 `mobile/src/components/EmptyState.vue`：按 `type`（appointment/member/ledger/forbidden）映射 4 张插画，支持 `description`、`size`，内部用 `van-empty` 的 `image` 属性
- [x] 2.2 H5 8 处 `van-empty` 换成 `EmptyState`：`MemberDetail.vue`（余额流水/订单/理发记录/积分流水）、`OrderDetail.vue`（订单不存在）、`Checkout.vue`（无上架项目/无匹配项目）、`Recharge.vue`（请先选择客户）
- [x] 2.3 新建 `frontend/src/components/EmptyBlock.vue` 并接入 PC 客户档案表格空态（插画 + 一行引导文案）
- [x] 2.4 接入 PC 订单列表表格空态
- [x] 2.5 静态冒烟：`mobile/scripts/smoke-theme.mjs` 增补断言「不再直接使用 van-empty 默认插画」；新增 `frontend/scripts/smoke-visual.mjs` 断言引用的 4 张插画文件在 `backend/static/` 下真实存在

## 3. 文档与验收

- [x] 3.1 `docs/配置体系.md` 补「视觉素材」一节：两类素材的尺寸/体积/命名、替换三步（放文件 → 改 config → 重启后端）、为什么建议门店换成实拍
- [x] 3.2 全量验证：`make lint` + 三端 build + `make smoke` + `make smoke-visual` + 两端 `npm run smoke:theme`
- [x] 3.3 实机截图：PC 登录页（改前纯渐变 / 改后有图）、H5 登录页、H5 一个空列表、PC 表格空态；确认窄屏（<900px）品牌带裁切不丢主体

**实现期补充（规格外多做的两处，已有冒烟守住）**

- [x] 3.4 顺带补齐两处**自定义**空态（不是 `van-empty`，规格盘点时漏掉）：`Orders.vue` 的「今天还没有订单」与 `Home.vue` 的「今天还没有开单」，否则同一页里一半插画一半纯文字
- [x] 3.5 `mobile/scripts/smoke-theme.mjs` 增补「不许出现裸 `van-empty`」断言，防止后续新页面绕开 `EmptyState`
