# 变更状态

mode: standard
档位: M（PC 客户详情 + 后端上传接口，单模块；若发现需改通用上传基座则升 L）
形态: PC 管理端（frontend/）客户详情头像上传/更换 + Go 后端接口
技术栈: Vue 3 + Element Plus（el-upload）、Go 1.25 + Gin + GORM、现有 /static 文件存储
验收方式: make test（含 guard）+ make lint + frontend npm run build；上传/更换/已有头像回显需浏览器 + 接口实测；头像存储目录与旧数据的兼容性需核对
更新: 2026-12-07
