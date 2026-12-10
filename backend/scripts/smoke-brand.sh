#!/usr/bin/env bash
# 品牌色下发冒烟（openspec/changes/brand-color-single-source 批次 1）。
#
# 链路：/api/system/info 下发 primary_color / danger_color →
#       有 logo 时是从图里采样出来的品牌色（非默认值、是合法 #rrggbb）→
#       连续两次请求同值（走缓存，不重复解码）→
#       工作目录没有 static/ 时回退默认主色 #1f6feb，接口仍 200。
#
# 每次都用全新临时库，连续执行两次都应退出码 0；任何断言失败 MUST 非 0 退出。
set -euo pipefail

for cmd in jq curl; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd" >&2
    exit 1
  fi
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/brand_smoke_XXXXXX)"
BIN_FILE="$TMP_DIR/backend"
DB_FILE="$TMP_DIR/brand.db"
SERVER_LOG="$TMP_DIR/server.log"

PORT="$((20000 + RANDOM % 20000))"
BASE_URL="http://127.0.0.1:${PORT}"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

HEX_RE='^#[0-9a-f]{6}$'

echo "==> 构建后端"
(cd "$BACKEND_DIR" && go build -o "$BIN_FILE" .)

start_server() { # start_server <workdir>
  # 用 pushd 而不是子 shell 包住后台命令：子 shell 里的 $! 会记成别的进程，
  # 导致 stop_server 杀不掉、下一个场景占用端口后静默复用上一个服务。
  local workdir="$1"
  pushd "$workdir" >/dev/null
  BASE_BACKEND_SERVER_PORT="$PORT" \
  BASE_BACKEND_DB_DSN="$DB_FILE" \
  BASE_BACKEND_GIN_MODE=release \
  "$BIN_FILE" >"$SERVER_LOG" 2>&1 &
  SERVER_PID=$!
  popd >/dev/null
  for _ in $(seq 1 40); do
    if curl -sf "$BASE_URL/api/system/info" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "❌ 服务启动超时" >&2
  cat "$SERVER_LOG" >&2
  exit 1
}

stop_server() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
    SERVER_PID=""
  fi
}

info() { curl -s "$BASE_URL/api/system/info"; }

# ---------------------------------------------------------------- 场景 1：有 logo
echo "==> [1] 有 logo：下发采样主色 + 固定危险色"
start_server "$BACKEND_DIR"

body="$(info)"
primary="$(printf '%s' "$body" | jq -r '.data.primary_color // empty')"
danger="$(printf '%s' "$body" | jq -r '.data.danger_color // empty')"

[[ "$primary" =~ $HEX_RE ]] || { echo "❌ primary_color 不是合法 #rrggbb：'${primary}'" >&2; echo "$body" >&2; exit 1; }
echo "   ✔ primary_color 合法：${primary}"

if [[ "$primary" == "#1f6feb" ]]; then
  echo "❌ 有 logo 时不应回退默认色（说明采样没跑或 static 没读到）" >&2
  exit 1
fi
echo "   ✔ 主色来自 logo 采样，不是默认值"

[[ "$danger" == "#d64545" ]] || { echo "❌ danger_color 应为 #d64545，实际 '${danger}'" >&2; exit 1; }
echo "   ✔ danger_color = #d64545"

second="$(info | jq -r '.data.primary_color')"
[[ "$second" == "$primary" ]] || { echo "❌ 两次请求主色不一致：${primary} → ${second}" >&2; exit 1; }
echo "   ✔ 连续两次请求同值（缓存命中）"

# 服务日志里不应出现解码失败提示
if grep -q "品牌色" "$SERVER_LOG" 2>/dev/null; then
  echo "❌ 采样过程报了错，请检查 static 下 logo 是否可解码：" >&2
  grep "品牌色" "$SERVER_LOG" >&2
  exit 1
fi

stop_server

# ---------------------------------------------------------------- 场景 2：无 static
echo "==> [2] 工作目录无 static/：回退默认主色，接口不报错"
start_server "$TMP_DIR"

body="$(info)"
primary="$(printf '%s' "$body" | jq -r '.data.primary_color // empty')"
[[ "$primary" == "#1f6feb" ]] || { echo "❌ 无 logo 时应回退 #1f6feb，实际 '${primary}'" >&2; echo "$body" >&2; exit 1; }
echo "   ✔ 回退默认主色 #1f6feb"

code="$(printf '%s' "$body" | jq -r '.code')"
[[ "$code" == "200" ]] || { echo "❌ system/info 应返回 code 200，实际 ${code}" >&2; exit 1; }
echo "   ✔ 接口仍返回 200"

stop_server

echo "✅ smoke-brand 全部通过"
