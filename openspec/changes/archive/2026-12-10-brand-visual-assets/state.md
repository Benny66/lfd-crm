# 变更状态

mode: standard
档位: M（场景 10 / 任务 12 / 预计 3 批）
形态: PC 网页 + H5 移动端（小程序不做）
技术栈: Go 1.x + Gin（后端 static 托管与 system/info）、Vue 3 + Element Plus（PC）、Vue 3 + Vant 4（H5）
验收方式: make lint + 三端 build + make smoke + make smoke-visual + 实机截图对比
更新: 2026-12-10

## 已定口径

1. 素材全部放 `backend/static/`，由后端 `/static/` 托管，不走前端打包——换图不重新构建。
2. 登录背景图用**写实门店摄影（深调）**，空状态插画用**单色线性（深藏青 #1a2b45）**，与刚统一的主题色同源。
3. 用户本轮已批准「先做登录背景 + 空状态插画这两件」，首页数据卡、宫格图标、PC 侧栏水印列为后续变更，不并入本次。

## 推断口径（待确认）

1. 插画不引入 SVG 手写，直接用 480×480 透明 PNG（@2x），因为当前工程没有图标构建链路，PNG 三端都能直接吃；若日后要换色跟随主题会有成本，先记风险。
2. 空状态统一封装为 H5 的 `components/EmptyState.vue`、PC 的 `components/EmptyBlock.vue`，避免 6 处各写一遍 image 路径。
