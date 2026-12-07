#!/usr/bin/env bash
# 成员头像全链路冒烟（openspec/changes/add-member-avatar-upload 批次 4.1）。
#
# 链路：登录 → 造成员 → 上传最小 PNG → 稳定 URL 回读图片字节 → PUT 写库并回读
#       → 无效令牌 404 → 非法格式/超限业务码 400 → 未登录 401 / 无 members:edit 403。
#
# 关键点：业务错误是 HTTP 200 + code 400；只有权限 401/403 与头像读取 404 用 HTTP 状态。
# 每次运行都在全新的临时 db 上跑，连续执行两次都应退出码 0。
set -euo pipefail

for cmd in jq curl base64 dd; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd" >&2
    exit 1
  fi
done

# macOS 用 -D 解码、GNU 用 -d，自动探测以免脚本绑定平台。
if base64 -d </dev/null >/dev/null 2>&1; then
  B64_DECODE_FLAG="-d"
else
  B64_DECODE_FLAG="-D"
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/member_avatar_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/avatar.db"
BIN_FILE="$TMP_DIR/backend"
SERVER_LOG="$TMP_DIR/server.log"
PNG_FILE="$TMP_DIR/avatar.png"
FAKE_FILE="$TMP_DIR/fake.png"
BIG_FILE="$TMP_DIR/big.png"
UPLOAD_RESP="$TMP_DIR/upload.json"
AVATAR_BIN="$TMP_DIR/avatar.bin"
AVATAR_HEADERS="$TMP_DIR/avatar.headers"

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
BASE_BACKEND_DB_LOG=silent \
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

api() { # api <token> <method> <path> [json-body]
  local token="$1" method="$2" path="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -s -X "$method" "$BASE_URL$path" \
      -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d "$body"
  else
    curl -s -X "$method" "$BASE_URL$path" -H "Authorization: Bearer $token"
  fi
}

login() { # login <username> <password> -> token
  local resp
  resp="$(curl -s -X POST "$BASE_URL/api/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$2\"}")"
  printf '%s' "$resp" | jq -r '.data.token // empty'
}

expect_code() { # expect_code <resp> <want> <desc>
  local resp="$1" want="$2" desc="${3:-未命名断言}" got
  got="$(printf '%s' "$resp" | jq -r '.code // "none"')"
  if [[ "$got" != "$want" ]]; then
    echo "❌ ${desc}：期望 code=${want}，实际 code=${got}" >&2
    echo "$resp" >&2
    exit 1
  fi
}

expect_eq() { # expect_eq <actual> <want> <desc>
  local actual="$1" want="$2" desc="${3:-未命名断言}"
  if [[ "$actual" != "$want" ]]; then
    echo "❌ ${desc}：期望 ${want}，实际 ${actual}" >&2
    exit 1
  fi
}

upload_avatar() { # upload_avatar <token> <file> -> HTTP 状态，响应体写 UPLOAD_RESP
  local token="$1" file="$2"
  curl -s -o "$UPLOAD_RESP" -w '%{http_code}' -X POST \
    "$BASE_URL/api/members/${MEMBER_ID}/avatar" \
    -H "Authorization: Bearer $token" -F "file=@${file}"
}

# 1x1 真实 PNG（sniffMime 识别为 image/png）。
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==' \
  | base64 "$B64_DECODE_FLAG" >"$PNG_FILE"
printf 'this is not an image\n' >"$FAKE_FILE"
dd if=/dev/zero of="$BIG_FILE" bs=1048576 count=6 2>/dev/null

# ============================================================================
echo "==> [1/8] 登录 admin..."
TOKEN="$(login admin admin123)"
if [[ -z "$TOKEN" ]]; then
  echo "❌ 登录失败" >&2
  exit 1
fi

echo "==> [2/8] 造账户与成员..."
RESP="$(api "$TOKEN" POST /api/accounts '{"phone":"13800000001","member_name":"头像冒烟","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "创建成员"
MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"
if [[ -z "$MEMBER_ID" || "$MEMBER_ID" == "null" || "$MEMBER_ID" -le 0 ]]; then
  echo "❌ 登记响应必须返回正数 member_id，实际「${MEMBER_ID}」" >&2
  exit 1
fi

echo "==> [3/8] 上传最小 PNG，断言稳定 URL..."
HTTP="$(upload_avatar "$TOKEN" "$PNG_FILE")"
expect_eq "$HTTP" "200" "合法头像上传 HTTP 状态"
RESP="$(<"$UPLOAD_RESP")"
expect_code "$RESP" 200 "合法头像上传业务码"
AVATAR_URL="$(printf '%s' "$RESP" | jq -r '.data.avatar // empty')"
if [[ "$AVATAR_URL" != /api/member_avatars/* ]]; then
  echo "❌ data.avatar 应为 /api/member_avatars/ 前缀，实际「${AVATAR_URL}」" >&2
  exit 1
fi
if [[ "$AVATAR_URL" == *"exp="* || "$AVATAR_URL" == *"sig="* || "$AVATAR_URL" == *"?"* ]]; then
  echo "❌ 稳定 URL 不得带 exp/sig 参数，实际「${AVATAR_URL}」" >&2
  exit 1
fi

echo "==> [4/8] GET 头像 URL 回读图片字节..."
HTTP="$(curl -s -o "$AVATAR_BIN" -D "$AVATAR_HEADERS" -w '%{http_code}' "$BASE_URL$AVATAR_URL")"
expect_eq "$HTTP" "200" "头像读取 HTTP 状态"
CTYPE="$(grep -i '^content-type:' "$AVATAR_HEADERS" | tr -d '\r' | head -n 1 | awk '{print $2}')"
expect_eq "$CTYPE" "image/png" "头像读取 Content-Type"
if [[ ! -s "$AVATAR_BIN" ]]; then
  echo "❌ 头像读取必须返回非空字节" >&2
  exit 1
fi

echo "==> [5/8] PUT 写库并回读 avatar..."
RESP="$(api "$TOKEN" PUT "/api/members/${MEMBER_ID}" "{\"avatar\":\"${AVATAR_URL}\"}")"
expect_code "$RESP" 200 "保存资料"
RESP="$(api "$TOKEN" GET "/api/members/${MEMBER_ID}")"
expect_code "$RESP" 200 "回读成员详情"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.member.avatar')" "$AVATAR_URL" "回读头像 URL 应等于上传返回值"

echo "==> [6/8] 无效令牌返回 404..."
HTTP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/api/member_avatars/invalidtoken")"
expect_eq "$HTTP" "404" "无效令牌读取 HTTP 状态"

echo "==> [7/8] 非法格式与超限返回业务码 400..."
HTTP="$(upload_avatar "$TOKEN" "$FAKE_FILE")"
expect_eq "$HTTP" "200" "非法格式上传使用统一响应协议"
expect_code "$(<"$UPLOAD_RESP")" 400 "非 jpg/png/webp 应被拒"
HTTP="$(upload_avatar "$TOKEN" "$BIG_FILE")"
expect_eq "$HTTP" "200" "超限上传使用统一响应协议"
expect_code "$(<"$UPLOAD_RESP")" 400 "超过 5MB 应被拒"

echo "==> [8/8] 未登录 401、无 members:edit 403..."
NOAUTH_HTTP="$(curl -s -o /dev/null -w '%{http_code}' -X POST \
  "$BASE_URL/api/members/${MEMBER_ID}/avatar" -F "file=@${PNG_FILE}")"
expect_eq "$NOAUTH_HTTP" "401" "未登录上传 HTTP 状态"

PERMS="$(api "$TOKEN" GET /api/permissions/all)"
expect_code "$PERMS" 200 "权限清单"
PERM_VIEW="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="members:view") | .id' | head -n 1)"
if [[ -z "$PERM_VIEW" || "$PERM_VIEW" == "null" ]]; then
  echo "❌ 未取到 members:view 权限 id" >&2
  exit 1
fi
RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟头像只读","code":"smoke_avatar_view","description":"smoke","sort":98}')"
expect_code "$RESP" 200 "建只读角色"
ROLE_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_ID}/assign" "{\"permission_ids\":[${PERM_VIEW}]}")"
expect_code "$RESP" 200 "只读角色绑定 members:view"
RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_avatar_viewer\",\"password\":\"smoke123456\",\"real_name\":\"头像只读\",\"status\":1,\"role_ids\":[${ROLE_ID}]}")"
expect_code "$RESP" 200 "建只读用户"
VIEWER_TOKEN="$(login smoke_avatar_viewer smoke123456)"
if [[ -z "$VIEWER_TOKEN" ]]; then
  echo "❌ 只读用户登录失败" >&2
  exit 1
fi
HTTP="$(upload_avatar "$VIEWER_TOKEN" "$PNG_FILE")"
expect_eq "$HTTP" "403" "无 members:edit 上传 HTTP 状态"

echo "✅ 成员头像链路冒烟通过"
