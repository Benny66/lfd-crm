<template>
  <div class="member-select">
    <!-- 禁用态不能再用 el-select：下拉未展开时 el-option 不渲染，组件内部没有可匹配的选项，
         选中值就会显示成空白灰块。禁用时直接输出文本。 -->
    <div v-if="disabled" class="member-plain">{{ plainLabel }}</div>
    <el-select
      v-else
      :model-value="modelValue || undefined"
      filterable
      clearable
      :remote="searchable"
      :remote-method="searchable ? search : undefined"
      :loading="loading"
      :disabled="!searchable"
      :placeholder="effectivePlaceholder"
      style="width: 100%"
      @change="onChange"
      @visible-change="onVisibleChange"
    >
      <el-option
        v-for="m in options"
        :key="m.id"
        :label="`${m.name}（${relationLabel(m.relation)}）`"
        :value="m.id"
      />
      <template #empty>
        <p class="opt-empty">
          {{ searchable ? '该账户下暂无成员' : '请先选择账户' }}
        </p>
      </template>
    </el-select>
    <!-- 依赖语义要写在界面上：没有账户时成员无从加载，避免用户以为是控件坏了 -->
    <div v-if="!searchable && !disabled" class="member-hint">请先选择账户，成员会按账户自动带出</div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { getBarberMember, getBarberMemberList } from '@/api'
import { relationLabel } from '@/utils/barber'

// 成员关联选择器：依赖账户。
//
// 两种模式：
// - 依赖模式（默认）：accountId > 0 时只列该账户成员，账户为空则禁用并提示；
// - 自由搜索模式（freeSearch）：不看账户，按姓名跨账户远程搜索，供一次消费页使用。
//
// 账户下只有一个成员时自动选中（家庭账户的常见形态），省掉一次点击。
const props = defineProps({
  modelValue: { type: Number, default: 0 },
  accountId: { type: Number, default: 0 },
  freeSearch: { type: Boolean, default: false },
  autoSelectSole: { type: Boolean, default: true },
  // 优先自动选中的关系（1=本人）。充值等「经办人默认户主」的场景传 1；
  // 0 表示不做关系偏好，只按「唯一成员」规则自动选中。
  preferRelation: { type: Number, default: 0 },
  placeholder: { type: String, default: '请选择成员' },
  disabled: { type: Boolean, default: false },
})
const emit = defineEmits(['update:modelValue', 'change'])

const options = ref([])
const loading = ref(false)
const keyword = ref('')
// 已选成员的实体：禁用态靠它输出文本，不依赖下拉是否渲染过
const currentMember = ref(null)

const searchable = computed(() => props.freeSearch || props.accountId > 0)
const effectivePlaceholder = computed(() => {
  if (!searchable.value) return '请先选择账户'
  if (props.freeSearch && !props.accountId) return '输入姓名搜索成员'
  return props.placeholder
})
// 禁用态展示文案：优先用已加载实体，取不到时退回占位符，避免渲染出空白
const plainLabel = computed(() => {
  if (!props.modelValue) return '—'
  if (currentMember.value) {
    return `${currentMember.value.name}（${relationLabel(currentMember.value.relation)}）`
  }
  return `成员 #${props.modelValue}`
})

// 竞态保护：切换账户或快速输入时，只接受最后一次请求的结果
let seq = 0
let timer = null

function emitChange(member) {
  emit('update:modelValue', member ? member.id : 0)
  emit('change', member)
}

function onChange(id) {
  const picked = options.value.find((m) => m.id === id) || null
  emit('update:modelValue', id || 0)
  emit('change', picked)
}

async function loadByAccount(accountId) {
  const current = ++seq
  loading.value = true
  try {
    const res = await getBarberMemberList({ account_id: accountId, page: 1, page_size: 50 })
    if (current !== seq) return
    options.value = res.data?.list || []
    autoPick()
  } catch {
    if (current === seq) options.value = []
  } finally {
    if (current === seq) loading.value = false
  }
}

// 自动选中：优先「本人」，其次账户只有一个人时直接选上，省掉一次点击。
// 已手动选过（modelValue 非 0）则不覆盖用户选择。
function autoPick() {
  if (props.modelValue) return
  if (props.preferRelation > 0) {
    const preferred = options.value.find((m) => m.relation === props.preferRelation)
    if (preferred) {
      emitChange(preferred)
      return
    }
  }
  if (props.autoSelectSole && options.value.length === 1) {
    emitChange(options.value[0])
  }
}

function search(kw) {
  if (!props.freeSearch) return
  keyword.value = kw || ''
  clearTimeout(timer)
  timer = setTimeout(async () => {
    const current = ++seq
    loading.value = true
    try {
      const res = await getBarberMemberList({
        keyword: keyword.value || undefined,
        page: 1,
        page_size: 20,
      })
      if (current !== seq) return
      options.value = res.data?.list || []
    } catch {
      if (current === seq) options.value = []
    } finally {
      if (current === seq) loading.value = false
    }
  }, 300)
}

function onVisibleChange(visible) {
  // 自由搜索模式首次展开给一批成员，避免空下拉
  if (visible && props.freeSearch && !props.accountId && options.value.length === 0 && !keyword.value) {
    search('')
  }
}

watch(
  () => props.accountId,
  (id, old) => {
    if (props.freeSearch) return
    options.value = []
    // 切换账户必须清空已选成员，否则会把上一个账户的人带进新账户的单据
    if (old && old !== id && props.modelValue) {
      emitChange(null)
    }
    if (id > 0) {
      loadByAccount(id)
    }
  },
  { immediate: true }
)

// 回显：编辑既有单据或父组件直接赋值时，把成员补进选项，否则下拉只剩一个 id 值没有姓名。
// 注意 GET /members/:id 返回的是 { member, account, preference }，不是成员本身。
watch(
  () => props.modelValue,
  async (id) => {
    if (!id) {
      currentMember.value = null
      return
    }
    const picked = options.value.find((m) => m.id === id)
    if (picked) {
      currentMember.value = picked
      return
    }
    try {
      const res = await getBarberMember(id)
      const member = res?.data?.member || res?.data
      if (member?.id) {
        currentMember.value = member
        if (!options.value.some((m) => m.id === member.id)) {
          options.value = [member, ...options.value]
        }
      }
    } catch {
      // 回显失败不阻塞表单，用户仍可重新搜索；禁用态会退回「成员 #id」
    }
  },
  { immediate: true }
)
</script>

<style scoped>
.member-hint {
  margin-top: 4px;
  color: #909399;
  font-size: 12px;
  line-height: 1.4;
}
.member-plain {
  min-height: 32px;
  line-height: 32px;
  padding: 0 11px;
  border-radius: 4px;
  background: #f5f7fa;
  color: #606266;
  font-size: 13px;
}
.opt-empty {
  padding: 8px 12px;
  color: #909399;
  font-size: 13px;
  text-align: center;
}
</style>
