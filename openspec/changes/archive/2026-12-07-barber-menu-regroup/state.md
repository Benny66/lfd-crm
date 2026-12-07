# 变更状态

mode: standard
档位: M
形态: 前端（frontend/，Vue 3 + Vue Router + Element Plus）+ ESLint 自定义规则
技术栈: 不新增依赖；复用 `eslint-rules/menu-group.js` 的 AST 解析与 `frontend/src/layout/Layout.vue` 的两级渲染
验收方式: `make lint`（menu-group 规则，含超限用例）+ `make test` + `frontend npm run build` + 浏览器实机走查（5 分组渲染、直链、权限过滤）
更新: 2026-12-07

## 规模说明

任务 10 条、需求 1 新增 + 1 修改，未超 M 档参考上限（任务 24），定 M 档。跨 2 个主文件（`eslint-rules/menu-group.js`、`frontend/src/router/index.js`），分 3 批推进。

## 口径来源

### 已定口径（用户明确说过）

1. 菜单按功能模块分类采用「拆成多个一级分组」，不做三级嵌套（2026-12-07）
2. 保留 `/barber` 根路径 redirect（2026-12-07 由 design 决策 5 确立）

### 推断口径（待确认）

1. 分组叶子数上限取 6 且 `meta.hidden` 下钻页不计入；若否决，改为只对可见叶子 > 8 报错（阈值改成 8）
2. 分组容器 path 用 `barber/customer` 这类带前缀写法，叶子 path 写为绝对路径 `/barber/xxx`（实现阶段修正：Vue Router 下相对子 path 会与容器 path 拼接，破坏既有 URL）；`Layout.vue` 菜单 index 增加「绝对 path 直用」分支。若否决，改动退回为「多个无前缀容器 path + URL 变更」

### 实现阶段追加的已定口径

1. `/barber` 老入口保留为独立 redirect 别名路由（`meta.standalone: true`，不进菜单），保证书签不 404
