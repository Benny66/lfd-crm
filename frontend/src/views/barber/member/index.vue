<template>
  <div>
    <el-card class="search-card" shadow="never" data-tour="member-search">
      <el-form inline>
        <el-form-item label="姓名">
          <el-input v-model="query.keyword" placeholder="姓名模糊检索" clearable style="width: 180px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="手机号后四位">
          <el-input v-model="query.phone_last_four" placeholder="后四位" clearable maxlength="4" style="width: 120px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="关系">
          <el-select v-model="query.relation" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in RELATION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源渠道">
          <el-select v-model="query.source_channel" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="o in SOURCE_CHANNEL_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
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
        <el-button v-if="appStore.hasPermission('accounts:create')" type="primary" data-tour="member-create" @click="openCreateAccount">
          新客登记
        </el-button>
        <!-- 模板与导出依赖 members:view；导入与批量编辑依赖 members:edit（不新增权限码） -->
        <el-button v-if="appStore.hasPermission('members:view')" data-tour="member-io" @click="handleDownloadTemplate">
          下载模板
        </el-button>
        <el-button v-if="appStore.hasPermission('members:edit')" @click="openImport">导入</el-button>
        <el-button v-if="appStore.hasPermission('members:view')" :loading="exporting" :disabled="appStore.demoMode" :title="appStore.demoMode ? '演示环境不开放全量导出' : ''" @click="handleExport">
          导出
        </el-button>
        <el-button
          v-if="appStore.hasPermission('members:edit')"
          :disabled="!selectedRows.length || appStore.demoMode"
          :title="appStore.demoMode ? '演示环境不开放批量编辑' : ''"
          @click="openBatchEdit"
        >
          批量编辑
        </el-button>
        <span v-if="selectedRows.length" class="selected-tip">已选 {{ selectedRows.length }} 位成员</span>
      </div>

      <el-table ref="tableRef" :data="list" v-loading="loading" border stripe data-tour="member-table" @selection-change="handleSelectionChange">
        <el-table-column type="selection" width="45" />
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column label="头像" width="70">
          <template #default="{ row }">
            <el-avatar :size="32" :src="row.avatar">{{ (row.name || '?').slice(0, 1) }}</el-avatar>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="姓名" min-width="100" />
        <el-table-column label="关系" width="90">
          <template #default="{ row }">{{ relationLabel(row.relation) }}</template>
        </el-table-column>
        <el-table-column prop="phone_masked" label="手机号" width="140" />
        <el-table-column label="账户" min-width="170">
          <template #default="{ row }">{{ row.account_title || '-' }}</template>
        </el-table-column>
        <el-table-column label="最近到店" width="170">
          <template #default="{ row }">{{ fmtTime(row.last_visit_at) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
              {{ row.status === 1 ? '正常' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="goDetail(row.id)">详情</el-button>
          </template>
        </el-table-column>
        <template #empty>
          <EmptyBlock type="member" description="没有符合条件的客户，换个姓名或手机号后四位试试" />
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

    <!-- 新客登记：账户 + 首位成员一次创建 -->
    <el-dialog v-model="createVisible" title="新客登记" width="520px">
      <el-form :model="createForm" label-width="100px">
        <el-form-item label="手机号" required>
          <el-input v-model="createForm.phone" maxlength="11" placeholder="11 位手机号" @blur="handlePhoneBlur" />
        </el-form-item>
        <el-form-item v-if="duplicate" label="查重结果">
          <el-alert type="warning" :closable="false" show-icon>
            该手机号已存在账户「{{ duplicate.account.title }}」，含 {{ duplicate.members.length }} 位成员。
            <div class="dup-actions">
              <el-button size="small" @click="goDetail(duplicate.members[0]?.id)">查看已有成员</el-button>
              <el-button size="small" type="primary" @click="switchToAddMember">新增家庭成员</el-button>
            </div>
          </el-alert>
        </el-form-item>
        <el-form-item label="账户称呼">
          <el-input v-model="createForm.title" placeholder="可空，默认取首位成员姓名" />
        </el-form-item>
        <el-form-item label="成员姓名" required>
          <el-input v-model="createForm.member_name" />
        </el-form-item>
        <el-form-item label="关系">
          <el-select v-model="createForm.relation" style="width: 100%">
            <el-option v-for="o in RELATION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源渠道">
          <el-select v-model="createForm.source_channel" clearable placeholder="未填" style="width: 100%">
            <el-option v-for="o in SOURCE_CHANNEL_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="生日">
          <el-date-picker v-model="createForm.birthday" type="date" value-format="YYYY-MM-DD" placeholder="可选" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="createForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreateAccount">保存</el-button>
      </template>
    </el-dialog>

    <!-- 在已有账户下新增家庭成员 -->
    <el-dialog v-model="memberVisible" title="新增家庭成员" width="480px">
      <el-form :model="memberForm" label-width="100px">
        <el-form-item label="账户" required>
          <AccountSelect v-model="memberForm.account_id" />
        </el-form-item>
        <el-form-item label="成员姓名" required>
          <el-input v-model="memberForm.name" />
        </el-form-item>
        <el-form-item label="关系">
          <el-select v-model="memberForm.relation" style="width: 100%">
            <el-option v-for="o in RELATION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="memberForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="memberVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreateMember">保存</el-button>
      </template>
    </el-dialog>

    <!-- 客户档案导入：上传 → 预览逐行原因 → 确认才写入（取消不写库） -->
    <el-dialog v-model="importVisible" title="导入客户档案" width="760px" @closed="resetImport">
      <el-alert type="info" :closable="false" show-icon class="import-tip">
        支持 .xlsx / .xls / .csv，单次不超过 1000 行、10MB；只做新增，手机号已存在的行会被跳过。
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
          <el-table-column prop="phone" label="手机号" width="140" />
          <el-table-column label="结果" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="importRowResultTag(row.result)">
                {{ importRowResultLabel(row.result) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="原因" min-width="220">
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

    <!-- 批量编辑：只允许「关系 / 来源渠道 / 备注」三项，全有或全无 -->
    <el-dialog v-model="batchEditVisible" title="批量编辑成员" width="560px" @closed="resetBatchEdit">
      <el-alert type="info" :closable="false" show-icon>
        已选 {{ selectedRows.length }} 位成员；任一成员不存在时整批不生效，不会修改任何一行。
      </el-alert>

      <el-form :model="batchEditForm" label-width="150px" class="batch-edit-form">
        <el-form-item>
          <el-checkbox v-model="batchEditForm.use_relation">修改「与户主关系」</el-checkbox>
          <el-select v-if="batchEditForm.use_relation" v-model="batchEditForm.relation" style="width: 100%">
            <el-option v-for="o in RELATION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="batchEditForm.use_channel">修改「来源渠道」</el-checkbox>
          <el-select v-if="batchEditForm.use_channel" v-model="batchEditForm.source_channel" placeholder="请选择" style="width: 100%">
            <el-option v-for="o in SOURCE_CHANNEL_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            <el-option label="未填（清空）" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="batchEditForm.use_remark">修改「备注」</el-checkbox>
          <el-input
            v-if="batchEditForm.use_remark"
            v-model="batchEditForm.remark"
            type="textarea"
            :rows="3"
            maxlength="500"
            show-word-limit
          />
        </el-form-item>
      </el-form>

      <div v-if="batchEditResult && batchEditResult.rows.length" class="batch-edit-errors">
        <el-alert type="error" :closable="false" show-icon>
          未修改任何成员（{{ batchEditResult.rows.length }} 行失败）
        </el-alert>
        <el-table :data="batchEditResult.rows" border stripe size="small" max-height="200">
          <el-table-column prop="id" label="成员ID" width="100" />
          <el-table-column prop="reason" label="失败原因" min-width="200" />
        </el-table>
      </div>

      <template #footer>
        <el-button @click="batchEditVisible = false">取消</el-button>
        <el-button type="primary" :loading="batchEditing" @click="submitBatchEdit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  batchEditMembers,
  checkBarberPhone,
  confirmMemberImport,
  createBarberAccount,
  createBarberMember,
  downloadMemberImportTemplate,
  exportMembers,
  getBarberMemberList,
  previewMemberImport,
} from '@/api'
import {
  fmtTime,
  importRowResultLabel,
  importRowResultTag,
  RELATION_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  relationLabel,
} from '@/utils/barber'
import AccountSelect from '@/components/AccountSelect.vue'
import EmptyBlock from '@/components/EmptyBlock.vue'

const appStore = useAppStore()
const router = useRouter()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const submitting = ref(false)
const query = reactive({
  page: 1,
  page_size: 10,
  keyword: '',
  phone_last_four: '',
  relation: null,
  source_channel: null,
})

const createVisible = ref(false)
const duplicate = ref(null)
const createForm = reactive({
  phone: '',
  title: '',
  member_name: '',
  relation: 1,
  source_channel: null,
  birthday: '',
  remark: '',
})

const memberVisible = ref(false)
const memberForm = reactive({ account_id: 0, name: '', relation: 1, remark: '' })

// 多选与批量编辑
const tableRef = ref(null)
const selectedRows = ref([])
const exporting = ref(false)
const batchEditVisible = ref(false)
const batchEditing = ref(false)
const batchEditResult = ref(null)
const batchEditForm = reactive({
  use_relation: false,
  relation: 1,
  use_channel: false,
  source_channel: null,
  use_remark: false,
  remark: '',
})

// 导入（上传 → 预览 → 确认）
const uploadRef = ref(null)
const importVisible = ref(false)
const importing = ref(false)
const confirming = ref(false)
const importFile = ref(null)
const importPreview = ref(null)

async function fetchList() {
  loading.value = true
  try {
    const res = await getBarberMemberList(query)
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
  query.phone_last_four = ''
  query.relation = null
  query.source_channel = null
  handleSearch()
}

function handlePageChange(page) {
  query.page = page
  fetchList()
}

function goDetail(id) {
  if (!id) return
  router.push({ name: 'BarberMemberDetail', params: { id } })
}

function openCreateAccount() {
  duplicate.value = null
  Object.assign(createForm, {
    phone: '',
    title: '',
    member_name: '',
    relation: 1,
    source_channel: null,
    birthday: '',
    remark: '',
  })
  createVisible.value = true
}

// 手机号失焦查重：命中已有账户时给出「查看已有成员 / 新增家庭成员」两个动作入口。
async function handlePhoneBlur() {
  duplicate.value = null
  const phone = createForm.phone.trim()
  if (phone.length !== 11) return
  const res = await checkBarberPhone(phone)
  if (res.data.matched) {
    duplicate.value = res.data
  }
}

function switchToAddMember() {
  memberForm.account_id = duplicate.value.account.id
  memberForm.name = ''
  memberForm.relation = 1
  memberForm.remark = ''
  createVisible.value = false
  memberVisible.value = true
}

async function submitCreateAccount() {
  if (!createForm.phone.trim() || !createForm.member_name.trim()) {
    ElMessage.warning('手机号与成员姓名必填')
    return
  }
  submitting.value = true
  try {
    await createBarberAccount({ ...createForm })
    ElMessage.success('登记成功')
    createVisible.value = false
    fetchList()
  } finally {
    submitting.value = false
  }
}

async function submitCreateMember() {
  if (!memberForm.name.trim()) {
    ElMessage.warning('成员姓名必填')
    return
  }
  submitting.value = true
  try {
    await createBarberMember({ ...memberForm })
    ElMessage.success('新增成功')
    memberVisible.value = false
    fetchList()
  } finally {
    submitting.value = false
  }
}

// ==================== 模板下载与导出 ====================
// 保存 blob 响应为本地文件。
//
// 模板与导出都是 blob：响应拦截器对 blob 不做 code 检查，所以后端用 JSON 体表达的
// 请求级失败（如「单次导出不能超过 10000 行，请缩小筛选范围」）会以 application/json
// 的 blob 到达这里。此时 MUST 把文案解出来提示，且 MUST NOT 落盘一个假文件。
async function saveBlob(res, fallbackName) {
  const data = res ? res.data : null
  if (data && typeof data.type === 'string' && data.type.indexOf('json') >= 0) {
    let msg = '操作失败'
    try {
      const parsed = JSON.parse(await data.text())
      msg = parsed.message || msg
    } catch {
      // 解不出 JSON 时保留兜底文案
    }
    ElMessage.error(msg)
    return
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
  const res = await downloadMemberImportTemplate()
  await saveBlob(res, '客户档案导入模板.xlsx')
}

// 导出筛选参数与列表接口同名，空值不下发（避免 '' 被当成筛选条件）。
function exportQueryParams() {
  const params = {}
  if (query.keyword.trim()) params.keyword = query.keyword.trim()
  if (query.phone_last_four.trim()) params.phone_last_four = query.phone_last_four.trim()
  if (query.relation) params.relation = query.relation
  if (query.source_channel) params.source_channel = query.source_channel
  return params
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportMembers(exportQueryParams())
    await saveBlob(res, '客户档案.xlsx')
  } finally {
    exporting.value = false
  }
}

// ==================== 批量编辑 ====================
function handleSelectionChange(rows) {
  selectedRows.value = rows || []
}

function openBatchEdit() {
  if (!selectedRows.value.length) {
    ElMessage.warning('请先勾选要修改的成员')
    return
  }
  batchEditResult.value = null
  Object.assign(batchEditForm, {
    use_relation: false,
    relation: 1,
    use_channel: false,
    source_channel: null,
    use_remark: false,
    remark: '',
  })
  batchEditVisible.value = true
}

async function submitBatchEdit() {
  if (!batchEditForm.use_relation && !batchEditForm.use_channel && !batchEditForm.use_remark) {
    ElMessage.warning('请至少选择一项要修改的内容')
    return
  }
  const payload = { ids: selectedRows.value.map((row) => row.id) }
  if (batchEditForm.use_relation) payload.relation = batchEditForm.relation
  if (batchEditForm.use_channel) {
    if (batchEditForm.source_channel === null || batchEditForm.source_channel === '') {
      ElMessage.warning('请选择来源渠道（「未填（清空）」会清空该列）')
      return
    }
    payload.source_channel = batchEditForm.source_channel
  }
  if (batchEditForm.use_remark) payload.remark = batchEditForm.remark

  batchEditing.value = true
  try {
    const res = await batchEditMembers(payload)
    const result = res.data || { updated_count: 0, rows: [] }
    if (result.rows && result.rows.length) {
      // 行级失败：逐行展示原因，MUST NOT 提示成功
      batchEditResult.value = result
      return
    }
    ElMessage.success(`已更新 ${result.updated_count} 位成员`)
    batchEditVisible.value = false
    selectedRows.value = []
    if (tableRef.value) tableRef.value.clearSelection()
    fetchList()
  } finally {
    batchEditing.value = false
  }
}

function resetBatchEdit() {
  batchEditResult.value = null
}

// ==================== 导入（上传 → 预览 → 确认） ====================
function openImport() {
  resetImport()
  importVisible.value = true
}

function handleImportFileChange(uploadFile) {
  importFile.value = uploadFile && uploadFile.raw ? uploadFile.raw : null
  // 换文件必须丢弃上一份预览，避免「预览 A 文件、确认 B 文件」。
  importPreview.value = null
}

function handleImportFileRemove() {
  importFile.value = null
  importPreview.value = null
}

function handleImportExceed() {
  ElMessage.warning('一次只能上传一个文件，请先移除已选文件')
}

async function submitPreview() {
  if (!importFile.value) {
    ElMessage.warning('请先选择要导入的文件')
    return
  }
  importing.value = true
  try {
    const res = await previewMemberImport(importFile.value)
    importPreview.value = res.data
    const batch = res.data.batch
    ElMessage.success(
      `解析完成：可导入 ${batch.success_rows} 行，失败 ${batch.failed_rows} 行，跳过 ${batch.skipped_rows} 行`,
    )
  } finally {
    importing.value = false
  }
}

// 只有点「确认导入」才写库；取消或关闭对话框不产生任何写入。
async function submitConfirmImport() {
  if (!importPreview.value) return
  confirming.value = true
  try {
    await confirmMemberImport(importPreview.value.batch.id)
    ElMessage.success('导入完成')
    importVisible.value = false
    fetchList()
  } finally {
    confirming.value = false
  }
}

function resetImport() {
  importFile.value = null
  importPreview.value = null
  if (uploadRef.value) uploadRef.value.clearFiles()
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
.dup-actions {
  margin-top: 8px;
}
.selected-tip {
  margin-left: 12px;
  color: #606266;
  font-size: 13px;
}
.import-tip {
  margin-bottom: 12px;
}
.import-upload {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 12px;
}
.import-counts {
  display: flex;
  gap: 12px;
  margin-bottom: 12px;
}
.batch-edit-form {
  margin-top: 12px;
}
.batch-edit-errors {
  margin-top: 12px;
}
</style>
