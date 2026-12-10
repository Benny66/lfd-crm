<template>
  <div class="page">
    <van-nav-bar title="理发记录" left-text="返回" left-arrow @click-left="router.back()" />

    <van-notice-bar v-if="!hasPhotoConsent" color="#fff" background="var(--van-danger-color)" wrapable>
      该成员尚未取得照片使用同意，拍照与相册入口已禁用。
    </van-notice-bar>

    <van-cell-group inset title="成员">
      <van-cell title="姓名" :value="memberName || '-'" />
      <van-cell v-if="!hasPhotoConsent" title="照片使用同意" is-link value="去告知并留痕" @click="askConsent" />
      <van-cell v-else title="照片使用同意" value="已取得" />
    </van-cell-group>

    <van-cell-group inset title="服务信息">
      <van-field
        v-model="itemText"
        label="服务项目"
        readonly
        required
        is-link
        placeholder="请选择"
        @click="itemPicker = true"
      />
      <van-field v-model="tagInput" label="发型标签" placeholder="多个用逗号分隔，如 短发,刘海" />
      <van-field v-model="form.formula" label="染膏配方" type="textarea" rows="2" placeholder="如 7/0 + 6/1 比例 2:1，停留 30 分钟" />
      <van-field v-model.number="form.duration_minutes" label="服务耗时" type="digit" placeholder="分钟，可留空" />
      <van-cell title="满意度">
        <template #value>
          <van-rate v-model="form.satisfaction" :size="18" allow-half />
        </template>
      </van-cell>
      <van-field v-model="form.feedback" label="客户反馈" maxlength="300" />
      <van-field v-model="form.remark" label="备注" maxlength="300" />
    </van-cell-group>

    <div v-if="!form.id" class="save-bar">
      <van-button block type="primary" :loading="saving" @click="handleSave">保存记录</van-button>
    </div>

    <template v-else>
      <van-cell-group inset title="照片（最多 9 张）">
        <div class="photo-actions">
          <van-button
            size="small"
            type="primary"
            plain
            :disabled="!hasPhotoConsent || photos.length >= 9 || uploading"
            @click="pickCamera"
          >
            直接拍照
          </van-button>
          <van-button
            size="small"
            plain
            :disabled="!hasPhotoConsent || photos.length >= 9 || uploading"
            @click="pickAlbum"
          >
            从相册选择
          </van-button>
          <span class="hint">选图后自动压缩并上传</span>
        </div>
        <div class="photo-grid">
          <div v-for="p in photos" :key="p.id" class="photo-item">
            <van-image :src="p.url" fit="cover" class="photo-img" @click="onPhotoTap(p)" />
            <van-tag v-if="p.id === coverPhotoId" type="success" class="cover-badge">封面</van-tag>
            <van-icon name="cross" class="photo-del" @click="removePhoto(p)" />
          </div>
          <div v-if="!photos.length" class="empty-hint">还没有照片</div>
        </div>
        <van-cell v-if="pendingCount > 0" title="待补传照片" :value="`${pendingCount} 张（联网后自动补传）`" />
      </van-cell-group>
    </template>

    <input ref="cameraInput" type="file" accept="image/*" capture="environment" hidden @change="onFiles" />
    <input ref="albumInput" type="file" accept="image/*" multiple hidden @change="onFiles" />

    <!-- 服务项目选择 -->
    <van-popup v-model:show="itemPicker" position="bottom" round>
      <div class="picker">
        <div class="picker-title">服务项目</div>
        <van-checkbox-group v-model="form.service_item_ids">
          <van-cell v-for="i in serviceItems" :key="i.id" :title="i.name" clickable @click="toggleItem(i.id)">
            <template #right-icon>
              <van-checkbox :name="i.id" @click.stop />
            </template>
          </van-cell>
        </van-checkbox-group>
        <div class="picker-footer">
          <van-button block type="primary" @click="itemPicker = false">确定</van-button>
        </div>
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showConfirmDialog, showToast } from 'vant'
import {
  createBarberConsent,
  createBarberHaircut,
  deleteBarberHaircutPhoto,
  getBarberHaircut,
  getBarberMember,
  getBarberServiceItemList,
  setBarberHaircutCover,
  uploadBarberHaircutPhotos,
} from '@/api'
import { enqueue, flush, pendingFor } from '@/utils/photoQueue'

const route = useRoute()
const router = useRouter()

const memberId = Number(route.query.member_id || 0)
const memberName = ref(route.query.member_name || '')
const accountId = ref(0)
const consents = ref([])
const serviceItems = ref([])
const photos = ref([])
const coverPhotoId = ref(0)
const pendingCount = ref(0)
const saving = ref(false)
const uploading = ref(false)
const itemPicker = ref(false)
const cameraInput = ref(null)
const albumInput = ref(null)
const tagInput = ref('')

const form = reactive({
  id: 0,
  service_date: '',
  service_item_ids: [],
  formula: '',
  duration_minutes: '',
  satisfaction: 0,
  feedback: '',
  remark: '',
})

const hasPhotoConsent = computed(() => consents.value.some((c) => c.consent_type === 4))
const itemText = computed(() =>
  form.service_item_ids
    .map((id) => serviceItems.value.find((i) => i.id === id)?.name)
    .filter(Boolean)
    .join('、'),
)

function toggleItem(id) {
  const idx = form.service_item_ids.indexOf(id)
  if (idx >= 0) form.service_item_ids.splice(idx, 1)
  else form.service_item_ids.push(id)
}

async function loadMember() {
  if (!memberId) return
  const res = await getBarberMember(memberId)
  memberName.value = res.data.member?.name || memberName.value
  accountId.value = res.data.account?.id || 0
  consents.value = res.data.consents || []
}

async function askConsent() {
  await showConfirmDialog({
    title: '照片使用告知',
    message:
      '我们将为该成员拍摄并存档发型照片，用于下次服务时复刻与对比。照片仅门店内部使用，不作对外传播；客户可随时要求删除。请确认客户已同意。',
    confirmButtonText: '客户已同意',
    cancelButtonText: '取消',
  })
  await createBarberConsent(memberId, {
    account_id: accountId.value,
    consent_type: 4,
    method: '口头确认',
  })
  showToast('已留痕')
  await loadMember()
}

function todayText() {
  const d = new Date()
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

async function handleSave() {
  if (!form.service_item_ids.length) {
    showToast('请选择服务项目')
    return
  }
  saving.value = true
  try {
    const res = await createBarberHaircut({
      member_id: memberId,
      service_date: form.service_date || todayText(),
      service_item_ids: form.service_item_ids,
      style_tags: tagInput.value
        ? tagInput.value.split(/[,，、\s]+/).filter(Boolean)
        : [],
      formula: form.formula,
      duration_minutes: Number(form.duration_minutes) || 0,
      satisfaction: form.satisfaction || 0,
      feedback: form.feedback,
      remark: form.remark,
    })
    form.id = res.data.id
    showToast('已保存，可以拍照了')
  } catch (err) {
    showToast(err?.response?.data?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

function pickCamera() {
  cameraInput.value && cameraInput.value.click()
}

function pickAlbum() {
  albumInput.value && albumInput.value.click()
}

// compress 压缩到长边 ≤1920px，质量 0.85（PRD 3.3.2）。
function compress(file) {
  return new Promise((resolve, reject) => {
    const img = new Image()
    const url = URL.createObjectURL(file)
    img.onload = () => {
      const maxEdge = 1920
      let { width, height } = img
      if (Math.max(width, height) > maxEdge) {
        const scale = maxEdge / Math.max(width, height)
        width = Math.round(width * scale)
        height = Math.round(height * scale)
      }
      const canvas = document.createElement('canvas')
      canvas.width = width
      canvas.height = height
      canvas.getContext('2d').drawImage(img, 0, 0, width, height)
      canvas.toBlob(
        (blob) => {
          URL.revokeObjectURL(url)
          if (!blob) {
            reject(new Error('压缩失败'))
            return
          }
          const name = (file.name || 'photo').replace(/\.[^.]+$/, '') + '.jpg'
          resolve(new File([blob], name, { type: 'image/jpeg' }))
        },
        'image/jpeg',
        0.85,
      )
    }
    img.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error('图片读取失败'))
    }
    img.src = url
  })
}

function fileToDataUrl(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result)
    reader.onerror = reject
    reader.readAsDataURL(file)
  })
}

async function onFiles(e) {
  const files = Array.from(e.target.files || [])
  e.target.value = ''
  if (!files.length) return
  if (photos.value.length + files.length > 9) {
    showToast('单条记录最多 9 张照片')
    return
  }
  uploading.value = true
  for (const raw of files) {
    const file = await compress(raw)
    const isFirst = photos.value.length === 0
    try {
      const res = await uploadBarberHaircutPhotos(form.id, [file])
      const created = (res.data.list || [])[0]
      if (created) {
        photos.value.push(created)
        if (isFirst) {
          coverPhotoId.value = created.id
        }
      }
    } catch (err) {
      // 弱网/失败：落本地队列，联网后补传（AC-3.3-01）
      const dataUrl = await fileToDataUrl(file)
      const ok = enqueue({ recordId: form.id, name: file.name, dataUrl })
      if (!ok) showToast('本地暂存空间不足，请先清理后重试')
      else showToast(err?.response?.data?.message || '已暂存，联网后自动补传')
      refreshPending()
    }
  }
  uploading.value = false
}

function refreshPending() {
  pendingCount.value = form.id ? pendingFor(form.id).length : 0
}

async function tryFlush() {
  if (!form.id || !pendingFor(form.id).length) return
  const before = pendingFor(form.id).length
  await flush(form.id, (recordId, files) => uploadBarberHaircutPhotos(recordId, files))
  await refreshPhotos()
  refreshPending()
  if (before > 0 && pendingFor(form.id).length === 0) showToast('待补传照片已上传')
}

async function refreshPhotos() {
  if (!form.id) return
  const res = await getBarberHaircut(form.id)
  photos.value = res.data.photos || []
  coverPhotoId.value = res.data.cover_photo_id || (photos.value[0] ? photos.value[0].id : 0)
}

async function setCover(photo) {
  await setBarberHaircutCover(form.id, photo.id)
  coverPhotoId.value = photo.id
  showToast('已设为封面')
}

async function removePhoto(photo) {
  await showConfirmDialog({ title: '删除照片', message: '确定删除这张照片？' })
  await deleteBarberHaircutPhoto(form.id, photo.id)
  await refreshPhotos()
}

function onPhotoTap(photo) {
  showConfirmDialog({
    title: '照片操作',
    message: `当前角度：${angleLabel(photo.angle)}`,
    confirmButtonText: '设为封面',
    cancelButtonText: '关闭',
  })
    .then(() => setCover(photo))
    .catch(() => {})
}

function angleLabel(v) {
  return { 1: '正面', 2: '左侧', 3: '右侧', 4: '背面', 5: '细节', 6: '其他' }[v] || '其他'
}

function onOnline() {
  tryFlush()
}

onMounted(async () => {
  await loadMember()
  const res = await getBarberServiceItemList({ page: 1, page_size: 200 })
  serviceItems.value = res.data.list || []
  form.service_date = todayText()
  window.addEventListener('online', onOnline)
  refreshPending()
})

onUnmounted(() => {
  window.removeEventListener('online', onOnline)
})
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
  padding-bottom: 80px;
}
.save-bar {
  padding: 16px;
}
.photo-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px 4px;
}
.hint {
  color: #969799;
  font-size: 12px;
}
.photo-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 12px 16px 16px;
}
.photo-item {
  position: relative;
  width: 96px;
  height: 96px;
}
.photo-img {
  width: 96px;
  height: 96px;
  border-radius: 4px;
  overflow: hidden;
}
.cover-badge {
  position: absolute;
  left: 2px;
  top: 2px;
}
.photo-del {
  position: absolute;
  right: 2px;
  top: 2px;
  color: #fff;
  background: rgba(0, 0, 0, 0.45);
  border-radius: 50%;
  padding: 2px;
}
.empty-hint {
  color: #969799;
  font-size: 13px;
  padding: 8px 0;
}
.picker {
  padding: 16px;
  max-height: 70vh;
  overflow-y: auto;
}
.picker-title {
  font-weight: 600;
  margin-bottom: 8px;
}
.picker-footer {
  margin-top: 16px;
}
</style>
