# brand-color Specification

## Purpose

TBD - created by archiving change brand-color-single-source. Update Purpose after archive.

## Requirements

### Requirement: 品牌色的唯一来源

系统 SHALL 通过 `GET /api/system/info` 下发 `primary_color` 与 `danger_color` 两个字段，取值均为 `#RRGGBB` 形式的十六进制颜色。`primary_color` MUST 由后端从当前配置的品牌 logo 采样得出，`danger_color` MUST 为固定值 `#d64545`。

#### Scenario: 有可用 logo 时下发提取出的主色

- **WHEN** `config.yaml` 的 `app.logo` 指向 `static/` 下存在的 PNG 或 JPEG 文件，请求 `GET /api/system/info`
- **THEN** 返回体中 `primary_color` 为该图片主色的十六进制值，且满足亮度钳制（HSL 明度不超过 0.5）

#### Scenario: logo 缺失或格式不支持时回退默认主色

- **WHEN** `app.logo` 为空、文件不存在、或文件不是 PNG/JPEG（如 SVG）
- **THEN** `primary_color` 返回 `#1f6feb`，接口仍返回 200，不报错也不阻塞启动

#### Scenario: 主色提取结果被缓存

- **WHEN** 连续多次请求 `GET /api/system/info`
- **THEN** logo 只被解码一次，后续请求复用首次结果，响应中 `primary_color` 保持一致

#### Scenario: 危险色与主色相互独立

- **WHEN** 品牌主色为任意颜色（例如红色系 logo，提取出 `#c0392b`）
- **THEN** `danger_color` 仍为 `#d64545`，不随主色变化

### Requirement: 移动端主色生效

H5 端 MUST 把下发的 `primary_color` 写入 CSS 变量 `--van-primary-color`，使所有使用 `type="primary"` 的 Vant 按钮、TabBar 选中态与主色文字都跟随品牌色。

#### Scenario: 登录按钮跟随品牌色

- **WHEN** 品牌主色为深藏青，打开登录页
- **THEN** 「登录」按钮背景为深藏青，不再是 Vant 默认蓝 `#1989fa`

#### Scenario: 结算页确认收款跟随品牌色

- **WHEN** 品牌主色为深藏青，进入开单结算页
- **THEN** 「确认收款」按钮与「补齐」等 primary 按钮均为深藏青

#### Scenario: TabBar 选中态跟随品牌色

- **WHEN** 品牌主色为深藏青，在底部 TabBar 切换页签
- **THEN** 选中项文字与图标为深藏青

#### Scenario: 首页渐变使用品牌色系

- **WHEN** 打开 H5 首页
- **THEN** 顶部问候区渐变的起止色均来自品牌色（`--brand-from` / `--brand-to`），不出现写死的 `#3f9bff`

### Requirement: 危险色语义保持

H5 端 MUST 把 `danger_color` 写入 CSS 变量 `--van-danger-color`。退出登录、删除、退款等负向操作按钮 MUST 使用 `type="danger"`，其颜色 MUST 等于品牌危险色，且与主色无关。

#### Scenario: 退出登录保持红色且不使用主色

- **WHEN** 品牌主色为深藏青，在「我的」页查看「退出登录」
- **THEN** 按钮为品牌危险色 `#d64545`，与 Vant 默认红 `#ee0a24` 不同，也不是主色

#### Scenario: 主色为红时危险按钮仍可区分

- **WHEN** 品牌主色提取结果为红色系
- **THEN** 危险按钮仍为 `#d64545`，与主色按钮在视觉上保持同一色系但可区分（主色由 logo 决定，危险色恒定）

### Requirement: 不许硬编码主题色

`mobile/src` 与 `miniapp/src` 下的源码 MUST NOT 出现以字面量形式写死的主题色（`#1989fa`、`#409eff`、`#3f9bff`、`#ee0a24`），包括 CSS 回退值；主色与危险色 MUST 一律通过 CSS 变量或后端下发字段获取。

#### Scenario: 静态冒烟拦截硬编码

- **WHEN** 执行 `npm run smoke:theme`
- **THEN** 若源码中出现上述任一色值字面量，脚本以非 0 退出并指出文件与行号

#### Scenario: 清理后全站无遗留

- **WHEN** 变更完成后全量扫描 `mobile/src`
- **THEN** 只存在 CSS 变量引用与 `colorExtract` 中的默认主色常量，无其它写死的主题色

### Requirement: 小程序跟随品牌色

小程序端 MUST 消费 `system/info` 下发的 `primary_color`，并用于登录页主按钮，不得使用 uni-app / 微信原生按钮的默认色。

#### Scenario: 小程序登录按钮跟随品牌色

- **WHEN** 品牌主色为深藏青，打开小程序登录页
- **THEN** 「登录」按钮背景为深藏青

#### Scenario: 小程序无下发值时回退默认主色

- **WHEN** 接口未返回 `primary_color`（老后端或请求失败）
- **THEN** 登录按钮使用默认主色 `#1f6feb`，不出现透明或系统默认色

### Requirement: 降级不破坏既有行为

当 `system/info` 未返回 `primary_color` 时，PC 与 H5 MUST 退回现有的「前端从 logo 本地提取」逻辑，按钮不得变成无主题色。

#### Scenario: 老后端仍能取到主题色

- **WHEN** 后端为未升级版本，`system/info` 无 `primary_color` 字段
- **THEN** PC 与 H5 各自按现有 `colorExtract` 从 logo 提取主色并注入，按钮颜色与升级前一致

#### Scenario: 请求失败不影响首页可用

- **WHEN** `system/info` 请求失败
- **THEN** 页面使用默认主色 `#1f6feb` 正常渲染，不出现空白或报错弹窗
