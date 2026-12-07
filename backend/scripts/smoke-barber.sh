#!/usr/bin/env bash
# 理发店业务全链路冒烟（openspec/changes/barber-core 批次 10）。
#
# 链路：登记新客 → 储值充值 → 开单（储值+现金组合） → 校验余额与积分 → 次卡购买与扣次
#       → 整单退款 → 导入预览 → 确认导入 → 回滚
#
# 每次运行都在全新的临时 db 上跑，因此「清理自身产生的数据」由临时库天然保证，
# 连续执行两次都应退出码 0。
set -euo pipefail

if ! command -v jq >/dev/null 2>&1; then
  echo "❌ 需要 jq 解析响应（macOS: brew install jq）" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/barber_smoke_XXXXXX)"
DB_FILE="$TMP_DIR/barber.db"
BIN_FILE="$TMP_DIR/barber"
SERVER_LOG="$TMP_DIR/server.log"
CSV_FILE="$TMP_DIR/import.csv"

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

expect_eq() { # expect_eq <actual> <want> <desc>
  local actual="$1" want="$2" desc="${3:-未命名断言}"
  if [[ "$actual" != "$want" ]]; then
    echo "❌ ${desc}：期望 ${want}，实际 $actual" >&2
    exit 1
  fi
}

account_field() { # account_field <account_id> <field>
  api GET "/api/accounts/$1" | jq -r ".data.$2"
}

# ============================================================================
echo "==> [1/16] 建服务项目「剪发」128 元..."
RESP="$(api POST /api/service_items '{"name":"冒烟剪发","category":"洗剪吹","price_cents":12800,"duration_minutes":30,"sort":1}')"
expect_code "$RESP" 200 "建服务项目"
ITEM_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"

echo "==> [2/16] 登记新客..."
RESP="$(api POST /api/accounts '{"phone":"13900000001","member_name":"冒烟客户","relation":1,"source_channel":1}')"
expect_code "$RESP" 200 "登记新客"
ACCOUNT_ID="$(printf '%s' "$RESP" | jq -r '.data.account_id')"
MEMBER_ID="$(printf '%s' "$RESP" | jq -r '.data.member_id')"

echo "==> [3/16] 建发型师账号（开单必填 stylist_id）..."
RESP="$(api POST /api/users '{"username":"smoke_stylist","password":"smoke123456","real_name":"冒烟发型师","status":1}')"
expect_code "$RESP" 200 "建发型师账号"
STYLIST_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
RESP="$(api GET /api/stylists)"
expect_code "$RESP" 200 "发型师候选列表"
if ! printf '%s' "$RESP" | jq -e --argjson id "$STYLIST_ID" '.data.list | map(.id) | index($id) != null' >/dev/null; then
  echo "❌ 发型师候选列表未包含新建的发型师" >&2
  echo "$RESP" >&2
  exit 1
fi

echo "==> [4/16] 储值充值：本金 1000 元 + 赠送 100 元..."
RESP="$(api POST /api/recharges "{\"account_id\":${ACCOUNT_ID},\"member_id\":${MEMBER_ID},\"principal_cents\":100000,\"gift_cents\":10000,\"pay_method\":2,\"share_notified\":true}")"
expect_code "$RESP" 200 "储值充值"
expect_eq "$(account_field "$ACCOUNT_ID" principal_balance_cents)" "100000" "充值后本金余额"
expect_eq "$(account_field "$ACCOUNT_ID" gift_balance_cents)" "10000" "充值后赠送金余额"

echo "==> [5/16] 开单结算：储值 100 元 + 现金 28 元（应收 128 元）..."
RESP="$(api POST /api/orders/checkout "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID},\"order_source\":1,\"items\":[{\"item_id\":${ITEM_ID},\"qty\":1}],\"payments\":[{\"method\":4,\"amount_cents\":10000},{\"method\":1,\"amount_cents\":2800}]}")"
expect_code "$RESP" 200 "开单结算"
# checkout 直接返回订单对象（controllers.CreateBarberOrderAndPay）
ORDER_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
# 支付拆分合计 MUST 等于实收：储值支付由系统拆成本金/赠送金两行，不得重复登记原行
RESP="$(api GET "/api/orders/${ORDER_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq '[.data.payments[].amount_cents] | add')" \
  "$(printf '%s' "$RESP" | jq -r '.data.order.paid_cents')" "支付拆分合计等于实收"

echo "==> [6/16] 校验余额与积分变动（储值 100 元由赠送金全额支付，本金不动）..."
expect_eq "$(account_field "$ACCOUNT_ID" principal_balance_cents)" "100000" "开单后本金余额"
expect_eq "$(account_field "$ACCOUNT_ID" gift_balance_cents)" "0" "开单后赠送金余额"
# 积分 = 消费 128 分（每元 1 分）+ 首单奖励 50 分
expect_eq "$(account_field "$ACCOUNT_ID" points_balance)" "178" "开单后积分余额"

echo "==> [7/16] 购买次卡 5 次..."
RESP="$(api POST /api/cards "{\"account_id\":${ACCOUNT_ID},\"member_id\":${MEMBER_ID},\"item_id\":${ITEM_ID},\"total_times\":5,\"price_cents\":50000}")"
expect_code "$RESP" 200 "购买次卡"
CARD_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"

echo "==> [8/16] 次卡扣次开单：剪发 2 次全额次卡支付..."
RESP="$(api POST /api/orders/checkout "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID},\"order_source\":1,\"items\":[{\"item_id\":${ITEM_ID},\"qty\":2}],\"payments\":[{\"method\":6,\"amount_cents\":0,\"card_id\":${CARD_ID},\"card_times\":2}]}")"
expect_code "$RESP" 200 "次卡开单"
RESP="$(api GET "/api/cards?page=1&page_size=10&account_id=${ACCOUNT_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[0].remaining_times')" "3" "次卡剩余次数"

echo "==> [9/16] 整单退款（退回储值 + 扣回积分）..."
RESP="$(api POST "/api/orders/${ORDER_ID}/refund" '{"reason":"冒烟测试退款"}')"
expect_code "$RESP" 200 "整单退款"
expect_eq "$(account_field "$ACCOUNT_ID" principal_balance_cents)" "100000" "退款后本金余额"
expect_eq "$(account_field "$ACCOUNT_ID" gift_balance_cents)" "10000" "退款后赠送金余额"
# 整单退款只扣回「该订单」发放的积分（178 分）；步骤 7 次卡订单发放的 256 分不受影响
expect_eq "$(account_field "$ACCOUNT_ID" points_balance)" "256" "退款后积分余额"

echo "==> [10/16] 存量导入：模板下载 → 上传预览 → 确认导入..."
TEMPLATE_CODE="$(curl -s -o "$TMP_DIR/template.csv" -w '%{http_code}' \
  "$BASE_URL/api/import_batches/template" -H "Authorization: Bearer $TOKEN")"
expect_eq "$TEMPLATE_CODE" "200" "模板下载"
if ! grep -q "账户手机号" "$TMP_DIR/template.csv"; then
  echo "❌ 模板内容未含表头「账户手机号」" >&2
  exit 1
fi

printf '\xEF\xBB\xBF账户手机号,账户称呼,储值本金余额(分),储值赠送金余额(分),积分余额,备注\n' >"$CSV_FILE"
printf '13900000002,导入客户,50000,10000,300,冒烟导入\n' >>"$CSV_FILE"
printf 'badphone,错误行,0,0,0,\n' >>"$CSV_FILE"

RESP="$(curl -s -X POST "$BASE_URL/api/import_batches/upload" \
  -H "Authorization: Bearer $TOKEN" -F "file=@$CSV_FILE")"
expect_code "$RESP" 200 "上传预览"
BATCH_ID="$(printf '%s' "$RESP" | jq -r '.data.batch.id')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.batch.success_rows')" "1" "预览通过行数"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.batch.failed_rows')" "1" "预览失败行数"
# 预览态 MUST NOT 写账户：该手机号此时应查不到
RESP="$(api GET '/api/accounts/check-phone?phone=13900000002')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.matched')" "false" "预览态不产生账户"

RESP="$(api POST "/api/import_batches/${BATCH_ID}/confirm" '{"overwrite_mode":1}')"
expect_code "$RESP" 200 "确认导入"
RESP="$(api GET '/api/accounts/check-phone?phone=13900000002')"
IMPORT_ACCOUNT_ID="$(printf '%s' "$RESP" | jq -r '.data.account.id')"
expect_eq "$(account_field "$IMPORT_ACCOUNT_ID" principal_balance_cents)" "50000" "导入后本金余额"
expect_eq "$(account_field "$IMPORT_ACCOUNT_ID" points_balance)" "300" "导入后积分余额"

echo "==> [11/16] 回滚导入批次..."
RESP="$(api POST "/api/import_batches/${BATCH_ID}/rollback")"
expect_code "$RESP" 200 "回滚导入"
expect_eq "$(account_field "$IMPORT_ACCOUNT_ID" principal_balance_cents)" "0" "回滚后本金余额"
expect_eq "$(account_field "$IMPORT_ACCOUNT_ID" points_balance)" "0" "回滚后积分余额"

echo "==> [12/16] 发型师必填 + 订单部分退款（按比例回滚、只允许一次）..."
# 12.1 不传 stylist_id 必须被拒（业务码 400），且不产生订单
RESP="$(api POST /api/orders/checkout "{\"member_id\":${MEMBER_ID},\"order_source\":1,\"items\":[{\"item_id\":${ITEM_ID},\"qty\":1}],\"payments\":[{\"method\":1,\"amount_cents\":12800}]}")"
expect_code "$RESP" 400 "开单未选发型师应被拒"

# 12.2 现金全额开单（不涉及储值，便于单独断言比例回滚）
RESP="$(api POST /api/orders/checkout "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID},\"order_source\":1,\"items\":[{\"item_id\":${ITEM_ID},\"qty\":1}],\"payments\":[{\"method\":1,\"amount_cents\":12800}]}")"
expect_code "$RESP" 200 "现金开单"
ORDER2_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
ORDER2_POINTS="$(printf '%s' "$RESP" | jq -r '.data.points_earned')"

POINTS_BEFORE="$(account_field "$ACCOUNT_ID" points_balance)"
RESP="$(api GET "/api/orders/${ORDER2_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.stylist_name')" "冒烟发型师" "订单详情带发型师姓名"

# 12.3 按金额部分退款 40 元：积分按 40/128 比例扣回，状态置为「部分退款」
RESP="$(api POST "/api/orders/${ORDER2_ID}/partial-refund" '{"amount_cents":4000,"reason":"冒烟部分退款","refund_mode":2}')"
expect_code "$RESP" 200 "部分退款"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.status')" "5" "订单状态应为部分退款"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.refunded_cents')" "4000" "订单已退金额"

WANT_ROLLED="$(jq -n --argjson p "$ORDER2_POINTS" '((($p * 4000) + 6400) / 12800 | floor)')"
POINTS_AFTER="$(account_field "$ACCOUNT_ID" points_balance)"
expect_eq "$((POINTS_BEFORE - POINTS_AFTER))" "$WANT_ROLLED" "部分退款按比例扣回积分"

RESP="$(api GET "/api/orders/${ORDER2_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.refunds | length')" "1" "退款记录条数"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.refunds[0].refund_mode')" "2" "退款方式应为按金额"

# 12.4 一张订单只允许一次部分退款
RESP="$(api POST "/api/orders/${ORDER2_ID}/partial-refund" '{"amount_cents":1000,"reason":"重复部分退款","refund_mode":2}')"
expect_code "$RESP" 400 "重复部分退款应被拒"

echo "==> [13/16] 充值退款：只退本金、只退一次、等级不下调..."
RESP="$(api POST /api/recharges "{\"account_id\":${ACCOUNT_ID},\"member_id\":${MEMBER_ID},\"principal_cents\":50000,\"gift_cents\":5000,\"pay_method\":2,\"share_notified\":true}")"
expect_code "$RESP" 200 "二次充值"
RECHARGE2_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"
LEVEL_BEFORE="$(account_field "$ACCOUNT_ID" level)"

RESP="$(api POST "/api/recharges/${RECHARGE2_ID}/refund" '{"amount_cents":20000,"reason":"冒烟充值退款"}')"
expect_code "$RESP" 200 "充值退款"
expect_eq "$(account_field "$ACCOUNT_ID" principal_balance_cents)" "130000" "退款后本金余额（100000+50000-20000）"
expect_eq "$(account_field "$ACCOUNT_ID" gift_balance_cents)" "15000" "赠送金不随退款扣回"
expect_eq "$(account_field "$ACCOUNT_ID" level)" "$LEVEL_BEFORE" "退款后等级不下调"

RESP="$(api POST "/api/recharges/${RECHARGE2_ID}/refund" '{"amount_cents":1000,"reason":"重复退款"}')"
expect_code "$RESP" 400 "重复充值退款应被拒"

echo "==> [14/16] 订单导出：密码二次验证 + xlsx 内容..."
EXPORT_CODE="$(curl -s -o "$TMP_DIR/orders.xlsx" -w '%{http_code}' \
  "$BASE_URL/api/orders/export?page=1&page_size=10" \
  -H "Authorization: Bearer $TOKEN" -H 'X-Confirm-Password: admin123')"
expect_eq "$EXPORT_CODE" "200" "导出订单（密码正确）"
if [[ "$(head -c 2 "$TMP_DIR/orders.xlsx")" != "PK" ]]; then
  echo "❌ 导出文件不是 xlsx（缺少 PK 头）" >&2
  exit 1
fi

BAD_CODE="$(curl -s -o /dev/null -w '%{http_code}' \
  "$BASE_URL/api/orders/export?page=1&page_size=10" \
  -H "Authorization: Bearer $TOKEN" -H 'X-Confirm-Password: wrong-password')"
expect_eq "$BAD_CODE" "403" "导出订单（密码错误应 403）"

echo "==> [15/16] 理发记录：创建、照片同意门禁、签名读取、9 张上限、回收站..."

# 15.1 创建记录（服务项目 + 发型师必填）
RESP="$(api POST /api/haircut_records "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID},\"service_item_ids\":[${ITEM_ID}],\"style_tags\":[\"短发\"],\"duration_minutes\":60,\"satisfaction\":5,\"formula\":\"7/0 + 6/1\"}")"
expect_code "$RESP" 200 "创建理发记录"
HAIRCUT_ID="$(printf '%s' "$RESP" | jq -r '.data.id')"

# 15.2 必填校验
RESP="$(api POST /api/haircut_records "{\"member_id\":${MEMBER_ID},\"service_item_ids\":[${ITEM_ID}]}")"
expect_code "$RESP" 400 "缺发型师应被拒"
RESP="$(api POST /api/haircut_records "{\"member_id\":${MEMBER_ID},\"stylist_id\":${STYLIST_ID}}")"
expect_code "$RESP" 400 "缺服务项目应被拒"

# 15.3 列表可查、带成员名与项目名
RESP="$(api GET "/api/haircut_records?member_id=${MEMBER_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "1" "理发记录列表条数"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.list[0].service_item_text')" "冒烟剪发" "列表项目名"

# 15.4 未取得照片使用同意时拒绝上传
PNG_FILE="$TMP_DIR/photo.png"
printf 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==' | base64 -d > "$PNG_FILE"
RESP="$(curl -s -X POST "$BASE_URL/api/haircut_records/${HAIRCUT_ID}/photos" \
  -H "Authorization: Bearer $TOKEN" -F "files=@${PNG_FILE};type=image/png")"
expect_code "$RESP" 400 "无照片同意应被拒"
if ! printf '%s' "$RESP" | jq -r '.message' | grep -q "照片使用同意"; then
  echo "❌ 无同意拒绝的提示应说明照片使用同意" >&2
  exit 1
fi

# 15.5 写入照片使用同意后上传成功
RESP="$(api POST "/api/members/${MEMBER_ID}/consents" "{\"account_id\":${ACCOUNT_ID},\"consent_type\":4,\"method\":\"口头确认\"}")"
expect_code "$RESP" 200 "写入照片使用同意留痕"
RESP="$(curl -s -X POST "$BASE_URL/api/haircut_records/${HAIRCUT_ID}/photos" \
  -H "Authorization: Bearer $TOKEN" -F "files=@${PNG_FILE};type=image/png")"
expect_code "$RESP" 200 "上传照片"
PHOTO_ID="$(printf '%s' "$RESP" | jq -r '.data.list[0].id')"
PHOTO_URL="$(printf '%s' "$RESP" | jq -r '.data.list[0].url')"

# 15.6 签名 URL 可读取；篡改签名 401
HTTP_CODE="$(curl -s -o "$TMP_DIR/photo_downloaded.png" -w '%{http_code}' "$BASE_URL${PHOTO_URL}")"
expect_eq "$HTTP_CODE" "200" "签名 URL 读取照片"
if ! file "$TMP_DIR/photo_downloaded.png" | grep -qi "PNG"; then
  echo "❌ 下载内容不是 PNG" >&2
  exit 1
fi
TAMPERED="$(printf '%s' "$PHOTO_URL" | sed 's/sig=./sig=0/')"
HTTP_CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL${TAMPERED}")"
expect_eq "$HTTP_CODE" "401" "篡改签名应 401"

# 15.7 单条记录最多 9 张
for _ in $(seq 1 8); do
  curl -s -X POST "$BASE_URL/api/haircut_records/${HAIRCUT_ID}/photos" \
    -H "Authorization: Bearer $TOKEN" -F "files=@${PNG_FILE};type=image/png" >/dev/null
done
RESP="$(curl -s -X POST "$BASE_URL/api/haircut_records/${HAIRCUT_ID}/photos" \
  -H "Authorization: Bearer $TOKEN" -F "files=@${PNG_FILE};type=image/png")"
expect_code "$RESP" 400 "第 10 张照片应被拒"
RESP="$(api GET "/api/haircut_records/${HAIRCUT_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.photo_count')" "9" "照片计数应为 9"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.cover_photo_id')" "$PHOTO_ID" "首张应为封面"

# 15.8 删除需二次确认，删除后默认列表不可见，回收站可见并可恢复
RESP="$(api DELETE "/api/haircut_records/${HAIRCUT_ID}" '{}')"
expect_code "$RESP" 400 "未确认删除应被拒"
RESP="$(api DELETE "/api/haircut_records/${HAIRCUT_ID}" '{"confirm":true}')"
expect_code "$RESP" 200 "确认删除"
RESP="$(api GET "/api/haircut_records?member_id=${MEMBER_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "0" "删除后默认列表为空"
RESP="$(api GET "/api/haircut_records/recycle")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "1" "回收站应有 1 条"
RESP="$(api POST "/api/haircut_records/${HAIRCUT_ID}/restore")"
expect_code "$RESP" 200 "从回收站恢复"
RESP="$(api GET "/api/haircut_records?member_id=${MEMBER_ID}")"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.total')" "1" "恢复后列表应有 1 条"

# 16. 统计报表（openspec/changes/barber-reports）
echo "[16/16] 统计报表五张表..."
# 16.1 客户统计：成员数与成员列表一致；未实现指标必须显式 null（不能用 0 冒充）
RESP="$(api GET "/api/reports/customers?range=month&refresh=1")"
expect_code "$RESP" 200 "客户统计报表"
MEMBERS_TOTAL="$(api GET '/api/members?page=1&page_size=1' | jq -r '.data.total')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.summary[] | select(.key=="total_members") | .value')" "$MEMBERS_TOTAL" "客户统计成员数口径"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.summary[] | select(.key=="rfm") | .value')" "null" "RFM 未实现应返回 null"
if ! printf '%s' "$RESP" | jq -e '.data.summary[] | select(.key=="total_members") | .definition' >/dev/null; then
  echo "❌ 每个指标都应带口径说明 definition" >&2
  exit 1
fi

# 16.2 店铺统计：营业额 > 0 且订单数与订单列表口径一致
RESP="$(api GET "/api/reports/store?range=month&refresh=1")"
expect_code "$RESP" 200 "店铺统计报表"
if ! printf '%s' "$RESP" | jq -e '(.data.summary[] | select(.key=="revenue") | .value) > 0' >/dev/null; then
  echo "❌ 报表营业额应大于 0" >&2
  printf '%s' "$RESP" | jq '.data.summary' >&2
  exit 1
fi
# 口径：已支付订单（status=2）+ 部分退款（status=5），整单退款与取消不计
PAID_TOTAL="$(api GET '/api/orders?status=2&page=1&page_size=1' | jq -r '.data.total')"
PARTIAL_TOTAL="$(api GET '/api/orders?status=5&page=1&page_size=1' | jq -r '.data.total')"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.summary[] | select(.key=="orders") | .value')" "$((PAID_TOTAL + PARTIAL_TOTAL))" "店铺统计订单数口径（已支付+部分退款）"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.summary[] | select(.key=="appointment_rate") | .value')" "null" "预约类指标未上线应为 null"

# 16.3 新用户统计：本期至少 1 名新客，且首访二访指标齐全
RESP="$(api GET "/api/reports/new-customers?range=month&refresh=1")"
expect_code "$RESP" 200 "新用户统计报表"
if ! printf '%s' "$RESP" | jq -e '(.data.summary[] | select(.key=="new_members") | .value) >= 1' >/dev/null; then
  echo "❌ 本期应至少有 1 名新客" >&2
  exit 1
fi

# 16.4 流失统计：流失率与名单结构存在
RESP="$(api GET "/api/reports/churn?range=month&refresh=1")"
expect_code "$RESP" 200 "客户流失统计报表"
if ! printf '%s' "$RESP" | jq -e '.data.summary[] | select(.key=="churn_rate") | has("value")' >/dev/null; then
  echo "❌ 流失率指标缺失" >&2
  exit 1
fi

# 16.5 预测报表：模型版本与参与预测人数；预测日期必须不早于今天
RESP="$(api GET "/api/reports/predictions?range=month&refresh=1")"
expect_code "$RESP" 200 "预测下次到店报表"
expect_eq "$(printf '%s' "$RESP" | jq -r '.data.meta.model_version')" "v1-rule" "预测模型版本"
if ! printf '%s' "$RESP" | jq -e '(.data.summary[] | select(.key=="covered") | .value) >= 1' >/dev/null; then
  echo "❌ 应至少有 1 名成员参与预测" >&2
  exit 1
fi
TODAY="$(date +%F)"
if printf '%s' "$RESP" | jq -r '.data.list.items[0].predict_date' | awk -v t="$TODAY" '$1 < t {exit 1}'; then :; else
  echo "❌ 预测日期不应早于今天" >&2
  exit 1
fi

# 16.6 非法区间应 400
RESP="$(api GET "/api/reports/store?range=bogus")"
expect_code "$RESP" 400 "非法时间区间应被拒"

echo "✅ 理发店全链路冒烟通过"
