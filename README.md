<p align="center">
  <img src="backend/static/logo-lfd-lockup.png" alt="LFD CRM" width="320">
</p>

<h3 align="center">理发店 AI 会员管理系统</h3>

<p align="center">
  <b>把熟客留在店里</b><br>
  会员档案 · 家庭账户 · 储值次卡 · 开单收银 · 理发记录 · 经营报表 · 到店预测
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white">
  <img alt="Gin" src="https://img.shields.io/badge/Gin-1.9-008ECF">
  <img alt="Vue" src="https://img.shields.io/badge/Vue-3-42B883?logo=vue.js&logoColor=white">
  <img alt="Element Plus" src="https://img.shields.io/badge/Element%20Plus-2-409EFF">
  <img alt="Vant" src="https://img.shields.io/badge/Vant-4-1989FA">
  <img alt="SQLite / MySQL" src="https://img.shields.io/badge/DB-SQLite%20%7C%20MySQL-003B57">
  <img alt="License" src="https://img.shields.io/badge/License-MIT-green">
  <img alt="Deploy" src="https://img.shields.io/badge/部署-单店%20%C2%B7%20本地数据-orange">
</p>

<p align="center">
  <img src="docs/images/产品海报.png" alt="LFD CRM 产品海报" width="380">
</p>

---

## 这是什么

一套面向**单店理发店**的一体化门店系统：一台电脑装好就能用，数据全部留在本地。

覆盖从「客人进门」到「月底看报表」的完整闭环——登记建档、家庭共享账户、储值充值、买卡扣次、开单收款（多方式组合支付）、退款回滚、理发记录与照片、存量数据导入、五张经营报表与下次到店预测。

- **管理后台**：Vue 3 + Element Plus，店主/店长在 PC 上做经营
- **店员端 H5**：Vue 3 + Vant，前台与发型师用手机开单、查档、充值、拍记录
- **后端**：Go + Gin + GORM，单体服务同时托管两个前端，无需 Node/Go 运行时即可部署

需求与验收的唯一真相：[`docs/理发店/PRD-理发店AI客户关系管理系统.md`](docs/理发店/PRD-理发店AI客户关系管理系统.md)

---

## 界面

### 管理后台

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/images/PC-登录页.png" alt="登录页" width="100%"><br>
      <sub>登录 · 品牌可配置</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/images/PC-统计报表.png" alt="统计报表" width="100%"><br>
      <sub>统计报表 · 五张表 + 对比上期</sub>
    </td>
  </tr>
</table>

### 店员端 H5（`/m/`）

<table>
  <tr>
    <td align="center" width="25%">
      <img src="docs/images/H5-首页.png" alt="工作台" width="100%"><br>
      <sub>今日工作台</sub>
    </td>
    <td align="center" width="25%">
      <img src="docs/images/H5-成员查档.png" alt="成员查档" width="100%"><br>
      <sub>成员查档</sub>
    </td>
    <td align="center" width="25%">
      <img src="docs/images/H5-开单结算.png" alt="开单结算" width="100%"><br>
      <sub>开单结算</sub>
    </td>
    <td align="center" width="25%">
      <img src="docs/images/H5-订单.png" alt="订单" width="100%"><br>
      <sub>今日订单</sub>
    </td>
  </tr>
</table>

---

## 功能地图

菜单按五个一级分组组织，与路由、权限码一一对应。

### 客户
- **客户档案**：手机号唯一账户 + 家庭成员；关系、来源渠道、生日、禁忌/偏好标签
- 成员详情：余额与积分流水、订单记录、理发记录时间轴、同账户成员切换
- 信息与照片使用同意留痕（`consent_type`）

### 交易
- **订单**：开单结算、组合支付（现金 / 微信 / 支付宝 / 储值本金 / 赠送金 / 次卡）、发型师必填
- 订单筛选（手机号后四位、状态、支付方式、发型师、实收区间）、订单导出（密码二次校验）
- 整单退款、部分退款（按明细行或按金额，积分与储值按比例回滚）
- **储值**：充值记录、充值退款（只退本金，赠送金保留）
- **次卡**：购卡、扣次、退次
- **积分**：积分流水、手工调整与核对

### 服务
- **理发记录**：服务日期、发型师、项目多选、发型标签、染膏配方、耗时、满意度、反馈
- 照片：单记录最多 9 张、六种角度、封面设置、软删 + 回收站（30 天后物理清理）
- **服务项目**：名称、分类（剪发 / 烫染 / 护理）、价格、时长、上下架

### 数据
- **存量导入**：模板下载 → 上传预览 → 确认导入 → 回滚
- **统计报表**：客户统计、店铺统计、新用户统计、客户流失统计、预测下次到店
  - 统一时间区间（今日 / 本周 / 本月 / 上月 / 自定义）+ 对比上期
  - 每个指标带口径说明；无数据源的指标返回「暂不可用」而不是 0
  - 预测引擎按 PRD 3.9.1：`w=min(n-1,5)/5` 融合个人间隔与项目基准间隔（剪发 45 / 烫染 90 / 护理 60）

### 设置
- **门店配置**：储值扣减顺序、积分规则、业务开关
- 用户 / 角色 / 权限 / 字典 / 日志（基座五件套）

### 店员 H5（`/m/`）
移动端完成：客户检索与登记、充值、购卡、开单结算、余额流水、理发记录拍照上传。
底部五格导航（首页 / 客户 / 开单 / 订单 / 我的），中间凸起「开单」；开单链路用 replace 压栈，结算后直达客户详情，返回一步回到首页。

---

## 当前状态

| 能力域 | 状态 |
|---|---|
| 客户档案 / 家庭账户 / 成员偏好 | ✅ 已上线 |
| 储值充值、余额流水、充值退款 | ✅ 已上线 |
| 开单结算（现金 / 储值 / 次卡组合支付） | ✅ 已上线 |
| 积分发放、流水、一致性校验 | ✅ 已上线 |
| 订单整单退款 / 部分退款（按比例回滚） | ✅ 已上线 |
| 存量储值导入（预览 / 确认 / 回滚） | ✅ 已上线 |
| 理发记录 + 多角度照片（同意门禁 / 回收站） | ✅ 已上线 |
| 统计报表五张表 + 下次到店预测（规则版 V1） | ✅ 已上线 |
| 菜单按功能模块分组（客户 / 交易 / 服务 / 数据 / 设置） | ✅ 已上线 |
| 店员端 H5 工作台 + 底部导航 | ✅ 已上线 |
| 操作指引（分步引导，按角色权限过滤） | ✅ 已上线 |
| 预约、积分兑换、账户合并、短信触达、多门店 | ⏳ 未实现 |

---

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.25 / Gin 1.9 / GORM / SQLite（WAL，开发默认）+ MySQL 双驱动 / JWT / bcrypt / excelize |
| 管理后台 | Vue 3 / Vite / Element Plus / Pinia / Vue Router / axios / dayjs / echarts |
| 店员 H5 | Vue 3 / Vite / Vant / Pinia / axios |
| 小程序端 | uniapp + Vue 3（当前仅登录/首页骨架，业务未铺开） |
| 照片存储 | 本地磁盘 `backend/uploads/barber_haircut/<record_id>/`，HMAC 签名 URL 限时访问，预留对象存储抽象 |
| 规格与验收 | OpenSpec 变更（`openspec/`）+ `wbspec` 校验、guard 架构护栏、smoke 冒烟脚本 |

依赖清单唯一真相：[`deps.yaml`](deps.yaml)（新增依赖 MUST 登记并附理由，guard 双向校验）。

---

## 快速启动

### 环境要求

| 工具 | 版本 |
|---|---|
| Go | >= 1.25 |
| Node.js | >= 18 |
| npm | >= 9 |

### 一键起后端 + 管理后台

```bash
make dev
```

### 或分别启动

```bash
# 后端：http://localhost:8080，自动迁移建表并初始化基础数据
cd backend && go mod tidy && go run main.go

# 管理后台：http://localhost:5173，/api 与 /static 已代理到 8080
cd frontend && npm install && npm run dev

# 店员 H5：http://localhost:5174，后端地址由 mobile/.env 的 VITE_API_BASE 决定
cd mobile && npm install && npm run dev
```

默认账号 `admin / admin123`（超管）。内置三个岗位账号，密码同为 `123456`：

| 账号 | 角色 | 权限数 | 登录后落地 |
|---|---|---|---|
| `manager` | 店长 | 39 | 统计报表 |
| `receptionist` | 前台 | 20 | 客户档案 |
| `stylist` | 发型师 | 6 | 客户档案 |

### 单进程部署

```bash
make package                    # 当前平台
make package TARGET=--linux     # Linux amd64
make package TARGET=--windows   # Windows amd64
```

产物在 `deploy/` 与 `lfd-crm-deploy-*.tar.gz|zip`：后端二进制 + 两个前端产物 + 配置 + 启动脚本，目标机无需 Go / Node。
桌面走 `/`，移动端走 `/m/`。

---

## 统一命令

```bash
make test        # 后端全部测试（含 internal/guard 架构护栏）
make lint        # go vet + 四端 ESLint（含 menu-group 菜单归组规则）
make smoke       # 基座冒烟：启动 → 登录 → 鉴权 → 数据权限收窄
make dev         # 同时启动后端 + 管理后台
make dev-backend / make dev-frontend

# 理发店业务全链路冒烟（推荐每次改业务代码都跑）
./backend/scripts/smoke-barber.sh

# 新增业务模块骨架（照 _example/ 生成）
make gen name=<模块> [group=<分组>]

# 生成示例数据，让五张统计报表打开就有内容（幂等）
make seed-demo
make seed-demo ARGS=-force   # 删掉旧示例数据后重建
make seed-demo ARGS=-reset   # 只清理，不生成
```

`seed-demo` 造的是「能被报表算出来」的数据：20 位成员按行为分层（活跃 10 / 沉睡 3 / 流失 2 /
新客 5，其中 3 位本月首访），15 个会员账户带储值余额，14 个服务项目按剪 / 烫染 / 护理分类，
3 个示例发型师（`demo_stylist_alan` / `demo_stylist_mia` / `demo_stylist_kevin`，密码 `admin123`），
以及 117 单跨 10 个月的历史订单。三条不变式保证数字自洽：支付拆分合计 = 实收、账户余额 = 流水累计、
成员消费统计 = 订单汇总。示例数据以手机号 `138000060xx` 与备注 `seed-demo` 标记，可整体清理。

`smoke-barber.sh` 覆盖 16 段：服务项目 → 新客登记 → 充值 → 组合支付开单 → 余额/积分校验 →
购卡与扣次 → 整单退款 → 存量导入与回滚 → 发型师必填与部分退款 → 充值退款 → 订单导出 →
理发记录（同意门禁 / 签名读取 / 9 张上限 / 回收站）→ 五张报表口径。

---

## 目录结构（业务相关）

```
lfd-crm/
├── backend/
│   ├── models/
│   │   ├── barber_account.go        # 账户 / 成员 / 偏好 / 同意留痕
│   │   ├── barber_order.go          # 订单 / 明细 / 支付拆分 / 退款
│   │   ├── barber_asset.go          # 储值流水 / 积分流水 / 次卡 / 充值
│   │   ├── barber_haircut.go        # 理发记录 / 照片 / 角度与照片约束
│   │   └── barber_catalog.go        # 服务项目 / 门店配置 / 积分规则
│   ├── services/
│   │   ├── barber_account_service.go
│   │   ├── barber_order_service.go          # 开单 / 退款 / 部分退款
│   │   ├── barber_recharge_service.go
│   │   ├── barber_haircut_service.go        # 记录 CRUD / 回收站 / 审计
│   │   ├── barber_haircut_photo_service.go  # 上传 / 封面 / 清理 / 同意门禁
│   │   ├── barber_predict_service.go        # 下次到店预测 V1 规则引擎
│   │   └── barber_report_service.go         # 报表聚合 / 区间 / 60s 缓存
│   ├── controllers/barber_*.go
│   ├── internal/guard/                      # 架构护栏（编译成会红的测试）
│   ├── internal/storage/store.go            # 本地文件存储抽象
│   ├── utils/photo_sign.go                  # 照片签名 URL
│   ├── utils/barber_serial.go               # 单据号格式与当日区间
│   ├── scripts/smoke-barber.sh              # 理发店全链路冒烟（16 段）
│   └── uploads/                             # 运行时照片目录（已 gitignore）
├── frontend/src/
│   ├── components/GuideTour.vue             # 分步操作指引引擎
│   ├── guide/                               # 指引内容表 / 记忆 / 图标
│   └── views/barber/                        # member / order / stored-value / card / points
│                                            # service-item / haircut / import / report / store-config
├── mobile/src/views/barber/                 # H5：Checkout / Recharge / BuyCard / HaircutRecord 等
├── miniapp/                                 # uniapp 小程序端（骨架）
├── docs/
│   ├── 理发店/PRD-理发店AI客户关系管理系统.md
│   └── images/                              # README 与文档截图
├── scripts/package.sh                       # 三平台打包
└── openspec/                                # 变更、规格、验收报告、归档
```

---

## 关键设计约束

- **会员口径**：账户层（手机号唯一，家庭共享）；成员层（实际到店的人）。储值/积分记在账户，到店行为记在成员。
- **金额单位**：数据库一律用「分」（`*_cents`）存储，前端展示换算为元。
- **退款**：整单退款按消费流水原路退回（本金回本金、赠送金回赠送金）；部分退款只允许一次，积分按比例扣回。
- **支付拆分**：储值支付落「本金行 + 赠送金行」，各方式金额合计 MUST 等于实收（冒烟有断言）。
- **次卡**：按项目整行核销，扣减次数 MUST 等于明细数量；支付行金额取明细小计，前后端口径同源。
- **照片**：需 `consent_type=4` 同意留痕才能上传；`<img>` 无法带请求头，读取走 HMAC 签名 URL（30 分钟有效）。
- **数据范围**：订单/储值/流水按 `stylist_id` 收窄；报表为全店聚合，仅 `reports:view`（店主/店长）可见，并在 guard 白名单登记豁免理由。
- **单店模型**：无 `store_id` 隔离与门店切换。
- **不产生资金流**：所有支付由店员手工登记，系统只记账、不对接支付通道。

主要权限码：

```
accounts:*  members:*  members:phone:view
orders:view|create|refund|export
recharges:view|create|refund|adjust
balance_ledgers:view|export   points_ledgers:view|adjust|verify
cards:view|create   stylists:view
import_batches:view|create|confirm|rollback
service_items:view|create|edit|delete
store_config:view|edit
haircut_records:view|create|update|delete
reports:view
```

---

## 工程护栏与交付流程

- **guard 护栏**（`backend/internal/guard/`，`make test` 强制）：分层不得越界、响应必须走 `utils/response`、
  受保护路由权限码必须已注册、`:view` 读路由必须同行挂 `DataScope`（或进豁免白名单）、模型必须内嵌 `BaseModel`。
- **前端护栏**（`eslint-rules/menu-group.js`）：菜单必须归入两级分组，单个分组可见叶子 ≤ 6；
  禁止裸 `import axios`、状态目录禁止 `store/` 单数。
- **交付流程**：每个需求以 `openspec/changes/<change>` 为单位，四件产物（proposal / design / specs / tasks）
  经 `wbspec validate` 校验，实现后补齐单测与冒烟、写 `verify-report.md`，再 `wbspec archive` 并入主规格。
  已归档变更见 `openspec/changes/archive/`。

---

## 文档导航

| 想知道什么 | 读哪里 |
|---|---|
| 业务需求、字段、验收标准 | [`docs/理发店/PRD-理发店AI客户关系管理系统.md`](docs/理发店/PRD-理发店AI客户关系管理系统.md) |
| 跨端铁律 / 依赖登记 / 验证入口 | [`AGENTS.md`](AGENTS.md) |
| 后端分层、RBAC 接线、数据库约定 | [`backend/CLAUDE.md`](backend/CLAUDE.md) |
| 前端请求封装、菜单结构、命名 | [`frontend/CLAUDE.md`](frontend/CLAUDE.md) |
| 代码导航地图、新模块命名 | [`docs/map.md`](docs/map.md) |
| 接口契约 | [`contracts/openapi.yaml`](contracts/openapi.yaml) |
| 基座可抽取能力（引导 / 列表 / 共享工具） | [`docs/基座可抽取能力-功能描述.md`](docs/基座可抽取能力-功能描述.md) |
| 历史变更与主规格 | `openspec/changes/`、`openspec/specs/` |

---

## License

[MIT](./LICENSE) © Benny66
