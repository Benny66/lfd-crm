<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="账户">
          <div style="width: 260px">
            <AccountSelect v-model="query.account_id" placeholder="全部账户" />
          </div>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in CARD_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="toolbar">
        <el-button v-if="appStore.hasPermission('cards:create')" type="primary" data-tour="card-create" @click="openCreate">
          购买次卡
        </el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe data-tour="card-table">
        <el-table-column prop="card_no" label="次卡号" min-width="160" />
        <el-table-column label="账户" min-width="170">
          <template #default="{ row }">
            <div>{{ row.account_title || '-' }}</div>
            <div v-if="row.account_phone_masked" class="sub-text">{{ row.account_phone_masked }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="item_name" label="绑定项目" min-width="140" />
        <el-table-column prop="total_times" label="总次数" width="90" />
        <el-table-column prop="remaining_times" label="剩余次数" width="100" />
        <el-table-column label="售价" width="110">
          <template #default="{ row }">{{ yuan(row.price_cents) }} 元</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">{{ cardStatusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="purchased_at" label="购买时间" width="170" :formatter="(r) => fmtTime(r.purchased_at)" />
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

    <el-dialog v-model="dialogVisible" title="购买次卡" width="460px">
      <el-form :model="form" label-width="110px">
        <el-form-item label="账户" required>
          <AccountSelect v-model="form.account_id" @change="onAccountChange" />
        </el-form-item>
        <el-form-item label="经办成员">
          <MemberSelect v-model="form.member_id" :account-id="form.account_id" />
        </el-form-item>
        <el-form-item label="绑定项目" required>
          <el-select v-model="form.item_id" placeholder="仅上架项目可选" style="width: 100%">
            <el-option v-for="it in items" :key="it.id" :label="`${it.name}（${yuan(it.price_cents)} 元）`" :value="it.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="总次数" required>
          <el-input-number v-model="form.total_times" :min="1" />
        </el-form-item>
        <el-form-item label="售价(元)" required>
          <el-input-number v-model="form.price_yuan" :min="0" :precision="2" :step="10" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { createBarberCard, getBarberCardList, getBarberServiceItemList } from '@/api'
import { fmtTime, CARD_STATUS_OPTIONS, cardStatusLabel, toCents, yuan } from '@/utils/barber'
import AccountSelect from '@/components/AccountSelect.vue'
import MemberSelect from '@/components/MemberSelect.vue'

const appStore = useAppStore()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const items = ref([])
const query = reactive({ page: 1, page_size: 10, account_id: null, status: null })

const dialogVisible = ref(false)
const form = reactive({ account_id: 0, member_id: 0, item_id: null, total_times: 10, price_yuan: 0 })

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberCardList(query)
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
  query.status = null
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

async function openCreate() {
  // 只列上架项目：下架项目不可用于开次卡。
  const res = await getBarberServiceItemList({ page: 1, page_size: 200, status: 1 })
  items.value = res.data.list || []
  Object.assign(form, { account_id: 0, member_id: 0, item_id: null, total_times: 10, price_yuan: 0 })
  dialogVisible.value = true
}

// 换账户即清空成员：成员是按账户带出的，留着上一个人的 id 会开到别人账上
function onAccountChange() {
  form.member_id = 0
}

async function submit() {
  if (!form.account_id) {
    ElMessage.warning('请选择账户')
    return
  }
  if (!form.item_id) {
    ElMessage.warning('请选择绑定项目')
    return
  }
  saving.value = true
  try {
    await createBarberCard({
      account_id: form.account_id,
      member_id: form.member_id,
      item_id: form.item_id,
      total_times: form.total_times,
      price_cents: toCents(form.price_yuan),
    })
    ElMessage.success('购买成功')
    dialogVisible.value = false
    fetchList()
  } finally {
    saving.value = false
  }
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
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
