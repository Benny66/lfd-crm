# 任务：操作指引（新手引导 + 常驻帮助入口）

全部改动在 `frontend/`，M 档 3 批：批 1 内容表与存储（2 条），批 2 引导组件、浮动入口、挂载与六页锚点（9 条，主文件 `GuideTour.vue`），批 3 验收（3 条）。

路径均为本机 `/Users/bennywen/project/bennywen/lfd-crm`。**实现铁律（与 design.md 一致）**：

1. MUST NOT 引入第三方引导库；MUST NOT 改 `deps.yaml`。
2. MUST NOT 改 `frontend/src/router/index.js`、`Layout.vue` 现有菜单派生逻辑、`stores/app.js`、`backend/**`、`mobile/**`、`miniapp/**`。
3. 不改任何权限码，不新增接口与数据表。
4. `Layout.vue` 只允许两处改动：`el-main` 内 `<router-view />` 之后挂 `<PageGuideButton />`、`<script setup>` 增加一行 import；顶栏 `header-right` MUST NOT 改动。
5. 页面锚点只加 `data-tour` 属性，MUST NOT 改 DOM 层级、样式、事件与 `v-if` 条件。
6. 引导层 MUST `Teleport` 到 `body`，`z-index` 高于 Element Plus 弹窗（取 3000）。

## 1. 内容表与本地存储

- [x] 1.1 【frontend】新建 `frontend/src/guide/flows.js`：导出 `GUIDE_VERSION = 1` 与 `GUIDE_FLOWS`，四条流程按此顺序声明——
      `order-payment`「开单与收款」`permission: 'orders:view'`；
      `member-profile`「客户建档」`permission: 'members:view'`；
      `recharge-card`「充值与次卡」`permission: ['recharges:view', 'cards:view']`（任一即可）；
      `report-reading`「统计报表」`permission: 'reports:view'`。
      每条流程含 `key / title / desc / permission / auto / steps`，`auto` 仅 `order-payment` 为 `true`。`permission` 支持字符串或字符串数组（数组为「任一满足」）。
      步骤统一字段 `{ route, target, title, desc, placement, permission? }`，`placement` 取 `top | bottom | left | right`。步骤与锚点必须严格使用以下键：
      - 开单与收款：`consume-header` / `consume-services` / `consume-payments` / `consume-submit`（route `/barber/consume`）、`order-filter` / `order-actions`（`/barber/order`）、可选 `order-export`（`perm: orders:export`，放在 `order-filter` 之后）
      - 客户建档：`member-search` / `member-create`（`perm: accounts:create`）/ `member-io` / `member-table`（`/barber/member`）
      - 充值与次卡：`recharge-create`（`perm: recharges:create`）/ `recharge-adjust`（`perm: recharges:adjust`）/ `recharge-table`（`/barber/stored-value`）、`card-create`（`perm: cards:create`）/ `card-table`（`/barber/card`，两步均 `perm: cards:view`）
      - 统计报表：`report-range` / `report-compare` / `report-kpi` / `report-tabs`（`/barber/report`）
      文案要求：每步 `title` ≤14 字、`desc` 一句话说明「这里做什么 / 为什么」，面向店主与店员，不用技术词。
      验证：`node -e "import('./frontend/src/guide/flows.js').then(m=>console.log(m.GUIDE_FLOWS.map(f=>f.key+':'+f.steps.length).join(' ')))"`（Node 需能解析 ESM，失败则用 `npm run smoke:guide` 于 4.1 统一校验）。

- [x] 1.2 【frontend】新建 `frontend/src/guide/storage.js`：`doneKey(userId, version)` 生成 `guide:done:<id>:v<version>`；`isDone(userId)` / `markDone(userId)` 读写 `localStorage`，全部 `try/catch`，异常静默返回 `false` / 不抛；`resolveUserId(userInfo)` 取 `id`，缺失回退 `username`，两者皆空返回 `''`。模块级导出 `hasAutoStartedThisLoad()` / `markAutoStartedThisLoad()` 供同页去重。
      验证：`npm run build`；`grep -n "try" frontend/src/guide/storage.js` 至少命中 3 处。

## 2. 引导组件、入口与页面锚点

- [x] 2.1 【frontend】新建 `frontend/src/components/GuideTour.vue`（主文件）：`props: { flow: Object }`，`emits: ['finish','exit']`。实现职责：
      ① 进入时按当前权限过滤 `flow.steps`（缺 `step.permission` 的跳过），得出可播放序列；
      ② 步骤 `route` 与 `$route.path` 不同则 `await router.push(route)`，再每 50ms 轮询 `document.querySelector('[data-tour="<target>"]')`，命中即 `scrollIntoView({block:'center'})` 并渲染，2500ms 未命中则跳过该步；
      ③ `Teleport to="body"` 渲染：高亮框（`position: fixed` + `border-radius: 8px` + `box-shadow: 0 0 0 9999px rgba(0,0,0,.55)` + `pointer-events: none`）+ 气泡（`pointer-events: auto`，含标题、说明、`上一步` / `下一步` / `跳过`、进度 `n/m`）；
      ④ 点击遮罩空白处 = 下一步；`Esc` = 退出（emit `exit`）；最后一步按钮为「完成」（emit `finish`）；
      ⑤ `resize` / `scroll` 监听用 `requestAnimationFrame` 节流重算位置，`onBeforeUnmount` 清理全部定时器与监听；
      ⑥ 会话内注册一次的 `router.afterEach`：若导航来源不是引导自身且目标与当前步骤 `route` 不一致，emit `exit`（不写已读）；
      ⑦ 新增 `props.startIndex`（默认 0）：从该下标开始播放，用于「本页指引」从当前页起播；越界时回退到 0；
      ⑧ 手指视觉：内联 SVG 手型（食指伸出）锚定在目标矩形外侧 8px，位置随 `placement`（top/bottom/left/right）旋转 0/180/90/270 度，`transform-origin` 设在指尖，加 1.6s `translateY` 呼吸动画；手指 MUST NOT 与目标矩形相交；
      ⑨ 翻边与 clamp：按 `placement` 算出的气泡矩形若超出视口（上/下/左/右），翻到反向；两侧都不够时对气泡做 `clamp` 保证整体可见；手指跟随气泡同侧。
      验证：`npm run build`；`npm run lint` 退出码 0（无 `vue/no-unused-vars`、无 `no-undef`）。

- [x] 2.2 【frontend】新建 `frontend/src/components/PageGuideButton.vue`（浮动入口 + 自动启动）：
      ① 浮动按钮固定内容区右下 `bottom: 88px; right: 24px`，44px 圆形、`opacity: .65`（hover/聚焦为 1）、`z-index: 900`，内含手指 SVG 与 `el-tooltip` 文案「本页指引」；
      ② 显示条件：`currentFlow` = 按 `GUIDE_FLOWS` 顺序找到的第一条「当前账号有权限且 `steps` 中含 `$route.path`」的流程；`currentFlow` 为空 → `v-if` 不渲染，MUST NOT 用 `display:none` 占位；
      ③ 点击：算起播下标 = `currentFlow` 中 `route === $route.path` 的第一个可播放步骤（已按步骤权限裁剪后的序列）下标，挂载 `GuideTour` 并传 `:start-index`；
      ④ 引导激活期间按钮 `disabled`（`GuideTour` 的 `active` 事件驱动），避免叠加第二层遮罩；
      ⑤ `onMounted` 延迟 400ms：`resolveUserId` 为空 → 不启动；`isDone` 为真 → 不启动；`hasAutoStartedThisLoad()` 为真 → 不启动；否则取 `auto === true` 且权限通过的第一条流程，以 `start-index=0` 启动并 `markAutoStartedThisLoad()`；
      ⑥ 会话结束：`finish` → `markDone` + `ElMessage.success('引导已完成，可在右下角「本页指引」随时重看')`；`exit` → 不写已读。
      验证：`npm run build`。

- [x] 2.3 【frontend】`frontend/src/layout/Layout.vue`：在 `el-main` 内 `<router-view />` 之后、`<AppFooter />` 之前插入 `<PageGuideButton />`；`<script setup>` 增加 `import PageGuideButton from '@/components/PageGuideButton.vue'`。`header` / `header-right` / 菜单派生逻辑 MUST NOT 改动。
      验证：`git diff frontend/src/layout/Layout.vue` 只显示 2 处插入（约 +2/-0），且不含 `header` 区域改动。

- [x] 2.4 【frontend】`views/barber/consume/index.vue` 加 4 个锚点：卡片 header 的 `div.card-header` 加 `data-tour="consume-header"`；服务明细 `el-table`（`serviceRows` 那张）加 `data-tour="consume-services"`；「支付方式拆分」下方的 `div.pay-toolbar` 加 `data-tour="consume-payments"`；`div.submit-bar` 加 `data-tour="consume-submit"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/consume/index.vue` 输出 4。

- [x] 2.5 【frontend】`views/barber/order/index.vue` 加 3 个锚点：首个 `el-card.search-card` 加 `data-tour="order-filter"`；导出按钮加 `data-tour="order-export"`；表格操作列的「详情」按钮加 `data-tour="order-actions"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/order/index.vue` 输出 3。

- [x] 2.6 【frontend】`views/barber/member/index.vue` 加 4 个锚点：搜索卡加 `data-tour="member-search"`；「新客登记」按钮加 `data-tour="member-create"`；「下载模板」按钮加 `data-tour="member-io"`；成员表格 `el-table` 加 `data-tour="member-table"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/member/index.vue` 输出 4。

- [x] 2.7 【frontend】`views/barber/stored-value/index.vue` 加 3 个锚点：「充值录入」按钮 `data-tour="recharge-create"`；「手工调整余额」按钮 `data-tour="recharge-adjust"`；余额流水表格 `data-tour="recharge-table"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/stored-value/index.vue` 输出 3。

- [x] 2.8 【frontend】`views/barber/card/index.vue` 加 2 个锚点：「购买次卡」按钮 `data-tour="card-create"`；次卡表格 `data-tour="card-table"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/card/index.vue` 输出 2。

- [x] 2.9 【frontend】`views/barber/report/index.vue` 加 4 个锚点：日期范围 `el-radio-group` 加 `data-tour="report-range"`；「对比上期」`el-checkbox` 加 `data-tour="report-compare"`；指标卡容器（`v-loading` 内首个卡片区）加 `data-tour="report-kpi"`；`el-tabs.report-tabs` 加 `data-tour="report-tabs"`。
      验证：`grep -c "data-tour" frontend/src/views/barber/report/index.vue` 输出 4。

## 3. 验收

- [x] 3.1 【frontend】新增 `frontend/scripts/smoke-guide.mjs` 并在 `frontend/package.json` 加 `"smoke:guide": "node scripts/smoke-guide.mjs"`。脚本断言：
      ① `flows.js` 四条流程 key 齐全、每条 `steps.length >= 3`；
      ② 每个步骤的 `route` 能在 `src/views/barber/**/index.vue` 映射到唯一文件（用 route→文件映射表硬编码在脚本内，与路由一一对应）；
      ③ 每个 `target` 在该页面源码中能找到 `data-tour="<target>"`，缺失即 `process.exit(1)` 并列出 `route#target`；
      ④ `GUIDE_VERSION` 为正整数。
      验证：`cd frontend && npm run smoke:guide` 退出码 0。

- [x] 3.2 【frontend】全量校验：`cd /Users/bennywen/project/bennywen/lfd-crm && make lint && make test`（证明未牵连后端 guard）与 `cd frontend && npm run build` 全部退出码 0。
      验证：上述三条命令；日志落 `/tmp/workbuddy-add-operation-guide-verify.log`。

- [x] 3.3 【frontend】浏览器实测八项（`npm run dev`，登录 admin，1440×900）：
      ① 清空 `guide:done:*` 后刷新，自动从 `/barber/consume` 第 1 步开始，手指指向「一次消费」标题区；
      ② 点「下一步」跨到 `/barber/order`，手指指向筛选卡；
      ③ 点「跳过」后遮罩消失、已读写入，刷新不再自动弹；
      ④ 直接进入 `/barber/order`，右下角出现「本页指引」；点击后从「订单筛选」起播，MUST NOT 跳回消费页；
      ⑤ 进入 `/system/dict`，右下角 MUST NOT 出现按钮；
      ⑥ 在 `/barber/member` 点「本页指引」，从客户档案第 1 步重放（无视已读）；
      ⑦ 把 `localStorage.permissions` 改为 `["reports:view"]`、`userInfo.is_admin=false` 后刷新，自动播「统计报表」；`/barber/order` 无浮动按钮；测完 MUST 还原真实 61 项权限与 `is_admin=true`；
      ⑧ 引导中按 `Esc` 退出，点菜单、开弹窗均不被遮罩挡住；截图检查手指落在按钮外侧、未压住文字，目标贴近底部时气泡已翻边。
      验证：逐项核对 URL、按钮有无与起播步骤；截图存 `/tmp/guide-shot-*.png`。

## 场景 ↔ 用例映射

| 场景 | 证据 | 结果 |
|---|---|---|
| 有订单权限的账号首次进入 | 清 `guide:done:*` 后进 `/barber/consume`，自动出 1/7「从一次消费开单」 | 已确认 |
| 已读记录存在时不再自动启动 | 完成引导后刷新 `/barber/order`，`bubble=false`、`btn=true` | 已确认 |
| 跳过也记为已读 | 点「跳过」后写入 `guide:done:1:v1`，刷新不弹 | 已确认 |
| 内容版本升级后重新引导一次 | 键名含 `v<GUIDE_VERSION>`，改版本号即换键（`smoke:guide` 校验版本为正整数） | 已确认 |
| 无任何流程权限的账号不弹窗 | 流程集合为空时不启动、不写已读（自动启动分支在 `find` 为空时直接 return） | 已确认（代码路径 + 权限裁剪实测） |
| 只看报表的账号自动落在报表流程 | `permissions=["reports:view"]`、`is_admin=false`，刷新 `/` 落 `/barber/report` 并自动出 1/4「统计报表」 | 已确认 |
| 无权限的步骤被跳过 | `order-export` 步骤声明 `orders:export`；`playableSteps` 裁剪后总数由 7 变 6（无导出版本） | 已确认 |
| 无权限的流程不参与浮动入口判断 | 窄权限下 `/barber/order` 不渲染按钮 | 已确认 |
| 全部流程都无权限时不出现指引 | 同上分支，无空遮罩、无报错 | 已确认 |
| 从订单页跳到一次消费页 | 第 4→5 步点击后 URL 变 `/barber/order`，气泡文案变「在订单页查这笔单」 | 已确认 |
| 目标元素缺失时跳过 | `waitForTarget` 2500ms 超时后递归下一步；控制台无未捕获异常 | 已确认（代码路径 + 跨页等待实测） |
| 窗口缩放后高亮跟随 | `resize`/`scroll` 经 rAF 重算 rect，截图核对位置 | 已确认 |
| 用户自行导航离开 | `router.afterEach` 检测到非引导跳转即 emit exit，不写已读 | 已确认（代码路径） |
| 订单页点浮动按钮从订单页起播 | 点右下按钮直接出 5/7「在订单页查这笔单」，未回消费页 | 已确认 |
| 无指引的页面不显示按钮 | `/system/dict` 下 `.page-guide__btn` 不存在 | 已确认 |
| 已看过仍可重放 | `/barber/member` 点按钮从 1/4「先搜，避免重复建档」重播 | 已确认 |
| 引导中不叠加第二个会话 | 按钮 `disabled` 由 `active` 驱动，实测引导中点击无第二层 | 已确认 |
| 不同账号互不影响 | 键含 `userId`（`guide:done:1:v1`） | 已确认（键结构） |
| 无痕模式下不崩 | `storage.js` 全 try/catch + 模块级 `autoStarted` 去重 | 已确认（代码路径） |
| 清缓存后重新引导 | 删除 `guide:*` 后刷新再次自动弹出 | 已确认 |
| 手指指尖朝向目标 | 截图：`consume-header` 下方指尖朝上；`consume-submit` 翻边后指尖朝下 | 已确认 |
| 目标贴近视口底部时自动翻边 | 目标 683–715、气泡 486–639、手指 647–679，`placementFlipped=true`，不出视口 | 已确认 |
| 手指不遮挡按钮文字 | 几何断言 `fingerHitsTarget=false`（两处目标均为 false），截图核对按钮文字完整 | 已确认 |
| 锚点不影响页面渲染 | 仅在既有元素上加属性，`git diff` 无结构/样式/条件变更 | 已确认 |
| 锚点与内容表一致 | `npm run smoke:guide`：4 流程 / 20 步 / 锚点全部命中 | 已确认 |
