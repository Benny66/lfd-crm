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
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  createBarberServiceItem,
  deleteBarberServiceItem,
  getBarberServiceItemList,
  updateBarberServiceItem,
} from '@/api'
import { toCents, yuan } from '@/utils/barber'

const appStore = useAppStore()

const list = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const query = reactive({ page: 1, page_size: 10, keyword: '', category: '', status: null })

const dialogVisible = ref(false)
const editingId = ref(null)
const form = reactive({ name: '', category: '', price_yuan: 0, duration_minutes: 30, sort: 0 })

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
</style>
