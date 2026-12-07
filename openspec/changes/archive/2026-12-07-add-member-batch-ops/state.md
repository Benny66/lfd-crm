# 变更状态

mode: standard
档位: L（跨端 + 新增批量接口 + Excel 文件读写，含批量写库这类不可逆操作）
形态: PC 管理端「客户档案/客户列表」+ Go 后端导入导出接口（excelize）
技术栈: Go 1.25 + Gin + GORM + excelize v2；Vue 3 + Vite + Element Plus（frontend/）
验收方式: make test（含 internal/guard 护栏）+ make lint + frontend npm run build + 导入导出接口测试；文件上传下载交互层人工确认
更新: 2026-12-07
