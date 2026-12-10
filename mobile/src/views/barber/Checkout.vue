<template>
  <div class="page">
    <van-nav-bar title="开单结算" left-text="返回" left-arrow @click-left="router.back()" />

    <van-loading v-if="loading" class="loading" size="24px">加载中</van-loading>

    <template v-else>
      <van-cell-group inset title="会员">
        <van-cell title="成员" :value="member?.name || '-'" />
        <van-cell title="账户" :value="account?.title || '-'" />
        <van-cell title="储值可用" :value="`${yuan(storeBalance)} 元`" />
        <van-cell title="积分" :value="String(account?.points_balance ?? 0)" />
      </van-cell-group>

      <van-cell-group inset title="服务发型师（必选）">
        <van-cell
          title="发型师"
          is-link
          :value="stylistLabel"
          @click="stylistPickerVisible = true"
        />
        <van-cell v-if="!stylistId" title="" value="请选择发型师后再结算" />
      </van-cell-group>

      <van-cell-group inset title="选择项目">
        <!-- 上架项目一多就会把「支付方式」挤出首屏：限高内部滚动 + 关键字过滤，
             已选中的项目始终保留在列表里，避免过滤后看不见自己刚勾的数量 -->
        <van-field v-model="itemKeyword" placeholder="搜索项目名称" clearable />
        <div class="item-scroll">
          <van-cell
            v-for="it in filteredItems"
            :key="it.id"
            :title="it.name"
            :label="`${yuan(it.price_cents)} 元 / ${it.duration_minutes} 分钟`"
          >
            <template #right-icon>
              <van-stepper
                :model-value="qtyOf(it.id)"
                :min="0"
                :max="99"
                @change="(v) => setQty(it.id, v)"
              />
            </template>
          </van-cell>
        </div>
        <EmptyState v-if="!items.length" type="member" description="暂无上架项目" />
        <EmptyState v-else-if="!filteredItems.length" type="member" description="没有匹配的项目" :size="60" />
      </van-cell-group>

      <van-cell-group inset title="支付方式（可组合）">
        <van-cell title="应收金额" :value="`${yuan(receivable)} 元`" />
        <van-cell title="已分配" :value="`${yuan(allocated)} 元`" />
        <!-- 差额不能挂 is-link 假箭头：整行不可点时箭头会误导用户点击。
             正差额直接给「补齐」动作，负差额提示多收，让店员自己删行 -->
        <van-cell
          v-if="diff > 0"
          title="还差"
          :value="`${yuan(diff)} 元`"
          center
        >
          <template #right-icon>
            <van-button size="small" type="primary" plain @click="fillDiff">补齐</van-button>
          </template>
        </van-cell>
        <van-cell
          v-else-if="diff < 0"
          title="多收"
          :value="`${yuan(-diff)} 元`"
          label="请减少支付金额或移除多余的支付方式"
        />
      </van-cell-group>

      <van-cell-group inset title="金额拆分">
        <van-cell v-for="(p, idx) in payments" :key="idx" :title="payMethodLabel(p.method)">
          <template #right-icon>
            <van-button size="mini" type="danger" plain @click="removePayment(idx)">移除</van-button>
          </template>
        </van-cell>

        <van-field
          v-for="(p, idx) in payments"
          :key="`amt-${idx}`"
          :label="`${payMethodLabel(p.method)}金额`"
          type="number"
          :model-value="p.amount_yuan"
          :disabled="p.method === 6"
          placeholder="元"
          @update:model-value="(v) => setAmount(idx, v)"
        >
          <template #button>
            <!-- 储值不足：置灰超额输入并显示差额 -->
            <span v-if="p.method === 4 && storeShortfall > 0" class="shortfall">
              储值不足，还差 {{ yuan(storeShortfall) }} 元
            </span>
            <span v-else-if="p.method === 4 && storeOverdraft > 0" class="shortfall">
              超出可用储值 {{ yuan(storeOverdraft) }} 元
            </span>
          </template>
        </van-field>

        <!-- 次卡支付需选卡并填次数 -->
        <van-cell v-for="(p, idx) in cardPayments" :key="`card-${idx}`" title="选择次卡" is-link @click="openCardPicker(idx)">
          <template #value>
            {{ p.card_id ? cardLabel(p.card_id) : '点击选择' }}
          </template>
        </van-cell>
        <van-field
          v-for="(p, idx) in cardPayments"
          :key="`times-${idx}`"
          label="扣减次数"
          type="number"
          :model-value="p.card_times"
          @update:model-value="(v) => (p.card_times = Number(v || 0))"
        />

        <!-- 五个支付方式原来挤在一行 24px 高的按钮里，375px 屏上拇指必然点错：
             改成 2 列网格，按钮高度 44px，储值/次卡各自带可用性说明 -->
        <div class="pay-grid">
          <van-button
            v-for="p in payActions"
            :key="p.method"
            size="normal"
            plain
            type="primary"
            class="pay-btn"
            :disabled="p.disabled"
            @click="addPayment(p.method)"
          >
            {{ p.label }}
          </van-button>
        </div>
      </van-cell-group>

      <van-cell-group inset title="其他">
        <van-field v-model="remark" label="备注" placeholder="可选" />
      </van-cell-group>

      <div class="submit-bar">
        <van-button block type="primary" :loading="submitting" :disabled="!canSubmit" @click="handleSubmit">
          确认结算（{{ yuan(receivable) }} 元）
        </van-button>
      </div>
    </template>

    <van-popup v-model:show="cardPickerVisible" position="bottom" round>
      <van-cell-group title="选择次卡">
        <van-cell
          v-for="c in pickerCards"
          :key="c.id"
          :title="`${c.item_name}（剩 ${c.remaining_times} 次）`"
          :label="c.card_no"
          is-link
          @click="pickCard(c)"
        />
        <EmptyState v-if="!pickerCards.length" type="member" description="本单项目暂无可用的次卡" />
      </van-cell-group>
    </van-popup>

    <van-popup v-model:show="stylistPickerVisible" position="bottom" round>
      <van-picker
        title="选择发型师"
        :columns="stylistColumns"
        @confirm="pickStylist"
        @cancel="stylistPickerVisible = false"
      />
      <EmptyState v-if="!stylistColumns.length" type="member" description="暂无可选发型师" />
    </van-popup>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import {
  createBarberOrderAndPay,
  getBarberCardList,
  getBarberMember,
  getBarberServiceItemList,
  getBarberStylistList,
} from '@/api'
import { payMethodLabel, toCents, yuan } from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const submitting = ref(false)
const member = ref(null)
const account = ref(null)
const items = ref([])
const cards = ref([])
const remark = ref('')
const itemKeyword = ref('')
const qtyMap = reactive({})
const payments = ref([])
const cardPickerVisible = ref(false)
const pendingCardIdx = ref(-1)

// 发型师必选：后端 createOrderTx 会拒 stylist_id = 0，这里提前在提交按钮上禁用。
const stylists = ref([])
const stylistId = ref(0)
const stylistPickerVisible = ref(false)
const stylistColumns = computed(() =>
  stylists.value.map((s) => ({ text: s.real_name, value: s.id })),
)
const stylistLabel = computed(
  () => stylists.value.find((s) => s.id === stylistId.value)?.real_name || '点击选择',
)

function pickStylist(event) {
  const option = event?.selectedOptions?.[0]
  if (option) stylistId.value = option.value
  stylistPickerVisible.value = false
}

const storeBalance = computed(
  () => (account.value?.principal_balance_cents || 0) + (account.value?.gift_balance_cents || 0),
)

const orderItems = computed(() =>
  items.value
    .filter((it) => qtyMap[it.id] > 0)
    .map((it) => ({ item_id: it.id, qty: qtyMap[it.id], discount_cents: 0 })),
)

// 过滤时保留已选项目：否则店员搜了别的词，自己刚加的数量就从列表里消失，
// 只能靠底部应收金额猜到选了什么。
const filteredItems = computed(() => {
  const kw = itemKeyword.value.trim()
  if (!kw) return items.value
  return items.value.filter((it) => qtyMap[it.id] > 0 || (it.name || '').includes(kw))
})

// 支付方式按钮：把「能不能点」的原因交给禁用状态，不用店员自己试。
const payActions = computed(() => [
  { method: 1, label: '+ 现金', disabled: false },
  { method: 2, label: '+ 微信', disabled: false },
  { method: 3, label: '+ 支付宝', disabled: false },
  { method: 4, label: '+ 储值', disabled: storeBalance.value <= 0 },
  { method: 6, label: '+ 次卡', disabled: !cards.value.length },
])

const receivable = computed(() =>
  orderItems.value.reduce((sum, li) => {
    const it = items.value.find((i) => i.id === li.item_id)
    return sum + (it ? it.price_cents * li.qty : 0)
  }, 0),
)

const allocated = computed(() =>
  payments.value.reduce((sum, p) => sum + toCents(p.amount_yuan), 0),
)

const diff = computed(() => receivable.value - allocated.value)

// 储值不足提示：只要选了储值支付且余额覆盖不了应收，就提示还差多少（spec 要求）。
// 这是提示而非阻断——差额由其它支付方式补齐后仍可提交。
const storeShortfall = computed(() => {
  if (!payments.value.some((p) => p.method === 4)) return 0
  if (diff.value === 0) return 0 // 差额已由其它支付方式补齐，不再提示
  return Math.max(0, receivable.value - storeBalance.value)
})

// 储值行金额不得超过可用余额（后端也会拒，这里提前给出可提交的判断）。
const storeOverdraft = computed(() => {
  const storePay = payments.value.filter((p) => p.method === 4).reduce((s, p) => s + toCents(p.amount_yuan), 0)
  return Math.max(0, storePay - storeBalance.value)
})

const cardPayments = computed(() =>
  payments.value.map((p, idx) => ({ ...p, idx })).filter((p) => p.method === 6),
)

const canSubmit = computed(
  () => orderItems.value.length > 0 && diff.value === 0 && storeOverdraft.value === 0 && stylistId.value > 0,
)

function qtyOf(id) {
  return qtyMap[id] || 0
}

function setQty(id, v) {
  qtyMap[id] = Number(v || 0)
}

function addPayment(method) {
  const remain = Math.max(0, diff.value)
  payments.value.push({
    method,
    // 储值行默认填「剩余应收」但不超余额，避免店员手输
    amount_yuan: method === 6 ? 0 : Number(yuan(method === 4 ? Math.min(remain, storeBalance.value) : remain)),
    card_id: 0,
    card_times: 0,
  })
}

function removePayment(idx) {
  payments.value.splice(idx, 1)
}

// 补齐差额：优先加到最后一笔非次卡支付上（店员刚加的那笔），没有可用行就补一笔现金。
// 次卡行的金额由项目小计推算，不能随手改。
function fillDiff() {
  const remain = diff.value
  if (remain <= 0) return
  const target = [...payments.value].reverse().find((p) => p.method !== 6)
  if (target) {
    target.amount_yuan = Number((Number(target.amount_yuan || 0) + yuan(remain)).toFixed(2))
    return
  }
  addPayment(1)
}

function setAmount(idx, v) {
  payments.value[idx].amount_yuan = Number(v || 0)
}

function cardLabel(cardId) {
  const c = cards.value.find((x) => x.id === cardId)
  return c ? `${c.item_name}（剩 ${c.remaining_times} 次）` : '-'
}

// 次卡金额口径与后端 validateCardPayments 一致：取卡绑定项目在订单中的明细小计
// （单价 × 数量），后端用 matched.SubtotalCents 计入合计并校验总额；前端不折算就永远凑不平差额。
function cardSubtotalCents(card) {
  if (!card) return 0
  const li = orderItems.value.find((x) => x.item_id === card.item_id)
  const it = items.value.find((x) => x.id === card.item_id)
  if (!li || !it) return 0
  return it.price_cents * li.qty
}

// 可用卡 = 账户有效卡 ∩ 绑定项目在订单中 ∩ 未被其它次卡行占用。
function availableCardsFor(idx) {
  const taken = payments.value
    .filter((p, i) => i !== idx && p.method === 6 && p.card_id)
    .map((p) => p.card_id)
  return cards.value.filter(
    (c) => !taken.includes(c.id) && orderItems.value.some((li) => li.item_id === c.item_id),
  )
}

const pickerCards = computed(() => availableCardsFor(pendingCardIdx.value))

function openCardPicker(idx) {
  pendingCardIdx.value = idx
  cardPickerVisible.value = true
}

function pickCard(card) {
  const p = payments.value[pendingCardIdx.value]
  if (!p) return
  p.card_id = card.id
  // 后端要求整行核销（明细数量 === 扣减次数），次数锁定为明细数量。
  const li = orderItems.value.find((x) => x.item_id === card.item_id)
  p.card_times = li ? li.qty : 0
  p.amount_yuan = Number(yuan(cardSubtotalCents(card)))
  cardPickerVisible.value = false
}

// 项目数量变化或取消勾选后，次卡行的金额/次数必须跟着重算，项目没了就清空该行。
watch(
  orderItems,
  (list) => {
    payments.value.forEach((p) => {
      if (p.method !== 6 || !p.card_id) return
      const card = cards.value.find((c) => c.id === p.card_id)
      if (!card) return
      const li = list.find((x) => x.item_id === card.item_id)
      if (!li) {
        p.card_id = 0
        p.card_times = 0
        p.amount_yuan = 0
        return
      }
      p.card_times = li.qty
      p.amount_yuan = Number(yuan(cardSubtotalCents(card)))
    })
  },
  { deep: true },
)

async function fetchContext() {
  loading.value = true
  try {
    const memberId = route.query.member_id
    const [detail, itemList, cardList, stylistList] = await Promise.all([
      getBarberMember(memberId),
      getBarberServiceItemList({ page: 1, page_size: 100, status: 1 }),
      getBarberCardList({ page: 1, page_size: 50, account_id: 0, status: 1 }),
      getBarberStylistList(),
    ])
    member.value = detail.data.member
    account.value = detail.data.account
    items.value = itemList.data.list || []
    stylists.value = stylistList.data.list || []
    // 只保留该账户的有效次卡
    const all = cardList.data.list || []
    cards.value = all.filter((c) => c.account_id === detail.data.account.id && c.remaining_times > 0)
  } finally {
    loading.value = false
  }
}

async function handleSubmit() {
  submitting.value = true
  try {
    const res = await createBarberOrderAndPay({
      member_id: member.value.id,
      stylist_id: stylistId.value,
      order_source: 1,
      remark: remark.value,
      items: orderItems.value,
      payments: payments.value.map((p) => ({
        method: p.method,
        amount_cents: toCents(p.amount_yuan),
        card_id: p.card_id,
        card_times: p.card_times,
      })),
    })
    showToast({ message: '结算成功', position: 'top' })
    // 流程内结算页是 replace 进来的，这里再 replace 成客户详情：
    // 历史上只剩「来源 tab + 客户详情」，返回即回到来源 tab（通常是首页）。
    router.replace({
      name: 'BarberMemberDetail',
      params: { id: member.value.id },
      query: route.query.from ? { from: route.query.from } : {},
    })
    return res
  } finally {
    submitting.value = false
  }
}

onMounted(fetchContext)
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
  padding-bottom: 80px;
}
.loading {
  padding: 32px 0;
  text-align: center;
}
/* 项目列表限高：支付区不能被十几个服务项目推到屏幕外 */
.item-scroll {
  max-height: 45vh;
  overflow-y: auto;
  -webkit-overflow-scrolling: touch;
}
.pay-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  padding: 12px 16px;
}
.pay-btn {
  height: 44px;
  font-size: 14px;
}
/* 5 个按钮排 2 列时最后一格跨满，避免右下角留一块空白 */
.pay-grid .pay-btn:last-child:nth-child(odd) {
  grid-column: span 2;
}
.shortfall {
  color: var(--van-danger-color);
  font-size: 12px;
}
.submit-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  padding: 12px 16px;
  background: #fff;
}
</style>
