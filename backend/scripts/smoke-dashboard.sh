#!/usr/bin/env bash
# 仪表盘接口与权限补授冒烟（openspec/changes/dashboard-landing 批次 3）。
#
# 链路：全新临时库首启 → dashboard:view 被创建并补授给 manager/receptionist（stylist 无）
#       → admin 取 overview：200 + trend 恰好 7 个点 + 末点等于 today
#       → manager/receptionist 200、stylist 403
#       → 重启一次（权限码已存在）不再补授：手工取消 manager 的授权后重启仍为无
#
# 每次都在全新临时库上跑，连续执行两次都应退出码 0；任何断言失败 MUST 非 0 退出。
set -euo pipefail

for cmd in jq curl sqlite3; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd" >&2
    exit 1
  fi
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/dashboard_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/dashboard.db"
BIN_FILE="$TMP_DIR/backend"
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

echo "==> 构建后端"
(cd "$BACKEND_DIR" && go build -o "$BIN_FILE" .)

start_server() {
  BASE_BACKEND_SERVER_PORT="$PORT" \
  BASE_BACKEND_DB_DSN="$DB_FILE" \
  BASE_BACKEND_GIN_MODE=release \
  "$BIN_FILE" >"$SERVER_LOG" 2>&1 &
  SERVER_PID=$!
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

req() { # req <token|-> <method> <path> -> "BODY\nHTTP_CODE"
  local token="$1" method="$2" path="$3"
  local args=(-s -w $'\n%{http_code}' -X "$method" "$BASE_URL$path")
  [[ "$token" != "-" ]] && args+=(-H "Authorization: Bearer $token")
  curl "${args[@]}"
}

expect_code() { # expect_code <token> <method> <path> <expect_http> <desc> -> body
  local token="$1" method="$2" path="$3" want="$4" desc="$5"
  local out http body
  out="$(req "$token" "$method" "$path")"
  http="$(printf '%s' "$out" | tail -n1)"
  body="$(printf '%s' "$out" | sed '$d')"
  if [[ "$http" != "$want" ]]; then
    echo "❌ ${desc}：期望 HTTP ${want}，实际 ${http}" >&2
    echo "$body" >&2
    exit 1
  fi
  # 进度信息走 stderr：stdout 只留给 body，供调用方 | jq
  echo "   ✔ ${desc} → HTTP ${http}" >&2
  printf '%s' "$body"
}

login() { # login <username> <password> -> token
  curl -s -X POST "$BASE_URL/api/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$2\"}" | jq -r '.data.token // empty'
}

role_has_perm() { # role_has_perm <role_code> -> 0/1
  local n
  n="$(sqlite3 "$DB_FILE" "
    SELECT COUNT(*) FROM role_permissions rp
    JOIN roles r ON r.id = rp.role_id
    JOIN permissions p ON p.id = rp.permission_id
    WHERE r.code = '$1' AND p.code = 'dashboard:view';")"
  [[ "$n" -gt 0 ]] && echo 1 || echo 0
}

# ---------------------------------------------------------------- 首次启动：种子与补授
echo "==> [1] 全新库首启：权限种子 + 默认角色补授"
start_server

perm_rows="$(sqlite3 "$DB_FILE" "SELECT COUNT(*) FROM permissions WHERE code='dashboard:view';")"
if [[ "$perm_rows" != "1" ]]; then
  echo "❌ dashboard:view 权限种子应为 1 行，实际 ${perm_rows}" >&2
  exit 1
fi
echo "   ✔ dashboard:view 权限已创建"

for r in manager receptionist; do
  if [[ "$(role_has_perm "$r")" != "1" ]]; then
    echo "❌ 角色 ${r} 应有 dashboard:view" >&2
    exit 1
  fi
  echo "   ✔ 角色 ${r} 已获得 dashboard:view"
done
if [[ "$(role_has_perm stylist)" != "0" ]]; then
  echo "❌ 角色 stylist 不应有 dashboard:view" >&2
  exit 1
fi
echo "   ✔ 角色 stylist 未获得 dashboard:view"

# ---------------------------------------------------------------- 接口与数据范围
ADMIN_TOKEN="$(login admin admin123)"
[[ -n "$ADMIN_TOKEN" ]] || { echo "❌ admin 登录失败" >&2; exit 1; }

echo "==> [2] admin 取概览"
body="$(expect_code "$ADMIN_TOKEN" GET /api/dashboard/overview 200 "admin 取概览")"
trend_len="$(printf '%s' "$body" | jq -r '.data.trend | length')"
[[ "$trend_len" == "7" ]] || { echo "❌ trend 应为 7 个点，实际 ${trend_len}" >&2; echo "$body" >&2; exit 1; }
echo "   ✔ trend 是 7 个点"
# 末点必须与今日卡同口径（同一后端函数），空库下二者都是 0
printf '%s' "$body" | jq -e '.data.trend[-1].order_count == .data.today.order_count and .data.trend[-1].paid_cents == .data.today.paid_cents' >/dev/null \
  || { echo "❌ 趋势末点与今日卡不一致" >&2; echo "$body" >&2; exit 1; }
echo "   ✔ 趋势末点与今日卡一致"
printf '%s' "$body" | jq -e '.data.today | has("order_count") and has("paid_cents") and has("pending_count")' >/dev/null \
  || { echo "❌ 今日卡字段不全" >&2; echo "$body" >&2; exit 1; }
echo "   ✔ 今日卡字段齐全"

echo "==> [3] 岗位账号取概览（数据范围与权限）"
MANAGER_TOKEN="$(login manager 123456)"
RECEPTION_TOKEN="$(login receptionist 123456)"
STYLIST_TOKEN="$(login stylist 123456)"
[[ -n "$MANAGER_TOKEN" && -n "$RECEPTION_TOKEN" && -n "$STYLIST_TOKEN" ]] \
  || { echo "❌ 默认岗位账号登录失败" >&2; exit 1; }

expect_code "$MANAGER_TOKEN" GET /api/dashboard/overview 200 "店长取概览" >/dev/null
expect_code "$RECEPTION_TOKEN" GET /api/dashboard/overview 200 "前台取概览" >/dev/null
expect_code "$STYLIST_TOKEN" GET /api/dashboard/overview 403 "发型师取概览（无 dashboard:view）" >/dev/null

# ---------------------------------------------------------------- 二次启动：不重复补授
echo "==> [4] 手工取消店长授权后重启：不自动回补"
stop_server
sqlite3 "$DB_FILE" "
  DELETE FROM role_permissions
  WHERE permission_id = (SELECT id FROM permissions WHERE code = 'dashboard:view')
    AND role_id = (SELECT id FROM roles WHERE code = 'manager');"
start_server
if [[ "$(role_has_perm manager)" != "0" ]]; then
  echo "❌ 二次启动不应回补已被取消的授权" >&2
  exit 1
fi
echo "   ✔ 二次启动未回补（权限码已存在时跳过补授）"

MANAGER_TOKEN="$(login manager 123456)"
expect_code "$MANAGER_TOKEN" GET /api/dashboard/overview 403 "取消授权后店长取概览" >/dev/null

echo "✅ smoke-dashboard 全部通过"
