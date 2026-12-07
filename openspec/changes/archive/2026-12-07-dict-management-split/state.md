# 变更状态

mode: standard
档位: L
形态: 后端（Go + Gin + GORM）+ 管理后台（frontend/，Vue 3 + Element Plus）
技术栈: Go + Gin + GORM；新增依赖 `github.com/xuri/excelize/v2`（已登记根 `deps.yaml`，理由：字典项 Excel 导入导出，通用可复用）；前端 Vue 3 + Element Plus + axios
验收方式: `make test`（含 guard 依赖护栏）+ `make lint`（含 menu-group 规则）+ `make smoke` + 浏览器实机手测（左右分栏交互、类型/字典项 CRUD、导入导出、403）
更新: 2026-12-07

## 规模说明

任务 29 条，超出 M 档参考上限（24），故定 L 档。

理由：变更跨后端（service 导入导出组装 + controller 3 个新接口 + 路由）与前端（页面形态整体重构为左右分栏），并引入新依赖与权限点校验，属于跨端跨模块改动。场景与任务按 7 个分组推进，无不可逆操作。

## 口径来源

### 已定口径（用户明确说过）

1. 交互形态：左右分栏，点左侧类型行即切换右侧，不再用弹窗
2. 导入语义：按 `value` 覆盖合并——已存在的 value 更新 label/sort/status/remark，不存在的 value 新增，文件未涉及的项保留
3. 导出两个层次：单类型导出（当前选中类型）+ 全量导出（每类型一个 sheet）
4. 不改数据模型、路由寻址与权限码（`/system/dict`、`dict:view/create/edit/delete` 保持不变）

### 推断口径（待确认）

1. 「下载模板」复用单类型导出接口 `ExportDictItems`（列头与导入一致，含表头行）；若否决，需新增独立模板接口
2. 全量导出的 sheet 名取 `type.name`，重名或含非法字符时回退为 `type.code`；若否决，需改为始终用 code
3. 导入单文件行数上限与 label/value 缺失行的处理（跳过而非整批失败）；若否决，需改为整批拒绝并返回行号

## 收尾记录

- 2026-12-07：7.5、7.6 手测完成并勾选；手测发现并修复前端 FormData 上传缺陷（详见 `verify-report.md` 第三节）。
