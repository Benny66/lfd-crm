## 1. 护栏扩展（主文件：eslint-rules/menu-group.js）

- [x] 1.1 在 `menu-group.js` 的分组检查分支内新增「叶子数 ≤ 6」判定：只统计 `meta.hidden !== true` 的叶子；超限时报错文案包含分组标题、当前可见叶子数与「按功能域拆分为多个一级分组」的处理建议
- [x] 1.2 在文件头注释的约束清单里补第 6 条（叶子数上限），使规则文档与实际判定一致
- [x] 1.3 手工构造一份临时违规路由（7 个叶子的分组）验证规则确实报红，再恢复；同时验证「6 可见 + 1 hidden」不报红

## 2. 路由重排（主文件：frontend/src/router/index.js）

- [x] 2.1 删除单一 `path: 'barber'` 分组，新建 `path: 'barber/customer'`（title 客户、icon UserFilled、redirect `/barber/member`），迁入 `member`、`member/:id`（hidden）两个叶子
- [x] 2.2 新建 `path: 'barber/trade'`（title 交易、icon Money、redirect `/barber/order`），迁入 `order`、`stored-value`、`card`、`points` 四个叶子
- [x] 2.3 新建 `path: 'barber/service'`（title 服务、icon Scissor、redirect `/barber/service-item`）迁入 `service-item`；新建 `path: 'barber/data'`（title 数据、icon DataAnalysis、redirect `/barber/import`）迁入 `import`；新建 `path: 'barber/settings'`（title 设置、icon Setting、redirect `/barber/store-config`）迁入 `store-config`
- [x] 2.4 保留 `/barber` 根路径 redirect 到 `/barber/member`，确认叶子 `path`、`name`、`component`、`meta`（含 permission）逐字未改
- [x] 2.5 在根路由 `children` 中按「客户 → 交易 → 服务 → 数据 → 设置」顺序排列并补齐注释（说明分组依据：按功能域划分，新增页面按域归组）

## 3. 验证与收口

- [x] 3.1 跑 `make lint` 与 `make test`，确认无新增报错；`frontend` 侧 `npm run build` 通过
- [x] 3.2 起本地前后端，实机走查：5 个分组渲染正确、逐个叶子可点开、`/barber` 与 `/barber/order` 直链可访问、仅授予 `orders:view` 的账号只看到「交易 → 订单」且空分组不渲染
- [x] 3.3 写 `verify-report.md`，记录 lint/test/走查证据与已知偏离（服务、数据两分组在本变更交付时各只有 1 个叶子）
