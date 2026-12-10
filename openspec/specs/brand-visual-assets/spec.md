# brand-visual-assets Specification

## Purpose

TBD - created by archiving change brand-visual-assets. Update Purpose after archive.

## Requirements

### Requirement: 登录背景图的素材约束

系统 SHALL 从 `backend/static/` 读取 `app.login_bg` 与 `app.login_bg_mobile` 指定的图片，并通过 `GET /api/system/info` 的 `login_bg` / `login_bg_mobile` 字段下发给前端。桌面图 MUST 为 1:1、短边不小于 1000 像素、体积不超过 300KB；移动图 MUST 为 1:2 竖幅、短边不小于 750 像素、体积不超过 200KB，且必须是深色调、上部留出可叠加白色文字的暗区。

#### Scenario: 配了桌面背景图

- **WHEN** `app.login_bg` 指向 `backend/static/` 下存在的文件
- **THEN** `system/info` 返回 `/static/<文件名>`，PC 登录页左栏渲染该图并在图上覆盖压暗遮罩，品牌名与副标题以白字可读

#### Scenario: 只配了桌面图

- **WHEN** `app.login_bg_mobile` 为空、`app.login_bg` 有值
- **THEN** H5 登录页回退使用桌面图，不出现白底或撕裂

#### Scenario: 两个字段都为空

- **WHEN** 两个字段均为空
- **THEN** 两端登录页回退到品牌色渐变，页面不报错、不留白块

#### Scenario: 配了不存在的文件

- **WHEN** 字段填写了 `backend/static/` 下不存在的文件名
- **THEN** 前端 `bgLoaded` 保持 false，静默回退渐变，不出现破图图标

### Requirement: 空状态插画的统一封装与渲染

H5 与 PC 的空列表状态 SHALL 使用同一套 4 张单色线性插画（空预约/订单、空客户、空流水、无权限），通过统一组件渲染，不得在各页面重复写图片路径。插画 MUST 为透明底 PNG、单色 `#1a2b45` 线条、480×480，单张不超过 100KB。

#### Scenario: 列表为空

- **WHEN** H5 的余额流水、订单、理发记录、积分流水、上架项目列表为空
- **THEN** 展示对应主题插画与该场景的说明文案，不出现 Vant 默认灰色插画

#### Scenario: PC 表格无数据

- **WHEN** PC 客户档案或订单列表查询结果为空
- **THEN** 表格区展示插画与一行引导文案（如「换个条件试试」），而不是裸「暂无数据」

#### Scenario: 无权限或资源不存在

- **WHEN** 用户访问无权限页面或订单详情指向已删除订单
- **THEN** 展示「无权限」插画与返回入口

### Requirement: 素材替换不依赖前端构建

所有视觉素材 MUST 由后端 `/static/` 托管，替换图片或修改 `config.yaml` 后 SHALL 仅需重启后端即可生效，不得要求重新构建 PC 或 H5 前端。

#### Scenario: 门店自行换登录背景

- **WHEN** 门店把新图放进 `backend/static/` 并改 `config.yaml` 后重启后端
- **THEN** 刷新登录页即看到新背景，无需执行任何前端构建命令
