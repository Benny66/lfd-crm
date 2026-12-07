#!/usr/bin/env bash
# 新客登记链路冒烟（openspec/changes/fix-member-registration 批次 3.1）。
#
# 链路：非法手机号四类被拒 → 合法号码登记 → 重复号码被拒 → 列表只一条账户
#       → 归一化判定（带空格）
#
# 关键点：判定 MUST 基于归一化值，MUST NOT 依赖原始串长度。
# 8 位、10 位纯数字正是旧守卫 `len(req.Phone) == 11` 的绕过路径，故单独断言。
#
# 每次运行都在全新的临时 db 上跑，连续执行两次都应退出码 0。
set -euo pipefail

if ! command -v jq >/dev/null 2>&1; then
  echo "❌ 需要 jq 解析响应（macOS: brew install jq）" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/member_reg_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/register.db"
BIN_FILE="$TMP_DIR/barber-register"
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
  local resp="$1" want="$2" desc="${3:-未命名断言}" got
  got="$(printf '%s' "$resp" | jq -r '.code // "none"')"
  if [[ "$got" != "$want" ]]; then
    echo "❌ ${desc}：期望 code=${want}，实际 code=$got" >&2
    echo "$resp" >&2
    exit 1
  fi
}

expect_message() { # expect_message <resp> <want> <desc>
  local resp="$1" want="$2" desc="${3:-未命名断言}" got
  got="$(printf '%s' "$resp" | jq -r '.message // "none"')"
  if [[ "$got" != "$want" ]]; then
    echo "❌ ${desc}：期望 message=「${want}」，实际「${got}」" >&2
    echo "$resp" >&2
    exit 1
  fi
}

expect_eq() { # expect_eq <actual> <want> <desc>
  local actual="$1" want="$2" desc="${3:-未命名断言}"
  if [[ "$actual" != "$want" ]]; then
    echo "❌ ${desc}：期望 ${want}，实际 $actual" >&2
    exit 1
  fi
}

members_total() { # 成员总数（口径：GET /api/members 的 data.total）
  api GET '/api/members?page=1&page_size=1' | jq -r '.data.total'
}

member_field() { # member_field <member_id> <jq-path>
  api GET "/api/members/$1" | jq -r ".data.$2"
}

# ============================================================================
echo "==> [1/5] 非法手机号四类 MUST 被拒且不写库..."
# 夹具「描述:号码」：8 位 / 10 位纯数字（旧守卫的绕过路径）/ 含字母 / 11 位非大陆
for item in "8位纯数字:13800000" "10位纯数字:1353535333" "含字母:138abc" "11位非大陆:12345678901"; do
  desc="${item%%:*}"
  phone="${item#*:}"
  RESP="$(api POST /api/accounts "{\"phone\":\"${phone}\",\"member_name\":\"冒烟客户\",\"relation\":1,\"source_channel\":1}")"
  expect_code "$RESP" 400 "非法手机号（${desc}）应被拒"
  expect_message "$RESP" "请输入 11 位手机号" "非法手机号（${desc}）的提示文案"
done
expect_eq "$(members_total)" "0" "四类非法输入 MUST NOT 写库（成员数应为 0）"

echo "==> [2/5] 合法手机号登记成功，成员详情可查..."
RESP="$(api POST /api/accounts '{"phone":"13800000000","member_name":"冒烟客户","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "合法手机号登记"
ACCOUNT_ID="$(printf '%s' "$RESP" | jq -r '.data.account_id')"
MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"
if [[ -z "$MEMBER_ID" || "$MEMBER_ID" == "null" || "$MEMBER_ID" -le 0 ]]; then
  echo "❌ 登记响应必须返回正数 member_id，实际「${MEMBER_ID}」" >&2
  echo "$RESP" >&2
  exit 1
fi
RESP="$(api GET "/api/members/${MEMBER_ID}")"
expect_code "$RESP" 200 "成员详情可查"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.account.phone_masked')" "138****0000" \
  "详情中的手机号应脱敏且为归一化值"

echo "==> [3/5] 同一手机号再次登记 MUST 返回明确业务错误..."
RESP="$(api POST /api/accounts '{"phone":"13800000000","member_name":"冒烟客户二","relation":1,"source_channel":1}')"
expect_code "$RESP" 400 "重复手机号应被拒"
expect_message "$RESP" "该手机号已存在账户" "重复手机号的提示文案"
expect_eq "$(members_total)" "1" "重复登记 MUST NOT 新建成员"

echo "==> [4/5] 列表校验：库中仅一条账户，该手机号成员只出现一次..."
RESP="$(api GET '/api/members?page=1&page_size=50')"
expect_code "$RESP" 200 "成员列表"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "1" "成员总数应为 1（库中仅一条账户）"
expect_eq "$(printf '%s' "$RESP" | jq -r '[.data.list[] | select(.phone_masked=="138****0000")] | length')" "1" \
  "该手机号对应的成员只能出现一次"

echo "==> [5/5] 归一化判定：带空格的号码按归一化值处理..."
# 5.1 带空格的同一号码：归一化后与已存在账户撞唯一索引 → 证明判定基于归一化值而非原始串
RESP="$(api POST /api/accounts '{"phone":"138 0000 0000","member_name":"冒烟归一化重复","relation":1,"source_channel":1}')"
expect_code "$RESP" 400 "带空格的同一号码应被判为重复"
expect_message "$RESP" "该手机号已存在账户" "带空格同一号码的提示文案"
expect_eq "$(members_total)" "1" "带空格同一号码 MUST NOT 新建账户"

# 5.2 带空格的新号码：归一化后合法 → MUST 放行，并以归一化值落库
RESP="$(api POST /api/accounts '{"phone":"137 0000 0001","member_name":"冒烟归一化新客","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "带空格的新号码应放行"
NORM_MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"
expect_eq "$(member_field "$NORM_MEMBER_ID" account.phone_masked)" "137****0001" \
  "含空格的号码应按归一化值落库"
# 归一化后可用纯数字号码查到同一条账户（查重只认归一化值）
RESP="$(api GET '/api/accounts/check-phone?phone=13700000001')"
expect_code "$RESP" 200 "按归一化号码查重"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.matched')" "true" "纯数字号码应命中该账户"

echo "✅ 新客登记链路冒烟通过"
