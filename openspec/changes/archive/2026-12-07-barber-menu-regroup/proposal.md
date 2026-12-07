## Why

理发店业务的 8 个页面（客户档案、订单、服务项目、储值与次卡充值、积分、次卡、存量导入、门店配置）全部挤在侧边栏唯一一个「理发店」分组里，加上本轮新增的「理发记录」与「统计报表」，单分组会达到 10 个叶子，店主找页面只能靠记忆，分组本身也不再携带任何信息。

现有菜单护栏（`eslint-rules/menu-group.js`）只约束「必须归组、分组要有标题图标、叶子要有权限码」，没有约束「一个分组能塞多少个页面」，因此「挤在一个分组」这件事在当前规则下是合法的、不会红的。

## What Changes

- 把理发店 8 个页面按功能域拆成 5 个一级分组：客户（客户档案、成员详情）／交易（订单、储值与次卡充值、次卡、积分）／服务（服务项目）／数据（存量导入）／设置（门店配置）。
- 仍为「分组 + 叶子」两级结构，**不改** Layout.vue 渲染、**不改** 任何页面 URL 与权限码（`/barber/member` 等寻址与 `members:view` 等权限码全部保持不变）。
- 菜单护栏新增一条结构约束：单个分组的叶子数 MUST ≤ 6，超出即 `make lint` 报红并提示拆分为功能域分组。
- 新增页面（理发记录、统计报表）不在此变更建占位路由，等 `barber-haircut-record` / `barber-reports` 落地时直接插入「服务」「数据」分组，避免出现空壳入口。

## Capabilities

### New Capabilities

无。

### Modified Capabilities

- `menu-grouping`: 新增「单个分组叶子数上限 ≤ 6，超限须拆分为功能域分组」的结构约束，并由 ESLint 规则强制；同时把「理发店业务按功能域划分的 5 个分组」作为分组命名的既有事实写入规格。

## Impact

- 前端：`frontend/src/router/index.js`（分组结构重排，叶子 path 改写为绝对路径，name/component/permission 不变）、`frontend/src/layout/Layout.vue`（菜单 index 支持绝对叶子 path，一处路径拼接分支，不改渲染层级）。
- 护栏：`eslint-rules/menu-group.js`（新增叶子数上限判定）、`eslint-rules/menu-group.test.js`（若存在则补用例）。
- 规格：`openspec/specs/menu-grouping/spec.md`（delta）。
- 不改后端、不改 H5、不改数据库、不新增依赖。
- 风险：书签与外部链接仍指向 `/barber/order` 等旧 URL，因叶子 path 不变故不受影响；`/barber` 根路径 redirect 需改指向新分组下的客户档案（`/barber/member` 仍有效）。
