#!/usr/bin/env bash
# 客户档案批量操作全链路冒烟（openspec/changes/add-member-batch-ops 批次 8）。
#
# 链路：模板下载 → 建「已存在」客户 → 导入预览（逐行判定）→ 确认导入 → 导出（脱敏）
#       → 批量编辑 → 受限用户权限门禁（members:view / 无 members 权限）
#
# 每次运行都在全新的临时 db 上跑，故「清理自身数据」由临时库天然保证，
# 连续执行两次都应退出码 0。任何断言失败 MUST 以非 0 退出，不允许软处理。
set -euo pipefail

for cmd in jq curl unzip; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd（macOS: brew install $cmd）" >&2
    exit 1
  fi
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_DIR="$(cd "$BACKEND_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/member_batch_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/member_batch.db"
BIN_FILE="$TMP_DIR/backend"
SERVER_LOG="$TMP_DIR/server.log"
CSV_FILE="$TMP_DIR/member_import.csv"
TEMPLATE_FILE="$TMP_DIR/template.xlsx"
EXPORT_FILE="$TMP_DIR/export.xlsx"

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

echo "==> 构建后端（仓库根 ${REPO_DIR}）..."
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

expect_contains() { # expect_contains <haystack> <needle> <desc>
  local hay="$1" needle="$2" desc="${3:-未命名断言}"
  if ! printf '%s' "$hay" | grep -qF -- "$needle"; then
    echo "❌ ${desc}：期望包含「${needle}」" >&2
    echo "$hay" >&2
    exit 1
  fi
}

expect_pk() { # expect_pk <file> <desc>：xlsx 必须是 zip（PK 头）
  local file="$1" desc="${2:-文件}"
  if [[ "$(head -c 2 "$file")" != "PK" ]]; then
    echo "❌ ${desc} 不是 xlsx（缺少 PK 头）" >&2
    exit 1
  fi
}

login() { # login <username> <password> -> token
  local resp
  resp="$(curl -s -X POST "$BASE_URL/api/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$2\"}")"
  printf '%s' "$resp" | jq -r '.data.token // empty'
}

# ============================================================================
echo "==> [1/8] 登录 admin..."
TOKEN="$(login admin admin123)"
if [[ -z "$TOKEN" ]]; then
  echo "❌ 登录失败" >&2
  exit 1
fi

echo "==> [2/8] 下载导入模板（断言 xlsx 头与表头含「成员姓名」）..."
TEMPLATE_CODE="$(curl -s -o "$TEMPLATE_FILE" -w '%{http_code}' \
  "$BASE_URL/api/member_batch/template" -H "Authorization: Bearer $TOKEN")"
expect_eq "$TEMPLATE_CODE" "200" "模板下载 HTTP 状态码"
expect_pk "$TEMPLATE_FILE" "模板文件"
TEMPLATE_SHARED="$(unzip -p "$TEMPLATE_FILE" xl/sharedStrings.xml)"
expect_contains "$TEMPLATE_SHARED" "成员姓名" "模板表头含「成员姓名」"
expect_contains "$TEMPLATE_SHARED" "账户手机号" "模板表头含「账户手机号」"
expect_contains "$TEMPLATE_SHARED" "生日格式 YYYY-MM-DD" "模板说明行写明生日格式"

echo "==> [3/8] 建「已存在」客户 13800000000..."
RESP="$(api "$TOKEN" POST /api/accounts '{"phone":"13800000000","member_name":"已存在客户","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "登记已存在客户"
EXIST_ACCOUNT_ID="$(printf '%s' "$RESP" | jq -r '.data.account_id')"
EXIST_MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"

echo "==> [4/8] 导入预览：已存在号 / 格式非法号 / 合法号..."
printf '\xEF\xBB\xBF账户手机号,账户称呼,成员姓名,与户主关系,来源渠道,生日,备注\n' >"$CSV_FILE"
printf '13800000000,已存在称呼,已存在,1,1,1990-01-01,命中存量\n' >>"$CSV_FILE"
printf '1234567890,错误称呼,错误行,1,1,,\n' >>"$CSV_FILE"
printf '13900000001,合法称呼,合法成员,1,1,1990-01-01,冒烟导入\n' >>"$CSV_FILE"

PREVIEW_RESP="$(curl -s -X POST "$BASE_URL/api/member_batch/imports" \
  -H "Authorization: Bearer $TOKEN" -F "file=@${CSV_FILE}")"
expect_code "$PREVIEW_RESP" 200 "上传预览业务码"
BATCH_ID="$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.id')"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.total_rows')" "3" "预览总行数"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.skipped_rows')" "1" "预览跳过行数"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.failed_rows')" "1" "预览失败行数"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.success_rows')" "1" "预览可导入行数"
SKIP_REASON="$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.rows[] | select(.phone=="13800000000") | .error_msg')"
expect_contains "$SKIP_REASON" "手机号已存在" "已存在号的原因文案"
FAIL_REASON="$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.rows[] | select(.phone=="1234567890") | .error_msg')"
expect_contains "$FAIL_REASON" "手机号格式错误" "格式非法号的原因文案"
# 预览态 MUST NOT 写账户与成员。
RESP="$(api "$TOKEN" GET '/api/accounts/check-phone?phone=13900000001')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.matched')" "false" "预览不新建账户"

echo "==> [5/8] 确认导入：新建账户与首位成员，批次转已确认..."
RESP="$(api "$TOKEN" POST "/api/member_batch/imports/${BATCH_ID}/confirm")"
expect_code "$RESP" 200 "确认导入"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.batch.status')" "2" "批次状态为已确认"
MEMBER_LIST="$(api "$TOKEN" GET '/api/members?page=1&page_size=10&phone_last_four=0001')"
expect_eq "$(printf '%s' "$MEMBER_LIST" | jq -r '.data.total')" "1" "导入后成员可查"
IMPORT_MEMBER_ID="$(printf '%s' "$MEMBER_LIST" | jq -r '.data.list[0].id')"
expect_eq "$(printf '%s' "$MEMBER_LIST" | jq -r '.data.list[0].name')" "合法成员" "导入成员姓名"
# 二次确认 MUST 被拒（证明批次状态已落为已确认）。
RESP="$(api "$TOKEN" POST "/api/member_batch/imports/${BATCH_ID}/confirm")"
expect_code "$RESP" 400 "已确认批次重复确认应被拒"
expect_contains "$(printf '%s' "$RESP" | jq -r '.message')" "该批次已确认导入" "重复确认的原因文案"

echo "==> [6/8] 导出：xlsx 可下载、手机号脱敏、无完整 11 位号..."
EXPORT_CODE="$(curl -s -o "$EXPORT_FILE" -w '%{http_code}' \
  "$BASE_URL/api/member_batch/export" -H "Authorization: Bearer $TOKEN")"
expect_eq "$EXPORT_CODE" "200" "导出 HTTP 状态码"
expect_pk "$EXPORT_FILE" "导出文件"
if unzip -l "$EXPORT_FILE" | grep -q 'xl/sharedStrings.xml'; then
  EXPORT_TEXT="$(unzip -p "$EXPORT_FILE" xl/sharedStrings.xml)"
else
  echo "❌ 导出文件既无 sharedStrings.xml，无法校验单元格内容" >&2
  exit 1
fi
expect_contains "$EXPORT_TEXT" "138****0000" "手机号脱敏（138****0000）"
expect_contains "$EXPORT_TEXT" "139****0001" "导入成员手机号脱敏（139****0001）"
if printf '%s' "$EXPORT_TEXT" | grep -Eq '1[3-9][0-9]{9}'; then
  echo "❌ 导出内容 MUST NOT 含完整 11 位手机号" >&2
  printf '%s' "$EXPORT_TEXT" | grep -E '1[3-9][0-9]{9}' >&2
  exit 1
fi

echo "==> [7/8] 批量编辑：统一设关系=配偶..."
RESP="$(api "$TOKEN" PUT /api/member_batch/batch-edit "{\"ids\":[${IMPORT_MEMBER_ID}],\"relation\":2}")"
expect_code "$RESP" 200 "批量编辑"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.updated_count')" "1" "批量编辑 updated_count"
RESP="$(api "$TOKEN" GET "/api/members?page=1&page_size=10&phone_last_four=0001")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[0].relation')" "2" "批量编辑后关系已变为配偶"
# 禁用字段 MUST 拒绝整批，且不修改任何行。
RESP="$(api "$TOKEN" PUT /api/member_batch/batch-edit "{\"ids\":[${IMPORT_MEMBER_ID}],\"name\":\"改名\"}")"
expect_code "$RESP" 400 "禁用字段应被拒"
expect_contains "$(printf '%s' "$RESP" | jq -r '.message')" "不允许批量修改" "禁用字段的原因文案"
RESP="$(api "$TOKEN" GET "/api/members?page=1&page_size=10&phone_last_four=0001")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[0].name')" "合法成员" "禁用字段被拒后姓名未变"

echo "==> [8/8] 权限门禁：只有 members:view / 无 members 权限..."
PERMS="$(api "$TOKEN" GET /api/permissions/all)"
expect_code "$PERMS" 200 "权限清单"
PERM_VIEW="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="members:view") | .id' | head -n1)"
PERM_OTHER="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="service_items:view") | .id' | head -n1)"
if [[ -z "$PERM_VIEW" || -z "$PERM_OTHER" ]]; then
  echo "❌ 未取到 members:view 或 service_items:view 权限 id（VIEW=${PERM_VIEW} OTHER=${PERM_OTHER}）" >&2
  exit 1
fi

RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟只读客户档案","code":"smoke_member_view","description":"smoke","sort":98}')"
expect_code "$RESP" 200 "建只读角色"
ROLE_VIEW="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_VIEW}/assign" "{\"permission_ids\":[${PERM_VIEW}]}")"
expect_code "$RESP" 200 "只读角色绑 members:view"

RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟无客户档案权限","code":"smoke_member_none","description":"smoke","sort":97}')"
expect_code "$RESP" 200 "建无客户档案权限角色"
ROLE_NONE="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_NONE}/assign" "{\"permission_ids\":[${PERM_OTHER}]}")"
expect_code "$RESP" 200 "无客户档案权限角色绑其它权限"

RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_member_viewer\",\"password\":\"smoke123456\",\"real_name\":\"只读用户\",\"status\":1,\"role_ids\":[${ROLE_VIEW}]}")"
expect_code "$RESP" 200 "建只读用户"
RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_member_none\",\"password\":\"smoke123456\",\"real_name\":\"无权限用户\",\"status\":1,\"role_ids\":[${ROLE_NONE}]}")"
expect_code "$RESP" 200 "建无权限用户"

TOKEN_VIEW="$(login smoke_member_viewer smoke123456)"
TOKEN_NONE="$(login smoke_member_none smoke123456)"
if [[ -z "$TOKEN_VIEW" || -z "$TOKEN_NONE" ]]; then
  echo "❌ 受限用户登录失败（VIEW=${TOKEN_VIEW} NONE=${TOKEN_NONE}）" >&2
  exit 1
fi

# 只有 members:view：模板与导出 MUST 可用（spec：两入口依赖 members:view），写入类 MUST 403。
VIEW_TEMPLATE_CODE="$(curl -s -o "$TMP_DIR/viewer_template.xlsx" -w '%{http_code}' \
  "$BASE_URL/api/member_batch/template" -H "Authorization: Bearer $TOKEN_VIEW")"
expect_eq "$VIEW_TEMPLATE_CODE" "200" "只读用户下载模板 HTTP 状态码"
expect_pk "$TMP_DIR/viewer_template.xlsx" "只读用户模板文件"

VIEW_EXPORT_CODE="$(curl -s -o "$TMP_DIR/viewer_export.xlsx" -w '%{http_code}' \
  "$BASE_URL/api/member_batch/export" -H "Authorization: Bearer $TOKEN_VIEW")"
expect_eq "$VIEW_EXPORT_CODE" "200" "只读用户导出 HTTP 状态码"
expect_pk "$TMP_DIR/viewer_export.xlsx" "只读用户导出文件"

expect_eq "$(http_code_json "$TOKEN_VIEW" PUT /api/member_batch/batch-edit "{\"ids\":[${IMPORT_MEMBER_ID}],\"relation\":1}")" "403" "只读用户批量编辑应 403"
expect_eq "$(http_code_json "$TOKEN_VIEW" POST "/api/member_batch/imports/${BATCH_ID}/confirm")" "403" "只读用户确认导入应 403"
VIEW_UPLOAD_CODE="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE_URL/api/member_batch/imports" \
  -H "Authorization: Bearer $TOKEN_VIEW" -F "file=@${CSV_FILE}")"
expect_eq "$VIEW_UPLOAD_CODE" "403" "只读用户上传预览应 403"
RESP="$(api "$TOKEN_VIEW" PUT /api/member_batch/batch-edit "{\"ids\":[${IMPORT_MEMBER_ID}],\"relation\":1}")"
expect_code "$RESP" 403 "只读用户批量编辑响应体 code"

# 无 members 权限：模板与导出 MUST 403 且不返回文件内容。
NONE_TEMPLATE_CODE="$(curl -s -o /dev/null -w '%{http_code}' \
  "$BASE_URL/api/member_batch/template" -H "Authorization: Bearer $TOKEN_NONE")"
expect_eq "$NONE_TEMPLATE_CODE" "403" "无权限用户下载模板 HTTP 状态码"
NONE_EXPORT_CODE="$(curl -s -o /dev/null -w '%{http_code}' \
  "$BASE_URL/api/member_batch/export" -H "Authorization: Bearer $TOKEN_NONE")"
expect_eq "$NONE_EXPORT_CODE" "403" "无权限用户导出 HTTP 状态码"

# 只读用户的批量编辑 MUST NOT 改动任何行（403 之后回查关系未被改回 1）。
RESP="$(api "$TOKEN" GET "/api/members?page=1&page_size=10&phone_last_four=0001")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[0].relation')" "2" "403 后成员关系未被修改"

# 已存在客户与已导入成员都在（证明链路数据自洽）。
expect_eq "$(api "$TOKEN" GET "/api/accounts/check-phone?phone=13900000001" | jq -r '.data.matched')" "true" "确认导入后账户可查"
if [[ -z "$EXIST_ACCOUNT_ID" || -z "$EXIST_MEMBER_ID" ]]; then
  echo "❌ 已存在客户的账户/成员 id 解析失败" >&2
  exit 1
fi

echo "✅ 客户档案批量操作全链路冒烟通过"
