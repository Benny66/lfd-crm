# 理发店 AI 客户关系管理系统（lfd-crm）

> 面向单店理发店的**会员 / 储值 / 收银 / 理发记录 / 经营报表**一体化系统。
> 后端 Go + Gin + GORM，管理后台 Vue3 + Element Plus，店员端 Vue3 + Vant（H5），
> 基于企业管理系统多端脚手架基座（Base）扩展业务模块。

需求与验收的唯一真相： [`docs/理发店/PRD-理发店AI客户关系管理系统.md`](docs/理发店/PRD-理发店AI客户关系管理系统.md)

---

## 一、当前状态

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
| 预约、积分兑换、账户合并、短信触达、多门店 | ⏳ 未实现 |

---

## 二、功能地图

菜单分五个一级分组，与路由、权限码一一对应：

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

---

## 三、技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.25 / Gin / GORM / SQLite（WAL，开发默认）+ MySQL 双驱动 / JWT / bcrypt / excelize |
| 管理后台 | Vue3 / Vite / Element Plus / Pinia / Vue Router / axios / dayjs / echarts |
| 店员 H5 | Vue3 / Vite / Vant / Pinia / axios |
| 小程序端 | uniapp + Vue3（当前仅登录/首页骨架，业务未铺开） |
| 照片存储 | 本地磁盘 `backend/uploads/barber_haircut/<record_id>/`，HMAC 签名 URL 限时访问，预留对象存储抽象 |
| 规格与验收 | OpenSpec 变更（`openspec/`）+ `wbspec` 校验、guard 架构护栏、smoke 冒烟脚本 |

依赖清单唯一真相：[`deps.yaml`](deps.yaml)（新增依赖 MUST 登记并附理由，guard 双向校验）。

---

## 四、目录结构（业务相关）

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
│   ├── internal/storage/store.go            # 本地文件存储抽象
│   ├── utils/photo_sign.go                  # 照片签名 URL
│   ├── scripts/smoke-barber.sh              # 理发店全链路冒烟（16 段）
│   └── uploads/                             # 运行时照片目录（已 gitignore）
├── frontend/src/views/barber/
│   ├── member/  order/  stored-value/  card/  points/
│   ├── service-item/  haircut/  import/  report/  store-config/
│   └── ...
├── mobile/src/views/barber/                 # H5：Checkout/Recharge/BuyCard/HaircutRecord 等
├── docs/理发店/PRD-理发店AI客户关系管理系统.md
└── openspec/                                # 变更、规格、验收报告、归档
```

---

## 五、快速启动

### 环境要求

| 工具 | 版本 |
|---|---|
| Go | >= 1.25 |
| Node.js | >= 18 |
| npm | >= 9 |

### 1. 后端

```bash
cd backend
go mod tidy
go run main.go          # 或根目录 make dev-backend
```

默认 `http://localhost:8080`，启动自动迁移建表并初始化基础数据，默认账号 `admin / admin123`。

### 2. 管理后台

```bash
cd frontend
npm install
npm run dev             # 或根目录 make dev-frontend
```

访问 `http://localhost:5173`，dev 已把 `/api`、`/static` 代理到 8080。

### 3. 店员 H5

```bash
cd mobile
npm install
npm run dev
```

访问 `http://localhost:5174`，后端地址由 `mobile/.env` 的 `VITE_API_BASE` 决定。

### 4. 单进程部署（可选）

前端产物分别构建到 `backend/dist/`（桌面）与 `backend/dist-mobile/`（H5），后端自动托管：
桌面走 `/`，移动端走 `/m/`。

---

## 六、统一命令

```bash
make test        # 后端全部测试（含 internal/guard 架构护栏）
make lint        # go vet + 四端 ESLint（含 menu-group 菜单归组规则）
make smoke       # 基座冒烟：启动 → 登录 → 鉴权 → 数据权限收窄
make dev         # 同时启动后端 + 管理后台
make dev-backend / make dev-frontend

# 理发店业务全链路冒烟（推荐每次改业务代码都跑）
./backend/scripts/smoke-barber.sh

# 新业务模块骨架（照 _example/ 生成）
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

## 七、关键设计约束

- **会员口径**：账户层（手机号唯一，家庭共享）；成员层（实际到店的人）。储值/积分记在账户，到店行为记在成员。
- **金额单位**：数据库一律用「分」（`*_cents`）存储，前端展示换算为元。
- **退款**：整单退款按消费流水原路退回（本金回本金、赠送金回赠送金）；部分退款只允许一次，积分按比例扣回。
- **支付拆分**：储值支付落「本金行 + 赠送金行」，各方式金额合计 MUST 等于实收（冒烟有断言）。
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

## 八、工程护栏与交付流程

- **guard 护栏**（`backend/internal/guard/`，`make test` 强制）：分层不得越界、响应必须走 `utils/response`、
  受保护路由权限码必须已注册、`:view` 读路由必须同行挂 `DataScope`（或进豁免白名单）、模型必须内嵌 `BaseModel`。
- **前端护栏**（`eslint-rules/menu-group.js`）：菜单必须归入两级分组，单个分组可见叶子 ≤ 6；
  禁止裸 `import axios`、状态目录禁止 `store/` 单数。
- **交付流程**：每个需求以 `openspec/changes/<change>` 为单位，四件产物（proposal / design / specs / tasks）
  经 `wbspec validate` 校验，实现后补齐单测与冒烟、写 `verify-report.md`，再 `wbspec archive` 并入主规格。
  已归档变更见 `openspec/changes/archive/`。

---

## 九、文档导航

| 想知道什么 | 读哪里 |
|---|---|
| 业务需求、字段、验收标准 | [`docs/理发店/PRD-理发店AI客户关系管理系统.md`](docs/理发店/PRD-理发店AI客户关系管理系统.md) |
| 跨端铁律 / 依赖登记 / 验证入口 | [`AGENTS.md`](AGENTS.md) |
| 后端分层、RBAC 接线、数据库约定 | [`backend/CLAUDE.md`](backend/CLAUDE.md) |
| 前端请求封装、菜单结构、命名 | [`frontend/CLAUDE.md`](frontend/CLAUDE.md) |
| 代码导航地图、新模块命名 | [`docs/map.md`](docs/map.md) |
| 接口契约 | [`contracts/openapi.yaml`](contracts/openapi.yaml) |
| 历史变更与主规格 | `openspec/changes/`、`openspec/specs/` |

---

## License

[MIT](./LICENSE) © Benny66
