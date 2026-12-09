<template>
  <div>
    <el-card class="search-card" shadow="never">
      <div class="toolbar">
        <el-button v-if="appStore.hasPermission('import_batches:create')" @click="handleDownloadTemplate">
          下载导入模板
        </el-button>
        <el-upload
          v-if="appStore.hasPermission('import_batches:create')"
          :show-file-list="false"
          :http-request="handleUpload"
          accept=".csv,.xlsx,.xls"
        >
          <el-button type="primary" :loading="uploading" :disabled="appStore.demoMode" :title="appStore.demoMode ? '演示环境不开放存量导入' : ''">上传文件并预览</el-button>
        </el-upload>
      </div>
      <div class="hint">
        单次最多 1000 行；仅支持 Excel 或 CSV。预览阶段不会写入任何账户与余额，确认导入后才生效。
      </div>
    </el-card>

    <!-- 当前预览批次 -->
    <el-card v-if="preview" shadow="never" class="mb16">
      <template #header>
        <div class="card-header">
          <span>预览批次 {{ preview.batch.batch_no }}（{{ preview.batch.file_name }}）</span>
          <el-tag size="small" :type="importStatusTag(preview.batch.status)">
            {{ importStatusLabel(preview.batch.status) }}
          </el-tag>
        </div>
      </template>

      <el-descriptions :column="4" border size="small" class="mb12">
        <el-descriptions-item label="总行数">{{ preview.batch.total_rows }}</el-descriptions-item>
        <el-descriptions-item label="通过">{{ preview.batch.success_rows }}</el-descriptions-item>
        <el-descriptions-item label="失败">{{ preview.batch.failed_rows }}</el-descriptions-item>
        <el-descriptions-item label="跳过">{{ preview.batch.skipped_rows }}</el-descriptions-item>
      </el-descriptions>

      <el-table :data="preview.rows" border size="small" max-height="360">
        <el-table-column prop="row_no" label="行号" width="70" />
        <el-table-column prop="phone" label="手机号" width="130" />
        <el-table-column prop="title" label="账户称呼" min-width="110" />
        <el-table-column label="本金(分)" width="100">
          <template #default="{ row }">{{ row.principal_cents }}</template>
        </el-table-column>
        <el-table-column label="赠送金(分)" width="110">
          <template #default="{ row }">{{ row.gift_cents }}</template>
        </el-table-column>
        <el-table-column prop="points" label="积分" width="80" />
        <el-table-column label="结果" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="importRowResultTag(row.result)">
              {{ importRowResultLabel(row.result) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="error_msg" label="失败原因" min-width="180" />
      </el-table>

      <div class="confirm-bar">
        <el-radio-group v-model="overwriteMode">
          <el-radio :value="1">手机号已存在时覆盖（累加期初余额）</el-radio>
          <el-radio :value="2">手机号已存在时跳过</el-radio>
        </el-radio-group>
        <el-button
          v-if="appStore.hasPermission('import_batches:confirm')"
          type="primary"
          :loading="submitting"
          :disabled="appStore.demoMode"
          :title="appStore.demoMode ? '演示环境不开放导入确认，可先预览校验结果' : ''"
          @click="handleConfirm"
        >
          确认导入
        </el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <template #header>导入批次</template>
      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="batch_no" label="批次号" min-width="160" />
        <el-table-column prop="file_name" label="文件名" min-width="160" />
        <el-table-column prop="total_rows" label="总行数" width="80" />
        <el-table-column prop="success_rows" label="成功" width="70" />
        <el-table-column prop="failed_rows" label="失败" width="70" />
        <el-table-column prop="skipped_rows" label="跳过" width="70" />
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="importStatusTag(row.status)">{{ importStatusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="confirmed_at" label="确认时间" width="170" />
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.id)">明细</el-button>
            <el-button
              v-if="row.status === 2 && appStore.hasPermission('import_batches:rollback')"
              link
              type="danger"
              :disabled="appStore.demoMode"
              :title="appStore.demoMode ? '演示环境不开放导入回滚' : ''"
              @click="handleRollback(row)"
            >
              回滚
            </el-button>
          </template>
        </el-table-column>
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

    <el-drawer v-model="detailVisible" title="批次明细" :size="drawerSize">
      <div v-if="detail">
        <el-descriptions :column="2" border size="small" class="mb12">
          <el-descriptions-item label="批次号">{{ detail.batch.batch_no }}</el-descriptions-item>
          <el-descriptions-item label="文件名">{{ detail.batch.file_name }}</el-descriptions-item>
          <el-descriptions-item label="文件哈希">{{ detail.batch.file_hash }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ importStatusLabel(detail.batch.status) }}</el-descriptions-item>
        </el-descriptions>
        <el-table :data="detail.rows" border size="small">
          <el-table-column prop="row_no" label="行号" width="70" />
          <el-table-column prop="phone" label="手机号" width="130" />
          <el-table-column prop="title" label="称呼" min-width="100" />
          <el-table-column label="结果" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="importRowResultTag(row.result)">
                {{ importRowResultLabel(row.result) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="error_msg" label="原因" min-width="150" />
        </el-table>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  confirmBarberImport,
  downloadBarberImportTemplate,
  getBarberImportBatch,
  getBarberImportBatchList,
  rollbackBarberImport,
  uploadBarberImportFile,
} from '@/api'
import {
  importRowResultLabel,
  importRowResultTag,
  importStatusLabel,
  importStatusTag,
} from '@/utils/barber'

const appStore = useAppStore()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const uploading = ref(false)
const submitting = ref(false)
const preview = ref(null)
const overwriteMode = ref(1)
const query = reactive({ page: 1, page_size: 10 })

const detailVisible = ref(false)
const detail = ref(null)

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberImportBatchList(query)
    list.value = res.data.list || []
    total.value = res.data.total || 0
  } finally {
    loading.value = false
  }
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

async function handleDownloadTemplate() {
  const res = await downloadBarberImportTemplate()
  const url = URL.createObjectURL(res.data)
  const link = document.createElement('a')
  link.href = url
  link.download = '储值存量导入模板.csv'
  link.click()
  URL.revokeObjectURL(url)
}

async function handleUpload(options) {
  uploading.value = true
  try {
    const res = await uploadBarberImportFile(options.file)
    preview.value = res.data
    ElMessage.success(`解析完成：通过 ${res.data.batch.success_rows} 行，失败 ${res.data.batch.failed_rows} 行`)
    fetchList()
  } finally {
    uploading.value = false
  }
}

async function handleConfirm() {
  await ElMessageBox.confirm(
    `确认导入后将对 ${preview.value.batch.success_rows} 行写入账户与期初余额，是否继续？`,
    '确认导入',
    { type: 'warning' },
  )
  submitting.value = true
  try {
    await confirmBarberImport(preview.value.batch.id, { overwrite_mode: overwriteMode.value })
    ElMessage.success('导入完成')
    preview.value = null
    fetchList()
  } finally {
    submitting.value = false
  }
}

async function openDetail(id) {
  const res = await getBarberImportBatch(id)
  detail.value = res.data
  detailVisible.value = true
}

async function handleRollback(row) {
  await ElMessageBox.confirm(
    `确定回滚批次 ${row.batch_no}？回滚会写反向流水恢复余额，且导入超过 24 小时或期间有消费时不可回滚。`,
    '回滚导入',
    { type: 'error' },
  )
  await rollbackBarberImport(row.id)
  ElMessage.success('回滚成功')
  fetchList()
}

// 抽屉宽度跟随视口：固定 720/640px 在窄屏（平板竖屏、小窗）会溢出并把左侧内容裁掉。
const drawerSize = ref('640px')
function syncDrawerSize() {
  drawerSize.value = Math.min(640, Math.floor(window.innerWidth * 0.94)) + 'px'
}
onMounted(() => {
  syncDrawerSize()
  window.addEventListener('resize', syncDrawerSize)
  fetchList()
})
onUnmounted(() => window.removeEventListener('resize', syncDrawerSize))
</script>

<style scoped>
.search-card {
  margin-bottom: 16px;
}
.toolbar {
  display: flex;
  gap: 8px;
  align-items: center;
}
.hint {
  margin-top: 8px;
  color: #909399;
  font-size: 12px;
}
.card-header {
  display: flex;
  align-items: center;
  gap: 8px;
}
.confirm-bar {
  margin-top: 16px;
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
.mb16 {
  margin-bottom: 16px;
}
.mb12 {
  margin-bottom: 12px;
}
</style>

