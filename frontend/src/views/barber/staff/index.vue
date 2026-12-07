<template>
  <div v-loading="loading">
    <el-card shadow="never">
      <template #header>
        <div class="card-header">
          <span>员工管理</span>
          <el-button v-if="canEdit" type="primary" size="small" @click="openCreate">新增员工</el-button>
        </div>
      </template>

      <el-table :data="list" border size="small">
        <el-table-column prop="staff_no" label="工号" min-width="140" />
        <el-table-column prop="name" label="姓名" min-width="120" />
        <el-table-column label="岗位" min-width="110">
          <template #default="{ row }">{{ staffTypeLabel(row.staff_type) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'info'" size="small">
              {{ row.status === 1 ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="关联账号" min-width="150">
          <template #default="{ row }">{{ row.username || '未关联' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <template v-if="canEdit">
              <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
              <el-button v-if="row.user_id" link type="warning" @click="handleUnlink(row)">解绑</el-button>
              <el-button v-else link type="primary" @click="openLink(row)">关联账号</el-button>
            </template>
            <span v-else class="hint">只读</span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑员工' : '新增员工'" width="460px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="工号">
          <el-input v-model="form.staff_no" :disabled="!!editingId" maxlength="32" placeholder="如 S001" />
        </el-form-item>
        <el-form-item label="姓名">
          <el-input v-model="form.name" maxlength="50" placeholder="员工姓名" />
        </el-form-item>
        <el-form-item label="手机号">
          <el-input v-model="form.phone" maxlength="20" placeholder="选填" />
        </el-form-item>
        <el-form-item label="岗位">
          <el-select v-model="form.staff_type" style="width: 100%">
            <el-option v-for="o in STAFF_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="editingId" label="状态">
          <el-switch v-model="form.status" :active-value="1" :inactive-value="0" active-text="启用" inactive-text="停用" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="linkVisible" title="关联登录账号" width="420px">
      <el-form label-width="100px">
        <el-form-item label="用户 ID">
          <el-input-number v-model="linkUserId" :min="1" controls-position="right" />
          <div class="hint">一个账号最多关联一名员工</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="linkVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitLink">关联</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { createStaff, getStaffList, linkStaffUser, unlinkStaffUser, updateStaff } from '@/api'

const appStore = useAppStore()
const canEdit = computed(() => appStore.hasPermission('staff:edit'))

const STAFF_TYPE_OPTIONS = [
  { value: 'barber', label: '发型师' },
  { value: 'manager', label: '店长' },
  { value: 'receptionist', label: '前台' },
  { value: 'technician', label: '技师' },
]
function staffTypeLabel(value) {
  const found = STAFF_TYPE_OPTIONS.find((o) => o.value === value)
  return found ? found.label : value || '-'
}

const loading = ref(false)
const saving = ref(false)
const list = ref([])

const dialogVisible = ref(false)
const editingId = ref(null)
const form = reactive({
  staff_no: '',
  name: '',
  phone: '',
  staff_type: 'barber',
  status: 1,
})

const linkVisible = ref(false)
const linkStaffId = ref(null)
const linkUserId = ref(null)

async function fetchList() {
  loading.value = true
  try {
    const res = await getStaffList()
    list.value = res.data || []
  } finally {
    loading.value = false
  }
}

function resetForm() {
  form.staff_no = ''
  form.name = ''
  form.phone = ''
  form.staff_type = 'barber'
  form.status = 1
}

function openCreate() {
  editingId.value = null
  resetForm()
  dialogVisible.value = true
}

function openEdit(row) {
  editingId.value = row.id
  form.staff_no = row.staff_no
  form.name = row.name
  form.phone = row.phone || ''
  form.staff_type = row.staff_type
  form.status = row.status
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      // 编辑只允许改岗位与状态，工号/姓名/手机号不提交。
      await updateStaff(editingId.value, { staff_type: form.staff_type, status: form.status })
    } else {
      await createStaff({
        staff_no: form.staff_no,
        name: form.name,
        phone: form.phone,
        staff_type: form.staff_type,
        status: form.status,
      })
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    await fetchList()
  } finally {
    saving.value = false
  }
}

function openLink(row) {
  linkStaffId.value = row.id
  linkUserId.value = null
  linkVisible.value = true
}

async function submitLink() {
  if (!linkUserId.value) {
    ElMessage.warning('请填写用户 ID')
    return
  }
  saving.value = true
  try {
    await linkStaffUser(linkStaffId.value, { user_id: linkUserId.value })
    ElMessage.success('关联成功')
    linkVisible.value = false
    await fetchList()
  } finally {
    saving.value = false
  }
}

async function handleUnlink(row) {
  await unlinkStaffUser(row.id)
  ElMessage.success('已解绑')
  await fetchList()
}

onMounted(fetchList)
</script>

<style scoped>
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.hint {
  color: #909399;
  font-size: 12px;
}
</style>
