#!/usr/bin/env bash
# 视觉素材冒烟（openspec/changes/brand-visual-assets 批次 1）。
#
# 守四件事：
#   1. 6 张素材都在盘上，且体积不超 spec 门槛（超了首屏就慢）；
#   2. /api/system/info 把 login_bg / login_bg_mobile 下发成可请求的 /static/ 路径；
#   3. 两张背景图真的能 200 取到、Content-Type 是 image/*（配错文件名在这里就红）；
#   4. 工作目录没有 static/ 时两个字段回退空串，接口仍 200（前端才会回退渐变）。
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
STATIC_DIR="$BACKEND_DIR/static"

TMP_DIR="$(mktemp -d /tmp/visual_smoke_XXXXXX)"
BIN_FILE="$TMP_DIR/backend"
DB_FILE="$TMP_DIR/visual.db"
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

# ---------------------------------------------------------------- 场景 1：素材门槛
echo "==> [1] 素材齐备且未超体积门槛"
check_asset() { # check_asset <文件名> <上限KB>
  local name="$1" max_kb="$2" path="$STATIC_DIR/$1"
  if [[ ! -f "$path" ]]; then
    echo "❌ 缺素材：static/${name}" >&2
    exit 1
  fi
  local kb=$(( ($(wc -c <"$path") + 1023) / 1024 ))
  if (( kb > max_kb )); then
    echo "❌ static/${name} 体积 ${kb}KB 超过门槛 ${max_kb}KB，请重新压缩" >&2
    exit 1
  fi
  echo "   ✔ ${name} ${kb}KB ≤ ${max_kb}KB"
}

check_asset "login-bg-desktop.jpg" 300
check_asset "login-bg-mobile.jpg" 200
check_asset "empty-appointment.png" 100
check_asset "empty-member.png" 100
check_asset "empty-ledger.png" 100
check_asset "empty-forbidden.png" 100

# ---------------------------------------------------------------- 场景 2：正常下发
echo "==> [2] 有素材：下发 /static/ 路径且资源可取"
(cd "$BACKEND_DIR" && go build -o "$BIN_FILE" .)

start_server() { # start_server <workdir>
  # 用 pushd 而不是子 shell 包住后台命令：子 shell 里的 $! 会记成别的进程，
  # 导致 stop_server 杀不掉、下一个场景静默复用上一个服务。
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

start_server "$BACKEND_DIR"

body="$(info)"
code="$(printf '%s' "$body" | jq -r '.code')"
[[ "$code" == "200" ]] || { echo "❌ system/info 应返回 code 200，实际 ${code}" >&2; exit 1; }
echo "   ✔ system/info 返回 200"

desktop="$(printf '%s' "$body" | jq -r '.data.login_bg // empty')"
mobile="$(printf '%s' "$body" | jq -r '.data.login_bg_mobile // empty')"
[[ "$desktop" == "/static/login-bg-desktop.jpg" ]] || {
  echo "❌ login_bg 应为 /static/login-bg-desktop.jpg，实际 '${desktop}'" >&2
  exit 1
}
[[ "$mobile" == "/static/login-bg-mobile.jpg" ]] || {
  echo "❌ login_bg_mobile 应为 /static/login-bg-mobile.jpg，实际 '${mobile}'" >&2
  exit 1
}
echo "   ✔ 两字段下发到 /static/ 独立路径（移动端不再回退桌面图）"

for url in "$desktop" "$mobile"; do
  read -r http_code content_type <<<"$(curl -s -o /dev/null -w '%{http_code} %{content_type}' "$BASE_URL$url")"
  [[ "$http_code" == "200" ]] || { echo "❌ ${url} 返回 ${http_code}" >&2; exit 1; }
  [[ "$content_type" == image/* ]] || { echo "❌ ${url} Content-Type 不是图片：${content_type}" >&2; exit 1; }
  echo "   ✔ ${url} 200 ${content_type}"
done

stop_server

# ---------------------------------------------------------------- 场景 3：无 static
echo "==> [3] 工作目录无 static/：两字段回退空串，接口不报错"
start_server "$TMP_DIR"

body="$(info)"
code="$(printf '%s' "$body" | jq -r '.code')"
[[ "$code" == "200" ]] || { echo "❌ 无素材时 system/info 应仍返回 200，实际 ${code}" >&2; exit 1; }
desktop="$(printf '%s' "$body" | jq -r '.data.login_bg // empty')"
mobile="$(printf '%s' "$body" | jq -r '.data.login_bg_mobile // empty')"
[[ -z "$desktop" && -z "$mobile" ]] || {
  echo "❌ 未配置时应下发空串（前端据此回退渐变），实际 '${desktop}' / '${mobile}'" >&2
  exit 1
}
echo "   ✔ 两字段为空串，前端会回退品牌色渐变"
echo "   ✔ 接口仍返回 200"

stop_server

echo "✅ smoke-visual 全部通过"
