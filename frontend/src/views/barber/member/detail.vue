<template>
  <div v-loading="loading">
    <!-- 账户条 -->
    <el-card class="account-bar" shadow="never">
      <div class="account-row">
        <div>
          <span class="account-title">{{ account?.title || '-' }}</span>
          <el-tag class="ml8" size="small">{{ levelLabel(account?.level) }}</el-tag>
          <el-tag class="ml8" size="small" :type="account?.is_member ? 'success' : 'info'">
            {{ account?.is_member ? '会员' : '非会员' }}
          </el-tag>
        </div>
        <div class="account-metrics">
          <span>储值本金 <b>{{ yuan(account?.principal_balance_cents) }}</b> 元</span>
          <span>赠送金 <b>{{ yuan(account?.gift_balance_cents) }}</b> 元</span>
          <span>积分 <b>{{ account?.points_balance ?? 0 }}</b></span>
        </div>
        <div>
          <span>手机号：{{ fullPhone || account?.phone_masked || '-' }}</span>
          <el-button
            v-if="appStore.hasPermission('members:phone:view') && !fullPhone"
            link
            type="primary"
            class="ml8"
            @click="handleShowPhone"
          >
            查看完整手机号
          </el-button>
        </div>
      </div>
      <!-- 成员切换：需先取得完整手机号（该动作写审计），再按手机号查回账户下全部成员 -->
      <div v-if="siblings.length > 1" class="sibling-row">
        <span class="sibling-label">账户成员：</span>
        <el-tag
          v-for="m in siblings"
          :key="m.id"
          class="sibling-tag"
          :type="m.id === memberId ? 'primary' : 'info'"
          @click="switchMember(m.id)"
        >
          {{ m.name }}（{{ relationLabel(m.relation) }}）
        </el-tag>
      </div>
    </el-card>

    <el-card shadow="never">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="基本信息" name="base">
          <el-form :model="baseForm" label-width="110px" style="max-width: 560px">
            <el-form-item label="姓名" required>
              <el-input v-model="baseForm.name" />
            </el-form-item>
            <el-form-item label="关系">
              <el-select v-model="baseForm.relation" style="width: 100%">
                <el-option v-for="o in RELATION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="头像">
              <div class="avatar-editor">
                <img
                  v-if="baseForm.avatar"
                  class="avatar-preview"
                  :src="baseForm.avatar"
                  alt="头像预览"
                />
                <el-avatar v-else :size="64">{{ (baseForm.name || '?').slice(0, 1) }}</el-avatar>
                <div v-if="appStore.hasPermission('members:edit')" class="avatar-actions">
                  <el-upload
                    :show-file-list="false"
                    accept="image/jpeg,image/png,image/webp"
                    :before-upload="beforeAvatarUpload"
                    :http-request="handleAvatarUpload"
                  >
                    <el-button size="small" type="primary">
                      {{ baseForm.avatar ? '更换头像' : '上传头像' }}
                    </el-button>
                  </el-upload>
                  <el-button v-if="baseForm.avatar" size="small" plain type="danger" @click="removeAvatar">
                    移除
                  </el-button>
                  <span class="avatar-tip">jpg/png/webp，不超过 5MB；点「保存资料」后生效</span>
                </div>
              </div>
            </el-form-item>
            <el-form-item label="微信号">
              <el-input v-model="baseForm.wechat" />
            </el-form-item>
            <el-form-item label="生日">
              <el-date-picker v-model="baseForm.birthday" type="date" value-format="YYYY-MM-DD" placeholder="可选" />
            </el-form-item>
            <el-form-item label="来源渠道">
              <el-select v-model="baseForm.source_channel" clearable placeholder="未填" style="width: 100%">
                <el-option v-for="o in SOURCE_CHANNEL_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="备注">
              <el-input v-model="baseForm.remark" type="textarea" :rows="2" />
            </el-form-item>
            <el-form-item label="到店统计">
              <span>到店 {{ member?.visit_count ?? 0 }} 次，累计消费 {{ yuan(member?.total_spent_cents) }} 元</span>
            </el-form-item>
            <el-form-item v-if="appStore.hasPermission('members:edit')">
              <el-button type="primary" :loading="saving" @click="submitBase">保存资料</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="偏好与禁忌" name="pref">
          <el-alert
            v-if="prefForm.taboo_tags.length"
            class="taboo-alert"
            type="error"
            :closable="false"
            show-icon
            title="禁忌提示"
            :description="prefForm.taboo_tags.join('、')"
          />
          <el-form :model="prefForm" label-width="110px" style="max-width: 560px">
            <el-form-item label="发型标签">
              <div class="tag-field">
                <el-select v-model="prefForm.hairstyle_tags" multiple filterable allow-create default-first-option style="flex: 1">
                  <el-option v-for="o in hairstyleTagOptions" :key="o.id" :label="o.label" :value="o.label" />
                </el-select>
                <el-link v-if="appStore.hasPermission('dict:create')" type="primary" :underline="false" @click="goAddTag('hairstyle_tags')">新增标签</el-link>
              </div>
            </el-form-item>
            <el-form-item label="长度偏好">
              <el-select v-model="prefForm.length_pref" style="width: 100%">
                <el-option v-for="o in LENGTH_PREF_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="染发标签">
              <div class="tag-field">
                <el-select v-model="prefForm.color_tags" multiple filterable allow-create default-first-option style="flex: 1">
                  <el-option v-for="o in colorTagOptions" :key="o.id" :label="o.label" :value="o.label" />
                </el-select>
                <el-link v-if="appStore.hasPermission('dict:create')" type="primary" :underline="false" @click="goAddTag('color_tags')">新增标签</el-link>
              </div>
            </el-form-item>
            <el-form-item label="染发备注">
              <el-input v-model="prefForm.color_note" />
            </el-form-item>
            <el-form-item label="禁忌标签">
              <div class="tag-field">
                <el-select v-model="prefForm.taboo_tags" multiple filterable allow-create default-first-option style="flex: 1">
                  <el-option v-for="o in tabooTagOptions" :key="o.id" :label="o.label" :value="o.label" />
                </el-select>
                <el-link v-if="appStore.hasPermission('dict:create')" type="primary" :underline="false" @click="goAddTag('taboo_tags')">新增标签</el-link>
              </div>
            </el-form-item>
            <el-form-item label="偏好店员ID">
              <el-input-number v-model="prefForm.preferred_staff_id" :min="0" />
            </el-form-item>
            <el-form-item label="时间偏好">
              <div class="tag-field">
                <el-select v-model="prefForm.time_prefs" multiple filterable allow-create default-first-option style="flex: 1">
                  <el-option v-for="o in timePrefOptions" :key="o.id" :label="o.label" :value="o.label" />
                </el-select>
                <el-link v-if="appStore.hasPermission('dict:create')" type="primary" :underline="false" @click="goAddTag('time_prefs')">新增标签</el-link>
              </div>
            </el-form-item>
            <el-form-item label="服务偏好">
              <div class="tag-field">
                <el-select v-model="prefForm.service_prefs" multiple filterable allow-create default-first-option style="flex: 1">
                  <el-option v-for="o in servicePrefOptions" :key="o.id" :label="o.label" :value="o.label" />
                </el-select>
                <el-link v-if="appStore.hasPermission('dict:create')" type="primary" :underline="false" @click="goAddTag('service_prefs')">新增标签</el-link>
              </div>
            </el-form-item>
            <el-form-item label="备注">
              <el-input v-model="prefForm.note" type="textarea" :rows="2" />
            </el-form-item>
            <el-form-item v-if="appStore.hasPermission('members:edit')">
              <el-button type="primary" :loading="saving" @click="submitPreference">保存偏好</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="余额流水" name="balance">
          <el-table :data="balanceLedgers" border stripe size="small">
            <el-table-column prop="ledger_no" label="流水号" min-width="150" />
            <el-table-column label="变动类型" width="100">
              <template #default="{ row }">{{ balanceChangeLabel(row.change_type) }}</template>
            </el-table-column>
            <el-table-column label="本金变动" width="110">
              <template #default="{ row }">{{ yuan(row.principal_change_cents) }}</template>
            </el-table-column>
            <el-table-column label="赠送金变动" width="110">
              <template #default="{ row }">{{ yuan(row.gift_change_cents) }}</template>
            </el-table-column>
            <el-table-column label="变动后本金" width="110">
              <template #default="{ row }">{{ yuan(row.principal_after_cents) }}</template>
            </el-table-column>
            <el-table-column prop="ref_no" label="关联单号" min-width="140" />
            <el-table-column prop="remark" label="备注" min-width="140" />
            <el-table-column prop="created_at" label="时间" width="170" :formatter="(r) => fmtTime(r.created_at)" />
          </el-table>
        </el-tab-pane>

        <el-tab-pane label="积分流水" name="points">
          <el-table :data="pointsLedgers" border stripe size="small">
            <el-table-column prop="ledger_no" label="流水号" min-width="150" />
            <el-table-column label="变动类型" width="100">
              <template #default="{ row }">{{ pointsChangeLabel(row.change_type) }}</template>
            </el-table-column>
            <el-table-column prop="amount" label="变动" width="90" />
            <el-table-column prop="balance_after" label="变动后" width="90" />
            <el-table-column label="来源" width="100">
              <template #default="{ row }">{{ pointsSourceLabel(row.source) }}</template>
            </el-table-column>
            <el-table-column prop="ref_no" label="关联单号" min-width="140" />
            <el-table-column prop="remark" label="备注" min-width="140" />
            <el-table-column prop="created_at" label="时间" width="170" :formatter="(r) => fmtTime(r.created_at)" />
          </el-table>
        </el-tab-pane>

        <el-tab-pane label="订单" name="order">
          <el-table
            :data="orders"
            border
            stripe
            size="small"
            row-key="id"
            v-loading="orderLoading"
            @expand-change="handleOrderExpand"
          >
            <el-table-column type="expand">
              <template #default="{ row }">
                <div class="order-expand">
                  <el-table :data="orderItemsMap[row.id] || []" border size="small">
                    <el-table-column prop="item_name" label="项目" min-width="140" />
                    <el-table-column prop="qty" label="数量" width="70" />
                    <el-table-column label="小计" width="110">
                      <template #default="{ row: it }">{{ yuan(it.subtotal_cents) }}</template>
                    </el-table-column>
                  </el-table>
                  <el-empty v-if="!orderItemsMap[row.id]" description="明细加载中" :image-size="60" />
                </div>
              </template>
            </el-table-column>
            <el-table-column prop="order_no" label="订单号" min-width="160" />
            <el-table-column label="项目摘要" min-width="180">
              <template #default="{ row }">{{ orderSummary(row) }}</template>
            </el-table-column>
            <el-table-column label="实收" width="110">
              <template #default="{ row }">{{ yuan(row.paid_cents) }}</template>
            </el-table-column>
            <el-table-column prop="points_earned" label="积分" width="80" />
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="orderStatusTag(row.status)">{{ orderStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="paid_at" label="支付时间" width="170" :formatter="(r) => fmtTime(r.paid_at)" />
          </el-table>
          <el-empty v-if="!orderLoading && !orders.length" description="该成员暂无订单" />
          <el-pagination
            v-if="orderTotal > orderQuery.page_size"
            class="pagination"
            :current-page="orderQuery.page"
            :page-size="orderQuery.page_size"
            :total="orderTotal"
            layout="total, prev, pager, next"
            @current-change="handleOrderPageChange"
          />
        </el-tab-pane>

        <el-tab-pane label="同意留痕" name="consent">
          <div class="toolbar">
            <el-select v-model="consentType" placeholder="选择告知类型" style="width: 220px">
              <el-option v-for="o in CONSENT_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
            <el-input v-model="consentMethod" placeholder="告知方式（口头/短信/纸质）" style="width: 200px" class="ml8" />
            <el-button
              v-if="appStore.hasPermission('members:edit')"
              type="primary"
              class="ml8"
              @click="submitConsent"
            >
              登记告知
            </el-button>
          </div>
          <el-table :data="consents" border stripe size="small">
            <el-table-column label="告知类型" width="200">
              <template #default="{ row }">
                {{ CONSENT_TYPE_OPTIONS.find((o) => o.value === row.consent_type)?.label || row.consent_type }}
              </template>
            </el-table-column>
            <el-table-column prop="method" label="方式" width="140" />
            <el-table-column prop="confirmed_by" label="确认人" width="90" />
            <el-table-column prop="confirmed_at" label="确认时间" width="170" />
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  checkBarberPhone,
  createBarberConsent,
  getBarberAccountPhone,
  getBarberBalanceLedgerList,
  getBarberMember,
  getBarberOrder,
  getBarberOrderList,
  getBarberPointsLedgerList,
  getDictItemsByCode,
  saveBarberPreference,
  updateBarberMember,
  uploadMemberAvatar,
} from '@/api'
import { fmtTime, CONSENT_TYPE_OPTIONS, LENGTH_PREF_OPTIONS, RELATION_OPTIONS, SOURCE_CHANNEL_OPTIONS, balanceChangeLabel, levelLabel, orderStatusLabel, orderStatusTag, pointsChangeLabel, pointsSourceLabel, relationLabel, toArray, yuan } from '@/utils/barber'

const appStore = useAppStore()
const route = useRoute()
const router = useRouter()

const memberId = computed(() => Number(route.params.id))
const loading = ref(false)
const saving = ref(false)
const activeTab = ref('base')

const member = ref(null)
const account = ref(null)
const consents = ref([])
const siblings = ref([])
const fullPhone = ref('')
const balanceLedgers = ref([])
const pointsLedgers = ref([])
const orders = ref([])
const orderTotal = ref(0)
const orderLoading = ref(false)
const orderQuery = reactive({ page: 1, page_size: 10 })
// 展开行时懒加载的订单明细：{ [orderID]: items }
const orderItemsMap = reactive({})

const baseForm = reactive({
  name: '',
  relation: 1,
  avatar: '',
  wechat: '',
  birthday: '',
  source_channel: null,
  remark: '',
})

const prefForm = reactive({
  hairstyle_tags: [],
  length_pref: 0,
  color_tags: [],
  color_note: '',
  taboo_tags: [],
  preferred_staff_id: 0,
  time_prefs: [],
  service_prefs: [],
  note: '',
})

// 五个偏好下拉的选项来源：字典公共池按 code 拉取的启用项（种子 label = value）。
// allow-create 的临时输入只进 prefForm 数组，不回写这些选项/字典池。
const hairstyleTagOptions = ref([])
const colorTagOptions = ref([])
const tabooTagOptions = ref([])
const timePrefOptions = ref([])
const servicePrefOptions = ref([])

const PREF_TAG_CODES = {
  hairstyle: 'hairstyle_tags',
  color: 'color_tags',
  taboo: 'taboo_tags',
  time: 'time_prefs',
  service: 'service_prefs',
}

// 并发拉取五个字典类型的启用项。单个失败降级为该下拉的空选项，并只提示一次，
// 不阻断成员详情渲染（这些选项只影响能否点选默认项，临时输入仍可用）。
async function fetchPrefTagOptions() {
  const codes = Object.values(PREF_TAG_CODES)
  let hasFailure = false
  const results = await Promise.all(
    codes.map((code) =>
      getDictItemsByCode(code)
        .then((res) => res?.data || [])
        .catch(() => {
          hasFailure = true
          return []
        })
    )
  )
  hairstyleTagOptions.value = results[0]
  colorTagOptions.value = results[1]
  tabooTagOptions.value = results[2]
  timePrefOptions.value = results[3]
  servicePrefOptions.value = results[4]
  if (hasFailure) {
    ElMessage.warning('部分标签选项加载失败，仍可手动输入标签')
  }
}

const consentType = ref(1)
const consentMethod = ref('口头告知')

function fillForms() {
  const m = member.value || {}
  Object.assign(baseForm, {
    name: m.name || '',
    relation: m.relation || 1,
    avatar: m.avatar || '',
    wechat: m.wechat || '',
    birthday: m.birthday ? String(m.birthday).slice(0, 10) : '',
    source_channel: m.source_channel || null,
    remark: m.remark || '',
  })
  const p = m.preference || {}
  Object.assign(prefForm, {
    hairstyle_tags: toArray(p.hairstyle_tags),
    length_pref: p.length_pref || 0,
    color_tags: toArray(p.color_tags),
    color_note: p.color_note || '',
    taboo_tags: toArray(p.taboo_tags),
    preferred_staff_id: p.preferred_staff_id || 0,
    time_prefs: toArray(p.time_prefs),
    service_prefs: toArray(p.service_prefs),
    note: p.note || '',
  })
}

async function fetchDetail() {
  loading.value = true
  try {
    const res = await getBarberMember(memberId.value)
    member.value = res.data.member
    account.value = res.data.account
    // MemberDetail 把 preference 放在顶层，不挂在 member 上；这里挂回去便于表单统一取值。
    member.value.preference = res.data.preference || null
    consents.value = res.data.consents || []
    fillForms()
    await Promise.all([fetchLedgers(), fetchOrders(), fetchPrefTagOptions()])
  } finally {
    loading.value = false
  }
}

async function fetchOrders() {
  if (!appStore.hasPermission('orders:view')) return
  orderLoading.value = true
  try {
    const res = await getBarberOrderList({
      page: orderQuery.page,
      page_size: orderQuery.page_size,
      member_id: memberId.value,
    })
    orders.value = res.data.list || []
    orderTotal.value = res.data.total || 0
  } finally {
    orderLoading.value = false
  }
}

function handleOrderPageChange(page) {
  orderQuery.page = page
  fetchOrders()
}

// 展开行时才拉明细，避免列表页 N+1。
async function handleOrderExpand(row, expanded) {
  if (!expanded || orderItemsMap[row.id]) return
  const res = await getBarberOrder(row.id)
  orderItemsMap[row.id] = res.data.items || []
}

function orderSummary(row) {
  const items = orderItemsMap[row.id]
  if (!items) return '展开查看明细'
  return items.map((it) => `${it.item_name}×${it.qty}`).join('、') || '-'
}

async function fetchLedgers() {
  if (!account.value) return
  const [balance, points] = await Promise.all([
    getBarberBalanceLedgerList({ page: 1, page_size: 50, account_id: account.value.id }),
    getBarberPointsLedgerList({ page: 1, page_size: 50, account_id: account.value.id }),
  ])
  balanceLedgers.value = balance.data.list || []
  pointsLedgers.value = points.data.list || []
}

async function handleShowPhone() {
  const res = await getBarberAccountPhone(account.value.id)
  fullPhone.value = res.data.phone
  const check = await checkBarberPhone(fullPhone.value)
  siblings.value = check.data.members || []
}

function switchMember(id) {
  if (id === memberId.value) return
  fullPhone.value = ''
  siblings.value = []
  router.push({ name: 'BarberMemberDetail', params: { id } })
}

// 新增标签：跳到字典页并带 code 定位到对应字典类型（字典页按 query.code 选中）。
function goAddTag(code) {
  router.push({ name: 'SystemDict', query: { code } })
}

// 前端仅做即时提示，真正的类型/大小判定以服务端 sniffMime 与 5MB 上限为准。
const avatarMimeTypes = ['image/jpeg', 'image/png', 'image/webp']
const avatarMaxBytes = 5 * 1024 ** 2

function beforeAvatarUpload(file) {
  const typeOk = avatarMimeTypes.includes(file.type) || /\.(jpe?g|png|webp)$/i.test(file.name || '')
  if (!typeOk) {
    ElMessage.warning('仅支持 jpg/png/webp 格式的头像')
    return false
  }
  if (file.size > avatarMaxBytes) {
    ElMessage.warning('头像不得超过 5MB')
    return false
  }
  return true
}

async function handleAvatarUpload({ file, onSuccess, onError }) {
  try {
    const res = await uploadMemberAvatar(memberId.value, file)
    baseForm.avatar = res.data.avatar
    onSuccess?.(res)
    ElMessage.success('头像已上传，点「保存资料」后生效')
  } catch (err) {
    onError?.(err)
    // 响应拦截器已提示错误，此处不重复弹窗
  }
}

function removeAvatar() {
  baseForm.avatar = ''
}

async function submitBase() {
  if (!baseForm.name.trim()) {
    ElMessage.warning('姓名必填')
    return
  }
  saving.value = true
  try {
    await updateBarberMember(memberId.value, { ...baseForm, birthday: baseForm.birthday || null })
    ElMessage.success('保存成功')
    fetchDetail()
  } finally {
    saving.value = false
  }
}

async function submitPreference() {
  saving.value = true
  try {
    await saveBarberPreference(memberId.value, { ...prefForm })
    ElMessage.success('偏好已保存')
    fetchDetail()
  } catch (err) {
    // 业务码 400 的「需先取得敏感信息单独同意」由请求封装 reject 为带 message 的 Error
    //（全局已提示一次原因）；这里补一次引导：切到「同意留痕」页补登记 ConsentTypeSensitive。
    // 其余错误由全局拦截处理，不在此重复弹窗。
    const msg = err?.message || ''
    if (msg.includes('需先取得敏感信息单独同意')) {
      ElMessage.warning('请先登记健康类信息的单独同意，再保存禁忌标签')
      activeTab.value = 'consent'
    }
  } finally {
    saving.value = false
  }
}

async function submitConsent() {
  if (!consentMethod.value.trim()) {
    ElMessage.warning('请填写告知方式')
    return
  }
  await createBarberConsent(memberId.value, {
    account_id: account.value.id,
    consent_type: consentType.value,
    method: consentMethod.value,
  })
  ElMessage.success('告知已留痕')
  fetchDetail()
}

watch(memberId, () => {
  activeTab.value = 'base'
  orderQuery.page = 1
  for (const key of Object.keys(orderItemsMap)) delete orderItemsMap[key]
  fetchDetail()
})

onMounted(fetchDetail)
</script>

<style scoped>
.account-bar {
  margin-bottom: 16px;
}
.account-row {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
}
.account-title {
  font-size: 16px;
  font-weight: 600;
}
.account-metrics {
  display: flex;
  gap: 16px;
  color: #606266;
}
.sibling-row {
  margin-top: 12px;
}
.sibling-label {
  color: #909399;
}
.sibling-tag {
  margin-right: 8px;
  cursor: pointer;
}
.taboo-alert {
  margin-bottom: 16px;
}
.tag-field {
  display: flex;
  align-items: center;
  gap: 8px;
}
.avatar-editor {
  display: flex;
  align-items: center;
  gap: 16px;
}
.avatar-preview {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  border: 1px solid #dcdfe6;
  object-fit: cover;
}
.avatar-actions {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}
.avatar-tip {
  color: #909399;
  font-size: 12px;
}
.toolbar {
  margin-bottom: 16px;
  display: flex;
  align-items: center;
}
.ml8 {
  margin-left: 8px;
}
.order-expand {
  padding: 8px 16px;
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
