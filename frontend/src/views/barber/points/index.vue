<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="账户">
          <div style="width: 260px">
            <AccountSelect v-model="query.account_id" placeholder="全部账户" />
          </div>
        </el-form-item>
        <el-form-item label="变动类型">
          <el-select v-model="query.change_type" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="o in POINTS_CHANGE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源">
          <el-select v-model="query.source" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="o in POINTS_SOURCE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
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
      <div class="toolbar">
        <el-button v-if="appStore.hasPermission('points_ledgers:adjust')" type="warning" @click="openAdjust">
          手工调整积分
        </el-button>
        <el-button v-if="appStore.hasPermission('points_ledgers:verify')" @click="handleVerify">
          一致性校验
        </el-button>
      </div>

      <el-alert
        v-if="verifyResult"
        class="mb12"
        :type="verifyResult.mismatched.length ? 'error' : 'success'"
        :closable="true"
        show-icon
        :title="`已校验 ${verifyResult.checked_accounts} 个账户，不一致 ${verifyResult.mismatched.length} 个`"
      />

      <el-table v-if="verifyResult?.mismatched.length" :data="verifyResult.mismatched" border size="small" class="mb12">
        <!-- 对账诊断：这里故意保留 id，定位不一致账户要精确主键 -->
        <el-table-column prop="account_id" label="账户" width="100" />
        <el-table-column prop="balance" label="账户积分余额" width="140" />
        <el-table-column prop="ledger_sum" label="流水合计" width="140" />
      </el-table>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="ledger_no" label="流水号" min-width="160" />
        <el-table-column label="账户" min-width="170">
          <template #default="{ row }">
            <div>{{ row.account_title || '-' }}</div>
            <div v-if="row.account_phone_masked" class="sub-text">{{ row.account_phone_masked }}</div>
          </template>
        </el-table-column>
        <el-table-column label="成员" width="110">
          <template #default="{ row }">{{ row.member_name || '-' }}</template>
        </el-table-column>
        <el-table-column label="变动类型" width="110">
          <template #default="{ row }">{{ pointsChangeLabel(row.change_type) }}</template>
        </el-table-column>
        <el-table-column prop="amount" label="变动" width="90" />
        <el-table-column prop="balance_after" label="变动后" width="90" />
        <el-table-column label="来源" width="110">
          <template #default="{ row }">{{ pointsSourceLabel(row.source) }}</template>
        </el-table-column>
        <el-table-column prop="ref_no" label="关联单号" min-width="140" />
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

    <el-dialog v-model="adjustVisible" title="手工调整积分" width="460px">
      <el-form :model="adjustForm" label-width="110px">
        <el-form-item label="账户" required>
          <AccountSelect v-model="adjustForm.account_id" />
        </el-form-item>
        <el-form-item label="变动积分" required>
          <el-input-number v-model="adjustForm.amount" />
          <span class="hint">正增负减</span>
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
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { adjustBarberPoints, getBarberPointsLedgerList, verifyBarberPoints } from '@/api'
import { fmtTime, POINTS_CHANGE_OPTIONS, POINTS_SOURCE_OPTIONS, pointsChangeLabel, pointsSourceLabel } from '@/utils/barber'
import AccountSelect from '@/components/AccountSelect.vue'

const appStore = useAppStore()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const dateRange = ref([])
const verifyResult = ref(null)
const query = reactive({
  page: 1,
  page_size: 10,
  account_id: null,
  change_type: null,
  source: null,
  start: '',
  end: '',
})

const adjustVisible = ref(false)
const adjustForm = reactive({ account_id: 0, amount: 0, reason: '' })

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberPointsLedgerList({
      ...query,
      start: dateRange.value?.[0] || '',
      end: dateRange.value?.[1] || '',
    })
    list.value = res.data.list || []
    total.value = res.data.total || 0
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  query.page = 1
  fetchList()
}

function handleReset() {
  query.account_id = null
  query.change_type = null
  query.source = null
  dateRange.value = []
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

function openAdjust() {
  Object.assign(adjustForm, { account_id: 0, amount: 0, reason: '' })
  adjustVisible.value = true
}

async function submitAdjust() {
  if (!adjustForm.reason.trim()) {
    ElMessage.warning('调整原因必填')
    return
  }
  saving.value = true
  try {
    await adjustBarberPoints({ ...adjustForm })
    ElMessage.success('调整成功')
    adjustVisible.value = false
    fetchList()
  } finally {
    saving.value = false
  }
}

// 一致性校验是手动触发（design：本次不做定时调度）。
async function handleVerify() {
  const res = await verifyBarberPoints()
  verifyResult.value = res.data
  ElMessage.success('校验完成')
}

onMounted(fetchList)
</script>

<style scoped>
/* 列表第二行：账户脱敏手机号，字号小一档不抢主行 */
.sub-text {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.4;
}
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
.hint {
  margin-left: 8px;
  color: #909399;
  font-size: 12px;
}
</style>
