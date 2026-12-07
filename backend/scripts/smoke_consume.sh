#!/usr/bin/env bash
# 一次消费组合入口冒烟（openspec/changes/fix-consume-workflow-linkage）。
#
# 链路：构建 → 随机端口 + 临时 db 启动 → 登录拿 token → 建账户/项目/发型师并启用积分规则
#       → POST /api/consume 一次消费 → 直连临时 db 断言三表联动 → PUT 编辑后三表仍各 1 条。
#
# 每次运行都在全新临时库上，连续执行两次都应退出码 0。
# 注意：业务错误是 HTTP 200 + 业务码，断言一律看响应体 .code，不看 HTTP status。
set -euo pipefail

if ! command -v jq >/dev/null 2>&1; then
  echo "❌ 需要 jq 解析响应（macOS: brew install jq）" >&2
  exit 1
fi
if ! command -v sqlite3 >/dev/null 2>&1; then
  echo "❌ 需要 sqlite3 直连临时 db 断言三表数据" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/consume_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/consume.db"
BIN_FILE="$TMP_DIR/consume"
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

echo "==> 构建后端..."
(cd "$BACKEND_DIR" && go build -o "$BIN_FILE" .)

echo "==> 启动服务（端口 ${PORT}，临时 db ${DB_FILE}）..."
# 与 smoke.sh 一致：在 backend/ 下启动，config.yaml 与 ./static 按工作目录解析。
cd "$BACKEND_DIR"
BASE_BACKEND_SERVER_PORT="$PORT" \
BASE_BACKEND_DB_DSN="$DB_FILE" \
BASE_BACKEND_GIN_MODE=release \
"$BIN_FILE" >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!

ready=0
for _ in $(seq 1 30); do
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

echo "==> 登录获取 token..."
LOGIN_RESP="$(curl -sf -X POST "$BASE_URL/api/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}')"
TOKEN="$(printf '%s' "$LOGIN_RESP" | jq -r '.data.token // empty')"
if [[ -z "$TOKEN" ]]; then
  echo "❌ 登录失败" >&2
  echo "$LOGIN_RESP" >&2
  exit 1
fi

api() { # api <method> <path> [json-body]
  local method="$1" path="$2" body="${3:-}"
  if [[ -n "$body" ]]; then
    curl -s -X "$method" "$BASE_URL$path" \
      -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$body"
  else
    curl -s -X "$method" "$BASE_URL$path" -H "Authorization: Bearer $TOKEN"
  fi
}

expect_code() { # expect_code <resp> <want> <desc>
  local resp="$1" want="$2" desc="$3" got
  got="$(printf '%s' "$resp" | jq -r '.code // "none"')"
  if [[ "$got" != "$want" ]]; then
    echo "❌ ${desc}：期望 business code=${want}，实际 ${got}" >&2
    echo "$resp" >&2
    exit 1
  fi
}

expect_eq() { # expect_eq <actual> <want> <desc>
  local actual="$1" want="$2" desc="$3"
  if [[ "$actual" != "$want" ]]; then
    echo "❌ ${desc}：期望 ${want}，实际 ${actual}" >&2
    exit 1
  fi
}

db_count() { sqlite3 "$DB_FILE" "SELECT COUNT(*) FROM $1;"; }

assert_three_tables() { # assert_three_tables <label> <order_id> <order_no>
  local label="$1" order_id="$2" order_no="$3"
  expect_eq "$(db_count barber_orders)" "1" "${label}：订单表条数"
  expect_eq "$(db_count barber_haircut_records)" "1" "${label}：理发记录表条数"
  # 消费与首单规则同时启用：积分流水为「消费 128 + 首单 50」两条，均关联同一订单号。
  expect_eq "$(db_count barber_points_ledgers)" "2" "${label}：积分流水表条数"
  expect_eq "$(sqlite3 "$DB_FILE" "SELECT COUNT(*) FROM barber_points_ledgers WHERE source = 1 AND ref_no = '${order_no}';")" \
    "1" "${label}：消费来源积分流水 1 条"
  expect_eq "$(sqlite3 "$DB_FILE" "SELECT COUNT(*) FROM barber_points_ledgers WHERE source = 2 AND ref_no = '${order_no}';")" \
    "1" "${label}：首单来源积分流水 1 条"
  expect_eq "$(sqlite3 "$DB_FILE" "SELECT COUNT(*) FROM barber_points_ledgers WHERE ref_no != '${order_no}';")" \
    "0" "${label}：积分 ref_no 全部等于订单号"
  expect_eq "$(sqlite3 "$DB_FILE" "SELECT order_id FROM barber_haircut_records LIMIT 1;")" \
    "$order_id" "${label}：理发 order_id 指向订单"
}

echo "==> [1/6] 建服务项目、账户成员与发型师..."
RESP="$(api POST /api/service_items '{"name":"冒烟剪发","category":"洗剪吹","price_cents":12800,"duration_minutes":30,"sort":1}')"
expect_code "$RESP" 200 "建服务项目"
ITEM_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"

RESP="$(api POST /api/accounts '{"phone":"13912345678","member_name":"消费冒烟客户","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "建账户与成员"
MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"

RESP="$(api POST /api/users '{"username":"smoke_consume_stylist","password":"smoke123456","real_name":"消费冒烟发型师","status":1}')"
expect_code "$RESP" 200 "建发型师"
STYLIST_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
if [[ -z "$ITEM_ID" || -z "$MEMBER_ID" || -z "$STYLIST_ID" ]]; then
  echo "❌ 基础数据 id 解析失败：item=$ITEM_ID member=$MEMBER_ID stylist=$STYLIST_ID" >&2
  exit 1
fi

echo "==> [2/6] 启用消费获取与首单奖励积分规则..."
RULES="$(api GET /api/points_rules)"
expect_code "$RULES" 200 "查询积分规则"
CONSUME_RULE_ID="$(printf '%s' "$RULES" | jq -r '.data[] | select(.rule_key=="consume") | .id' | head -n1)"
FIRST_RULE_ID="$(printf '%s' "$RULES" | jq -r '.data[] | select(.rule_key=="first_visit") | .id' | head -n1)"
if [[ -z "$CONSUME_RULE_ID" || -z "$FIRST_RULE_ID" ]]; then
  echo "❌ 未找到消费/首单积分规则，规则响应：${RULES}" >&2
  exit 1
fi
RESP="$(api PUT "/api/points_rules/${CONSUME_RULE_ID}" '{"points_value":1,"enabled":true}')"
expect_code "$RESP" 200 "启用消费获取规则"
RESP="$(api PUT "/api/points_rules/${FIRST_RULE_ID}" '{"points_value":50,"enabled":true}')"
expect_code "$RESP" 200 "启用首单奖励规则"

echo "==> [3/6] POST /api/consume 一次消费..."
RESP="$(api POST /api/consume "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID},\"order_source\":1,\"remark\":\"冒烟一次消费\",\"items\":[{\"item_id\":${ITEM_ID},\"qty\":1,\"discount_cents\":0}],\"payments\":[{\"method\":1,\"amount_cents\":12800}],\"points_earned\":9999,\"points_balance\":9999,\"principal_balance\":9999,\"gift_balance\":9999}")"
expect_code "$RESP" 200 "一次消费保存"
ORDER_ID="$(printf '%s' "$RESP" | jq -r '.data.order.id')"
ORDER_NO="$(printf '%s' "$RESP" | jq -r '.data.order.order_no')"
if [[ -z "$ORDER_ID" || -z "$ORDER_NO" || "$ORDER_ID" == "null" || "$ORDER_NO" == "null" ]]; then
  echo "❌ 订单 id/单号解析失败：${RESP}" >&2
  exit 1
fi

echo "==> [4/6] 直连临时 db 断言三表联动（订单/理发各 1 条、消费与首单流水各 1 条）..."
assert_three_tables "首次保存" "$ORDER_ID" "$ORDER_NO"

echo "==> [5/6] PUT /api/consume/:id 重复保存（仅备注与理发档案）..."
RESP="$(api PUT "/api/consume/${ORDER_ID}" '{"remark":"冒烟编辑备注","formula":"7/0 + 6/1","duration_minutes":35,"satisfaction":5,"feedback":"满意"}')"
expect_code "$RESP" 200 "编辑一次消费"

echo "==> [6/6] 再次直连断言三表仍各 1 条、无重复记录..."
assert_three_tables "重复保存" "$ORDER_ID" "$ORDER_NO"

echo "✅ 一次消费冒烟通过：订单号 ${ORDER_NO}，订单/理发各 1 条、消费与首单流水各 1 条，编辑后无重复"
