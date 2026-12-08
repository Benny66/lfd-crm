# 变更状态

mode: standard
档位: M（7 需求 / 21 场景 / 12 任务 / 8 批）
形态: PC 管理端 + 后端；单模块新增能力，无数据结构迁移
技术栈: Go 1.25 + Gin + GORM + excelize/v2；Vue3 + Element Plus + Vite
验收方式: make test（含 guard）+ make smoke + make lint + frontend npm run build + 冒烟脚本 smoke-service-item-batch.sh + 浏览器人工确认 3 项
更新: 2026-12-08
