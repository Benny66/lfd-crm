# 变更状态

mode: standard
档位: L（跨端：后端新增品牌色派生 + PC/H5/小程序三端消费 + 移动端样式清理；场景 16 / 任务 13 / 3 批）
形态: 品牌色单一来源（后端下发）+ 移动端按钮与主题色统一
技术栈: Go 1.26 / Gin · Vue3 + Vant 4（H5）· uni-app + Vue3（小程序）
验收方式: go test ./... + make smoke-brand + frontend/mobile npm run smoke:theme + 实机 H5 三页截图 + 换色验证
更新: 2026-12-10

## 已定口径（用户明确拍板）

1. **危险按钮保留红色语义**：退出登录、删除、退款仍是红色，但红色收进统一 token（品牌危险色），不再各页各写一个红。
2. **覆盖 H5 + 小程序**：两端都是 Vant，一起改，避免下次再报「小程序也割裂」。
3. **无 logo 时默认主色 = #1f6feb**：沿用 `colorExtract` 的 `DEFAULT_PRIMARY`，与 PC 端无 logo 时的取值一致。

## 推断口径（待确认，不影响骨架）

1. **主色改由后端下发**：`GET /api/system/info` 新增 `primary_color` / `danger_color`，由后端从 `static/` 下的 logo 采样一次（进程内缓存）。理由是小程序无 DOM、做不了 canvas 采样，且现在 frontend 与 mobile 各有一份提取算法，两份容易漂移。若否决，则小程序只能固定用 #1f6feb。
2. **危险色取固定值 `#d64545`，不做配置项**：危险色的语义要求稳定（用户要能一眼认出），不该随 logo 变。若否决，需在 config.yaml 增加 `app.danger_color`。
3. **前端本地提取降级为兜底**：后端未下发 `primary_color` 时（老后端 / 请求失败），PC 与 H5 仍按现有逻辑本地提取，不出现「没颜色」；小程序回退默认色。
