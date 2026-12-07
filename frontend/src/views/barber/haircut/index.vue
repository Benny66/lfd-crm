<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="客户">
          <el-select
            v-model="query.member_id"
            filterable
            remote
            clearable
            reserve-keyword
            placeholder="姓名搜索"
            :remote-method="searchMembers"
            :loading="memberLoading"
            style="width: 160px"
          >
            <el-option v-for="m in memberOptions" :key="m.id" :label="m.name" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="发型师">
          <el-select v-model="query.stylist_id" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="s in stylists" :key="s.id" :label="s.real_name" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="发型标签">
          <el-input v-model="query.style_tag" clearable placeholder="如 短发" style="width: 120px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="服务日期">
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
        <el-button type="primary" @click="openCreate">新增理发记录</el-button>
        <el-button @click="openRecycle">回收站</el-button>
      </div>

      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column label="封面" width="90">
          <template #default="{ row }">
            <el-image
              v-if="row.cover_url"
              :src="row.cover_url"
              :preview-src-list="[row.cover_url]"
              fit="cover"
              class="cover-thumb"
              preview-teleported
            />
            <span v-else class="muted">无照片</span>
          </template>
        </el-table-column>
        <el-table-column label="服务日期" width="160">
          <template #default="{ row }">{{ row.service_date }}</template>
        </el-table-column>
        <el-table-column prop="member_name" label="成员" width="100" />
        <el-table-column prop="stylist_name" label="发型师" width="100" />
        <el-table-column prop="service_item_text" label="服务项目" min-width="140" show-overflow-tooltip />
        <el-table-column label="发型标签" min-width="120">
          <template #default="{ row }">
            <el-tag v-for="t in row.style_tags" :key="t" size="small" class="tag-gap">{{ t }}</el-tag>
            <span v-if="!row.style_tags || !row.style_tags.length" class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column label="耗时" width="80">
          <template #default="{ row }">{{ row.duration_minutes ? row.duration_minutes + ' 分' : '-' }}</template>
        </el-table-column>
        <el-table-column label="满意度" width="90">
          <template #default="{ row }">
            <span v-if="row.satisfaction">{{ '★'.repeat(row.satisfaction) }}</span>
            <span v-else class="muted">未评</span>
          </template>
        </el-table-column>
        <el-table-column label="照片" width="70">
          <template #default="{ row }">{{ row.photo_count }}</template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button
              v-if="row.order_id > 0"
              link
              type="primary"
              @click="router.push({ name: 'BarberConsume', query: { order_id: row.order_id } })"
            >编辑消费</el-button>
            <el-button link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        v-if="total > query.page_size"
        v-model:current-page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        layout="total, prev, pager, next"
        class="pager"
        @current-change="loadList"
      />
    </el-card>

    <!-- 新增/编辑抽屉 -->
    <el-drawer v-model="drawer" :title="form.id ? '编辑理发记录' : '新增理发记录'" size="560px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="关联成员" required>
          <el-select
            v-model="form.member_id"
            filterable
            remote
            reserve-keyword
            placeholder="姓名搜索"
            :remote-method="searchMembers"
            :loading="memberLoading"
            style="width: 100%"
          >
            <el-option v-for="m in memberOptions" :key="m.id" :label="m.name" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="服务日期" required>
          <el-date-picker
            v-model="form.service_date"
            type="datetime"
            value-format="YYYY-MM-DD HH:mm:ss"
            placeholder="默认当前时间"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="发型师" required>
          <el-select v-model="form.stylist_id" placeholder="请选择" style="width: 100%">
            <el-option v-for="s in stylists" :key="s.id" :label="s.real_name" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="服务项目" required>
          <el-select v-model="form.service_item_ids" multiple style="width: 100%">
            <el-option v-for="i in serviceItems" :key="i.id" :label="i.name" :value="i.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="发型标签">
          <el-select
            v-model="form.style_tags"
            multiple
            filterable
            allow-create
            default-first-option
            placeholder="实际完成效果，可自由输入"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="染膏配方">
          <el-input v-model="form.formula" type="textarea" :rows="2" placeholder="如 7/0 + 6/1 比例 2:1，停留 30 分钟" />
        </el-form-item>
        <el-form-item label="服务耗时">
          <el-input-number v-model="form.duration_minutes" :min="0" :max="600" controls-position="right" />
          <span class="unit">分钟</span>
        </el-form-item>
        <el-form-item label="满意度">
          <el-rate v-model="form.satisfaction" :max="5" clearable />
        </el-form-item>
        <el-form-item label="客户反馈">
          <el-input v-model="form.feedback" maxlength="300" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" maxlength="300" />
        </el-form-item>
      </el-form>

      <!-- 照片区：需先保存记录拿到 id -->
      <el-divider content-position="left">照片（最多 9 张）</el-divider>
      <div v-if="!form.id" class="muted">保存记录后可上传照片</div>
      <template v-else>
        <div class="photo-actions">
          <el-button type="primary" plain :loading="uploading" @click="pickFiles">上传照片</el-button>
          <span class="muted">支持 jpg/png/webp，单张 ≤5MB</span>
          <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/webp" multiple hidden @change="handleFiles" />
        </div>
        <div class="photo-grid">
          <div v-for="p in photos" :key="p.id" class="photo-item">
            <el-image :src="p.url" fit="cover" class="photo-img" :preview-src-list="[p.url]" preview-teleported />
            <el-tag v-if="p.id === coverPhotoId" size="small" type="success" class="cover-badge">封面</el-tag>
            <div class="photo-ops">
              <el-select :model-value="p.angle" size="small" style="width: 84px" @change="(v) => changeAngle(p, v)">
                <el-option v-for="o in PHOTO_ANGLE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
              <el-button link type="primary" size="small" @click="setCover(p)">设封面</el-button>
              <el-button link type="danger" size="small" @click="removePhoto(p)">删除</el-button>
            </div>
          </div>
          <div v-if="!photos.length" class="muted">暂无照片</div>
        </div>
      </template>

      <template #footer>
        <el-button @click="drawer = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
    </el-drawer>

    <!-- 回收站抽屉 -->
    <el-drawer v-model="recycleDrawer" title="理发记录回收站（保留 30 天）" size="720px">
      <el-table v-loading="recycleLoading" :data="recycleRows" border>
        <el-table-column label="删除时间" width="160">
          <template #default="{ row }">{{ row.deleted_at }}</template>
        </el-table-column>
        <el-table-column prop="member_name" label="成员" width="100" />
        <el-table-column label="服务日期" width="160">
          <template #default="{ row }">{{ row.service_date }}</template>
        </el-table-column>
        <el-table-column prop="service_item_text" label="服务项目" min-width="120" show-overflow-tooltip />
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="handleRestore(row)">恢复</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'
import {
  getBarberHaircutList,
  getBarberHaircut,
  createBarberHaircut,
  updateBarberHaircut,
  deleteBarberHaircut,
  restoreBarberHaircut,
  getBarberHaircutRecycleBin,
  uploadBarberHaircutPhotos,
  updateBarberHaircutPhoto,
  deleteBarberHaircutPhoto,
  setBarberHaircutCover,
  getBarberStylistList,
  getBarberServiceItemList,
  getBarberMemberList,
} from '@/api'
import { PHOTO_ANGLE_OPTIONS } from '@/utils/barber'

const loading = ref(false)
const router = useRouter()
const saving = ref(false)
const uploading = ref(false)
const rows = ref([])
const total = ref(0)
const dateRange = ref([])
const query = reactive({ page: 1, page_size: 20, member_id: null, stylist_id: null, style_tag: '', from: '', to: '' })

const stylists = ref([])
const serviceItems = ref([])
const memberOptions = ref([])
const memberLoading = ref(false)

const drawer = ref(false)
const form = reactive({
  id: 0,
  member_id: null,
  service_date: '',
  stylist_id: null,
  service_item_ids: [],
  style_tags: [],
  formula: '',
  duration_minutes: 0,
  satisfaction: 0,
  feedback: '',
  remark: '',
})
const photos = ref([])
const coverPhotoId = ref(0)
const fileInput = ref(null)

const recycleDrawer = ref(false)
const recycleLoading = ref(false)
const recycleRows = ref([])

function buildParams() {
  const params = { page: query.page, page_size: query.page_size }
  if (query.member_id) params.member_id = query.member_id
  if (query.stylist_id) params.stylist_id = query.stylist_id
  if (query.style_tag) params.style_tag = query.style_tag
  if (dateRange.value && dateRange.value.length === 2) {
    params.from = dateRange.value[0]
    params.to = dateRange.value[1]
  }
  return params
}

async function loadList() {
  loading.value = true
  try {
    const res = await getBarberHaircutList(buildParams())
    rows.value = res.data.list || []
    total.value = res.data.total || 0
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  query.page = 1
  loadList()
}

function handleReset() {
  query.member_id = null
  query.stylist_id = null
  query.style_tag = ''
  dateRange.value = []
  query.page = 1
  loadList()
}

async function searchMembers(keyword) {
  memberLoading.value = true
  try {
    const res = await getBarberMemberList({ keyword: keyword || '', page: 1, page_size: 20 })
    memberOptions.value = res.data.list || []
  } finally {
    memberLoading.value = false
  }
}

function resetForm() {
  Object.assign(form, {
    id: 0,
    member_id: null,
    service_date: '',
    stylist_id: null,
    service_item_ids: [],
    style_tags: [],
    formula: '',
    duration_minutes: 0,
    satisfaction: 0,
    feedback: '',
    remark: '',
  })
  photos.value = []
  coverPhotoId.value = 0
}

function openCreate() {
  resetForm()
  drawer.value = true
}

async function openEdit(row) {
  resetForm()
  const res = await getBarberHaircut(row.id)
  const d = res.data
  Object.assign(form, {
    id: d.id,
    member_id: d.member_id,
    service_date: d.service_date,
    stylist_id: d.stylist_id,
    service_item_ids: d.service_item_ids || [],
    style_tags: d.style_tags || [],
    formula: d.formula || '',
    duration_minutes: d.duration_minutes || 0,
    satisfaction: d.satisfaction || 0,
    feedback: d.feedback || '',
    remark: d.remark || '',
  })
  // 成员下拉需要能看到当前成员名
  memberOptions.value = [{ id: d.member_id, name: d.member_name || `成员 ${d.member_id}` }]
  photos.value = d.photos || []
  coverPhotoId.value = d.cover_photo_id || (d.photos && d.photos[0] ? d.photos[0].id : 0)
  drawer.value = true
}

async function handleSave() {
  if (!form.member_id || !form.stylist_id || !form.service_item_ids.length) {
    ElMessage.warning('成员、发型师、服务项目为必填')
    return
  }
  saving.value = true
  try {
    const payload = { ...form }
    delete payload.id
    if (form.id) {
      await updateBarberHaircut(form.id, payload)
      ElMessage.success('已保存')
      await refreshPhotos()
    } else {
      const res = await createBarberHaircut(payload)
      form.id = res.data.id
      ElMessage.success('已创建，可继续上传照片')
      photos.value = []
    }
    loadList()
  } finally {
    saving.value = false
  }
}

async function refreshPhotos() {
  if (!form.id) return
  const res = await getBarberHaircut(form.id)
  photos.value = res.data.photos || []
  coverPhotoId.value = res.data.cover_photo_id || 0
}

function pickFiles() {
  fileInput.value && fileInput.value.click()
}

async function handleFiles(e) {
  const files = Array.from(e.target.files || [])
  e.target.value = ''
  if (!files.length) return
  if (photos.value.length + files.length > 9) {
    ElMessage.warning('单条记录最多 9 张照片')
    return
  }
  uploading.value = true
  try {
    await uploadBarberHaircutPhotos(form.id, files)
    ElMessage.success('上传成功')
    await refreshPhotos()
    loadList()
  } catch (err) {
    ElMessage.error(err?.response?.data?.message || err?.message || '上传失败')
  } finally {
    uploading.value = false
  }
}

async function changeAngle(photo, angle) {
  await updateBarberHaircutPhoto(form.id, photo.id, { angle })
  photo.angle = angle
}

async function setCover(photo) {
  await setBarberHaircutCover(form.id, photo.id)
  coverPhotoId.value = photo.id
  ElMessage.success('已设为封面')
  loadList()
}

async function removePhoto(photo) {
  await ElMessageBox.confirm('删除这张照片？', '提示', { type: 'warning' })
  await deleteBarberHaircutPhoto(form.id, photo.id)
  await refreshPhotos()
  loadList()
}

async function handleDelete(row) {
  await ElMessageBox.confirm(
    `删除 ${row.member_name} 在 ${row.service_date} 的理发记录？删除后可在回收站恢复（保留 30 天）。`,
    '删除确认',
    { type: 'warning' },
  )
  await deleteBarberHaircut(row.id, { confirm: true })
  ElMessage.success('已移入回收站')
  loadList()
}

async function openRecycle() {
  recycleDrawer.value = true
  recycleLoading.value = true
  try {
    const res = await getBarberHaircutRecycleBin({ page: 1, page_size: 50 })
    recycleRows.value = res.data.list || []
  } finally {
    recycleLoading.value = false
  }
}

async function handleRestore(row) {
  await restoreBarberHaircut(row.id)
  ElMessage.success('已恢复')
  recycleRows.value = recycleRows.value.filter((r) => r.id !== row.id)
  loadList()
}

onMounted(async () => {
  loadList()
  const [s, items] = await Promise.all([getBarberStylistList(), getBarberServiceItemList({ page: 1, page_size: 200 })])
  stylists.value = s.data.list || []
  serviceItems.value = items.data.list || []
})
</script>

<style scoped>
.search-card {
  margin-bottom: 12px;
}
.toolbar {
  margin-bottom: 12px;
}
.cover-thumb {
  width: 56px;
  height: 56px;
  border-radius: 4px;
}
.photo-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
.photo-item {
  position: relative;
  width: 150px;
}
.photo-img {
  width: 150px;
  height: 120px;
  border-radius: 4px;
}
.photo-ops {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 4px;
}
.cover-badge {
  position: absolute;
  top: 4px;
  left: 4px;
}
.photo-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.tag-gap {
  margin-right: 4px;
}
.muted {
  color: #909399;
  font-size: 12px;
}
.pager {
  margin-top: 12px;
  justify-content: flex-end;
}
.unit {
  margin-left: 8px;
  color: #909399;
}
</style>
