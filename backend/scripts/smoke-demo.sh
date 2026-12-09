#!/usr/bin/env bash
# 演示环境限制冒烟（openspec/changes/demo-mode-guard 批次 4）。
#
# 链路：开启 demo → system/info 下发 → admin 自愈登录 → 六类破坏性操作被 400 拦下
#       → 开单前的业务写入（建账户、建会员）与列表查询放行 → admin 改密被 service 拦
#       → 直接把库里 admin 密码改坏 → 重启后按配置密码自愈可登录 → 关闭 demo 后限制解除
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

TMP_DIR="$(mktemp -d /tmp/demo_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/demo.db"
BIN_FILE="$TMP_DIR/backend"
SERVER_LOG="$TMP_DIR/server.log"
ADMIN_PWD="demo-pass-1234"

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

start_server() { # start_server <demo:1|0>
  local demo="$1"
  BASE_BACKEND_SERVER_PORT="$PORT" \
  BASE_BACKEND_DB_DSN="$DB_FILE" \
  BASE_BACKEND_GIN_MODE=release \
  BASE_BACKEND_DEMO_ENABLED="$demo" \
  BASE_BACKEND_DEMO_ADMIN_PASSWORD="$ADMIN_PWD" \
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

req() { # req <token|-> <method> <path> [body] -> "HTTP_CODE\nBODY"
  local token="$1" method="$2" path="$3" body="${4:-}"
  local args=(-s -w $'\n%{http_code}' -X "$method" "$BASE_URL$path")
  [[ "$token" != "-" ]] && args+=(-H "Authorization: Bearer $token")
  if [[ -n "$body" ]]; then
    args+=(-H 'Content-Type: application/json' -d "$body")
  fi
  curl "${args[@]}"
}

expect_demo_block() { # expect_demo_block <token> <method> <path> [body] <desc>
  local out http body code
  out="$(req "$@")"
  http="$(printf '%s' "$out" | tail -n1)"
  body="$(printf '%s' "$out" | sed '$d')"
  code="$(printf '%s' "$body" | jq -r '.code // "none"')"
  local desc="${!#}"
  if [[ "$http" != "400" || "$code" != "40301" ]]; then
    echo "❌ ${desc}：期望 HTTP 400 + code 40301，实际 HTTP ${http} code ${code}" >&2
    echo "$body" >&2
    exit 1
  fi
  echo "   ✔ ${desc} 被拦下"
}

expect_ok() { # expect_ok <token> <method> <path> [body] <desc>
  local out http body code
  out="$(req "$@")"
  http="$(printf '%s' "$out" | tail -n1)"
  body="$(printf '%s' "$out" | sed '$d')"
  code="$(printf '%s' "$body" | jq -r '.code // "none"')"
  local desc="${!#}"
  if [[ "$http" != "200" || "$code" != "200" ]]; then
    echo "❌ ${desc}：期望 HTTP 200 + code 200，实际 HTTP ${http} code ${code}" >&2
    echo "$body" >&2
    exit 1
  fi
  echo "   ✔ ${desc} 放行"
}

login() { # login <username> <password> -> token（失败返回空）
  req - POST /api/auth/login "{\"username\":\"$1\",\"password\":\"$2\"}" \
    | sed '$d' | jq -r '.data.token // empty'
}

# ---------------------------------------------------------------- 演示模式开启
echo "==> [1] 开启演示模式启动"
start_server 1

info="$(req - GET /api/system/info | sed '$d')"
if [[ "$(printf '%s' "$info" | jq -r '.data.demo_mode')" != "true" ]]; then
  echo "❌ system/info 未下发 demo_mode=true" >&2
  echo "$info" >&2
  exit 1
fi
echo "   ✔ system/info 下发 demo_mode=true"

TOKEN="$(login admin "$ADMIN_PWD")"
if [[ -z "$TOKEN" ]]; then
  echo "❌ 自愈后的 admin 无法用配置密码登录" >&2
  tail -20 "$SERVER_LOG" >&2
  exit 1
fi
echo "   ✔ admin 按 demo.admin_password 自愈后登录成功"

echo "==> [2] 破坏性操作必须被拦"
expect_demo_block "$TOKEN" DELETE /api/users/1 "" "删除用户"
expect_demo_block "$TOKEN" GET /api/orders/export "" "订单全量导出"
expect_demo_block "$TOKEN" GET /api/member_batch/export "" "成员全量导出"
expect_demo_block "$TOKEN" POST /api/orders/1/refund '{"reason":"smoke"}' "订单退款"
expect_demo_block "$TOKEN" POST /api/recharges/1/refund '{"reason":"smoke"}' "充值退款"
expect_demo_block "$TOKEN" POST /api/service_item_batch/imports/1/confirm '{}' "导入确认"
expect_demo_block "$TOKEN" POST /api/import_batches/upload "" "存量导入上传"
expect_demo_block "$TOKEN" PUT /api/member_batch/batch-edit '{"ids":[],"fields":{}}' "会员批量编辑"
expect_demo_block "$TOKEN" POST /api/users '{"username":"x","password":"x1234567","real_name":"x"}' "新增用户"
expect_demo_block "$TOKEN" PUT /api/users/1/password '{"password":"x1234567"}' "重置密码"
expect_demo_block "$TOKEN" POST /api/roles '{"name":"x","code":"x"}' "新增角色"

echo "==> [3] 业务写入与读取必须放行"
expect_ok "$TOKEN" GET /api/users "" "用户列表"
expect_ok "$TOKEN" GET /api/orders "" "订单列表"

acct="$(req "$TOKEN" POST /api/accounts '{"phone":"13900001234","member_name":"演示顾客","relation":1}' | sed '$d')"
ACCT_ID="$(printf '%s' "$acct" | jq -r '.data.account_id // .data.account.id // .data.id // empty')"
if [[ -z "$ACCT_ID" ]]; then
  echo "❌ 建账户失败（演示环境应允许业务写入）" >&2
  echo "$acct" >&2
  exit 1
fi
echo "   ✔ 建账户放行（id=${ACCT_ID}）"

expect_ok "$TOKEN" POST /api/members "{\"account_id\":${ACCT_ID},\"name\":\"演示顾客女儿\",\"relation\":2}" "新建会员"

# admin 自助改密：路由放行，service 必须拦
out="$(req "$TOKEN" PUT /api/auth/password "{\"old_password\":\"${ADMIN_PWD}\",\"new_password\":\"hacked-1234\"}")"
body="$(printf '%s' "$out" | sed '$d')"
if ! printf '%s' "$body" | jq -r '.message' | grep -q '演示环境已锁定'; then
  echo "❌ admin 改密未被 service 守卫拦下" >&2
  echo "$body" >&2
  exit 1
fi
echo "   ✔ admin 改密被 service 守卫拒绝"

# ---------------------------------------------------------------- 自愈：库里改坏密码
echo "==> [4] 直接改库里 admin 密码后重启，验证自愈"
stop_server
sqlite3 "$DB_FILE" "UPDATE users SET password='broken', status=0, is_admin=0 WHERE username='admin';"

start_server 1
TOKEN="$(login admin "$ADMIN_PWD")"
if [[ -z "$TOKEN" ]]; then
  echo "❌ 重启后 admin 未自愈，仍无法登录" >&2
  tail -20 "$SERVER_LOG" >&2
  exit 1
fi
echo "   ✔ 重启后按配置密码自愈，admin 可登录"

# ---------------------------------------------------------------- 关闭演示
echo "==> [5] 关闭演示模式后限制解除"
stop_server
start_server 0

info="$(req - GET /api/system/info | sed '$d')"
if [[ "$(printf '%s' "$info" | jq -r '.data.demo_mode')" != "false" ]]; then
  echo "❌ 关闭后 system/info 仍报 demo_mode=true" >&2
  exit 1
fi
echo "   ✔ demo_mode=false"

TOKEN="$(login admin "$ADMIN_PWD")"
[[ -z "$TOKEN" ]] && { echo "❌ 关闭演示后无法登录" >&2; exit 1; }

# 同一批接口不再返回演示拦截码（业务上可能失败，但不是 40301）
for spec in "GET /api/orders/export" "DELETE /api/users/999999" "POST /api/orders/1/refund"; do
  method="${spec%% *}"; path="${spec#* }"
  body="$(req "$TOKEN" "$method" "$path" '{}' | sed '$d')"
  code="$(printf '%s' "$body" | jq -r '.code // "none"')"
  if [[ "$code" == "40301" ]]; then
    echo "❌ 关闭演示后 $method $path 仍被演示拦截" >&2
    echo "$body" >&2
    exit 1
  fi
done
echo "   ✔ 退款/删除/导出不再被演示拦截"

# ---------------------------------------------------------------- 只靠 yaml 开启
echo "==> [6] 只写 config.yaml 开启演示（不注入任何 demo 环境变量）"
stop_server
# 曾经这里是个真 bug：yamlFile 结构体没有 demo 段，配了 demo.enabled: true
# 也完全没生效。故这一步必须用真实配置文件 + 真实二进制验证。
cat > "$TMP_DIR/config.yaml" <<YAML
demo:
  enabled: true
  admin_password: "$ADMIN_PWD"
YAML
# 把库里密码改坏，确认 yaml 里的密码真的进了自愈逻辑
sqlite3 "$DB_FILE" "UPDATE users SET password='broken' WHERE username='admin';"

env BASE_BACKEND_SERVER_PORT="$PORT" \
    BASE_BACKEND_DB_DSN="$DB_FILE" \
    BASE_BACKEND_GIN_MODE=release \
    "$BIN_FILE" >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!
ready=0
for _ in $(seq 1 40); do
  if curl -sf "$BASE_URL/api/system/info" >/dev/null 2>&1; then ready=1; break; fi
  sleep 0.5
done
if [[ "$ready" != "1" ]]; then
  echo "❌ 仅靠 config.yaml 启动失败" >&2
  cat "$SERVER_LOG" >&2
  exit 1
fi

info="$(req - GET /api/system/info | sed '$d')"
if [[ "$(printf '%s' "$info" | jq -r '.data.demo_mode')" != "true" ]]; then
  echo "❌ config.yaml 的 demo.enabled 未生效（demo_mode 仍为 false）" >&2
  echo "$info" >&2
  exit 1
fi
echo "   ✔ config.yaml 的 demo.enabled 生效"

TOKEN="$(login admin "$ADMIN_PWD")"
if [[ -z "$TOKEN" ]]; then
  echo "❌ config.yaml 的 demo.admin_password 未用于自愈，admin 无法登录" >&2
  tail -20 "$SERVER_LOG" >&2
  exit 1
fi
echo "   ✔ config.yaml 的 demo.admin_password 用于自愈"

# yaml 开启的演示同样要拦改密
out="$(req "$TOKEN" PUT /api/auth/password "{\"old_password\":\"${ADMIN_PWD}\",\"new_password\":\"hacked-5678\"}")"
body="$(printf '%s' "$out" | sed '$d')"
if ! printf '%s' "$body" | jq -r '.message' | grep -q '演示环境已锁定'; then
  echo "❌ yaml 开启演示后 admin 改密未被拦下" >&2
  echo "$body" >&2
  exit 1
fi
echo "   ✔ yaml 开启演示后 admin 改密被拦下"

echo ""
echo "✅ 演示环境限制冒烟通过"
