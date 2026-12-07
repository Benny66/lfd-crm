## Why

成员详情「偏好与禁忌」页的发型标签、染发标签、禁忌标签、时间偏好、服务偏好五个多选下拉，当前是**零选项**的 `el-select`（只配了 `multiple filterable allow-create default-first-option`，没有任何 `el-option`）。店员每次只能逐字手敲标签，带来三个问题：

1. 效率低，且同一含义的标签在不同成员间写法不一（「短发/短头发」「头皮敏感/敏感头皮」），无法统计与检索。
2. 系统没有一份可维护的默认标签清单，新店员不知道该填什么。
3. 健康类禁忌（如「头皮敏感」）虽已有 sensitive 同意留痕门禁，但入口隐蔽、标签写法随意时容易绕过关键词判定。

字典模块（`DictType` / `DictItem`）已经提供「类型 + 键值对选项 + 增删改查 + 按 code 取启用项」的完整能力，复用它即可用最小改动解决以上问题，无需新增标签表、页面、路由或权限码。

## What Changes

- 在现有 `dict` 模块中新增 5 个 `DictType`（发型/染发/禁忌/时间/服务标签）及其推荐默认 `DictItem`，以**按 code 幂等**的方式在 `initBaseData` 中初始化（不使用「字典表为空才 seed」的整批守卫，避免非空库漏种子）。
- 成员详情五个空下拉改为从 `GET /api/dict/code/:code` 拉取启用选项并按 `sort` 展示；保留 `allow-create` 供临时输入，但**临时输入只随偏好保存，不回写字典公共池**。
- 五个下拉旁各加一个「新增标签」链接，跳转 `/system/dict` 并带 query 定位到对应 `DictType`；字典页读取 query 选中该类型，集中新增走既有 `dict:create` 权限进入公共池。
- 健康类禁忌标签保存前继续走既有 sensitive 同意留痕门禁；补齐默认清单中语义为健康类但当前关键词未覆盖的项，保证「清单内健康类项均需单独同意」。
- 保存仍走 `PUT /api/members/:id/preference`，五字段与 JSON 数组字符串存储结构不变；保存成功后刷新回显一致。

## Capabilities

### New Capabilities
- `member-preference-tags`: 五类偏好标签的字典选项来源、默认种子、字典页跳转维护、健康类禁忌同意门禁落地，以及偏好保存/回显一致性。与既有 `dict-management-split`（字典页的分栏、导入导出能力）边界不重叠——本能力只消费字典接口并新增种子，不改动字典页的分栏与导入导出语义。

### Modified Capabilities
（无。现有 `barber-account` 的「首次登记写入告知与同意留痕」「成员理发偏好结构化存储」需求与 `dict-management-split` 的需求均保持不变；本变更只在其之上落地新能力，不构成需求级修改。）

## Impact

- 后端：`backend/database/database.go`（新增按 code 幂等的字典 seed 钩子）、`backend/services/barber_account_service.go`（健康类禁忌判定词表补齐）、`backend/services/dict_service_test.go`（新增）、`backend/services/barber_account_service_test.go`（补充用例）。
- 前端：`frontend/src/views/barber/member/detail.vue`（五个下拉接字典接口 + 新增标签链接）、`frontend/src/views/system/dict/index.vue`（读取 query 定位类型）。
- API：全部复用既有接口——`GET /api/dict/code/:code`、`PUT /api/members/:id/preference`、`POST /api/dict/items`；无新增接口、无新增路由、无新增权限码。
- 权限：沿用 `dict:view` / `dict:create` / `dict:edit` / `dict:delete` 与 `members:edit`；零新增码；`initBaseData` 权限声明块不动。
- 菜单：`system` 分组已满 6 个可见叶子（menu-grouping 上限 6），本变更不新建页面/路由，不触碰分组结构。
- 数据：只新增字典类型与字典项种子；偏好存储结构（`BarberMemberPreference` 五字段）与业务数据表不变。单店场景，字典项不含 `store_id`，全局共享。
- 验证：`make test`（含 internal/guard）、`make lint`、`cd backend && go build ./...`、`cd frontend && npm run build`，以及新增冒烟脚本 `backend/scripts/smoke-member-preference-tags.sh`。
