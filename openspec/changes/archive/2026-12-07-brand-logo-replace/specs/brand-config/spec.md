## ADDED Requirements

### Requirement: 品牌 logo 更换为指定图片并即时生效

系统品牌 logo MUST 更换为用户提供的图片（源文件 `/tmp/lfd-logo/logo-a.png`）：该图片 MUST 以新文件名 `logo-lfd.png` 放入 `backend/static/`，且 `backend/config.yaml` 与 `deploy/config.yaml` 的 `app.logo` MUST 指向 `logo-lfd.png`。原 `backend/static/logo.png` MUST 保留不删除，作为配置缺失时的兜底。`GET /api/system/info` 返回的 `logo` MUST 为 `/static/logo-lfd.png`，`GET /static/logo-lfd.png` MUST 返回 200 且 `Content-Type` 为 `image/png`。

#### Scenario: 后端以新配置启动后返回新 logo

- **WHEN** 后端以 `app.logo: "logo-lfd.png"` 启动，客户端请求 `GET /api/system/info` 与 `GET /static/logo-lfd.png`
- **THEN** `system/info` 的 `logo` 字段等于 `/static/logo-lfd.png`；静态请求返回 HTTP 200、`Content-Type: image/png`，响应体为新 logo 图片

#### Scenario: 品牌主题色缓存随 logo URL 失效

- **WHEN** 使用者浏览器 localStorage 中已有旧 logo（`/static/logo.png`）对应的主题色缓存，随后 logo 变为 `/static/logo-lfd.png`
- **THEN** 缓存 key 因 logo URL 变化而未命中，前端重新从新 logo 提取主色并注入主题变量，不沿用旧主题色

#### Scenario: 配置缺失时旧 logo 仍可兜底

- **WHEN** 启动时 `config.yaml` 缺失或 `app.logo` 留空，后端回退代码默认值 `logo.png`
- **THEN** `GET /static/logo.png` 返回 HTTP 200（文件仍存在），前端展示旧 logo，不产生破图
