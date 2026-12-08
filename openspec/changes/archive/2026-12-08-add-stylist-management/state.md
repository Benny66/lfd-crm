# 变更状态

mode: standard
档位: L（7 需求 / 30 场景 / 14 任务 / 6 批）
形态: PC 管理端 + 后端；跨模型、历史数据迁移与数据范围改造
技术栈: Go 1.25 + Gin + GORM + SQLite(测试)/MySQL(生产)；Vue3 + Element Plus + Vite
验收方式: make test（含 guard）+ make smoke + make lint + frontend npm run build + 冒烟脚本 smoke-staff-management.sh + 浏览器人工确认 3 项
更新: 2026-12-08
