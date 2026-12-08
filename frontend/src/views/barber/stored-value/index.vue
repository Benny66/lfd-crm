<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="账户ID">
          <el-input-number v-model="query.account_id" :min="1" controls-position="right" placeholder="全部" style="width: 130px" />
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
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-tabs v-model="activeTab" data-tour="recharge-table" @tab-change="handleTabChange">
        <el-tab-pane label="充值记录" name="recharge" />
        <el-tab-pane label="余额流水" name="ledger" />
      </el-tabs>

      <div class="toolbar">
        <el-button v-if="appStore.hasPermission('recharges:create')" type="primary" data-tour="recharge-create" @click="openRecharge">
          充值录入
        </el-button>
        <el-button v-if="appStore.hasPermission('recharges:adjust')" type="warning" data-tour="recharge-adjust" @click="openAdjust">
          手工调整余额
        </el-button>
        <el-button v-if="appStore.hasPermission('balance_ledgers:export')" @click="handleExport">
          导出余额
        </el-button>
      </div>

      <el-table v-if="activeTab === 'recharge'" :data="list" v-loading="loading" border stripe>
        <el-table-column prop="recharge_no" label="充值单号" min-width="160" />
        <el-table-column prop="account_id" label="账户ID" width="80" />
        <el-table-column label="本金" width="110">
          <template #default="{ row }">{{ yuan(row.principal_cents) }}</template>
        </el-table-column>
        <el-table-column label="赠送金" width="110">
          <template #default="{ row }">{{ yuan(row.gift_cents) }}</template>
        </el-table-column>
        <el-table-column label="支付方式" width="100">
          <template #default="{ row }">{{ rechargePayMethodLabel(row.pay_method) }}</template>
        </el-table-column>
        <el-table-column prop="activity_name" label="活动" min-width="120" />
        <el-table-column prop="purchaser_name" label="购卡人" min-width="100" />
        <el-table-column label="共享告知" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="row.share_notified ? 'success' : 'warning'">
              {{ row.share_notified ? '已告知' : '未告知' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="recharged_at" label="充值时间" width="170" :formatter="(r) => fmtTime(r.recharged_at)" />
        <el-table-column label="已退金额" width="110">
          <template #default="{ row }">
            <span v-if="row.refunded_cents">{{ yuan(row.refunded_cents) }}</span>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="appStore.hasPermission('recharges:refund') && !row.refunded_cents"
              link
              type="danger"
              @click="openRefund(row)"
            >
              退款
            </el-button>
            <el-tag v-else-if="row.refunded_cents" size="small" type="warning">已退款</el-tag>
          </template>
        </el-table-column>
      </el-table>

      <el-table v-else :data="list" v-loading="loading" border stripe>
        <el-table-column prop="ledger_no" label="流水号" min-width="160" />
        <el-table-column prop="account_id" label="账户ID" width="80" />
        <el-table-column label="变动类型" width="110">
          <template #default="{ row }">{{ balanceChangeLabel(row.change_type) }}</template>
        </el-table-column>
        <el-table-column label="本金变动" width="110">
          <template #default="{ row }">{{ yuan(row.principal_change_cents) }}</template>
        </el-table-column>
        <el-table-column label="赠送金变动" width="110">
          <template #default="{ row }">{{ yuan(row.gift_change_cents) }}</template>
        </el-table-column>
        <el-table-column label="变动后本金" width="110">
          <template #default="{ row }">{{ yuan(row.principal_after_cents) }}</template>
        </el-table-column>
        <el-table-column prop="ref_no" label="关联单号" min-width="140" />
        <el-table-column label="告知客户" width="150">
          <template #default="{ row }">
            <el-tag size="small" :type="row.notified_customer ? 'success' : 'warning'">
              {{ row.notified_customer ? '已告知' : '未告知' }}
            </el-tag>
            <el-button
              v-if="!row.notified_customer && appStore.hasPermission('recharges:create')"
              link
              type="primary"
              @click="handleNotify(row)"
            >
              补登记
            </el-button>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="140" />
        <el-table-column prop="created_at" label="时间" width="170" :formatter="(r) => fmtTime(r.created_at)" />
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

    <!-- 充值录入 -->
    <el-dialog v-model="rechargeVisible" title="充值录入" width="560px">
      <el-form :model="rechargeForm" label-width="130px">
        <el-form-item label="账户ID" required>
          <el-input-number v-model="rechargeForm.account_id" :min="1" />
        </el-form-item>
        <el-form-item label="经办成员" required>
          <el-select
            v-model="rechargeForm.member_id"
            placeholder="按账户自动带出，可切换"
            style="width: 100%"
            :loading="rechargeMembersLoading"
          >
            <el-option
              v-for="m in rechargeMembers"
              :key="m.id"
              :label="`${m.name}（${relationLabel(m.relation)}，ID ${m.id}）`"
              :value="m.id"
            />
          </el-select>
          <div v-if="!rechargeMembersLoading && !rechargeMembers.length" class="member-hint">
            账户 {{ rechargeForm.account_id }} 下暂无成员，请先确认账户 ID
          </div>
        </el-form-item>
        <el-form-item label="本金(元)" required>
          <el-input-number v-model="rechargeForm.principal_yuan" :min="0.01" :precision="2" :step="100" />
        </el-form-item>
        <el-form-item label="赠送金(元)">
          <el-input-number v-model="rechargeForm.gift_yuan" :min="0" :precision="2" :step="10" />
        </el-form-item>
        <el-form-item label="支付方式">
          <el-select v-model="rechargeForm.pay_method" style="width: 100%">
            <el-option v-for="o in RECHARGE_PAY_METHOD_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="活动名称">
          <el-input v-model="rechargeForm.activity_name" />
        </el-form-item>
        <el-form-item label="预付合同编号">
          <el-input v-model="rechargeForm.prepaid_contract_no" />
        </el-form-item>

        <el-divider>购卡人信息{{ subjectType === 2 ? '（企业法人必填）' : '（选填）' }}</el-divider>
        <el-form-item label="购卡人姓名" :required="subjectType === 2">
          <el-input v-model="rechargeForm.purchaser_name" />
        </el-form-item>
        <el-form-item label="证件类型">
          <el-input v-model="rechargeForm.purchaser_id_type" placeholder="身份证/营业执照" />
        </el-form-item>
        <el-form-item label="证件号" :required="subjectType === 2">
          <el-input v-model="rechargeForm.purchaser_id_no" />
        </el-form-item>
        <el-form-item label="购卡人手机号">
          <el-input v-model="rechargeForm.purchaser_phone" maxlength="11" />
        </el-form-item>

        <el-form-item label="共享告知" required>
          <el-checkbox v-model="rechargeForm.share_notified">
            已告知客户「储值与积分由账户下全部成员共享」
          </el-checkbox>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="rechargeVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitRecharge">保存</el-button>
      </template>
    </el-dialog>

    <!-- 充值退款（仅店主/管理员）：只退本金、赠送金保留、一笔充值只退一次 -->
    <el-dialog v-model="refundVisible" title="充值退款" width="520px">
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        class="mb12"
        title="只退本金，赠送金保留在账户；一笔充值只允许退款一次；退款后会员等级不下调"
      />
      <el-descriptions :column="1" border size="small" class="mb12">
        <el-descriptions-item label="充值单号">{{ refundTarget?.recharge_no }}</el-descriptions-item>
        <el-descriptions-item label="充值本金">{{ yuan(refundTarget?.principal_cents) }} 元</el-descriptions-item>
        <el-descriptions-item label="赠送金">{{ yuan(refundTarget?.gift_cents) }} 元</el-descriptions-item>
      </el-descriptions>
      <el-form :model="refundForm" label-width="130px">
        <el-form-item label="退款金额(元)" required>
          <el-input-number
            v-model="refundForm.amount_yuan"
            :min="0.01"
            :max="yuan(refundTarget?.principal_cents || 0)"
            :precision="2"
            style="width: 200px"
          />
        </el-form-item>
        <el-form-item label="退款原因" required>
          <el-input v-model="refundForm.reason" type="textarea" :rows="2" maxlength="200" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="refundVisible = false">取消</el-button>
        <el-button type="danger" :loading="saving" @click="submitRefund">确认退款</el-button>
      </template>
    </el-dialog>

    <!-- 手工调整余额（仅店主） -->
    <el-dialog v-model="adjustVisible" title="手工调整余额" width="480px">
      <el-alert type="warning" :closable="false" show-icon class="mb12" title="调整 MUST 填写原因，且调整后余额不可为负" />
      <el-form :model="adjustForm" label-width="130px">
        <el-form-item label="账户ID" required>
          <el-input-number v-model="adjustForm.account_id" :min="1" />
        </el-form-item>
        <el-form-item label="本金变动(元)">
          <el-input-number v-model="adjustForm.principal_yuan" :precision="2" :step="10" />
        </el-form-item>
        <el-form-item label="赠送金变动(元)">
          <el-input-number v-model="adjustForm.gift_yuan" :precision="2" :step="10" />
        </el-form-item>
        <el-form-item label="调整原因" required>
          <el-input v-model="adjustForm.reason" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="adjustVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitAdjust">确认调整</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  adjustBarberBalance,
  createBarberRecharge,
  exportBarberBalance,
  getBarberBalanceLedgerList,
  getBarberMemberList,
  getBarberRechargeList,
  getBarberStoreConfig,
  markBarberLedgerNotified,
  refundBarberRecharge,
} from '@/api'
import { fmtTime, RECHARGE_PAY_METHOD_OPTIONS, balanceChangeLabel, rechargePayMethodLabel, relationLabel, toCents, yuan } from '@/utils/barber'

const appStore = useAppStore()

const activeTab = ref('recharge')
const list = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const dateRange = ref([])
const subjectType = ref(1)
const query = reactive({ page: 1, page_size: 10, account_id: null, start: '', end: '' })

const rechargeVisible = ref(false)
const rechargeMembers = ref([])
const rechargeMembersLoading = ref(false)
const rechargeForm = reactive({
  account_id: 1,
  member_id: 0,
  principal_yuan: 100,
  gift_yuan: 0,
  pay_method: 2,
  activity_name: '',
  prepaid_contract_no: '',
  purchaser_name: '',
  purchaser_id_type: '',
  purchaser_id_no: '',
  purchaser_phone: '',
  share_notified: false,
})

const adjustVisible = ref(false)
const adjustForm = reactive({ account_id: 1, principal_yuan: 0, gift_yuan: 0, reason: '' })

const refundVisible = ref(false)
const refundTarget = ref(null)
const refundForm = reactive({ amount_yuan: 0, reason: '' })

async function fetchList() {
  loading.value = true
  try {
    const params = {
      page: query.page,
      page_size: query.page_size,
      account_id: query.account_id || 0,
      start: dateRange.value?.[0] || '',
      end: dateRange.value?.[1] || '',
    }
    const res =
      activeTab.value === 'recharge'
        ? await getBarberRechargeList(params)
        : await getBarberBalanceLedgerList(params)
    list.value = res.data.list || []
    total.value = res.data.total || 0
  } finally {
    loading.value = false
  }
}

function handleTabChange() {
  query.page = 1
  fetchList()
}

function handleSearch() {
  query.page = 1
  fetchList()
}

function handleReset() {
  query.account_id = null
  dateRange.value = []
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

async function openRecharge() {
  const cfg = await getBarberStoreConfig()
  subjectType.value = cfg.data.subject_type
  rechargeForm.share_notified = false
  rechargeForm.member_id = 0
  rechargeMembers.value = []
  rechargeVisible.value = true
  await loadRechargeMembers()
}

// 经办成员必须来自该账户：账户 ID 是手输的，做 400ms 防抖，并对回包校验账户未再变化。
// 用 watch 而不是 el-input-number 的 @change：后者只在失焦/步进时触发，
// 通过弹窗打开、程序化赋值等路径改账户时不会带出成员，会退回「成员 0 直接提交」的老问题。
let memberLoadTimer = null
let memberLoadSeq = 0

watch(
  () => rechargeForm.account_id,
  () => {
    if (!rechargeVisible.value) return
    rechargeForm.member_id = 0
    rechargeMembers.value = []
    if (memberLoadTimer) clearTimeout(memberLoadTimer)
    memberLoadTimer = setTimeout(() => {
      memberLoadTimer = null
      loadRechargeMembers()
    }, 400)
  },
)

async function loadRechargeMembers() {
  const accountId = Number(rechargeForm.account_id || 0)
  if (!accountId) {
    rechargeMembers.value = []
    return
  }
  const seq = ++memberLoadSeq
  rechargeMembersLoading.value = true
  try {
    const res = await getBarberMemberList({ page: 1, page_size: 100, account_id: accountId })
    if (seq !== memberLoadSeq) return // 账户已再次变化，丢弃过期回包
    if (Number(rechargeForm.account_id || 0) !== accountId) return
    const rows = res.data?.list || []
    rechargeMembers.value = rows
    // 默认「本人」（relation = 1），没有本人取第一个；已手动选过则不覆盖。
    if (!rechargeForm.member_id) {
      const owner = rows.find((m) => m.relation === 1) || rows[0]
      rechargeForm.member_id = owner ? owner.id : 0
    }
  } catch (e) {
    if (seq === memberLoadSeq) {
      rechargeMembers.value = []
      ElMessage.error(e?.message || '账户成员加载失败')
    }
  } finally {
    if (seq === memberLoadSeq) rechargeMembersLoading.value = false
  }
}

async function submitRecharge() {
  if (!rechargeForm.account_id) {
    ElMessage.warning('请填写账户 ID')
    return
  }
  if (!rechargeForm.member_id) {
    ElMessage.warning('请选择经办成员')
    return
  }
  if (!rechargeForm.principal_yuan || rechargeForm.principal_yuan <= 0) {
    ElMessage.warning('充值本金必须大于 0')
    return
  }
  if (!rechargeForm.share_notified) {
    ElMessage.warning('请先勾选共享告知')
    return
  }
  saving.value = true
  try {
    await createBarberRecharge({
      account_id: rechargeForm.account_id,
      member_id: rechargeForm.member_id,
      principal_cents: toCents(rechargeForm.principal_yuan),
      gift_cents: toCents(rechargeForm.gift_yuan),
      pay_method: rechargeForm.pay_method,
      activity_name: rechargeForm.activity_name,
      prepaid_contract_no: rechargeForm.prepaid_contract_no,
      purchaser_name: rechargeForm.purchaser_name,
      purchaser_id_type: rechargeForm.purchaser_id_type,
      purchaser_id_no: rechargeForm.purchaser_id_no,
      purchaser_phone: rechargeForm.purchaser_phone,
      share_notified: rechargeForm.share_notified,
    })
    ElMessage.success('充值成功')
    rechargeVisible.value = false
    fetchList()
  } catch (e) {
    // 后端 message 已是可读中文，直接透出；弹窗保持打开以便修改。
    ElMessage.error(e?.message || '充值失败')
  } finally {
    saving.value = false
  }
}

function openRefund(row) {
  refundTarget.value = row
  Object.assign(refundForm, { amount_yuan: Number(yuan(row.principal_cents)), reason: '' })
  refundVisible.value = true
}

async function submitRefund() {
  if (!refundForm.reason.trim()) {
    ElMessage.warning('退款原因必填')
    return
  }
  saving.value = true
  try {
    await refundBarberRecharge(refundTarget.value.id, {
      amount_cents: toCents(refundForm.amount_yuan),
      reason: refundForm.reason,
    })
    ElMessage.success('退款成功')
    refundVisible.value = false
    fetchList()
  } finally {
    saving.value = false
  }
}

function openAdjust() {  Object.assign(adjustForm, { account_id: 1, principal_yuan: 0, gift_yuan: 0, reason: '' })
  adjustVisible.value = true
}

async function submitAdjust() {
  if (!adjustForm.reason.trim()) {
    ElMessage.warning('调整原因必填')
    return
  }
  saving.value = true
  try {
    await adjustBarberBalance({
      account_id: adjustForm.account_id,
      principal_change_cents: toCents(adjustForm.principal_yuan),
      gift_change_cents: toCents(adjustForm.gift_yuan),
      reason: adjustForm.reason,
    })
    ElMessage.success('调整成功')
    adjustVisible.value = false
    fetchList()
  } finally {
    saving.value = false
  }
}

async function handleNotify(row) {
  await markBarberLedgerNotified(row.id)
  ElMessage.success('已补登记告知')
  fetchList()
}

// 导出走二次验证：要求重新输入登录密码，密码走请求头（design 第十七节）。
async function handleExport() {
  const { value: password } = await ElMessageBox.prompt(
    '导出余额流水需二次验证，请输入当前登录密码',
    '导出确认',
    { inputType: 'password', inputValidator: (v) => (v ? true : '密码必填') },
  )
  const res = await exportBarberBalance(
    {
      account_id: query.account_id || 0,
      start: dateRange.value?.[0] || '',
      end: dateRange.value?.[1] || '',
    },
    password,
  )
  const url = URL.createObjectURL(res.data)
  const link = document.createElement('a')
  link.href = url
  link.download = '余额流水.csv'
  link.click()
  URL.revokeObjectURL(url)
  ElMessage.success('导出成功')
}

onMounted(fetchList)
</script>

<style scoped>
.search-card {
  margin-bottom: 16px;
}
.toolbar {
  margin-bottom: 16px;
  display: flex;
  gap: 8px;
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
.mb12 {
  margin-bottom: 12px;
}
.member-hint {
  margin-top: 4px;
  font-size: 12px;
  color: var(--el-color-warning);
  line-height: 1.4;
}
</style>
