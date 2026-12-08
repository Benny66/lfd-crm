## Context

前端是 Vue 3 + Vue Router 4 + Element Plus + Pinia。布局为 `Layout.vue`（左侧 `el-menu` 由路由表派生、顶栏 `header-right` 目前只有一个用户下拉）、内容区 `el-main`（`overflow: auto`，是页面主滚动容器）。页面按业务分六组，共 12 个业务页 + 5 个系统页，路由均已带 `meta.permission`。

现有代码里没有任何引导、帮助、tour、onboarding 相关实现，`package.json` 也没有相关依赖。项目的 `deps.yaml` 是依赖登记制（`internal/guard` 会校验），新增运行时依赖需要登记并说明理由。

上一轮已完成「根路径按权限解析落地页」，因此「登录后看到哪个页面」已有确定答案；本次要解决的是「看到之后怎么用」。

## Goals / Non-Goals

**Goals:**

1. 首次进入的账号能在 2 分钟内看懂自己权限内的主流程，且随时可退出。
2. 老用户在任何有指引的页面，点右下角浮动按钮即可重看本页及其后续步骤，不需要记住入口路径。
3. 引导内容与代码解耦到一张静态表，后续改文案、加流程不改渲染层。
4. 不引入运行时依赖、不改后端、不改路由规则、不改页面业务逻辑。
5. 页面改版导致锚点漂移时，引导降级为「跳过该步」而不是白屏或错位高亮。

**Non-Goals:**

- 不做后台可编辑的引导内容管理页（本次内容写死在前端）。
- 不做视频教程、长图文帮助中心、站内搜索。
- 不做按角色（role）差异化，只按权限码（permission）裁剪。
- 不做埋点、完成率统计、A/B。
- 不覆盖 `mobile/`、`miniapp/`。
- 不改 `router/index.js` 的任何规则（落地页、分组顺序、权限守卫保持现状）。

## Decisions

### D1 自研遮罩 + 气泡，不引 driver.js / intro.js

引导层是低频功能，第三方库会带来主题覆盖（与 Element Plus 变量冲突）、包体积与升级维护成本，且本项目依赖登记制需要为它写理由。实际需要的只有「计算矩形 + 挖洞遮罩 + 定位气泡 + 上一步/下一步」，约 250 行可控代码。自研后样式与项目主色一致，也不需要为第三方库的 CSS 覆盖写 `!important`。

### D2 高亮用单元素 `box-shadow` 挖洞，不用四块遮罩拼接

一个 `position: fixed` 的空 `div` 定位到目标矩形，圆角 8px，`box-shadow: 0 0 0 9999px rgba(0,0,0,.55)` 形成四周压暗。相比四块 div 拼接，没有缝隙与拖影问题，`border-radius` 天然跟随。代价是超大屏（>9999px 视口）边缘可能不满，实际不可达，接受。

高亮框本身 `pointer-events: none`：引导期间目标控件**不可点击**，避免用户在高亮区误触产生真实业务数据；`pointer-events` 只开在气泡上。

### D3 锚点用 `data-tour` 属性，不用 class 或文案选择器

现有页面用了大量 Element Plus 内部 class（`.toolbar`、`.search-card`），文案也会随运营改。`data-tour="order-filter"` 是显式契约：改样式、改文案都不影响引导；锚点 key 与 `flows.js` 的 `target` 一一对应，可被冒烟脚本静态校验。属性不可见、不占位、不影响布局。

### D4 跨页步骤用「先 push 再轮询」，不用 MutationObserver

路由组件可能是异步 chunk，`MutationObserver` 需要挂在正确的容器上且要处理替换节点。更稳的做法：`await router.push(step.route)` → 每 50ms 读一次 `document.querySelector('[data-tour="..."]')` 的 `getBoundingClientRect()`，命中即渲染；超过 2500ms 判定缺失并跳过该步。轮询在会话结束时统一 `clearInterval`。

`scrollIntoView({ block: 'center' })` 会滚动最近的滚动祖先，正好命中 `el-main`，不需要手动算 offset。

### D5 浮动按钮与自动启动都挂在 `PageGuideButton.vue`（常驻 `Layout` 内容区）

不进全局守卫：守卫已承担落地页解析，再加引导会形成关注点耦合，且守卫每次导航都跑。`PageGuideButton` 常驻在 `el-main` 内（`position: fixed` 右下角），一次登录只挂载一次，`onMounted` 后延迟 400ms（等首屏列表与卡片渲染完）判断是否自动启动。

按钮的显示与否由 `$route.path` 与 `flows.js` 计算：当前页若不在任何有权限流程的步骤中，`v-if` 直接不渲染，因此系统管理、字典等页面右下角保持干净。点击时定位「当前页所属流程」并取当前页第一个可播放步骤作为起播点。

### D6 已读键含用户 ID 与内容版本

`guide:done:<userId>:v<version>`。含用户 ID 是为了同一台电脑多账号不互相污染；含版本是为了文案大改后老用户能再看一次。`userId` 缺失回退 `username`，都缺失则不自动启动（不写兜底共享键，避免所有账号互相压制）。

### D7 localStorage 读写全部 try/catch，并留内存兜底

`stores/app.js` 里 `readBrandCache` 已有同样的无痕模式处理先例。`storage.js` 提供 `isDone()` / `markDone()`，内部 try/catch；自动启动前额外检查模块级 `autoStartedThisLoad` 布尔，保证即使存储不可用也不会同页重复弹。

### D8 首次只自动跑一条流程，其余走本页浮动按钮

四条流程串起来约 20 步、4 次跨页，首次使用直接走完体验冗长且极易在某一步放弃。本次取「声明顺序中第一条有权限的流程」自动播放（从该流程第 1 步开始，会跨页），结束时气泡提示「其它页面可点右下角『本页指引』查看」。是否改成四条连播属内容策略，改 `flows.js` 的 `auto` 标记即可，不动渲染层。

### D9 手指图标用内联 SVG，按 placement 旋转，位置在控件外侧

手指是引导的视觉主体，用 emoji（👆）在不同系统渲染差异大、无法控制指尖朝向。改为内联 SVG 手型（食指伸出），按 `placement` 旋转 0/90/180/270 度，锚定在目标矩形外侧 8px 处，`transform-origin` 设在指尖，配合 `translateY` 呼吸动画。

翻边逻辑：先按 `placement` 计算气泡矩形，若超出视口则翻到反向；手指跟随气泡一侧；两者都不出视口，必要时对气泡位置做 clamp（保底可见）。

### D10 浮动按钮避开分页与页脚

按钮固定 `bottom: 88px; right: 24px`，默认 44px 圆形、半透明（`opacity: .65`），hover/聚焦恢复不透明；`z-index: 900`（低于引导层 3000，高于内容）。88px 的底部偏移避开 `AppFooter` 与表格分页器（分页器通常贴内容区底部）。

## Risks / Trade-offs

| 风险 | 处置 |
|---|---|
| 遮罩层级被 Element Plus 弹窗（`z-index: 2000+`）盖住 | 引导层固定 `z-index: 3000`；引导期间页面不应打开弹窗，步骤也不指向弹窗内控件 |
| 遮罩吃掉点击导致用户以为卡死 | 遮罩任意位置点击 = 下一步；气泡常驻「跳过」与「上一步」；`Esc` 随时退出 |
| 目标元素被 `v-if` 隐藏（如无导出权限、列表为空） | 步骤级 `permission` 先裁掉；仍找不到则 2500ms 后跳过，不中断 |
| 页面后续改版删掉锚点 | 冒烟脚本静态校验 `data-tour`，CI 阶段即报红；运行期降级为跳过 |
| 浮动按钮压住表格分页器或页脚 | 固定 `bottom: 88px`，并在 1440×900 下实测；仍遮挡则改为贴右侧中部 |
| 手指指向长在视口外的目标 | 先 `scrollIntoView` 再计算，只用滚动后的矩形；翻边 + clamp 双保险 |
| 用户引导中途点菜单离开 | 监听 `router.afterEach`（仅在会话内注册），路由与当前步骤 `route` 不一致且不是引导自身发起的跳转 → 结束会话、不写已读 |
| `userInfo.id` 在旧 token 上可能缺失 | 已定回退 `username`；两者都无则不自动弹，手动入口仍可用 |
| `el-main` 内 `position: fixed` 元素受父级 `transform`/`filter` 影响 | `Layout` 与 `el-main` 无 `transform`，`fixed` 相对于视口成立；组件统一 `Teleport to="body"` 规避后续改动 |
