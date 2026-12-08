# 收口部门管理：隐藏入口、收窄数据范围选择器

## Why

「部门管理」是从基座变更 `add-data-scope-permission` 带进来的**集团式组织树**（总公司 → 研发部 → 前端组），理发店真实组织是扁的：店主 / 发型师 / 前台 / 技师，这一维度已经由 `barber_staff.staff_type` + `user_id` 承担。两套组织模型并存，业务只用员工那套。

现状证据（2026-12-08 本机库 `backend/base_backend.db`）：

| 检查项 | 实际值 |
|---|---|
| `departments` 行数 | 2（`部门1` / `部门1-1`，演示形状） |
| 用户 `dept_id <> 0` | 0（共 4 个用户） |
| `data_scope_rules` 行数 | 0（所有角色都是「未配置 = 全量」） |
| `data_scope_rule_departments` 行数 | 0 |
| 订单 / 充值 / 流水 / 次卡 / 积分 / 理发记录 / 导入批次 / 报表里出现部门的位置 | 0 处 |
| 仓库快照（拉取后的干净库） | 0 个部门、0 条规则 |

更关键的是**下游半残**：部门的唯一消费方是数据范围，而 `services.ApplyDataScope` 的接入方里只有用户列表声明了部门列：

```
users          { Owner: "users.id", Dept: "users.dept_id" }   ← 唯一接了 Dept
orders         { Owner: "stylist_id" }
haircut        { Owner: "stylist_id" }
recharges      { Owner: "operator_id" }
points / cards / import_batches / balance_ledgers   { Owner: "operator_id" }
```

于是某个角色一旦被配上「本部门数据」，看订单列表时 `DeptIDs` 有值却拼不出条件 → `1 = 0` → **订单列表直接空**。这已经不是一个「没人用所以无害」的摆设，而是一个踩了就极难定位的坑。

## What Changes

只做**前台收口**，不动后端能力与数据：

1. 侧边栏不再出现「部门管理」入口（路由保留 `meta.hidden: true`，地址 `/system/dept` 仍可直达）。
2. 角色页「数据范围」选择器只提供「未配置（全量）」与「仅本人」两项；`dept` / `dept_and_child` / `custom` 三档以及自定义部门树从界面移除。
3. 「分配权限」树不再展示 `departments:view` / `create` / `edit` / `delete` 四项。

明确保留：`departments` 表、4 个后端接口、4 个权限码、`views/system/dept/index.vue` 页面文件、`data-scope` 的后端五档语义。任何一项将来要用，去掉 `meta.hidden` 与过滤即可恢复。

## Capabilities

### New Capabilities

无。

### Modified Capabilities

- `frontend-rbac`：新增三条需求——部门管理入口不进侧边栏但保留直达、数据范围选择器只暴露两档、分配权限树不展示部门权限码。

## Impact

**代码**

| 文件 | 改动 |
|---|---|
| `frontend/src/router/index.js` | `system` 分组下 `dept` 叶子加 `meta.hidden: true` |
| `frontend/src/views/system/role/index.vue` | `scopeOptions` 收到两项；移除 `el-tree` 部门树与 `openDeptTree` 调用；建树前过滤 `departments:` 前缀 |
| `frontend/src/layout/Layout.vue` | 不改（已支持 `meta.hidden`，见 `Layout.vue:149`） |
| `frontend/src/utils/permissionTree.js` | 不改（共用模块，权限管理列表页仍在用） |

**不改**：`backend/**`（含 `router.go`、`controllers/department.go`、`services/datascope_*.go`）、`database/database.go` 权限码声明、`openspec/specs/department-hierarchy/`、`openspec/specs/data-scope/`、任何数据库迁移。

**风险面**：无数据结构、无迁移、无权限码变更、无接口契约变更；最坏情况是菜单少一项、角色页少三档选项，回滚＝撤掉 `meta.hidden` 与过滤。
