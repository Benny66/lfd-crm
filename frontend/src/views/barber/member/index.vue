<template>
  <div>
    <el-card class="search-card" shadow="never">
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
        <el-button v-if="appStore.hasPermission('accounts:create')" type="primary" @click="openCreateAccount">
          新客登记
        </el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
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
        <el-table-column prop="account_id" label="账户ID" width="80" />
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
        <el-form-item label="账户ID" required>
          <el-input-number v-model="memberForm.account_id" :min="1" />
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
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  checkBarberPhone,
  createBarberAccount,
  createBarberMember,
  getBarberMemberList,
} from '@/api'
import { fmtTime, RELATION_OPTIONS, SOURCE_CHANNEL_OPTIONS, relationLabel } from '@/utils/barber'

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
const memberForm = reactive({ account_id: 1, name: '', relation: 1, remark: '' })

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
</style>
