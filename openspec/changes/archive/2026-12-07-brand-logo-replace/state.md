# 变更状态

mode: fast
档位: S
形态: 品牌静态资源 + 配置（`backend/static/`、`backend/config.yaml`、`deploy/config.yaml`）
技术栈: 不新增依赖；复用 `brand-config` 的 `/static` 托管与 `GetSystemInfo`，复用 `brand-color-extract` 的缓存失效机制
验收方式: `backend/scripts/smoke.sh` 新增品牌 logo 断言（`/api/system/info` 的 `logo` 字段 + `GET` 该路径 200 且 `Content-Type: image/*`）+ `make test` + 浏览器实机走查（桌面登录页品牌块 / 侧边栏 / H5）
更新: 2026-12-07

## 规模说明

业务目标文件 3 个（新增 1 个静态资源 + 改 2 处 `app.logo` 配置），无数据结构 / 迁移 / 鉴权 / 权限改动，场景 3 条、任务 6 条，均在 `fast` 与 S 档上限内，定 `fast` + S 档。`backend/scripts/smoke.sh` 的断言属于验收产物（流水线要求带界面变更必须提交冒烟脚本），不计入业务目标文件；若认为应按 4 个目标文件计，则升回 `standard` 并补 proposal / design。

## 口径来源

### 已定口径（用户明确说过）

1. 品牌 logo 更换为 `/tmp/lfd-logo/logo-a.png` 这张图（2026-12-07）

### 推断口径（待确认）

1. **用新文件名 `logo-lfd.png` 而不是覆盖 `logo.png`**：`brand-color-extract` 的缓存 key 含 logo URL（design D5），同名覆盖会让 localStorage 里的旧主题色与浏览器图片缓存都不失效，用户看到旧图 / 旧主题色。若否决，改为覆盖 `logo.png`（只需改 1 个文件，但需手动清缓存）
2. **旧 `backend/static/logo.png` 保留不删**：它是 `config.go` 的代码默认值与 `config.example.yaml` 的示例，删除会让「配置缺失」场景破图。若否决，一并删除
3. **图片原样使用，不压缩**：源图 2048×2048 RGBA、2.29 MB，侧边栏实际显示约 32px，原样使用会让每个页面首屏多加载 2.29 MB（favicon 也回退到它）。若否决，改为等比压缩到 512×512 透明 PNG（体积约百 KB 内，显示效果无差异）

## 未纳入本变更

- `app.name` / `app.subtitle` / `app.footer` 仍为基座默认文案（"Base Backend" 等），本次不动
- `app.favicon` 保持留空（按 `brand-config` 规格自动回退到 logo）
- `login_bg` / `login_bg_mobile` 登录背景图不动
