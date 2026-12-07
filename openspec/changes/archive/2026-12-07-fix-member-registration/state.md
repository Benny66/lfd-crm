# 变更状态

mode: standard
档位: M（跨端但只涉及「新客登记/账户-成员」单一模块，按低档先试；规格写不下再升 L）
形态: 移动端 H5（Vant）+ Go 后端接口
技术栈: Go 1.25 + Gin + GORM + SQLite/MySQL；Vue 3 + Vite + Vant 4
验收方式: make test（含 internal/guard 护栏）+ make lint + backend go build + mobile npm run build；交互层人工确认（H5 真机/浏览器）；可自动化部分落冒烟脚本
更新: 2026-12-07
