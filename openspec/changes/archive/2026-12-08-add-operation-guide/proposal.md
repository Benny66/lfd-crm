## Why

理发店后台的日常使用者是店主与店员，不是软件操作员。当前系统有 12 个业务页面、5 个系统页面，收银、建档、充值、看报表各有自己的入口和前置条件，新员工只能靠口头带教；店主自己也不清楚「一次消费」和「订单」的关系、「储值充值」和「次卡」的区别。现有系统里没有任何引导、帮助或说明文字，用户点错页面、重复建档、找不到退款入口的成本直接落在门店经营上。

已经完成的「默认落地页按权限选择」解决了「登录后看到什么」，但没有解决「看到之后怎么做」。本次补上从「第一次进来」到「日常查帮助」的完整指引链路。

## What Changes

- 新增前端新手引导层：首次登录后按账号权限自动启动分步高亮引导，逐步指向真实控件并说明用途。
- 引导内容覆盖四条核心流程：开单收款、客户建档、充值与次卡、统计报表；每条流程 4–6 步。
- 新增每页浮动的「本页指引」按钮：仅当当前页属于某条有权限的流程时出现，点击即从**本页第一步**开始用手指指向具体按钮播放，不依赖「是否看过」状态。
- 引导视觉为「手指指向」：高亮框 + 轻压暗遮罩 + 手指图标指向目标按钮，手指落在控件外侧、指尖朝向控件，并随视口边缘自动翻边。
- 引导内容为前端静态数据（`frontend/src/guide/flows.js`），不新增后端接口、不新增数据表、不新增权限码。
- 「已看过」状态写 `localStorage`，键含用户 ID 与内容版本号；换设备或清缓存会重新引导，属可接受损失。
- 目标页面加 `data-tour` 锚点属性（仅加属性，不改动页面逻辑与样式）。

## Capabilities

### New Capabilities

- `operation-guide`: 面向店长与店员的分步操作引导与常驻帮助入口，包含首次自动触发、按权限裁剪、跨页步骤、锚点容错与本地已读记录。

### Modified Capabilities

无。本次不改动任何既有能力的需求语义：菜单结构、权限模型、落地页规则、页面业务行为均保持不变。

## Impact

**前端**（唯一改动端）
- 新增：`frontend/src/guide/flows.js`、`frontend/src/guide/storage.js`、`frontend/src/components/GuideTour.vue`、`frontend/src/components/PageGuideButton.vue`
- 修改：`frontend/src/layout/Layout.vue`（内容区挂载浮动按钮，一行模板 + 一个 import；顶栏不动）
- 修改：`frontend/src/views/barber/{order,consume,member,stored-value,card,report}/index.vue`（各加 3–4 个 `data-tour` 属性）
- 新增脚本：`frontend/scripts/smoke-guide.mjs` + `package.json` 一条 `smoke:guide`

**不改**
- `backend/**`（无接口、无表、无权限码）
- `mobile/**`、`miniapp/**`
- `deps.yaml`（不引入第三方引导库，遮罩与气泡用原生 CSS 实现）
- 路由表 `frontend/src/router/index.js`

**风险面**：遮罩层是全局 fixed 覆盖，若层级或 pointer-events 处理不当会挡住页面操作；通过「只在引导激活时挂载 + Esc/跳过随时退出 + 遮罩不吃点击」控制。
