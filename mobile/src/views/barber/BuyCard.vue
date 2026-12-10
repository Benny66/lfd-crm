<template>
  <div class="page">
    <van-nav-bar title="购买次卡" left-text="返回" left-arrow @click-left="router.back()" />

    <!-- 购卡必须落到具体账户：没有账户时先引导选客户，而不是让店员手输账户ID -->
    <EmptyState v-if="!form.account_id" type="member" description="请先选择客户">
      <van-button round type="primary" @click="goPick">去选择客户</van-button>
    </EmptyState>

    <van-form v-else @submit="handleSubmit">
      <van-cell-group inset title="账户">
        <van-cell title="账户" :value="accountLabel" />
      </van-cell-group>

      <van-cell-group inset title="经办成员">
        <van-field name="member_id" label="经办成员" required>
          <template #input>
            <van-radio-group v-model="form.member_id">
              <!-- 经办成员是后端必填字段（spec：充值/购卡记录 MUST 含经办成员），只能从账户成员里选 -->
              <van-radio v-for="m in members" :key="m.id" :name="m.id">
                {{ m.name }}（{{ relationLabel(m.relation) }}）
              </van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <van-cell v-if="!members.length" title="该账户暂无成员" value="请先到成员档案登记" />
      </van-cell-group>

      <van-cell-group inset title="次卡内容">
        <van-field name="item_id" label="绑定项目" required>
          <template #input>
            <van-radio-group v-model="form.item_id">
              <!-- 仅上架项目可选：下架项目不出现在这里 -->
              <van-radio v-for="it in items" :key="it.id" :name="it.id">
                {{ it.name }}（{{ yuan(it.price_cents) }} 元/次）
              </van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <van-field v-model.number="form.total_times" label="总次数" type="number" required />
        <van-field v-model="form.price_yuan" label="售价(元)" type="number" required />
      </van-cell-group>

      <div class="submit-bar">
        <van-button block type="primary" native-type="submit" :loading="submitting">确认购买</van-button>
      </div>
    </van-form>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { createBarberCard, getBarberAccount, getBarberMemberList, getBarberServiceItemList } from '@/api'
import { relationLabel, toCents, yuan } from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()

const items = ref([])
const account = ref(null)
const members = ref([])

const accountLabel = computed(() => {
  if (!account.value) return `ID ${form.account_id}`
  return `${account.value.title || "未命名"} · ${account.value.phone_masked || ''}（ID ${form.account_id}）`
})
const submitting = ref(false)
const form = reactive({
  account_id: Number(route.query.account_id || 0),
  member_id: Number(route.query.member_id || 0),
  item_id: 0,
  total_times: 10,
  price_yuan: '',
})

async function handleSubmit() {
  if (!form.member_id) {
    showToast({ message: '请选择经办成员', position: 'top' })
    return
  }
  if (!form.item_id) {
    showToast({ message: '请选择绑定项目', position: 'top' })
    return
  }
  submitting.value = true
  try {
    await createBarberCard({
      account_id: form.account_id,
      member_id: form.member_id,
      item_id: form.item_id,
      total_times: form.total_times,
      price_cents: toCents(form.price_yuan),
    })
    showToast({ message: '购买成功', position: 'top' })
    router.back()
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  const res = await getBarberServiceItemList({ page: 1, page_size: 100, status: 1 })
  items.value = res.data.list || []
  if (!form.account_id) return
  const acc = await getBarberAccount(form.account_id)
  account.value = acc.data
  const ms = await getBarberMemberList({ page: 1, page_size: 20, account_id: form.account_id })
  members.value = ms.data.list || []
  if (!form.member_id && members.value.length) {
    const self = members.value.find((m) => m.relation === 1)
    form.member_id = (self || members.value[0]).id
  }
})
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
}
.submit-bar {
  padding: 24px 16px;
}
</style>
