# 变更状态

mode: standard
档位: L（跨模块：订单 / 理发记录 / 积分三处数据联动，含数据一致性与补偿）
形态: PC 管理端「一次消费」录入 + Go 后端事务联动生成三类记录
技术栈: Vue 3 + Element Plus、Go 1.25 + Gin + GORM（事务）、既有 orders / haircuts / points 模块
验收方式: make test（含 guard）+ make lint + frontend npm run build；三类记录在同一次保存后均可查、数量/积分口径一致需接口实测 + 浏览器验证
更新: 2026-12-07
