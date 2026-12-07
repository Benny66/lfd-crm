#!/usr/bin/env bash
# 通用员工管理全链路冒烟（openspec/changes/add-stylist-management 批次 6.1）。
#
# 五段：① 旧库历史迁移 + 重启幂等 ② self 档按 staff.id / 其他资源仍 user.id
#      ③ 候选只含在岗发型师且带 username ④ 订单/报表/理发记录取名取员工表
#      ⑤ 只持 stylists:view 的用户读写门禁
#
# 每次运行都在全新临时 db 上跑，连续执行两次都应退出码 0。任何断言失败 MUST 非 0 退出。
set -euo pipefail

for cmd in jq curl sqlite3; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd" >&2
    exit 1
  fi
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/staff_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/staff.db"
BIN_FILE="$TMP_DIR/backend"
SERVER_LOG="$TMP_DIR/server.log"
PORT="$((22000 + RANDOM % 20000))"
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

start_server() { # start_server <fresh|reuse>
  if [[ "$1" == "fresh" ]]; then
    : >"$SERVER_LOG"
  fi
  BASE_BACKEND_SERVER_PORT="$PORT" \
  BASE_BACKEND_DB_DSN="$DB_FILE" \
  BASE_BACKEND_GIN_MODE=release \
    "$BIN_FILE" >>"$SERVER_LOG" 2>&1 &
  SERVER_PID=$!
  local ready=0
  for _ in $(seq 1 40); do
    if curl -sf "$BASE_URL/api/system/info" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$ready" != "1" ]]; then
    echo "❌ 服务启动超时" >&2
    cat "$SERVER_LOG" >&2
    exit 1
  fi
}

stop_server() {
  kill "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
  SERVER_PID=""
}

api() { # api <token> <method> <path> [json-body]
  local token="$1" method="$2" path="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -s -X "$method" "$BASE_URL$path" \
      -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d "$body"
  else
    curl -s -X "$method" "$BASE_URL$path" -H "Authorization: Bearer $token"
  fi
}

http_code_json() { # http_code_json <token> <method> <path> [json-body] -> HTTP 状态码
  local token="$1" method="$2" path="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -s -o /dev/null -w '%{http_code}' -X "$method" "$BASE_URL$path" \
      -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d "$body"
  else
    curl -s -o /dev/null -w '%{http_code}' -X "$method" "$BASE_URL$path" \
      -H "Authorization: Bearer $token"
  fi
}

expect_code() {
  local resp="$1" want="$2" desc="${3:-未命名断言}" got
  got="$(printf '%s' "$resp" | jq -r '.code // "none"')"
  if [[ "$got" != "$want" ]]; then
    echo "❌ ${desc}：期望 code=${want}，实际 code=${got}" >&2
    echo "$resp" >&2
    exit 1
  fi
}

expect_eq() {
  local actual="$1" want="$2" desc="${3:-未命名断言}"
  if [[ "$actual" != "$want" ]]; then
    echo "❌ ${desc}：期望 ${want}，实际 ${actual}" >&2
    exit 1
  fi
}

expect_true() { # expect_true <jq-filter-result> <desc>：必须是 true
  if [[ "$1" != "true" ]]; then
    echo "❌ $2：期望 true，实际 $1" >&2
    exit 1
  fi
}

login() { # login <username> <password> -> token
  curl -s -X POST "$BASE_URL/api/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$2\"}" | jq -r '.data.token // empty'
}

echo "==> 构建后端..."
(cd "$BACKEND_DIR" && go build -o "$BIN_FILE" .)

# ---------------------------------------------------------------------------
echo "==> [准备] 首次启动空库，建全部表与管理员..."
start_server fresh
ADMIN_TOKEN="$(login admin admin123)"
if [[ -z "$ADMIN_TOKEN" ]]; then
  echo "❌ 管理员登录失败" >&2
  cat "$SERVER_LOG" >&2
  exit 1
fi

PERMS="$(api "$ADMIN_TOKEN" GET /api/permissions/all)"
perm_id() { printf '%s' "$PERMS" | jq -r --arg c "$1" '.data[] | select(.code==$c) | .id' | head -n1; }
P_ORDERS="$(perm_id orders:view)"
P_HAIRCUT="$(perm_id haircut_records:view)"
P_RECHARGE="$(perm_id recharges:view)"
P_CARD="$(perm_id cards:view)"
P_STYLISTS="$(perm_id stylists:view)"
for pair in "orders:${P_ORDERS}" "haircut:${P_HAIRCUT}" "recharge:${P_RECHARGE}" \
            "card:${P_CARD}" "stylists:${P_STYLISTS}"; do
  if [[ "${pair#*:}" == "null" || -z "${pair#*:}" ]]; then
    echo "❌ 权限码未注册：${pair%%:*}" >&2
    exit 1
  fi
done

RESP="$(api "$ADMIN_TOKEN" POST /api/roles '{"name":"冒烟self","code":"smoke_self","description":"smoke","sort":98}')"
expect_code "$RESP" 200 "建 self 角色"
ROLE_SELF="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$ADMIN_TOKEN" POST "/api/permissions/role/${ROLE_SELF}/assign" \
  "{\"permission_ids\":[${P_ORDERS},${P_HAIRCUT},${P_RECHARGE},${P_CARD}]}")"
expect_code "$RESP" 200 "self 角色绑定四个只读权限"
RESP="$(api "$ADMIN_TOKEN" PUT "/api/roles/${ROLE_SELF}/data-scope" '{"scope":"self"}')"
expect_code "$RESP" 200 "self 角色写入 self 档"

RESP="$(api "$ADMIN_TOKEN" POST /api/roles '{"name":"冒烟候选只读","code":"smoke_stylists_only","description":"smoke","sort":97}')"
expect_code "$RESP" 200 "建候选只读角色"
ROLE_VIEWER="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$ADMIN_TOKEN" POST "/api/permissions/role/${ROLE_VIEWER}/assign" "{\"permission_ids\":[${P_STYLISTS}]}")"
expect_code "$RESP" 200 "只读角色仅绑 stylists:view"

create_user() { # create_user <username> <real_name> <role_id> -> user id
  local resp
  resp="$(api "$ADMIN_TOKEN" POST /api/users \
    "{\"username\":\"$1\",\"password\":\"smoke123456\",\"real_name\":\"$2\",\"status\":1,\"role_ids\":[$3]}")"
  expect_code "$resp" 200 "建用户 $1"
  printf '%s' "$resp" | jq -r '.data.id'
}
UID_A="$(create_user smoke_staff_a 账号阿伦 "$ROLE_SELF")"
UID_B="$(create_user smoke_staff_b 账号米娅 "$ROLE_SELF")"
UID_V="$(create_user smoke_staff_viewer 只读用户 "$ROLE_VIEWER")"

echo "==> [准备] 停服造旧库：删员工表，写 stylist_id=user.id 的历史行 + stylist_id=0..."
stop_server
sqlite3 "$DB_FILE" <<SQL
DROP TABLE IF EXISTS barber_staff;
INSERT INTO barber_orders (order_no, member_id, account_id, stylist_id, order_source,
  receivable_cents, paid_cents, status, operator_id, paid_at, created_at, updated_at)
VALUES
  ('SMOKE-OLD-A', 1, 1, ${UID_A}, 1, 10000, 10000, 2, 1, datetime('now'), datetime('now'), datetime('now')),
  ('SMOKE-OLD-B', 1, 1, ${UID_B}, 1, 20000, 20000, 2, 1, datetime('now'), datetime('now'), datetime('now')),
  ('SMOKE-OLD-Z', 1, 1, 0, 1, 3000, 3000, 2, 1, datetime('now'), datetime('now'), datetime('now'));
INSERT INTO barber_haircut_records (member_id, account_id, order_id, service_date, stylist_id,
  operator_id, created_at, updated_at)
VALUES
  (1, 1, 0, datetime('now'), ${UID_A}, 1, datetime('now'), datetime('now')),
  (1, 1, 0, datetime('now'), ${UID_B}, 1, datetime('now'), datetime('now')),
  (1, 1, 0, datetime('now'), 0, 1, datetime('now'), datetime('now'));
INSERT INTO barber_recharges (recharge_no, account_id, member_id, principal_cents, gift_cents,
  pay_method, operator_id, recharged_at, created_at, updated_at)
VALUES
  ('SMOKE-RCH-A', 1, 1, 10000, 0, 1, ${UID_A}, datetime('now'), datetime('now'), datetime('now')),
  ('SMOKE-RCH-B', 1, 1, 20000, 0, 1, ${UID_B}, datetime('now'), datetime('now'), datetime('now'));
INSERT INTO barber_cards (card_no, account_id, item_id, item_name, total_times, remaining_times,
  price_cents, status, operator_id, purchased_at, created_at, updated_at)
VALUES
  ('SMOKE-CARD-A', 1, 1, '剪发', 10, 10, 10000, 1, ${UID_A}, datetime('now'), datetime('now'), datetime('now')),
  ('SMOKE-CARD-B', 1, 1, '剪发', 10, 10, 10000, 1, ${UID_B}, datetime('now'), datetime('now'), datetime('now'));
SQL

echo "==> [①] 启动触发历史迁移，断言两表 stylist_id 已换成 staff.id、0 保留..."
start_server reuse
ADMIN_TOKEN="$(login admin admin123)"
STAFF_RESP="$(api "$ADMIN_TOKEN" GET '/api/staff')"
expect_code "$STAFF_RESP" 200 "员工列表"
STAFF_A="$(printf '%s' "$STAFF_RESP" | jq -r --argjson u "$UID_A" '.data[] | select(.user_id==$u) | .id' | head -n1)"
STAFF_B="$(printf '%s' "$STAFF_RESP" | jq -r --argjson u "$UID_B" '.data[] | select(.user_id==$u) | .id' | head -n1)"
if [[ -z "$STAFF_A" || -z "$STAFF_B" || "$STAFF_A" == "null" || "$STAFF_B" == "null" ]]; then
  echo "❌ 迁移未按 user_id 建员工" >&2
  echo "$STAFF_RESP" >&2
  exit 1
fi
expect_eq "$(printf '%s' "$STAFF_RESP" | jq -r --argjson id "$STAFF_A" '.data[] | select(.id==$id) | .staff_type')" "barber" "迁移员工岗位"
expect_eq "$(printf '%s' "$STAFF_RESP" | jq -r --argjson id "$STAFF_A" '.data[] | select(.id==$id) | .staff_no')" "MIG-${UID_A}" "迁移员工工号"
ORDERS="$(api "$ADMIN_TOKEN" GET '/api/orders?page=1&page_size=100')"
expect_true "$(printf '%s' "$ORDERS" | jq -r --argjson a "$STAFF_A" --argjson b "$STAFF_B" \
  '[.data.list[] | .stylist_id] | sort == ([0,$a,$b] | sort)')" "订单 stylist_id=staff.id 且 0 保留"
HAIRCUTS="$(api "$ADMIN_TOKEN" GET '/api/haircut_records?page=1&page_size=100')"
expect_true "$(printf '%s' "$HAIRCUTS" | jq -r --argjson a "$STAFF_A" --argjson b "$STAFF_B" \
  '[.data.list[] | .stylist_id] | sort == ([0,$a,$b] | sort)')" "理发记录 stylist_id=staff.id 且 0 保留"
expect_eq "$(printf '%s' "$ORDERS" | jq -r '.data.list[] | select(.stylist_id==0) | .stylist_name')" "未指定" "0 订单展示未指定"

echo "==> [①] 重启一次断言幂等（三表行数不变）..."
STAFF_COUNT_1="$(printf '%s' "$STAFF_RESP" | jq -r '.data | length')"
ORDER_COUNT_1="$(printf '%s' "$ORDERS" | jq -r '.data.total')"
HAIRCUT_COUNT_1="$(printf '%s' "$HAIRCUTS" | jq -r '.data.total')"
stop_server
start_server reuse
ADMIN_TOKEN="$(login admin admin123)"
expect_eq "$(api "$ADMIN_TOKEN" GET '/api/staff' | jq -r '.data | length')" "$STAFF_COUNT_1" "重启后员工行数"
expect_eq "$(api "$ADMIN_TOKEN" GET '/api/orders?page=1&page_size=100' | jq -r '.data.total')" "$ORDER_COUNT_1" "重启后订单行数"
expect_eq "$(api "$ADMIN_TOKEN" GET '/api/haircut_records?page=1&page_size=100' | jq -r '.data.total')" "$HAIRCUT_COUNT_1" "重启后理发记录行数"

# ---------------------------------------------------------------------------
echo "==> [②] self 档：订单/理发按 staff.id，充值/次卡仍按 user.id..."
SELF_TOKEN="$(login smoke_staff_a smoke123456)"
if [[ -z "$SELF_TOKEN" ]]; then
  echo "❌ self 用户登录失败" >&2
  exit 1
fi
SELF_ORDERS="$(api "$SELF_TOKEN" GET '/api/orders?page=1&page_size=100')"
expect_code "$SELF_ORDERS" 200 "self 用户订单列表"
expect_true "$(printf '%s' "$SELF_ORDERS" | jq -r --argjson a "$STAFF_A" '[.data.list[] | .stylist_id] | all(. == $a)')" "self 订单只含本人 staff.id"
expect_true "$(printf '%s' "$SELF_ORDERS" | jq -r '[.data.list[] | .stylist_id] | length == 1')" "self 订单只一条"
SELF_HAIRCUTS="$(api "$SELF_TOKEN" GET '/api/haircut_records?page=1&page_size=100')"
expect_code "$SELF_HAIRCUTS" 200 "self 用户理发记录列表"
expect_true "$(printf '%s' "$SELF_HAIRCUTS" | jq -r --argjson a "$STAFF_A" '[.data.list[] | .stylist_id] | all(. == $a)')" "self 理发记录只含本人 staff.id"
SELF_RECHARGES="$(api "$SELF_TOKEN" GET '/api/recharges?page=1&page_size=100')"
expect_code "$SELF_RECHARGES" 200 "self 用户充值列表"
expect_true "$(printf '%s' "$SELF_RECHARGES" | jq -r --argjson u "$UID_A" '[.data.list[] | .operator_id] | all(. == $u)')" "充值仍按 user.id"
SELF_CARDS="$(api "$SELF_TOKEN" GET '/api/cards?page=1&page_size=100')"
expect_code "$SELF_CARDS" 200 "self 用户次卡列表"
expect_true "$(printf '%s' "$SELF_CARDS" | jq -r --argjson u "$UID_A" '[.data.list[] | .operator_id] | all(. == $u)')" "次卡仍按 user.id"

# ---------------------------------------------------------------------------
echo "==> [③] 候选：只含在岗发型师且关联账号启用，带 username 字段..."
RESP="$(api "$ADMIN_TOKEN" POST /api/staff '{"staff_no":"SMOKE-OFF","name":"离职米娅","staff_type":"barber","status":1}')"
expect_code "$RESP" 200 "建停用发型师"
STAFF_OFF="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$ADMIN_TOKEN" PUT "/api/staff/${STAFF_OFF}" '{"status":0}')"
expect_code "$RESP" 200 "停用发型师"
RESP="$(api "$ADMIN_TOKEN" POST /api/staff '{"staff_no":"SMOKE-MGR","name":"店长","staff_type":"manager"}')"
expect_code "$RESP" 200 "建店长（非发型师）"
CANDIDATES="$(api "$ADMIN_TOKEN" GET /api/stylists)"
expect_code "$CANDIDATES" 200 "候选列表"
expect_true "$(printf '%s' "$CANDIDATES" | jq -r --argjson a "$STAFF_A" --argjson b "$STAFF_B" \
  '[.data.list[].id] | sort == ([$a,$b] | sort)')" "候选只含两名在岗发型师"
expect_true "$(printf '%s' "$CANDIDATES" | jq -r '[.data.list[] | has("username")] | all')" "候选项均含 username 字段"
expect_eq "$(printf '%s' "$CANDIDATES" | jq -r --argjson a "$STAFF_A" '.data.list[] | select(.id==$a) | .username')" \
  "smoke_staff_a" "候选 username 取关联账号"

# ---------------------------------------------------------------------------
echo "==> [④] 取名：订单/报表/理发记录均取员工 name（与账号 real_name 不同）..."
stop_server
sqlite3 "$DB_FILE" <<SQL
UPDATE barber_staff SET name = '展示名阿伦' WHERE id = ${STAFF_A};
INSERT INTO barber_orders (order_no, member_id, account_id, stylist_id, order_source,
  receivable_cents, paid_cents, status, operator_id, paid_at, created_at, updated_at)
VALUES ('SMOKE-NAME-1', 1, 1, ${STAFF_A}, 1, 5000, 5000, 2, 1,
  datetime('now'), datetime('now'), datetime('now'));
INSERT INTO barber_haircut_records (member_id, account_id, order_id, service_date, stylist_id,
  operator_id, created_at, updated_at)
VALUES (1, 1, 0, datetime('now'), ${STAFF_A}, 1, datetime('now'), datetime('now'));
SQL
start_server reuse
ADMIN_TOKEN="$(login admin admin123)"
ORDER_NAME="$(api "$ADMIN_TOKEN" GET '/api/orders?page=1&page_size=100' | \
  jq -r --argjson a "$STAFF_A" '.data.list[] | select(.order_no=="SMOKE-NAME-1") | .stylist_name')"
expect_eq "$ORDER_NAME" "展示名阿伦" "订单列表取名取员工 name"
ORDER_ID="$(sqlite3 "$DB_FILE" "SELECT id FROM barber_orders WHERE order_no='SMOKE-NAME-1';")"
DETAIL_NAME="$(api "$ADMIN_TOKEN" GET "/api/orders/${ORDER_ID}" | jq -r '.data.stylist_name')"
expect_eq "$DETAIL_NAME" "展示名阿伦" "订单详情取名取员工 name"
HAIRCUT_NAME="$(api "$ADMIN_TOKEN" GET '/api/haircut_records?page=1&page_size=100' | \
  jq -r --argjson a "$STAFF_A" '.data.list[] | select(.stylist_id==$a and .stylist_name=="展示名阿伦") | .stylist_name' | head -n1)"
expect_eq "$HAIRCUT_NAME" "展示名阿伦" "理发记录取名取员工 name"
REPORT="$(api "$ADMIN_TOKEN" GET '/api/reports/store?range=month&refresh=true')"
expect_code "$REPORT" 200 "店铺报表"
expect_eq "$(printf '%s' "$REPORT" | jq -r --argjson a "$STAFF_A" \
  '.data.sections.stylists[] | select(.stylist_id==$a) | .stylist_name')" "展示名阿伦" "报表业绩取名取员工 name"

# ---------------------------------------------------------------------------
echo "==> [⑤] 权限：只持 stylists:view 的用户候选 200、员工读写 403..."
VIEWER_TOKEN="$(login smoke_staff_viewer smoke123456)"
if [[ -z "$VIEWER_TOKEN" ]]; then
  echo "❌ 只读用户登录失败" >&2
  exit 1
fi
expect_eq "$(http_code_json "$VIEWER_TOKEN" GET /api/stylists)" "200" "只读用户候选 HTTP 状态"
expect_eq "$(http_code_json "$VIEWER_TOKEN" GET /api/staff)" "403" "只读用户员工列表 HTTP 状态"
expect_eq "$(http_code_json "$VIEWER_TOKEN" POST /api/staff '{\"staff_no\":\"X\",\"name\":\"X\",\"staff_type\":\"barber\"}')" "403" "只读用户新增员工 HTTP 状态"
expect_eq "$(http_code_json "$VIEWER_TOKEN" PUT "/api/staff/${STAFF_A}" '{\"status\":0}')" "403" "只读用户编辑员工 HTTP 状态"
expect_eq "$(http_code_json "$VIEWER_TOKEN" PUT "/api/staff/${STAFF_A}/link-user" '{\"user_id\":1}')" "403" "只读用户关联 HTTP 状态"
expect_eq "$(http_code_json "$VIEWER_TOKEN" PUT "/api/staff/${STAFF_A}/unlink-user")" "403" "只读用户解绑 HTTP 状态"

echo "✅ 员工管理全链路冒烟通过"
