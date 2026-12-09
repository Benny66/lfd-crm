<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="关键字">
          <el-input v-model="query.keyword" clearable placeholder="项目名称" style="width: 180px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="分类">
          <el-input v-model="query.category" clearable placeholder="分类" style="width: 140px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
            <el-option label="上架" :value="1" />
            <el-option label="下架" :value="0" />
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
        <el-button v-if="appStore.hasPermission('service_items:create')" type="primary" @click="openCreate">
          新增项目
        </el-button>
        <el-button v-if="appStore.hasPermission('service_items:view')" @click="handleDownloadTemplate">
          下载模板
        </el-button>
        <el-button v-if="appStore.hasPermission('service_items:edit')" @click="importVisible = true">
          导入
        </el-button>
        <el-button v-if="appStore.hasPermission('service_items:view')" :loading="exporting" :disabled="appStore.demoMode" :title="appStore.demoMode ? '演示环境不开放全量导出' : ''" @click="handleExport">
          导出
        </el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column prop="name" label="项目名称" min-width="140" />
        <el-table-column prop="category" label="分类" width="120" />
        <el-table-column label="价格" width="110">
          <template #default="{ row }">{{ yuan(row.price_cents) }} 元</template>
        </el-table-column>
        <el-table-column prop="duration_minutes" label="时长(分钟)" width="110" />
        <el-table-column prop="sort" label="排序" width="80" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
              {{ row.status === 1 ? '上架' : '下架' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button v-if="appStore.hasPermission('service_items:edit')" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button
              v-if="appStore.hasPermission('service_items:edit')"
              link
              type="warning"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? '下架' : '上架' }}
            </el-button>
            <el-button v-if="appStore.hasPermission('service_items:delete')" link type="danger" @click="handleDelete(row)">
              删除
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

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑项目' : '新增项目'" width="480px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="项目名称" required>
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="分类">
          <el-input v-model="form.category" />
        </el-form-item>
        <el-form-item label="价格(元)" required>
          <el-input-number v-model="form.price_yuan" :min="0" :precision="2" :step="10" />
        </el-form-item>
        <el-form-item label="时长(分钟)">
          <el-input-number v-model="form.duration_minutes" :min="0" :step="5" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">保存</el-button>
      </template>
    </el-dialog>

    <!-- 服务项目导入：上传 → 预览逐行原因 → 确认才写入（取消不写库） -->
    <el-dialog v-model="importVisible" title="导入服务项目" width="760px" @closed="resetImport">
      <el-alert type="info" :closable="false" show-icon class="import-tip">
        支持 .xlsx / .xls / .csv，单次不超过 1000 行、10MB；按项目名称匹配，
        已存在则更新文件中填写的列，不存在则新建。
      </el-alert>

      <div class="import-upload">
        <el-upload
          ref="uploadRef"
          :auto-upload="false"
          :limit="1"
          accept=".xlsx,.xls,.csv"
          :on-change="handleImportFileChange"
          :on-remove="handleImportFileRemove"
          :on-exceed="handleImportExceed"
        >
          <el-button>选择文件</el-button>
        </el-upload>
        <el-button type="primary" :loading="importing" :disabled="!importFile" @click="submitPreview">
          上传并预览
        </el-button>
      </div>

      <template v-if="importPreview">
        <div class="import-counts">
          <el-tag type="success">可导入 {{ importPreview.batch.success_rows }} 行</el-tag>
          <el-tag type="danger">失败 {{ importPreview.batch.failed_rows }} 行</el-tag>
          <el-tag type="info">跳过 {{ importPreview.batch.skipped_rows }} 行</el-tag>
        </div>
        <el-table :data="importPreview.rows" border stripe size="small" max-height="320">
          <el-table-column prop="row_no" label="行号" width="70" />
          <el-table-column prop="item_name" label="项目名称" min-width="140" />
          <el-table-column label="价格(元)" width="100">
            <template #default="{ row }">
              {{ row.item_price_cents != null ? (row.item_price_cents / 100).toFixed(2) : '-' }}
            </template>
          </el-table-column>
          <el-table-column label="结果" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="importRowResultTag(row.result)">
                {{ importRowResultLabel(row.result) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="原因" min-width="200">
            <template #default="{ row }">{{ row.error_msg || '-' }}</template>
          </el-table-column>
        </el-table>
      </template>

      <template #footer>
        <el-button @click="importVisible = false">取消</el-button>
        <el-button
          type="primary"
          :loading="confirming"
          :disabled="!importPreview || !importPreview.batch.success_rows || appStore.demoMode"
          :title="appStore.demoMode ? '演示环境不开放导入确认，可先预览校验结果' : ''"
          @click="submitConfirmImport"
        >
          确认导入（{{ importPreview ? importPreview.batch.success_rows : 0 }} 行）
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  confirmServiceItemImport,
  createBarberServiceItem,
  deleteBarberServiceItem,
  downloadServiceItemImportTemplate,
  exportServiceItems,
  getBarberServiceItemList,
  previewServiceItemImport,
  updateBarberServiceItem,
} from '@/api'
import { importRowResultLabel, importRowResultTag, toCents, yuan } from '@/utils/barber'

const appStore = useAppStore()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const query = reactive({ page: 1, page_size: 10, keyword: '', category: '', status: null })

const dialogVisible = ref(false)
const editingId = ref(null)
const form = reactive({ name: '', category: '', price_yuan: 0, duration_minutes: 30, sort: 0 })

// 导入 / 导出状态
const exporting = ref(false)
const importVisible = ref(false)
const importing = ref(false)
const confirming = ref(false)
const importFile = ref(null)
const importPreview = ref(null)
const uploadRef = ref(null)

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberServiceItemList(query)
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
  query.keyword = ''
  query.category = ''
  query.status = null
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

function openCreate() {
  editingId.value = null
  Object.assign(form, { name: '', category: '', price_yuan: 0, duration_minutes: 30, sort: 0 })
  dialogVisible.value = true
}

function openEdit(row) {
  editingId.value = row.id
  Object.assign(form, {
    name: row.name,
    category: row.category,
    price_yuan: Number(yuan(row.price_cents)),
    duration_minutes: row.duration_minutes,
    sort: row.sort,
  })
  dialogVisible.value = true
}

async function submit() {
  if (!form.name.trim()) {
    ElMessage.warning('项目名称必填')
    return
  }
  saving.value = true
  try {
    const payload = {
      name: form.name,
      category: form.category,
      price_cents: toCents(form.price_yuan),
      duration_minutes: form.duration_minutes,
      sort: form.sort,
    }
    if (editingId.value) {
      await updateBarberServiceItem(editingId.value, payload)
    } else {
      await createBarberServiceItem(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    fetchList()
  } finally {
    saving.value = false
  }
}

// 下架后开单列表不再出现该项目的验证由后端「上架项目才可开单」保证。
async function toggleStatus(row) {
  await updateBarberServiceItem(row.id, { status: row.status === 1 ? 0 : 1 })
  ElMessage.success(row.status === 1 ? '已下架' : '已上架')
  fetchList()
}

async function handleDelete(row) {
  await ElMessageBox.confirm(`确定删除项目「${row.name}」？`, '提示', { type: 'warning' })
  await deleteBarberServiceItem(row.id)
  ElMessage.success('删除成功')
  fetchList()
}

// ==================== 模板下载 / 导入 / 导出 ====================
function saveBlob(res, fallbackName) {
  const data = res && res.data ? res.data : res
  if (data && data.type === 'application/json') {
    return data.text().then((text) => {
      const parsed = JSON.parse(text)
      throw new Error(parsed.message || '导出失败')
    })
  }

  let filename = fallbackName
  const cd = res && res.headers ? res.headers['content-disposition'] : ''
  const matched = cd ? /filename\*=UTF-8''([^;]+)/.exec(cd) : null
  if (matched && matched[1]) {
    try {
      filename = decodeURIComponent(matched[1])
    } catch {
      // 保留兜底文件名
    }
  }

  const url = URL.createObjectURL(new Blob([data]))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
}

async function handleDownloadTemplate() {
  const res = await downloadServiceItemImportTemplate()
  await saveBlob(res, '服务项目导入模板.xlsx')
}

// 导出参数与列表接口同名，空值不下发（避免 '' 被当成筛选条件）。
function exportQueryParams() {
  const params = {}
  if (query.keyword.trim()) params.keyword = query.keyword.trim()
  if (query.category.trim()) params.category = query.category.trim()
  if (query.status === 0 || query.status === 1) params.status = query.status
  return params
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportServiceItems(exportQueryParams())
    await saveBlob(res, '服务项目.xlsx')
  } catch (e) {
    ElMessage.error(e.message || '导出失败')
  } finally {
    exporting.value = false
  }
}

function handleImportFileChange(file) {
  importFile.value = file.raw
  importPreview.value = null
}

function handleImportFileRemove() {
  importFile.value = null
  importPreview.value = null
}

function handleImportExceed(files) {
  uploadRef.value?.clearFiles()
  const file = files[0]
  if (file) {
    uploadRef.value?.handleStart(file)
  }
}

function resetImport() {
  importFile.value = null
  importPreview.value = null
  uploadRef.value?.clearFiles()
}

async function submitPreview() {
  if (!importFile.value) {
    ElMessage.warning('请先选择文件')
    return
  }
  importing.value = true
  try {
    const res = await previewServiceItemImport(importFile.value)
    importPreview.value = res.data
    const batch = res.data.batch
    ElMessage.success(
      `解析完成：可导入 ${batch.success_rows} 行，失败 ${batch.failed_rows} 行，跳过 ${batch.skipped_rows} 行`,
    )
  } catch (e) {
    // 请求级错误（超大 / 超行数 / 后缀不支持 / 同文件已导入）文案由后端原样透传。
    const msg = e?.response?.data?.message || e?.message || '预览失败'
    ElMessage.error(msg)
  } finally {
    importing.value = false
  }
}

async function submitConfirmImport() {
  if (!importPreview.value) return
  confirming.value = true
  try {
    await confirmServiceItemImport(importPreview.value.batch.id)
    ElMessage.success('导入完成')
    importVisible.value = false
    fetchList()
  } catch (e) {
    const msg = e?.response?.data?.message || e?.message || '确认导入失败'
    ElMessage.error(msg)
  } finally {
    confirming.value = false
  }
}

onMounted(fetchList)
</script>

<style scoped>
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
.import-tip {
  margin-bottom: 12px;
}
.import-upload {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  margin-bottom: 12px;
}
.import-counts {
  display: flex;
  gap: 8px;
  margin-bottom: 12px;
}
</style>
