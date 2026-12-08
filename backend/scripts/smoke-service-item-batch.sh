#!/usr/bin/env bash
# 服务项目批量操作全链路冒烟（openspec/changes/add-service-item-batch-ops 批次 8）。
#
# 链路：登录 → 系统种子 14 项 → 模板下载（表头）→ 上传预览（逐行判定）
#       → 确认导入（新增 / 改价 / 失败行不写入）→ 导出（跟随筛选、表头同源）
#       → 权限门禁（只有 view / 无 view / 只有 edit 缺 create）
#
# 每次运行都在全新的临时 db 上跑，故「清理自身数据」由临时库天然保证，
# 连续执行两次都应退出码 0。任何断言失败 MUST 以非 0 退出，不允许软处理。
set -euo pipefail

for cmd in jq curl unzip go; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "❌ 需要 $cmd（macOS: brew install $cmd）" >&2
    exit 1
  fi
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/service_item_batch_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/service_item_batch.db"
BIN_FILE="$TMP_DIR/backend"
SERVER_LOG="$TMP_DIR/server.log"
CSV_FILE="$TMP_DIR/service_item_import.csv"
CSV_EDIT_FILE="$TMP_DIR/service_item_import_edit.csv"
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

echo "==> 构建后端（${BACKEND_DIR}）..."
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

expect_absent() { # expect_absent <haystack> <needle> <desc>
  local hay="$1" needle="$2" desc="${3:-未命名断言}"
  if printf '%s' "$hay" | grep -qF -- "$needle"; then
    echo "❌ ${desc}：不应包含「${needle}」" >&2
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

xlsx_text() { # xlsx_text <file> -> 所有单元格文本（表头与内容都在 sharedStrings）
  local file="$1"
  # 优先 sharedStrings（模板与导出的文案都在这里）；缺失时退回 worksheet。
  # 不用 `unzip -l | grep -q`：set -o pipefail 下 grep 提前退出会让 unzip 收到
  # SIGPIPE 返回非 0，把「存在 sharedStrings」误判成不存在。
  unzip -p "$file" xl/sharedStrings.xml 2>/dev/null || unzip -p "$file" 'xl/worksheets/*.xml'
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

echo "==> [2/8] 断言系统默认种子 14 项..."
SEED_LIST="$(api "$TOKEN" GET '/api/service_items?page=1&page_size=100')"
expect_code "$SEED_LIST" 200 "服务项目列表"
expect_eq "$(printf '%s' "$SEED_LIST" | jq -r '.data.total')" "14" "系统默认项目数"
expect_contains "$(printf '%s' "$SEED_LIST" | jq -r '.data.list[].name')" "男士精剪" "种子含「男士精剪」"
expect_contains "$(printf '%s' "$SEED_LIST" | jq -r '.data.list[].name')" "修眉" "种子含「修眉」"
SEED_PRICE="$(printf '%s' "$SEED_LIST" | jq -r '.data.list[] | select(.name=="男士精剪") | .price_cents')"
expect_eq "$SEED_PRICE" "6800" "种子「男士精剪」价格为 6800 分"

echo "==> [3/8] 下载导入模板（断言 xlsx 头与 6 列表头）..."
TEMPLATE_CODE="$(curl -s -o "$TEMPLATE_FILE" -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/template" -H "Authorization: Bearer $TOKEN")"
expect_eq "$TEMPLATE_CODE" "200" "模板下载 HTTP 状态码"
expect_pk "$TEMPLATE_FILE" "模板文件"
TEMPLATE_TEXT="$(xlsx_text "$TEMPLATE_FILE")"
for header in "项目名称" "分类" "价格(元)" "时长(分钟)" "状态" "排序"; do
  expect_contains "$TEMPLATE_TEXT" "$header" "模板表头含「${header}」"
done

echo "==> [4/8] 上传预览：已存在改价 / 空项目名 / 新项目..."
printf '\xEF\xBB\xBF项目名称,分类,价格(元),时长(分钟),状态,排序\n' >"$CSV_FILE"
printf '男士精剪,剪发,75.00,,\n' >>"$CSV_FILE"
printf ',剪发,58.00,,\n' >>"$CSV_FILE"
printf '男士空气烫,烫染,388.00,120,上架,20\n' >>"$CSV_FILE"

PREVIEW_RESP="$(curl -s -X POST "$BASE_URL/api/service_item_batch/imports" \
  -H "Authorization: Bearer $TOKEN" -F "file=@${CSV_FILE}")"
expect_code "$PREVIEW_RESP" 200 "上传预览业务码"
BATCH_ID="$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.id')"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.total_rows')" "3" "预览总行数"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.success_rows')" "2" "预览可导入行数"
expect_eq "$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.batch.failed_rows')" "1" "预览失败行数"
FAIL_REASON="$(printf '%s' "$PREVIEW_RESP" | jq -r '.data.rows[] | select(.result==2) | .error_msg')"
expect_contains "$FAIL_REASON" "项目名称不能为空" "空项目名的原因文案"
# 预览态 MUST NOT 写入服务项目。
RESP="$(api "$TOKEN" GET '/api/service_items?page=1&page_size=100')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "14" "预览不新建项目"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[] | select(.name=="男士精剪") | .price_cents')" "6800" "预览不改价"

echo "==> [5/8] 确认导入：新增 1 项、改价 1 项、失败行不写入..."
RESP="$(api "$TOKEN" POST "/api/service_item_batch/imports/${BATCH_ID}/confirm")"
expect_code "$RESP" 200 "确认导入"
LIST_AFTER="$(api "$TOKEN" GET '/api/service_items?page=1&page_size=100')"
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '.data.total')" "15" "确认后新增 1 项"
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '.data.list[] | select(.name=="男士精剪") | .price_cents')" "7500" "已存在项目改价 6800→7500"
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '.data.list[] | select(.name=="男士精剪") | .duration_minutes')" "45" "留空列保持原值（时长 45）"
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '.data.list[] | select(.name=="男士空气烫") | .price_cents')" "38800" "新项目价格 388.00 元→38800 分"
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '.data.list[] | select(.name=="男士空气烫") | .category')" "烫染" "新项目分类"
# 空项目名行 MUST NOT 落库（空名不产生项目）。
expect_eq "$(printf '%s' "$LIST_AFTER" | jq -r '[.data.list[] | select(.name=="")] | length')" "0" "空项目名未写入"
# 二次确认 MUST 被拒。
RESP="$(api "$TOKEN" POST "/api/service_item_batch/imports/${BATCH_ID}/confirm")"
expect_code "$RESP" 400 "已确认批次重复确认应被拒"
expect_contains "$(printf '%s' "$RESP" | jq -r '.message')" "该批次已确认导入" "重复确认的原因文案"

echo "==> [6/8] 导出：xlsx、表头与模板同源、只含筛选分类..."
EXPORT_CODE="$(curl -s -o "$EXPORT_FILE" -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/export?category=%E5%89%AA%E5%8F%91" -H "Authorization: Bearer $TOKEN")"
expect_eq "$EXPORT_CODE" "200" "导出 HTTP 状态码"
expect_pk "$EXPORT_FILE" "导出文件"
EXPORT_TEXT="$(xlsx_text "$EXPORT_FILE")"
for header in "项目名称" "分类" "价格(元)" "时长(分钟)" "状态" "排序"; do
  expect_contains "$EXPORT_TEXT" "$header" "导出表头含「${header}」（与模板一致）"
done
expect_contains "$EXPORT_TEXT" "男士精剪" "导出含剪发项目「男士精剪」"
expect_absent "$EXPORT_TEXT" "深层护理" "导出不含护理分类项目"
expect_contains "$EXPORT_TEXT" "上架" "导出状态列为中文标签"

echo "==> [7/8] 权限门禁：只有 view / 无 view / 只有 edit 缺 create..."
PERMS="$(api "$TOKEN" GET /api/permissions/all)"
expect_code "$PERMS" 200 "权限清单"
PERM_VIEW="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="service_items:view") | .id' | head -n1)"
PERM_EDIT="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="service_items:edit") | .id' | head -n1)"
PERM_OTHER="$(printf '%s' "$PERMS" | jq -r '.data[] | select(.code=="members:view") | .id' | head -n1)"
if [[ -z "$PERM_VIEW" || -z "$PERM_EDIT" || -z "$PERM_OTHER" ]]; then
  echo "❌ 未取到权限 id（VIEW=${PERM_VIEW} EDIT=${PERM_EDIT} OTHER=${PERM_OTHER}）" >&2
  exit 1
fi

RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟只读服务项目","code":"smoke_service_item_view","description":"smoke","sort":96}')"
expect_code "$RESP" 200 "建只读角色"
ROLE_VIEW="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_VIEW}/assign" "{\"permission_ids\":[${PERM_VIEW}]}")"
expect_code "$RESP" 200 "只读角色绑 service_items:view"

RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟无服务项目权限","code":"smoke_service_item_none","description":"smoke","sort":95}')"
expect_code "$RESP" 200 "建无服务项目权限角色"
ROLE_NONE="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_NONE}/assign" "{\"permission_ids\":[${PERM_OTHER}]}")"
expect_code "$RESP" 200 "无服务项目权限角色绑其它权限"

RESP="$(api "$TOKEN" POST /api/roles '{"name":"冒烟编辑服务项目","code":"smoke_service_item_edit","description":"smoke","sort":94}')"
expect_code "$RESP" 200 "建编辑角色"
ROLE_EDIT="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api "$TOKEN" POST "/api/permissions/role/${ROLE_EDIT}/assign" "{\"permission_ids\":[${PERM_EDIT}]}")"
expect_code "$RESP" 200 "编辑角色只绑 service_items:edit"

RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_service_item_viewer\",\"password\":\"smoke123456\",\"real_name\":\"只读用户\",\"status\":1,\"role_ids\":[${ROLE_VIEW}]}")"
expect_code "$RESP" 200 "建只读用户"
RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_service_item_none\",\"password\":\"smoke123456\",\"real_name\":\"无权限用户\",\"status\":1,\"role_ids\":[${ROLE_NONE}]}")"
expect_code "$RESP" 200 "建无权限用户"
RESP="$(api "$TOKEN" POST /api/users "{\"username\":\"smoke_service_item_editor\",\"password\":\"smoke123456\",\"real_name\":\"编辑用户\",\"status\":1,\"role_ids\":[${ROLE_EDIT}]}")"
expect_code "$RESP" 200 "建编辑用户"

TOKEN_VIEW="$(login smoke_service_item_viewer smoke123456)"
TOKEN_NONE="$(login smoke_service_item_none smoke123456)"
TOKEN_EDIT="$(login smoke_service_item_editor smoke123456)"
if [[ -z "$TOKEN_VIEW" || -z "$TOKEN_NONE" || -z "$TOKEN_EDIT" ]]; then
  echo "❌ 受限用户登录失败（VIEW=${TOKEN_VIEW} NONE=${TOKEN_NONE} EDIT=${TOKEN_EDIT}）" >&2
  exit 1
fi

# 只有 view：模板与导出 MUST 200，写入类 MUST 403。
VIEW_TEMPLATE_CODE="$(curl -s -o "$TMP_DIR/viewer_template.xlsx" -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/template" -H "Authorization: Bearer $TOKEN_VIEW")"
expect_eq "$VIEW_TEMPLATE_CODE" "200" "只读用户下载模板 HTTP 状态码"
expect_pk "$TMP_DIR/viewer_template.xlsx" "只读用户模板文件"

VIEW_EXPORT_CODE="$(curl -s -o "$TMP_DIR/viewer_export.xlsx" -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/export" -H "Authorization: Bearer $TOKEN_VIEW")"
expect_eq "$VIEW_EXPORT_CODE" "200" "只读用户导出 HTTP 状态码"
expect_pk "$TMP_DIR/viewer_export.xlsx" "只读用户导出文件"

VIEW_UPLOAD_CODE="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE_URL/api/service_item_batch/imports" \
  -H "Authorization: Bearer $TOKEN_VIEW" -F "file=@${CSV_FILE}")"
expect_eq "$VIEW_UPLOAD_CODE" "403" "只读用户上传预览应 403"
expect_eq "$(http_code_json "$TOKEN_VIEW" POST "/api/service_item_batch/imports/${BATCH_ID}/confirm")" "403" "只读用户确认导入应 403"

# 无 view：模板与导出 MUST 403。
NONE_TEMPLATE_CODE="$(curl -s -o /dev/null -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/template" -H "Authorization: Bearer $TOKEN_NONE")"
expect_eq "$NONE_TEMPLATE_CODE" "403" "无权限用户下载模板 HTTP 状态码"
NONE_EXPORT_CODE="$(curl -s -o /dev/null -w '%{http_code}' \
  "$BASE_URL/api/service_item_batch/export" -H "Authorization: Bearer $TOKEN_NONE")"
expect_eq "$NONE_EXPORT_CODE" "403" "无权限用户导出 HTTP 状态码"
NONE_UPLOAD_CODE="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE_URL/api/service_item_batch/imports" \
  -H "Authorization: Bearer $TOKEN_NONE" -F "file=@${CSV_FILE}")"
expect_eq "$NONE_UPLOAD_CODE" "403" "无权限用户上传预览应 403"

# 只有 edit（缺 create）：预览 200，确认 403（确认须同时具备 create + edit）。
# 用不同内容的文件，避免命中「该文件已导入过」。
printf '\xEF\xBB\xBF项目名称,分类,价格(元),时长(分钟),状态,排序\n' >"$CSV_EDIT_FILE"
printf '编辑用户新建项目,造型,28.00,30,上架,30\n' >>"$CSV_EDIT_FILE"
EDIT_PREVIEW="$(curl -s -X POST "$BASE_URL/api/service_item_batch/imports" \
  -H "Authorization: Bearer $TOKEN_EDIT" -F "file=@${CSV_EDIT_FILE}")"
expect_code "$EDIT_PREVIEW" 200 "只有 edit 的用户上传预览业务码"
EDIT_BATCH_ID="$(printf '%s' "$EDIT_PREVIEW" | jq -r '.data.batch.id')"
expect_eq "$(http_code_json "$TOKEN_EDIT" POST "/api/service_item_batch/imports/${EDIT_BATCH_ID}/confirm")" "403" "只有 edit 的用户确认导入应 403"

echo "==> [8/8] 收尾自洽：确认被拒后没有新增..._"
LIST_FINAL="$(api "$TOKEN" GET '/api/service_items?page=1&page_size=100')"
expect_eq "$(printf '%s' "$LIST_FINAL" | jq -r '.data.total')" "15" "403 后项目数未变"

echo "✅ 服务项目批量操作全链路冒烟通过"
