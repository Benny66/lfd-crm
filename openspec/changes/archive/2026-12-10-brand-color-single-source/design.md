## Context

系统已有的品牌色链路是 `brand-color-extract`：前端拉到 `system/info` 的 logo 地址后，用 canvas 把图片缩到 64×64、按色相分桶取主色、把过亮的明度钳到 0.5，最后注入 `--el-color-primary` 系列 CSS 变量。

问题出在「注入给谁」：

- PC 用 Element Plus，`--el-color-primary` 是它的主题变量，所以 PC 的按钮一直是品牌色，没有人抱怨。
- H5 用 Vant 4，它的主题变量是 `--van-primary-color`，而这个变量从来没有被赋值。`deriveThemeVars()` 只派生 Element 那一套，于是所有 `van-button type="primary"` 落到 Vant 默认蓝 `#1989fa`，`type="danger"` 落到默认红 `#ee0a24`。
- 小程序没有 DOM，画不了 canvas，连提取能力都没有，只能在代码里写死颜色。

也就是说：品牌色存在，但移动端没有拿它当主题色；而且「主色算法」在 `frontend/src/utils` 与 `mobile/src/utils` 各有一份，两份迟早会漂移。

## Goals / Non-Goals

**Goals:**

- 移动端所有按钮、TabBar 选中态、品牌渐变都跟随同一个品牌主色。
- 危险操作（退出登录、删除、退款）保留红色语义，但红色只有一个来源。
- 品牌色只有一个来源：后端下发。三端（PC / H5 / 小程序）消费同一份值。
- 源码里不再有硬编码主题色，且用静态冒烟守住这条规则。

**Non-Goals:**

- 不做深色模式、不做主题切换器、不做多套肤色。
- 不改 `config.yaml` 结构（不增加 `primary_color` / `danger_color` 配置项）。
- 不动 PC 端的视觉表现（PC 本来就是品牌色，只换数据来源）。
- 不改数据库、权限模型、接口鉴权。

## Decisions

### D1 主色由后端下发，前端本地提取降级为兜底

`GET /api/system/info` 新增 `primary_color`、`danger_color`。

理由：

1. 小程序没有 DOM，做不了 canvas 采样，后端下发是唯一不写死颜色的路径。
2. 现在 frontend 与 mobile 各有一份提取算法，后端统一后只剩一份，消除漂移。
3. 换 logo 后 PC 与 H5 必须同时变，后端算一次比前端各算一次更可控。

代价：logo 文件换了要重启后端才生效（缓存见 D3）。配置变更本来就要求重启，接受。

### D2 后端采样算法与前端保持一致

`services/brand_color.go` 照搬前端 `colorExtract.js` 的三条规则，避免「PC 一次采样、H5 另一次采样」出现两个色：

- 缩到 64×64 采样，跳过 alpha < 128 的像素；
- 跳过灰白黑（饱和度低 / 明度过高或过低）的像素，避免把字标黑字当主色；
- 按 10° 色相分桶（36 桶），取像素最多的桶的主要色；明度超过 0.5 钳到 0.5。

只支持 PNG / JPEG（Go 标准库 `image/png`、`image/jpeg`）。SVG 无法栅格化，直接回退默认色并在启动日志写一行提示——不为了一个 SVG 引入头文件依赖。

### D3 进程内缓存，按 logo 路径缓存

用一个 `sync.Map`（key = logo 文件路径）缓存提取结果。首次请求 `system/info` 时采样，之后命中缓存。

不做过期与文件 mtime 比对：logo 是部署期资源，改了要重启，这是既有约定；加 mtime 检查会让每次请求多一次 stat，收益不抵复杂度。

### D4 危险色固定 `#d64545`，不做配置

危险色的作用是让人一眼认出「这是会掉东西的按钮」，它必须稳定。跟着 logo 变的红会失去警示含义（主色若是红色系，危险按钮就再也分辨不出来）。

选 `#d64545` 而不是 Vant 默认 `#ee0a24`：默认红偏亮偏橙，与深色品牌调子不搭；`#d64545` 更沉，与深藏青主色并置时对比清晰。

### D5 H5 只注入两个 Vant 变量

Vant 4 的 CSS 变量里与主题相关的只有 `--van-primary-color` 与 `--van-danger-color`（light/dark 变体由组件内部用透明度实现，Vant 4 未暴露）。

所以 `deriveThemeVars()` 增加两个键即可，无需派生一整族。同时保留 `--el-color-primary` 系列不变——H5 里也有少量 Element Plus 组件（日期选择器等），一起跟随。

### D6 小程序用 `:style` 绑定，不依赖 CSS 变量

小程序无法在运行时给 `page` 根节点写 CSS 变量（`uni.setPageStyle` 不存在）。做法：

- `stores/app.js` 增加 `primaryColor` / `dangerColor` 状态（持久化到 storage，避免每次冷启动闪一下默认色）；
- 登录页按钮用 `:style="{ background: primaryColor, borderColor: primaryColor }"`；
- 需要品牌色的其它元素（后续新增页面）同样绑定，不写死。

### D7 硬编码清理清单

| 文件 | 现状 | 改为 |
|---|---|---|
| `mobile/src/views/Login.vue` | 渐变回退 `#1989fa` | `var(--brand-from, #1f6feb)` |
| `mobile/src/components/TabBar.vue` | `var(--van-primary-color, #1989fa)` ×2 | 去掉回退值 |
| `mobile/src/views/Home.vue` | 渐变第二色 `#3f9bff`、图表色 `#1989fa` | `var(--brand-to)` / `var(--van-primary-color)` |
| `mobile/src/views/Mine.vue` | 一处 `color: #1989fa` | `var(--van-primary-color)` |
| `mobile/src/views/barber/MemberSearch.vue` | 一处 `color: #409eff` | `var(--van-primary-color)` |
| `mobile/src/views/barber/Orders.vue` | `var(--van-primary-color, #1989fa)` ×2 | 去掉回退值 |

回退值必须删除：留着等于「变量没生效时也能看」，但恰恰让变量失效这件事永远暴露不出来。

### D8 前端降级的判定

`fetchSystemInfo` 拿到响应后：`primary_color` 存在 → 直接注入；不存在 → 走现有本地提取。判定放在 store 里一次，不要让每个页面各自判断。

## Risks / Trade-offs

- **后端采样与前端采样结果可能略有差异**（缩放算法不同）。缓解：正常路径只信后端值，前端不再采样；PC 与 H5 因此必定同色。
- **logo 换文件需重启后端**。可接受（配置类变更本来要重启），但要在 `docs/配置体系.md` 的品牌章节补一句。
- **SVG logo 拿不到品牌色**，回退默认蓝。若门店用 SVG，视觉上等于「没配主题色」。启动日志会提示，文档也会写明只支持 PNG/JPEG。
- **静态冒烟只能查字面量**，查不出「用变量但用错变量」（例如把 danger 用在主按钮上）。缓解：冒烟里额外断言 `Mine.vue` 的退出登录仍是 `type="danger"`。
- **小程序无法本地验证**：没有微信开发者工具环境，只能靠构建通过 + 源码静态断言。验收摘要必须标注「小程序按钮颜色待真机确认」。
