# 变更状态

mode: standard
档位: L（跨端 + 新增标签数据源/字典 + 前端五类下拉 + 跳转新增页）
形态: PC 管理端（frontend/）客户详情「偏好与禁忌」+ 系统默认标签与自定义标签维护
技术栈: Vue 3 + Element Plus、Go 1.25 + Gin + GORM + 既有 dict 字典能力？待探路确认
验收方式: make test（含 guard）+ make lint + frontend npm run build；默认标签可见、自定义新增、跳转链接可用需浏览器 + 接口实测
更新: 2026-12-07
