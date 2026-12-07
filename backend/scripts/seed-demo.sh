#!/usr/bin/env bash
# 为「统计报表」生成示例数据。
#
# 用法：
#   ./scripts/seed-demo.sh            # 生成；已有示例数据则提示并退出
#   ./scripts/seed-demo.sh -force     # 清掉旧示例数据后重建
#   ./scripts/seed-demo.sh -reset     # 只清理示例数据
#
# 也可以从仓库根目录：make seed-demo
set -euo pipefail

BACKEND_DIR="$(cd "$(dirname "$0")/.." && pwd)"

if ! command -v go >/dev/null 2>&1; then
    echo "未找到 go 命令。请先安装 Go 1.25+，或把 Go 加入 PATH 后重试。"
    echo "提示：本机可通过 export PATH=\"\$HOME/.goenv/versions/1.26.2/bin:\$PATH\" 载入。"
    exit 1
fi

cd "$BACKEND_DIR"
# 关闭 SQL 日志：迁移与权限同步会刷几百行，结论反而看不见。
export BASE_BACKEND_DB_LOG=silent
exec go run ./cmd/seed-demo "$@"
