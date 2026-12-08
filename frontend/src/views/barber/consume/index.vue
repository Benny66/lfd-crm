<template>
  <div class="consume-page">
    <el-card shadow="never">
      <template #header>
        <div class="card-header" data-tour="consume-header">
          <span>{{ isEdit ? '编辑消费' : '一次消费' }}</span>
          <el-button @click="router.back()">返回</el-button>
        </div>
      </template>

      <el-form :model="form" label-width="100px" v-loading="pageLoading">
        <el-divider content-position="left">基本信息</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="成员" required>
              <el-select
                v-model="form.member_id"
                filterable
                placeholder="请选择成员"
                :disabled="isEdit"
                style="width: 100%"
                @change="onMemberChange"
              >
                <el-option v-for="m in members" :key="m.id" :label="m.name" :value="m.id" />
              </el-select>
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
              <el-checkbox v-model="row.checked" :disabled="isEdit" />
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
                :disabled="isEdit || !row.checked"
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
                :disabled="isEdit || !row.checked"
              />
            </template>
          </el-table-column>
        </el-table>

        <el-divider content-position="left">支付方式拆分</el-divider>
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
                >
                  <el-option
                    v-for="c in availableCards"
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
                  :disabled="isEdit"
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
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  createConsume,
  getBarberCardList,
  getBarberHaircutList,
  getBarberMember,
  getBarberMemberList,
  getBarberOrder,
  getBarberServiceItemList,
  getBarberStylistList,
  updateConsume,
} from '@/api'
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
const members = ref([])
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
const allocated = computed(() =>
  form.payments.reduce((sum, p) => sum + (p.method === 6 ? 0 : toCents(p.amount_yuan)), 0),
)
const diff = computed(() => receivable.value - allocated.value)
const availableCards = computed(() =>
  allCards.value.filter((c) => !memberAccountId.value || c.account_id === memberAccountId.value),
)
const canSubmit = computed(() => {
  if (pageLoading.value || submitting.value) return false
  if (isEdit.value) return form.member_id > 0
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

async function onMemberChange(id) {
  memberAccountId.value = 0
  if (!id) return
  try {
    const res = await getBarberMember(id)
    memberAccountId.value = res.data?.account?.id || 0
  } catch {
    memberAccountId.value = 0
  }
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
  if (row.method === 6) {
    row.amount_yuan = 0
  } else {
    row.card_id = 0
    row.card_times = 0
  }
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
  if (edit) return profile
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
      amount_cents: p.method === 6 ? 0 : toCents(p.amount_yuan),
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
    const [memberRes, stylistRes, itemRes, cardRes] = await Promise.all([
      getBarberMemberList({ page: 1, page_size: 200 }),
      getBarberStylistList(),
      getBarberServiceItemList({ page: 1, page_size: 100, status: 1 }),
      getBarberCardList({ page: 1, page_size: 100, status: 1 }),
    ])
    members.value = memberRes.data?.list || []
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
