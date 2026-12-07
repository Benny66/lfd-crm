#!/usr/bin/env bash
# 会员偏好标签链路冒烟（openspec/changes/add-member-preference-tags 批次 6.1）。
#
# 覆盖：①五类种子清单（8 项/顺序/label==value）→ ②禁用一项后仍不再返回且不新增
#       → ③重启两次不翻倍 → ④字典页新增项进公共池且无 store_id
#       → ⑤不存在 code 业务码 404 → ⑥保存五类偏好含临时词回读一致且不回写字典
#       → ⑦二次保存覆盖为最新 → ⑧健康类禁忌三词无同意被拒、补同意后可保存
#
# 关键点：业务错误是 HTTP 200 + 业务码，断言用 .code 而非 HTTP 状态。
# 每次运行都在全新的临时 db 上跑，连续执行两次都应退出码 0。
set -euo pipefail

if ! command -v jq >/dev/null 2>&1; then
  echo "❌ 需要 jq 解析响应（macOS: brew install jq）" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/member_pref_tags_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/pref_tags.db"
BIN_FILE="$TMP_DIR/pref-tags-server"
SERVER_LOG="$TMP_DIR/server.log"

PORT="$((30000 + RANDOM % 20000))"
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

start_server() {
  BASE_BACKEND_SERVER_PORT="$PORT" \
  BASE_BACKEND_DB_DSN="$DB_FILE" \
  BASE_BACKEND_GIN_MODE=release \
  "$BIN_FILE" >"$SERVER_LOG" 2>&1 &
  SERVER_PID=$!
  local ready=0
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
}

stop_server() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
    SERVER_PID=""
  fi
}

echo "==> 首次启动服务（端口 ${PORT}，临时 db ${DB_FILE}）..."
start_server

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

# 五类 code → 期望清单（顺序即 sort 升序）
codes=(hairstyle_tags color_tags taboo_tags time_prefs service_prefs)
hairstyle_tags=(短发 长发 中长发 刘海 卷发 寸头 锁骨发 蓬松感)
color_tags=(黑色 深棕 栗色 亚麻色 金色 灰色 酒红 挑染)
taboo_tags=(头皮敏感 染膏过敏 孕期哺乳期 不做漂染 不剪短 忌含氨染膏 气味敏感 忌拉扯)
time_prefs=(工作日白天 工作日晚间 周末 上午 下午 晚上 需预约 不赶时间)
service_prefs=(安静不闲聊 喜欢聊天 指定发型师 拒绝推销 慢一点 快一点 重造型 只洗剪)

# 按 code 取启用项数组（断言响应 code=200）
dict_items() { # dict_items <code> → jq '.data' 数组文本
  local code="$1" resp
  resp="$(api GET "/api/dict/code/${code}")"
  expect_code "$resp" 200 "按 code 取字典项（${code}）"
  printf '%s' "$resp" | jq -c '.data'
}

# 校验某类的 8 项：条数、顺序、label==value、全部启用
assert_seed_list() { # assert_seed_list <code> <desc>
  local code="$1" desc="$2" data expected name arr i
  data="$(dict_items "$code")"
  expected="$(printf '%s' "$code" | tr '-' '_')"
  # 间接取同名数组的期望值
  eval "arr=(\"\${${expected}[@]}\")"
  expect_eq "$(printf '%s' "$data" | jq 'length')" "8" "${desc}：${code} 应有 8 项"
  for i in "${!arr[@]}"; do
    expect_eq "$(printf '%s' "$data" | jq -r ".[${i}].label")" "${arr[$i]}" \
      "${desc}：${code} 第 $((i+1)) 项 label（顺序）"
    expect_eq "$(printf '%s' "$data" | jq -r ".[${i}].value")" "${arr[$i]}" \
      "${desc}：${code} 第 $((i+1)) 项 value==label"
    expect_eq "$(printf '%s' "$data" | jq -r ".[${i}].status")" "1" \
      "${desc}：${code} 第 $((i+1)) 项应启用"
    expect_eq "$(printf '%s' "$data" | jq -r ".[${i}].sort")" "$((i+1))" \
      "${desc}：${code} 第 $((i+1)) 项 sort"
  done
}

# 全库字典项总数（跨所有类型）：GET /api/dict/items 的 data.total
dict_total_all() {
  api GET '/api/dict/items?page=1&page_size=1' | jq -r '.data.total'
}

# 取某 code 的字典类型 id
type_id_of() { # type_id_of <code>
  local code="$1" resp
  resp="$(api GET "/api/dict/types?keyword=${code}&page=1&page_size=50")"
  expect_code "$resp" 200 "按 keyword 查字典类型（${code}）"
  printf '%s' "$resp" | jq -r --arg c "$code" '.data.list[] | select(.code==$c) | .id'
}

MEMBER_ID=""
ACCOUNT_ID=""

# ============================================================================
echo "==> [1/8] 首次启动：五类种子各 8 项、顺序与 label==value..."
for code in "${codes[@]}"; do
  assert_seed_list "$code" "首次初始化"
done

echo "==> [2/8] 禁用一项后重启：不再返回该项，且字典项总数不增..."
# 禁用 hairstyle_tags 的第一项（短发）
DISABLE_ID="$(dict_items hairstyle_tags | jq -r '.[0].id')"
RESP="$(api PUT "/api/dict/items/${DISABLE_ID}" '{"status":0}')"
expect_code "$RESP" 200 "禁用字典项（短发）"
TOTAL_BEFORE_DISABLE="$(dict_total_all)"
stop_server
start_server
DISABLED_DATA="$(dict_items hairstyle_tags)"
expect_eq "$(printf '%s' "$DISABLED_DATA" | jq 'length')" "7" "禁用后 hairstyle_tags 只返回 7 个启用项"
expect_eq "$(printf '%s' "$DISABLED_DATA" | jq -r '[.[]|select(.label=="短发")]|length')" "0" \
  "禁用项「短发」不得出现在下拉"
expect_eq "$(dict_total_all)" "$TOTAL_BEFORE_DISABLE" "禁用+重启后字典项总数不增（禁用不删记录）"

echo "==> [3/8] 再重启两次：五类项数不翻倍..."
stop_server; start_server
stop_server; start_server
for code in "${codes[@]}"; do
  # hairstyle_tags 在第 2 步禁用了「短发」，启用项恒为 7；其余四类恒为 8。
  want="8"
  [[ "$code" == "hairstyle_tags" ]] && want="7"
  expect_eq "$(dict_items "$code" | jq 'length')" "$want" "二次重启后 ${code} 仍为 ${want} 项（不翻倍）"
done
expect_eq "$(dict_items hairstyle_tags | jq -r '[.[]|select(.label=="短发")]|length')" "0" \
  "重启多次后禁用项仍不返回（seed 不覆盖店员改动）"

echo "==> [4/8] 字典页新增项进公共池，且响应/库记录无 store_id..."
HAIRSTYLE_TYPE_ID="$(type_id_of hairstyle_tags)"
if [[ -z "$HAIRSTYLE_TYPE_ID" || "$HAIRSTYLE_TYPE_ID" == "null" ]]; then
  echo "❌ 取不到 hairstyle_tags 的字典类型 id" >&2
  exit 1
fi
RESP="$(api POST /api/dict/items "{\"dict_type_id\":${HAIRSTYLE_TYPE_ID},\"label\":\"堆叠卷\",\"value\":\"堆叠卷\",\"sort\":99}")"
expect_code "$RESP" 200 "字典项新增（堆叠卷）"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data | has("store_id")')" "false" \
  "新增项响应 MUST NOT 含 store_id"
expect_eq "$(dict_items hairstyle_tags | jq -r '[.[]|select(.label=="堆叠卷")]|length')" "1" \
  "新增项在公共池可见"
# 库记录无 store_id：按 code 取回该项，断言其 JSON 无 store_id 字段
expect_eq "$(dict_items hairstyle_tags | jq -r '[.[]|select(.label=="堆叠卷")][0] | has("store_id")')" "false" \
  "库记录对应项 MUST NOT 含 store_id 字段"

echo "==> [5/8] 不存在的 code：业务码 404、message「字典类型不存在」..."
RESP="$(api GET /api/dict/code/not_exist)"
expect_code "$RESP" 404 "不存在的 code 应返回业务码 404"
expect_message "$RESP" "字典类型不存在" "不存在 code 的提示文案"

echo "==> [6/8] 保存五类偏好（含 allow-create 临时词）回读一致，且不回写字典..."
RESP="$(api POST /api/accounts '{"phone":"13900001234","member_name":"标签冒烟","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "登记成员"
MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"
ACCOUNT_ID="$(printf '%s' "$RESP" | jq -r '.data.account_id')"
if [[ -z "$MEMBER_ID" || "$MEMBER_ID" == "null" || "$MEMBER_ID" -le 0 ]]; then
  echo "❌ 登记响应必须返回正数 member_id，实际「${MEMBER_ID}」" >&2
  exit 1
fi

TEMP_WORD="临时卷度XYZ"
SAVE_BODY="{\"hairstyle_tags\":[\"长发\",\"${TEMP_WORD}\"],\"color_tags\":[\"栗色\"],\"taboo_tags\":[\"不剪短\"],\"time_prefs\":[\"周末\"],\"service_prefs\":[\"安静不闲聊\"],\"note\":\"冒烟偏好\"}"
RESP="$(api PUT "/api/members/${MEMBER_ID}/preference" "$SAVE_BODY")"
expect_code "$RESP" 200 "保存五类偏好"
DICT_TOTAL_BEFORE_SAVE="$(dict_total_all)"
DETAIL="$(api GET "/api/members/${MEMBER_ID}")"
expect_code "$DETAIL" 200 "成员详情可查"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.hairstyle_tags|join(",")')" "长发,${TEMP_WORD}" \
  "发型标签回读含默认项与临时词且顺序一致"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.color_tags|join(",")')" "栗色" "染发标签回读一致"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.taboo_tags|join(",")')" "不剪短" "禁忌标签回读一致"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.time_prefs|join(",")')" "周末" "时间偏好回读一致"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.service_prefs|join(",")')" "安静不闲聊" "服务偏好回读一致"
# 临时词不回写字典池
expect_eq "$(dict_items hairstyle_tags | jq -r "[.[]|select(.label==\"${TEMP_WORD}\")]|length")" "0" \
  "allow-create 临时词 MUST NOT 回写字典"
expect_eq "$(dict_total_all)" "$DICT_TOTAL_BEFORE_SAVE" "保存偏好前后字典项总数不变（无字典写接口）"

echo "==> [7/8] 再保存一次不同值：覆盖为最新偏好..."
SAVE_BODY2='{"hairstyle_tags":["寸头"],"color_tags":["灰色"],"taboo_tags":["不做漂染"],"time_prefs":["晚上"],"service_prefs":["喜欢聊天"],"note":"最新偏好"}'
RESP="$(api PUT "/api/members/${MEMBER_ID}/preference" "$SAVE_BODY2")"
expect_code "$RESP" 200 "二次保存偏好"
DETAIL="$(api GET "/api/members/${MEMBER_ID}")"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.hairstyle_tags|join(",")')" "寸头" "发型标签应为最新值"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.color_tags|join(",")')" "灰色" "染发标签应为最新值"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.time_prefs|join(",")')" "晚上" "时间偏好应为最新值"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.service_prefs|join(",")')" "喜欢聊天" "服务偏好应为最新值"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.note')" "最新偏好" "备注应为最新值"
expect_eq "$(printf '%s' "$DETAIL" | jq -r '.data.preference.hairstyle_tags|index("长发") // empty')" "" \
  "旧值不得残留（偏好是覆盖而非合并）"

echo "==> [8/8] 健康类禁忌三词：无同意被拒、补 consent_type=2 后可保存..."
# 先给一个不含健康词的基线偏好，便于断言「被拒后偏好未变」
BASE_BODY='{"taboo_tags":["不剪短"],"note":"基线"}'
RESP="$(api PUT "/api/members/${MEMBER_ID}/preference" "$BASE_BODY")"
expect_code "$RESP" 200 "设置基线偏好"
BASELINE="$(api GET "/api/members/${MEMBER_ID}" | jq -c '.data.preference.taboo_tags')"

for tag in "头皮敏感" "孕期哺乳期" "忌含氨染膏"; do
  RESP="$(api PUT "/api/members/${MEMBER_ID}/preference" "{\"taboo_tags\":[\"${tag}\"]}")"
  expect_code "$RESP" 400 "无敏感同意保存「${tag}」应被拒（业务码 400）"
  expect_message "$RESP" "需先取得敏感信息单独同意" "「${tag}」被拒文案"
  expect_eq "$(api GET "/api/members/${MEMBER_ID}" | jq -c '.data.preference.taboo_tags')" "$BASELINE" \
    "「${tag}」被拒后偏好 MUST NOT 变化"
done

# 补一条 consent_type = 2 的敏感信息单独同意留痕
RESP="$(api POST "/api/members/${MEMBER_ID}/consents" "{\"account_id\":${ACCOUNT_ID},\"consent_type\":2,\"method\":\"冒烟口头告知\"}")"
expect_code "$RESP" 200 "登记敏感信息单独同意（consent_type=2）"

for tag in "头皮敏感" "孕期哺乳期" "忌含氨染膏"; do
  RESP="$(api PUT "/api/members/${MEMBER_ID}/preference" "{\"taboo_tags\":[\"${tag}\"]}")"
  expect_code "$RESP" 200 "补齐同意后保存「${tag}」应成功"
  expect_eq "$(api GET "/api/members/${MEMBER_ID}" | jq -r '.data.preference.taboo_tags|join(",")')" "$tag" \
    "「${tag}」补齐同意后应落库"
done

echo "✅ 会员偏好标签链路冒烟通过"
