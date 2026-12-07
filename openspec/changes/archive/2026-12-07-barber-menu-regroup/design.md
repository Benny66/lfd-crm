## Context

`frontend/src/router/index.js` 的 `path: '/'` 根路由下，理发店业务目前只有 1 个分组 `path: 'barber'`（`meta.title = '理发店'`、`redirect: '/barber/member'`），内部平铺 9 个叶子（其中 `member/:id` 为 `hidden: true` 下钻页）。页面实现分布在 `frontend/src/views/barber/` 下 8 个目录。

`frontend/src/layout/Layout.vue` 只渲染两级：外层 `el-sub-menu`（分组，v-for menus）＋内层 `el-menu-item`（叶子，v-for group.children），分组标题没有独立的路由跳转、也不支持第三级渲染。

`eslint-rules/menu-group.js` 只检查根路由的直接 children：叶子不得裸挂顶层（`meta.standalone` 豁免）、分组必有 `meta.title` + `meta.icon`、分组 children 非空、叶子必有 `meta.title`/`meta.icon`/`meta.permission`、分组可达（有 `path: ''` 子项或自身 `redirect`）。**没有叶子数量上限约束**，这正是「10 个页面挤在一个分组」能通过 `make lint` 的原因。

已归档的 `menu-grouping`（2026-09-04）确立了「分组 + 叶子」两级与 URL 不变的迁移原则；`fix-sidebar-menu-scroll`（2026-12-07）已处理菜单滚动。本轮只需重排分组内容，不需要动渲染层。

## Goals / Non-Goals

**Goals:**

- 让理发店业务页面按功能域分散到 5 个语义明确的一级分组，单分组叶子数可控。
- 把「一个分组最多 6 个叶子」编译成 ESLint 红灯，防止后续 AI 继续往单分组里堆页面。
- 所有现有页面 URL、`name`、`meta.permission` 与权限码零变更（书签与 RBAC 不受影响）。

**Non-Goals:**

- 不改 `Layout.vue` 渲染（不引入三级菜单折叠）。
- 不改任何后端接口、H5 页面、数据库结构。
- 不做菜单排序拖拽、收藏、搜索等增强。
- 不在本变更新建「理发记录」「统计报表」页面（由后续两个变更落地）。

## Decisions

1. **采用 5 个平级一级分组，而非三级嵌套。** 用户 2026-12-07 拍板选「拆成多个一级分组」。理由：`Layout.vue` 目前只渲染两级，三级需要改渲染递归 + 扩展 ESLint 护栏 + 面包屑，改动面远大于收益；平级分组对「8–10 个页面」的量级已经够用。分组命名与内容：
   - 客户（`customer`，icon `UserFilled`）：客户档案、成员详情（hidden）
   - 交易（`trade`，icon `Money`）：订单、储值与次卡充值、次卡、积分
   - 服务（`service`，icon `Scissors`）：服务项目（理发记录落地后并入）
   - 数据（`data`，icon `DataAnalysis`）：存量导入（统计报表落地后并入）
   - 设置（`settings`，icon `Setting`）：门店配置
2. **叶子 path 保持 `/barber/xxx` 不变，且写成绝对路径**，分组容器 path 用 `barber/customer` 这类带前缀的容器路径。这样 `/barber/order` 等既有 URL 与权限码完全不动。实现阶段发现两处必须配套改动（原计划写「不改 Layout」，实测后修正）：
   - Vue Router 的子路由 path 若不以 `/` 开头会与父 path 拼接（`barber/customer` + `member` = `/barber/customer/member`），破坏既有 URL，故叶子一律写绝对路径。
   - `Layout.vue` 的菜单 index 原本无条件按「父 path + 子 path」拼接，会让绝对 path 叶子变成 `/barber/customer/barber/member`，故为该处补一个「子 path 以 `/` 开头则直接使用」的分支。这是路径拼接修正，不涉及渲染层级。
3. **`/barber` 老入口保留为独立 redirect 别名路由**（`meta.standalone: true`，不是菜单项）。`Layout` 只渲染带 children 的分组，该别名不出现在侧边栏；`standalone` 仅用于豁免「叶子禁止裸挂顶层」的护栏。
3. **叶子数上限取 6。** 现有最大分组（交易）4 个叶子，加上理发记录（服务）、统计报表（数据）后仍 ≤ 6；上限 6 与 `docs/map.md` 的「分组不宜过宽」口径一致，且给后续页面留 2 个槽位。超限报错文案必须直接给出拆分建议，而不是只说「超了」。
4. **护栏规则扩展而非新规则。** 在 `menu-group.js` 内追加判定，与既有 5 条同处一个规则、共用 AST 解析与「解析失效要报错」的兜底，避免出现两条规则互相不知道对方存在。
5. **`/barber` 根路径保留 redirect 到 `/barber/member`**，保证老入口不 404。

## Risks / Trade-offs

- **风险：一级分组变多（5 个）压窄侧边栏** → 分组标题短（2 字），且 `fix-sidebar-menu-scroll` 已保证可滚动；实测展开后仍在一屏内。
- **风险：`服务`「数据」两个分组初期只有 1 个叶子，看起来像空壳** → 与本轮另两个变更同批交付，`服务` 补理发记录、`数据` 补统计报表；若本轮只交付菜单变更，这两个分组暂时单叶子是可接受的中间态。
- **风险：`make gen` 的分组注入逻辑依赖「分组 path = 模块复数名」假设** → 本次只重排既有分组，不碰生成器；生成器若对 `barber/xxx` 形式容器 path 不识别，需在 tasks 中验证并记录，不做无谓改造。
- **取舍：不给分组加折叠状态记忆** → 超出本轮需求，后续如店主反馈再补。
