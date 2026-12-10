<template>
  <div>
    <el-card class="search-card" shadow="never" data-tour="order-filter">
      <el-form inline>
        <el-form-item label="客户">
          <el-input
            v-model="query.keyword"
            clearable
            placeholder="姓名 / 手机号 / 账户称呼"
            style="width: 200px"
            @keyup.enter="handleSearch"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in ORDER_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="支付方式">
          <el-select v-model="query.pay_method" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="o in PAY_METHOD_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="发型师">
          <el-select v-model="query.stylist_id" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="s in stylists" :key="s.id" :label="s.real_name" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="实收金额(元)">
          <el-input-number
            v-model="query.min_paid_yuan"
            :min="0"
            :precision="2"
            controls-position="right"
            placeholder="下限"
            style="width: 120px"
          />
          <span class="range-sep">~</span>
          <el-input-number
            v-model="query.max_paid_yuan"
            :min="0"
            :precision="2"
            controls-position="right"
            placeholder="上限"
            style="width: 120px"
          />
        </el-form-item>
        <el-form-item label="日期">
          <el-date-picker
            v-model="dateRange"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
          <el-button v-if="appStore.hasPermission('orders:export')" data-tour="order-export" :disabled="appStore.demoMode" :title="appStore.demoMode ? '演示环境不开放全量导出' : ''" @click="handleExport">导出</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table :data="list" v-loading="loading" border stripe>
        <!-- 18 位单号在默认字号下会折成两行：压字号 + 禁止换行，比单纯加宽列更省横向空间 -->
        <el-table-column prop="order_no" label="订单号" min-width="160" class-name="col-order-no" show-overflow-tooltip />
        <el-table-column label="消费成员" min-width="140">
          <template #default="{ row }">
            <div>{{ row.member_name || '-' }}</div>
            <div v-if="row.account_title" class="sub-text">{{ row.account_title }}</div>
          </template>
        </el-table-column>
        <el-table-column label="发型师" min-width="100">
          <template #default="{ row }">{{ row.stylist_name || '-' }}</template>
        </el-table-column>
        <el-table-column label="应收" width="110">
          <template #default="{ row }">{{ yuan(row.receivable_cents) }}</template>
        </el-table-column>
        <el-table-column label="实收" width="110">
          <template #default="{ row }">{{ yuan(row.paid_cents) }}</template>
        </el-table-column>
        <el-table-column prop="points_earned" label="积分" width="80" />
        <el-table-column label="来源" width="110">
          <template #default="{ row }">{{ orderSourceLabel(row.order_source) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="orderStatusTag(row.status)">{{ orderStatusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="paid_at" label="支付时间" width="170" :formatter="(r) => fmtTime(r.paid_at)" />
        <el-table-column label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" data-tour="order-actions" @click="openDetail(row.id)">详情</el-button>
            <el-button link type="primary" @click="router.push({ name: 'BarberConsume', query: { order_id: row.id } })">编辑消费</el-button>
          </template>
        </el-table-column>
        <template #empty>
          <EmptyBlock type="appointment" description="这段时间没有订单，换个时间范围看看" />
        </template>
      </el-table>

      <el-pagination
        class="pagination"
        :current-page="query.page"
        :page-size="query.page_size"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="handlePageChange"
      />
    </el-card>

    <!-- 订单详情：明细、支付拆分、关联余额与积分流水 -->
    <el-drawer v-model="detailVisible" title="订单详情" :size="drawerSize">
      <div v-if="detail" v-loading="detailLoading">
        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="订单号">{{ detail.order.order_no }}</el-descriptions-item>
          <el-descriptions-item label="发型师">{{ detail.stylist_name || '-' }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag size="small" :type="orderStatusTag(detail.order.status)">
              {{ orderStatusLabel(detail.order.status) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="应收">{{ yuan(detail.order.receivable_cents) }} 元</el-descriptions-item>
          <el-descriptions-item label="实收">{{ yuan(detail.order.paid_cents) }} 元</el-descriptions-item>
          <el-descriptions-item label="折扣">{{ yuan(detail.order.discount_cents) }} 元</el-descriptions-item>
          <el-descriptions-item label="发放积分">{{ detail.order.points_earned }}</el-descriptions-item>
          <el-descriptions-item label="备注">{{ detail.order.remark || '-' }}</el-descriptions-item>
          <el-descriptions-item v-if="detail.order.refund_reason" label="退款原因">
            {{ detail.order.refund_reason }}
          </el-descriptions-item>
        </el-descriptions>

        <h4>项目明细</h4>
        <el-table :data="detail.items" border size="small">
          <el-table-column prop="item_name" label="项目" min-width="140" />
          <el-table-column prop="qty" label="数量" width="70" />
          <el-table-column label="单价" width="100">
            <template #default="{ row }">{{ yuan(row.unit_price_cents) }}</template>
          </el-table-column>
          <el-table-column label="行折扣" width="100">
            <template #default="{ row }">{{ yuan(row.discount_cents) }}</template>
          </el-table-column>
          <el-table-column label="小计" width="110">
            <template #default="{ row }">{{ yuan(row.subtotal_cents) }}</template>
          </el-table-column>
        </el-table>

        <h4>支付拆分</h4>
        <el-table :data="detail.payments" border size="small">
          <el-table-column label="方式" width="120">
            <template #default="{ row }">{{ payMethodLabel(row.method) }}</template>
          </el-table-column>
          <el-table-column label="金额" width="120">
            <template #default="{ row }">{{ yuan(row.amount_cents) }}</template>
          </el-table-column>
          <el-table-column label="次卡" min-width="200">
            <template #default="{ row }">
              <template v-if="row.card_id">
                {{ cardLabel(row.card_id) }}
              </template>
              <span v-else class="muted">-</span>
            </template>
          </el-table-column>
          <el-table-column prop="card_times" label="扣次数" width="90" />
        </el-table>

        <h4>关联余额流水</h4>
        <el-table :data="detail.balance_ledgers" border size="small">
          <el-table-column prop="ledger_no" label="流水号" min-width="150" />
          <el-table-column label="类型" width="100">
            <template #default="{ row }">{{ balanceChangeLabel(row.change_type) }}</template>
          </el-table-column>
          <el-table-column label="本金变动" width="110">
            <template #default="{ row }">{{ yuan(row.principal_change_cents) }}</template>
          </el-table-column>
          <el-table-column label="赠送金变动" width="110">
            <template #default="{ row }">{{ yuan(row.gift_change_cents) }}</template>
          </el-table-column>
        </el-table>

        <h4>关联积分流水</h4>
        <el-table :data="detail.points_ledgers" border size="small">
          <el-table-column prop="ledger_no" label="流水号" min-width="150" />
          <el-table-column label="类型" width="100">
            <template #default="{ row }">{{ pointsChangeLabel(row.change_type) }}</template>
          </el-table-column>
          <el-table-column prop="amount" label="变动" width="90" />
          <el-table-column prop="balance_after" label="变动后" width="90" />
        </el-table>

        <template v-if="detail.refunds?.length">
          <h4>退款记录</h4>
          <el-table :data="detail.refunds" border size="small">
            <el-table-column prop="refund_no" label="退款单号" min-width="150" />
            <el-table-column label="方式" width="100">
              <template #default="{ row }">{{ refundModeLabel(row.refund_mode) }}</template>
            </el-table-column>
            <el-table-column label="金额" width="110">
              <template #default="{ row }">{{ yuan(row.amount_cents) }}</template>
            </el-table-column>
            <el-table-column prop="points_rolled" label="扣回积分" width="90" />
            <el-table-column prop="reason" label="原因" min-width="140" />
            <el-table-column prop="refunded_at" label="退款时间" width="170" :formatter="(r) => fmtTime(r.refunded_at)" />
          </el-table>
        </template>

        <div v-if="detail.order.status === 2 && appStore.hasPermission('orders:refund')" class="refund-bar">
          <el-button
            type="warning"
            :disabled="hasCardPayment || appStore.demoMode"
            :title="appStore.demoMode ? '演示环境不开放退款操作' : (hasCardPayment ? '含次卡支付的订单不支持部分退款，请整单退款' : '')"
            @click="openPartialRefund"
          >
            部分退款
          </el-button>
          <el-button type="danger" :disabled="appStore.demoMode" :title="appStore.demoMode ? '演示环境不开放退款操作' : ''" @click="handleRefund">整单退款</el-button>
        </div>
      </div>
    </el-drawer>

    <!-- 部分退款：按明细行勾选或按金额输入，两种方式二选一 -->
    <el-dialog v-model="partialVisible" title="部分退款" width="640px">
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        class="mb12"
        title="一张订单只允许一次部分退款；提交后不可撤销"
      />
      <el-radio-group v-model="partialForm.refund_mode" class="mb12">
        <el-radio :value="1">按明细行勾选</el-radio>
        <el-radio :value="2">按金额输入</el-radio>
      </el-radio-group>

      <el-table
        v-if="partialForm.refund_mode === 1"
        ref="itemTableRef"
        :data="detail?.items || []"
        border
        size="small"
        @selection-change="handleItemSelection"
      >
        <el-table-column type="selection" width="50" />
        <el-table-column prop="item_name" label="项目" min-width="140" />
        <el-table-column prop="qty" label="数量" width="70" />
        <el-table-column label="小计" width="110">
          <template #default="{ row }">{{ yuan(row.subtotal_cents) }}</template>
        </el-table-column>
      </el-table>

      <el-form v-else label-width="120px">
        <el-form-item label="退款金额(元)" required>
          <el-input-number
            v-model="partialForm.amount_yuan"
            :min="0.01"
            :max="yuan(detail?.order.paid_cents || 0)"
            :precision="2"
            style="width: 200px"
          />
          <span class="range-sep">实收 {{ yuan(detail?.order.paid_cents || 0) }} 元</span>
        </el-form-item>
      </el-form>

      <el-form label-width="120px" class="mt12">
        <el-form-item label="退款原因" required>
          <el-input v-model="partialForm.reason" type="textarea" :rows="2" maxlength="200" show-word-limit />
        </el-form-item>
      </el-form>

      <el-descriptions :column="1" border size="small" class="mt12">
        <el-descriptions-item label="将退回储值">
          {{ yuan(refundPreview.store_back_cents) }} 元（本金 {{ yuan(refundPreview.principal_back_cents) }} / 赠送金 {{ yuan(refundPreview.gift_back_cents) }}）
        </el-descriptions-item>
        <el-descriptions-item label="将扣回积分">{{ refundPreview.points_rolled }}</el-descriptions-item>
      </el-descriptions>

      <template #footer>
        <el-button @click="partialVisible = false">取消</el-button>
        <el-button type="warning" :loading="submitting" :disabled="!partialAmountCents" @click="submitPartialRefund">
          确认部分退款（{{ yuan(partialAmountCents) }} 元）
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { useRouter } from 'vue-router'
import {
  exportBarberOrders,
  getBarberOrder,
  getBarberOrderList,
  getBarberStylistList,
  partialRefundBarberOrder,
  refundBarberOrder,
} from '@/api'
import { fmtTime, ORDER_STATUS_OPTIONS, PAY_METHOD_OPTIONS, balanceChangeLabel, orderSourceLabel, orderStatusLabel, orderStatusTag, payMethodLabel, pointsChangeLabel, toCents, yuan } from '@/utils/barber'
import EmptyBlock from '@/components/EmptyBlock.vue'

const appStore = useAppStore()
const router = useRouter()

// 退款方式文案（与后端 models.RefundMode* 对齐）
const REFUND_MODE_LABELS = { 1: '按明细行', 2: '按金额', 3: '整单' }
const refundModeLabel = (v) => REFUND_MODE_LABELS[v] || '-'

// 比例取整与后端 services.scaleAmount 保持一致（四舍五入）。
function scaleAmount(base, num, den) {
  if (den <= 0 || base <= 0 || num <= 0) return 0
  return Math.floor((base * num + den / 2) / den)
}

const list = ref([])
const total = ref(0)
const loading = ref(false)
const dateRange = ref([])
const stylists = ref([])
const query = reactive({
  page: 1,
  page_size: 10,
  keyword: '',
  status: null,
  pay_method: null,
  stylist_id: null,
  min_paid_yuan: null,
  max_paid_yuan: null,
  start: '',
  end: '',
})

// 次卡展示：「卡号 · 项目名」，后端 detail.card_briefs 已按 card_id 带出
function cardLabel(cardId) {
  const brief = detail.value?.card_briefs?.[cardId]
  if (!brief) return `次卡 #${cardId}`
  return `${brief.card_no} · ${brief.item_name}`
}

const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref(null)

// 部分退款弹窗状态
const partialVisible = ref(false)
const submitting = ref(false)
const itemTableRef = ref(null)
const selectedItems = ref([])
const partialForm = reactive({ refund_mode: 1, amount_yuan: 0, reason: '' })

// 列表与导出共用同一套筛选参数，避免两处口径漂移。
function buildParams() {
  return {
    page: query.page,
    page_size: query.page_size,
    keyword: query.keyword,
    status: query.status || 0,
    pay_method: query.pay_method || 0,
    stylist_id: query.stylist_id || 0,
    min_paid_cents: query.min_paid_yuan ? toCents(query.min_paid_yuan) : 0,
    max_paid_cents: query.max_paid_yuan ? toCents(query.max_paid_yuan) : 0,
    start: dateRange.value?.[0] || '',
    end: dateRange.value?.[1] || '',
  }
}

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberOrderList(buildParams())
    list.value = res.data.list || []
    total.value = res.data.total || 0
  } finally {
    loading.value = false
  }
}

async function fetchStylists() {
  if (!appStore.hasPermission('stylists:view')) return
  try {
    const res = await getBarberStylistList()
    stylists.value = res.data.list || []
  } catch {
    stylists.value = []
  }
}

function handleSearch() {
  query.page = 1
  fetchList()
}

function handleReset() {
  query.keyword = ''
  query.status = null
  query.pay_method = null
  query.stylist_id = null
  query.min_paid_yuan = null
  query.max_paid_yuan = null
  dateRange.value = []
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

// 导出走二次验证：重新输入登录密码，密码放请求头（不进 query / body）。
async function handleExport() {
  const { value: password } = await ElMessageBox.prompt(
    '导出订单明细需二次验证，请输入当前登录密码',
    '导出确认',
    { inputType: 'password', inputValidator: (v) => (v ? true : '密码必填') },
  )
  const params = buildParams()
  delete params.page
  delete params.page_size
  const res = await exportBarberOrders(params, password)
  const url = URL.createObjectURL(res.data)
  const link = document.createElement('a')
  link.href = url
  link.download = '订单明细.xlsx'
  link.click()
  URL.revokeObjectURL(url)
  ElMessage.success('导出成功')
}

async function openDetail(id) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    const res = await getBarberOrder(id)
    detail.value = res.data
  } finally {
    detailLoading.value = false
  }
}

async function handleRefund() {
  const { value: reason } = await ElMessageBox.prompt('请填写退款原因（必填）', '整单退款', {
    confirmButtonText: '确认退款',
    cancelButtonText: '取消',
    inputPlaceholder: '退款原因',
    inputValidator: (v) => (v && v.trim() ? true : '退款原因必填'),
  })
  await refundBarberOrder(detail.value.order.id, { reason })
  ElMessage.success('退款成功')
  await openDetail(detail.value.order.id)
  fetchList()
}

// ==================== 部分退款 ====================

const hasCardPayment = computed(() =>
  (detail.value?.payments || []).some((p) => p.method === 6),
)

function openPartialRefund() {
  Object.assign(partialForm, { refund_mode: 1, amount_yuan: 0, reason: '' })
  selectedItems.value = []
  partialVisible.value = true
}

function handleItemSelection(rows) {
  selectedItems.value = rows
}

// 按明细行模式下金额由所选行小计合计得出；按金额模式取输入值。
const partialAmountCents = computed(() => {
  if (partialForm.refund_mode === 1) {
    return selectedItems.value.reduce((sum, it) => sum + (it.subtotal_cents || 0), 0)
  }
  return partialForm.amount_yuan ? toCents(partialForm.amount_yuan) : 0
})

// 提交前预估回滚：与后端 PartialRefundOrder 的比例口径一致，仅作提示，以实际结果为准。
const refundPreview = computed(() => {
  const d = detail.value
  const amount = partialAmountCents.value
  if (!d || !amount) return { store_back_cents: 0, principal_back_cents: 0, gift_back_cents: 0, points_rolled: 0 }

  const paid = d.order.paid_cents || 0
  let consumedPrincipal = 0
  let consumedGift = 0
  for (const l of d.balance_ledgers || []) {
    if (l.change_type !== 2) continue // 2 = 储值消费
    consumedPrincipal -= l.principal_change_cents || 0
    consumedGift -= l.gift_change_cents || 0
  }
  const storeTotal = Math.max(0, consumedPrincipal + consumedGift)
  let storeBack = Math.min(storeTotal, scaleAmount(storeTotal, amount, paid))
  let giftBack = Math.min(consumedGift, scaleAmount(consumedGift, storeBack, storeTotal || 1))
  let principalBack = storeBack - giftBack
  if (principalBack > consumedPrincipal) {
    principalBack = consumedPrincipal
    giftBack = storeBack - principalBack
  }

  const pointsRolled = Math.min(
    d.order.points_earned || 0,
    scaleAmount(d.order.points_earned || 0, amount, paid),
  )
  return {
    store_back_cents: storeBack,
    principal_back_cents: principalBack,
    gift_back_cents: giftBack,
    points_rolled: pointsRolled,
  }
})

async function submitPartialRefund() {
  if (!partialForm.reason.trim()) {
    ElMessage.warning('退款原因必填')
    return
  }
  const amount = partialAmountCents.value
  if (!amount) {
    ElMessage.warning('请选择明细行或输入退款金额')
    return
  }
  submitting.value = true
  try {
    await partialRefundBarberOrder(detail.value.order.id, {
      amount_cents: amount,
      reason: partialForm.reason,
      refund_mode: partialForm.refund_mode,
      item_ids: partialForm.refund_mode === 1 ? selectedItems.value.map((it) => it.id) : [],
    })
    ElMessage.success('部分退款成功')
    partialVisible.value = false
    await openDetail(detail.value.order.id)
    fetchList()
  } finally {
    submitting.value = false
  }
}

// 抽屉宽度跟随视口：固定 720/640px 在窄屏（平板竖屏、小窗）会溢出并把左侧内容裁掉。
const drawerSize = ref('720px')
function syncDrawerSize() {
  drawerSize.value = Math.min(720, Math.floor(window.innerWidth * 0.94)) + 'px'
}
onMounted(() => {
  syncDrawerSize()
  window.addEventListener('resize', syncDrawerSize)
  fetchStylists()
  fetchList()
})
onUnmounted(() => window.removeEventListener('resize', syncDrawerSize))
</script>

<style scoped>
.search-card {
  margin-bottom: 16px;
}
/* 订单号等宽显示：数字位数固定，换行后整列读起来像两条记录 */
:deep(.col-order-no .cell) {
  white-space: nowrap;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
.muted {
  color: var(--el-text-color-placeholder);
}
/* 第二行账户称呼：比主行小一号、灰一档，不抢成员姓名的视觉重量 */
.sub-text {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.4;
}
h4 {
  margin: 20px 0 8px;
  font-weight: 600;
}
.refund-bar {
  margin-top: 24px;
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
.range-sep {
  margin: 0 8px;
  color: #909399;
}
.mb12 {
  margin-bottom: 12px;
}
.mt12 {
  margin-top: 12px;
}
</style>

