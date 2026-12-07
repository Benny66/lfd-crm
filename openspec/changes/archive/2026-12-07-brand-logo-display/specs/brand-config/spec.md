## ADDED Requirements

### Requirement: 品牌资源区分横向字标与方形标志

系统 MUST 支持两个品牌图片配置：`app.logo`（横向字标，用于登录页与展开态侧边栏）与 `app.logo_mark`（方形标志，用于折叠态侧边栏与小尺寸方形槽位）。`app.logo_mark` 留空时 MUST 回退为 `app.logo`。`GetSystemInfo` MUST 返回 `logo` 与 `logo_mark` 两个完整路径（`/static/<file>`），且该两字段 MUST 被 `frontend`、`mobile`、`miniapp` 三端 `stores/app.js` 的 `fetchSystemInfo` 解构消费。

品牌图片 MUST 不含生成平台水印等非品牌元素；`backend/static/logo-lfd-lockup.png` 与 `backend/static/logo-lfd-mark.png` 均从同一源图裁剪得到，且不得包含水印区域。

#### Scenario: 配置方形标志

- **WHEN** `app.logo: "logo-lfd-lockup.png"`、`app.logo_mark: "logo-lfd-mark.png"`
- **THEN** `GET /api/system/info` 返回 `logo=/static/logo-lfd-lockup.png`、`logo_mark=/static/logo-lfd-mark.png`，两个路径 `GET` 均返回 200 且 `Content-Type` 为 `image/*`

#### Scenario: 未配置方形标志时回退

- **WHEN** `app.logo_mark` 留空（或配置文件缺该键）
- **THEN** `GetSystemInfo` 返回的 `logo_mark` 等于 `logo`，行为与未引入该字段前一致，前端不报错

#### Scenario: 品牌图片不含水印

- **WHEN** 检查 `backend/static/logo-lfd-lockup.png` 的像素内容
- **THEN** 源图中 `x[1642,2011] y[33,141]` 的水印区域不在裁剪结果内（按主体包围盒 `y≥613` 裁剪，水印位于 `y≤141`）

### Requirement: 深色底上品牌图必须可辨认

侧边栏（`#001529`）、桌面登录页品牌区与 H5 登录页品牌区均为深色底，品牌图 MUST 置于白色圆角容器（chip）内渲染，不得直接把深藏青字标贴在深色底上。侧边栏折叠态（宽 64px）MUST 改用方形标志渲染，展开态 MUST 使用横向字标。

#### Scenario: 展开态侧边栏

- **WHEN** 侧边栏处于展开态（200px）且品牌图可加载
- **THEN** logo 区域渲染白色圆角 chip，内部为横向字标，字标高度约 30px、宽度自适应且不超出 chip

#### Scenario: 折叠态侧边栏

- **WHEN** 使用者点击顶栏折叠按钮，侧边栏收窄到 64px
- **THEN** logo 区域渲染方形标志（约 28×28），横向字标不再渲染

#### Scenario: 小尺寸方形槽位

- **WHEN** H5 首页渲染 navbar 图标（28×28）与用户头像位（60×60）
- **THEN** 两处均使用方形标志而非横向字标；头像位使用圆角方形（`radius=12`）而非正圆，避免圆形裁切标志边角
