# dict-management-split 验收报告

变更：`openspec/changes/dict-management-split`（模式 standard / 档位 L）
证据日志：`/tmp/wb_lint.log`、`/tmp/wb_test.log`、`/tmp/wb_smoke.log`（本轮重跑），手测记录见本文件第二、三节

## 验收结论

**通过（含待人工确认）**

- 构建、逻辑、交互三层均有自动化命令且退出码 0；交互与视觉层由浏览器实机手测覆盖（单视口 979×811）。
- 待人工确认项见第五节（共 3 条）。

## 一、四层覆盖

| 层 | 验证手段 | 结果 |
|---|---|---|
| 构建 | `make lint`（四端 ESLint，含 menu-group 规则）、`frontend npm run build` | 退出码 0 |
| 逻辑 | `make test`（含 guard 依赖护栏，校验 `deps.yaml` 登记的 excelize）、`make smoke` | 退出码 0 |
| 交互 | 浏览器实机手测：左右分栏切换、左栏翻页不重置右栏、类型 CRUD、字典项 CRUD、单类型导出、导入覆盖合并、403 | 通过；发现并修复 1 个前端缺陷，见第三节 |
| 视觉 | 同上，979×811 视口截图核对左右分栏布局与 hover 操作 | 通过（单视口） |

## 二、手测证据（2026-12-07，走查服务 127.0.0.1:18080）

1. **左右分栏**：选中「通用状态」→ 右栏切换为是/否字典项；左栏行 hover 出现编辑/删除。
2. **翻页不重置右栏**：造 12 个类型使左栏达 14 条 2 页，选中「通用状态」后左栏翻到第 2 页，右栏仍保持「通用状态 common_status」。
3. **类型 CRUD**：新增 `wb_ui_new`（「创建成功」，共 15 条）→ 编辑改名「UI改名类型」（编码字段 disabled 不可改）→ 删除（弹出「警告」二次确认）后回到 14 条。
4. **字典项 CRUD**：右栏新增「UI新增项 / 值 9」→ 编辑改名「UI改名项」→ 删除（二次确认）后回到 2 条。
5. **单类型导出**：点「导出」→ 浏览器下载成功 `用户状态(1).xlsx`（6124 字节，1 个 sheet「字典项」）。
6. **全量导出**：点「导出全部」→ `GET /api/dict/types/export` 返回 200，产物 11518 字节、**15 个 sheet**（`Sheet1` 汇总 + 14 个类型各一 sheet）。浏览器侧文件落地被自动下载策略拦截，产物用 API 核对。
7. **导入覆盖合并**：未导入过的文件经 API 返回 `{"new":1,"updated":2}`（1 行新增 + 2 行覆盖，幂等覆盖语义）；**修复后** UI 上传实测提示「导入完成：新增 0 条，更新 3 条」，数据与预期一致。
8. **403**：造无权限角色 `wb_no_perm` + 用户 `wb_noperm`，导出与导入均返回 HTTP 403 / `{"code":403,"message":"您没有权限执行此操作"}`。
9. 全程 console 无报错（修复前仅上传相关的「请上传文件」错误，修复后清零）。

## 三、修复的缺陷

**UI 导入不可用（前端请求层）**：`frontend/src/utils/request.js` 的 axios 实例默认 `Content-Type: application/json`，上传 FormData 时未清除该头，浏览器不会生成 `multipart/form-data; boundary`，gin `c.FormFile("file")` 解析不到文件，UI 报「请上传文件」（API 直连正常，问题只在前端）。

修复：请求拦截器中判断 `config.data instanceof FormData` 时 `delete config.headers['Content-Type']`，交由浏览器自动生成带 boundary 的头。该修复对所有 FormData 上传点通用（含 barber 存量导入）。重建前端后 UI 导入实测通过、console 无报错。

## 四、未修复项

无。

## 五、待人工确认

1. **全量导出与「下载模板」的浏览器文件落地**：UI 点击后请求均返回 200，但文件落地被浏览器自动下载策略（`multiple_downloads` 权限）拦截；「下载模板」与单类型导出同一接口同一 `downloadBlob` 实现，单类型导出 UI 下载已实测成功。建议在常规浏览器环境（已允许该站点多文件下载）复点一次。
2. **走查视口单一**：手测在 979×811 视口下完成，未覆盖窄屏/移动端宽度。
3. **state.md 3 条推断口径**（模板复用导出接口、全量 sheet 名回退规则、导入行数上限与缺字段行处理）仍无用户确认。
