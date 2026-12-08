<template>
  <el-select
    :model-value="modelValue || undefined"
    filterable
    remote
    clearable
    :remote-method="search"
    :loading="loading"
    :disabled="disabled"
    :placeholder="placeholder"
    style="width: 100%"
    @change="onChange"
    @visible-change="onVisibleChange"
  >
    <el-option v-for="a in options" :key="a.id" :label="optionLabel(a)" :value="a.id">
      <span class="opt-title">{{ a.title }}</span>
      <span class="opt-meta">{{ a.phone_masked }} · {{ a.member_count }} 人</span>
    </el-option>
    <template #empty>
      <p class="opt-empty">
        {{ keyword ? '无匹配账户，换个称呼或手机号片段试试' : '暂无可选账户' }}
      </p>
    </template>
  </el-select>
</template>

<script setup>
import { ref, watch } from 'vue'
import { getBarberAccount, getBarberAccountList } from '@/api'

// 账户关联选择器：员工按「称呼 / 手机号 / 成员姓名」找账户，不再手填主键。
//
// v-model 绑定 account_id；change 事件回传完整账户对象，供父组件带出成员、
// 展示余额等联动信息。父组件不要再自己拼 option 文案，口径统一在这里。
const props = defineProps({
  modelValue: { type: Number, default: 0 },
  placeholder: { type: String, default: '输入账户称呼 / 手机号 / 成员姓名搜索' },
  disabled: { type: Boolean, default: false },
})
const emit = defineEmits(['update:modelValue', 'change'])

const options = ref([])
const loading = ref(false)
const keyword = ref('')
// 竞态保护：el-select 的 remote-method 无法可靠 abort 在途请求，
// 用递增序号丢弃过期响应，避免旧结果覆盖新结果。
let seq = 0
let timer = null
let loadedOnce = false

function optionLabel(a) {
  // 回显条目可能来自账户详情（没有 member_count），此时不显示人数，避免出现「0 人」误导
  const parts = [a.title, a.phone_masked]
  if (a.member_count != null) parts.push(`${a.member_count} 人`)
  return parts.filter(Boolean).join(' · ')
}

async function fetchList(kw) {
  const current = ++seq
  loading.value = true
  try {
    const res = await getBarberAccountList({ keyword: kw || undefined, page: 1, page_size: 20 })
    if (current !== seq) return
    options.value = res.data?.list || []
  } catch {
    if (current === seq) options.value = []
  } finally {
    if (current === seq) loading.value = false
  }
}

function search(kw) {
  keyword.value = kw || ''
  clearTimeout(timer)
  timer = setTimeout(() => fetchList(keyword.value), 300)
}

function onVisibleChange(visible) {
  // 首次展开先给一批默认账户，避免用户面对空下拉无从下手
  if (visible && !loadedOnce) {
    loadedOnce = true
    fetchList('')
  }
}

function onChange(id) {
  const picked = options.value.find((a) => a.id === id) || null
  emit('update:modelValue', id || 0)
  emit('change', picked)
}

// 编辑态或从详情页带入 account_id 时，补一条选项用于回显（否则下拉显示空白）
watch(
  () => props.modelValue,
  async (id) => {
    if (!id || options.value.some((a) => a.id === id)) return
    try {
      const res = await getBarberAccount(id)
      const a = res.data
      if (a) {
        options.value = [a, ...options.value]
      }
    } catch {
      // 回显失败不阻塞表单，用户仍可重新选择
    }
  },
  { immediate: true }
)
</script>

<style scoped>
.opt-title {
  margin-right: 8px;
}
.opt-meta {
  color: #909399;
  font-size: 12px;
}
.opt-empty {
  padding: 8px 12px;
  color: #909399;
  font-size: 13px;
  text-align: center;
}
</style>
