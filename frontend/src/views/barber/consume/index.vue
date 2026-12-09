<template>
  <div class="consume-page">
    <el-card shadow="never">
      <template #header>
        <div class="card-header" data-tour="consume-header">
          <span>{{ isEdit ? '编辑消费' : '一次消费' }}</span>
          <el-button @click="router.back()">返回</el-button>
        </div>
      </template>

      <el-alert
        v-if="isEdit"
        class="mb12"
        :type="itemsLocked ? 'info' : 'warning'"
        :closable="false"
        show-icon
        :title="itemsLocked
          ? '已支付订单：只能修改备注与理发档案，项目与金额已锁定'
          : '待支付订单：可修改项目、数量与折扣；成员、发型师和支付方式不可换'"
      />

      <el-form :model="form" label-width="100px" v-loading="pageLoading">
        <el-divider content-position="left">基本信息</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="成员" required>
              <MemberSelect
                v-model="form.member_id"
                free-search
                :auto-select-sole="false"
                placeholder="输入姓名搜索成员"
                :disabled="isEdit"
                @change="onMemberChange"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="发型师" required>
              <el-select
                v-model="form.stylist_id"
                filterable
                placeholder="请选择发型师"
                :disabled="isEdit"
                style="width: 100%"
              >
                <el-option
                  v-for="s in stylists"
                  :key="s.id"
                  :label="s.real_name || s.username"
                  :value="s.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="订单来源">
              <el-select v-model="form.order_source" :disabled="isEdit" style="width: 100%">
                <el-option
                  v-for="o in ORDER_SOURCE_OPTIONS"
                  :key="o.value"
                  :label="o.label"
                  :value="o.value"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="备注">
              <el-input v-model="form.remark" maxlength="500" placeholder="可选" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-divider content-position="left">服务项目</el-divider>
        <el-table :data="serviceRows" border size="small" data-tour="consume-services">
          <el-table-column label="选择" width="60">
            <template #default="{ row }">
              <el-checkbox v-model="row.checked" :disabled="itemsLocked" />
            </template>
          </el-table-column>
          <el-table-column prop="name" label="项目" min-width="140" />
          <el-table-column label="单价(元)" width="100">
            <template #default="{ row }">{{ yuan(row.price_cents) }}</template>
          </el-table-column>
          <el-table-column label="数量" width="130">
            <template #default="{ row }">
              <el-input-number
                v-model="row.qty"
                :min="0"
                :max="99"
                size="small"
                :disabled="itemsLocked || !row.checked"
              />
            </template>
          </el-table-column>
          <el-table-column label="折扣(元)" width="130">
            <template #default="{ row }">
              <el-input-number
                v-model="row.discount_yuan"
                :min="0"
                :precision="2"
                size="small"
                :disabled="itemsLocked || !row.checked"
              />
            </template>
          </el-table-column>
        </el-table>

        <el-divider content-position="left">支付方式拆分</el-divider>
        <el-alert
          v-if="isEdit"
          class="mb12"
          type="info"
          :closable="false"
          show-icon
          title="支付方式与金额在订单保存后不可修改；如需换支付方式，请取消订单后重新开单"
        />
        <template v-else>
        <div class="pay-toolbar" data-tour="consume-payments">
          <el-button
            v-for="m in PAY_METHODS"
            :key="m"
            size="small"
            plain
            :disabled="isEdit"
            @click="addPayment(m)"
          >
            +{{ payMethodLabel(m) }}
          </el-button>
        </div>
        <el-table :data="form.payments" border size="small">
          <el-table-column label="支付方式" width="140">
            <template #default="{ row }">
              <el-select v-model="row.method" size="small" :disabled="isEdit" @change="onPayMethodChange(row)">
                <el-option v-for="m in PAY_METHODS" :key="m" :label="payMethodLabel(m)" :value="m" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="金额(元)" width="140">
            <template #default="{ row }">
              <el-input-number
                v-model="row.amount_yuan"
                :min="0"
                :precision="2"
                size="small"
                :disabled="isEdit || row.method === 6"
              />
            </template>
          </el-table-column>
          <el-table-column label="次卡与次数" min-width="220">
            <template #default="{ row }">
              <template v-if="row.method === 6">
                <el-select
                  v-model="row.card_id"
                  size="small"
                  :disabled="isEdit"
                  placeholder="选择次卡"
                  style="width: 130px"
                  @change="onCardSelect(row)"
                >
                  <el-option
                    v-for="c in cardsForRow(row)"
                    :key="c.id"
                    :label="`${c.item_name}（剩 ${c.remaining_times}）`"
                    :value="c.id"
                  />
                </el-select>
                <el-input-number
                  v-model="row.card_times"
                  :min="1"
                  size="small"
                  class="ml8"
                  :disabled="isEdit || !!row.card_id"
                />
              </template>
              <span v-else class="muted">-</span>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="80">
            <template #default="{ $index }">
              <el-button link type="danger" :disabled="isEdit" @click="form.payments.splice($index, 1)">
                移除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        </template>
        <div class="amount-bar">
          <span>应收：{{ yuan(receivable) }} 元</span>
          <span>已分配：{{ yuan(allocated) }} 元</span>
          <span :class="diff === 0 ? 'ok' : 'warn'">差额：{{ yuan(Math.abs(diff)) }} 元</span>
        </div>

        <el-divider content-position="left">理发档案</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="服务日期">
              <el-date-picker
                v-model="form.service_date"
                type="datetime"
                value-format="YYYY-MM-DD HH:mm:ss"
                placeholder="留空则取当前时间"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="发型标签">
              <el-select
                v-model="form.style_tags"
                multiple
                filterable
                allow-create
                default-first-option
                placeholder="输入后回车"
                style="width: 100%"
              >
                <el-option v-for="t in ['短发', '长发', '染发', '烫发']" :key="t" :label="t" :value="t" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="染膏配方">
              <el-input v-model="form.formula" maxlength="500" placeholder="如 7/0 + 6/1 比例 2:1" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="耗时(分)">
              <el-input-number v-model="form.duration_minutes" :min="0" :max="600" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="满意度">
              <el-select v-model="form.satisfaction" style="width: 100%">
                <el-option
                  v-for="o in SATISFACTION_OPTIONS"
                  :key="o.value"
                  :label="o.label"
                  :value="o.value"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="客户反馈">
              <el-input v-model="form.feedback" maxlength="300" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <div class="submit-bar" data-tour="consume-submit">
        <el-button type="primary" :loading="submitting" :disabled="!canSubmit" @click="handleSubmit">
          {{ isEdit ? '保存修改' : '确认消费' }}
        </el-button>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  createConsume,
  getBarberCardList,
  getBarberHaircutList,
  getBarberOrder,
  getBarberServiceItemList,
  getBarberStylistList,
  updateConsume,
} from '@/api'
import MemberSelect from '@/components/MemberSelect.vue'
import {
  ORDER_SOURCE_OPTIONS,
  SATISFACTION_OPTIONS,
  payMethodLabel,
  toCents,
  yuan,
} from '@/utils/barber'

// 与移动端 Checkout 一致：现金 / 微信 / 支付宝 / 储值 / 次卡（赠送金行由服务端按配置拆分）。
const PAY_METHODS = [1, 2, 3, 4, 6]

const route = useRoute()
const router = useRouter()

const pageLoading = ref(false)
const submitting = ref(false)
const isEdit = ref(false)
const editOrderId = ref(0)
// 编辑态订单原状态：1=待支付。只有待支付能改项目/数量/折扣，已支付只留备注与档案。
const editStatus = ref(0)
const itemsLocked = computed(() => isEdit.value && editStatus.value !== 1)
const stylists = ref([])
const serviceItems = ref([])
const serviceRows = ref([])
const allCards = ref([])
const memberAccountId = ref(0)

const form = reactive({
  member_id: 0,
  stylist_id: 0,
  order_source: 1,
  remark: '',
  payments: [],
  service_date: '',
  style_tags: [],
  formula: '',
  duration_minutes: 0,
  satisfaction: 0,
  feedback: '',
})

const selectedServices = computed(() => serviceRows.value.filter((r) => r.checked && r.qty > 0))
const receivable = computed(() =>
  selectedServices.value.reduce(
    (sum, r) => sum + Math.max(0, r.price_cents * r.qty - toCents(r.discount_yuan)),
    0,
  ),
)
const allocated = computed(() => form.payments.reduce((sum, p) => sum + toCents(p.amount_yuan), 0))
const diff = computed(() => receivable.value - allocated.value)
const availableCards = computed(() =>
  allCards.value.filter((c) => !memberAccountId.value || c.account_id === memberAccountId.value),
)

// 次卡支付金额口径与后端 validateCardPayments 一致：取卡绑定项目在订单中的明细小计
// （单价 × 数量 − 行折扣），后端用 matched.SubtotalCents 计入合计并校验总额，前端均摊售价会必然 400。
function cardSubtotalCents(card) {
  if (!card) return 0
  const row = selectedServices.value.find((r) => r.id === card.item_id)
  if (!row) return 0
  return Math.max(0, row.price_cents * row.qty - toCents(row.discount_yuan))
}

// 可用卡 = 账户有效卡 ∩ 绑定项目在订单中 ∩ 未被其它次卡行占用。
function cardsForRow(row) {
  const taken = form.payments
    .filter((p) => p !== row && p.method === 6 && p.card_id > 0)
    .map((p) => p.card_id)
  return availableCards.value.filter(
    (c) => !taken.includes(c.id) && selectedServices.value.some((r) => r.id === c.item_id),
  )
}

function onCardSelect(row) {
  const card = availableCards.value.find((c) => c.id === row.card_id)
  if (!card) {
    row.amount_yuan = 0
    row.card_times = 0
    return
  }
  const subtotal = cardSubtotalCents(card)
  const svc = selectedServices.value.find((r) => r.id === card.item_id)
  // 后端要求整行核销（明细数量 === 扣减次数），次数直接锁定为明细数量。
  row.card_times = svc ? svc.qty : 0
  row.amount_yuan = Number(yuan(subtotal))
  if (subtotal <= 0) {
    ElMessage.warning('次卡绑定项目不在本单，或该行金额为 0，请先选择项目与数量')
  }
}

// 项目数量/勾选变化后，已选次卡行的金额与次数必须跟着重算（次数 == 明细数量）；
// 项目被取消勾选时清空该次卡行，避免提交出必然失败的请求。
watch(
  selectedServices,
  (rows) => {
    form.payments.forEach((p) => {
      if (p.method !== 6 || !p.card_id) return
      const card = availableCards.value.find((c) => c.id === p.card_id)
      if (!card) return
      const row = rows.find((r) => r.id === card.item_id)
      if (!row) {
        p.card_id = 0
        p.card_times = 0
        p.amount_yuan = 0
        return
      }
      p.card_times = row.qty
      p.amount_yuan = Number(yuan(cardSubtotalCents(card)))
    })
  },
  { deep: true },
)
const canSubmit = computed(() => {
  if (pageLoading.value || submitting.value) return false
  if (isEdit.value) return form.member_id > 0 && (itemsLocked.value || selectedServices.value.length > 0)
  return (
    form.member_id > 0 &&
    form.stylist_id > 0 &&
    selectedServices.value.length > 0 &&
    diff.value === 0
  )
})

function makeServiceRow(it, original) {
  const oi = original?.find((x) => x.item_id === it.id)
  return {
    id: it.id,
    name: it.name,
    price_cents: it.price_cents,
    checked: !!oi,
    qty: oi ? oi.qty : 0,
    discount_yuan: oi ? Number(yuan(oi.discount_cents || 0)) : 0,
  }
}

// MemberSelect 的 change 直接回传成员对象（含 account_id），省掉按 id 回查详情的一次请求
function onMemberChange(member) {
  memberAccountId.value = member?.account_id || 0
}

function addPayment(method) {
  const remain = Math.max(0, diff.value)
  form.payments.push({
    method,
    amount_yuan: method === 6 ? 0 : Number(yuan(remain)),
    card_id: 0,
    card_times: 0,
  })
}

function onPayMethodChange(row) {
  row.card_id = 0
  row.card_times = 0
  if (row.method === 6) {
    row.amount_yuan = 0
    return
  }
  const others = form.payments.reduce(
    (sum, p) => (p === row ? sum : sum + toCents(p.amount_yuan)),
    0,
  )
  row.amount_yuan = Number(yuan(Math.max(0, receivable.value - others)))
}

async function loadForEdit(id) {
  pageLoading.value = true
  try {
    const [orderRes, haircutRes] = await Promise.all([
      getBarberOrder(id),
      getBarberHaircutList({ order_id: id, page: 1, page_size: 10 }),
    ])
    const detail = orderRes.data || {}
    const order = detail.order || {}
    editStatus.value = order.status || 0
    form.member_id = order.member_id || 0
    form.stylist_id = order.stylist_id || 0
    form.order_source = order.order_source || 1
    form.remark = order.remark || ''
    // 金额与项目只读回填：仅用于展示，编辑 payload 不携带它们。
    serviceRows.value = serviceItems.value.map((it) => makeServiceRow(it, detail.items || []))
    form.payments = (detail.payments || []).map((p) => ({
      method: p.method,
      amount_yuan: Number(yuan(p.amount_cents || 0)),
      card_id: p.card_id || 0,
      card_times: p.card_times || 0,
    }))

    const record = (haircutRes.data?.list || [])[0]
    if (record) {
      form.service_date = record.service_date || ''
      form.style_tags = Array.isArray(record.style_tags) ? [...record.style_tags] : []
      form.formula = record.formula || ''
      form.duration_minutes = record.duration_minutes || 0
      form.satisfaction = record.satisfaction || 0
      form.feedback = record.feedback || ''
    }
    if (form.member_id) await onMemberChange(form.member_id)
  } finally {
    pageLoading.value = false
  }
}

function buildPayload(edit) {
  // 积分与余额字段一律不出现：由服务端按既有规则生成。
  const profile = {
    remark: form.remark,
    service_date: form.service_date,
    style_tags: form.style_tags,
    formula: form.formula,
    duration_minutes: Number(form.duration_minutes || 0),
    satisfaction: Number(form.satisfaction || 0),
    feedback: form.feedback,
  }
  if (edit) {
    // 已支付订单后端只认备注与档案，不发 items 避免无意义的校验往返
    if (itemsLocked.value) return profile
    return {
      ...profile,
      items: selectedServices.value.map((r) => ({
        item_id: r.id,
        qty: Number(r.qty),
        discount_cents: toCents(r.discount_yuan),
      })),
    }
  }
  return {
    member_id: Number(form.member_id),
    stylist_id: Number(form.stylist_id),
    order_source: Number(form.order_source || 1),
    ...profile,
    items: selectedServices.value.map((r) => ({
      item_id: r.id,
      qty: Number(r.qty),
      discount_cents: toCents(r.discount_yuan),
    })),
    payments: form.payments.map((p) => ({
      method: Number(p.method),
      // 次卡行金额已按明细小计折算，必须原样上报，否则后端「支付合计 ≠ 应收」会拒单。
      amount_cents: toCents(p.amount_yuan),
      card_id: Number(p.card_id || 0),
      card_times: Number(p.card_times || 0),
    })),
  }
}

async function handleSubmit() {
  submitting.value = true
  try {
    if (isEdit.value) {
      await updateConsume(editOrderId.value, buildPayload(true))
      ElMessage.success('消费已更新')
    } else {
      await createConsume(buildPayload(false))
      ElMessage.success('一次消费保存成功')
    }
    router.push({ name: 'BarberOrder' })
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  pageLoading.value = true
  try {
    const [stylistRes, itemRes, cardRes] = await Promise.all([
      getBarberStylistList(),
      getBarberServiceItemList({ page: 1, page_size: 100, status: 1 }),
      getBarberCardList({ page: 1, page_size: 100, status: 1 }),
    ])
    stylists.value = stylistRes.data?.list || []
    serviceItems.value = itemRes.data?.list || []
    serviceRows.value = serviceItems.value.map((it) => makeServiceRow(it, []))
    allCards.value = cardRes.data?.list || []
  } finally {
    pageLoading.value = false
  }

  const orderId = route.query.order_id
  if (orderId) {
    isEdit.value = true
    editOrderId.value = Number(orderId)
    await loadForEdit(editOrderId.value)
  }
})
</script>

<style scoped>
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.pay-toolbar {
  margin-bottom: 10px;
}
.amount-bar {
  display: flex;
  gap: 24px;
  padding: 10px 0;
  font-weight: 600;
}
.amount-bar .ok {
  color: #67c23a;
}
.amount-bar .warn {
  color: #e6a23c;
}
.submit-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
.ml8 {
  margin-left: 8px;
}
.muted {
  color: #909399;
}
</style>
