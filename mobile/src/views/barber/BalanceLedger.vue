<template>
  <div class="page">
    <van-nav-bar title="余额流水" left-text="返回" left-arrow @click-left="router.back()" />

    <!-- 客户上下文必须显式展示：此前这里是「输入账户ID查询」，等于让店员背数据库主键 -->
    <van-cell-group v-if="accountId" inset class="customer">
      <van-cell
        title="当前客户"
        :label="accountPhone"
        :value="accountLabel"
        is-link
        @click="goPick"
      />
    </van-cell-group>

    <EmptyState v-else type="member" description="请先选择客户">
      <van-button round type="primary" @click="goPick">去选择客户</van-button>
    </EmptyState>

    <van-loading v-if="accountId && loading" class="loading" size="24px">加载中</van-loading>

    <EmptyState v-else-if="accountId && !list.length" type="ledger" description="暂无余额流水" />

    <!-- 后端按时间倒序返回，前端不做二次排序 -->
    <van-cell-group v-else-if="accountId" inset>
      <van-cell
        v-for="l in list"
        :key="l.id"
        :title="balanceChangeLabel(l.change_type)"
        :label="`${l.ledger_no} · ${fmtTime(l.created_at)}`"
      >
        <template #value>
          <div class="amount">
            <div>本金 {{ signed(l.principal_change_cents) }}</div>
            <div>赠送 {{ signed(l.gift_change_cents) }}</div>
            <div class="after">变动后 {{ yuan(l.principal_after_cents) }} 元</div>
            <van-tag v-if="l.notified_customer" size="medium" type="success">已告知</van-tag>
            <!-- 未告知可当场补登记：spec 要求流水 MUST 记录是否已当面告知客户 -->
            <van-button
              v-else
              size="mini"
              type="warning"
              plain
              :loading="marking === l.id"
              @click="markNotified(l.id)"
            >
              补登记告知
            </van-button>
          </div>
        </template>
      </van-cell>
    </van-cell-group>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getBarberAccount, getBarberBalanceLedgerList, markBarberLedgerNotified } from '@/api'
import { balanceChangeLabel, fmtTime, yuan } from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const accountId = ref(Number(route.query.account_id || 0))
const account = ref(null)
const list = ref([])
const loading = ref(false)
const marking = ref(0)

const accountLabel = computed(() => {
  const a = account.value
  if (!a) return '加载中…'
  return a.title || '未命名账户'
})
const accountPhone = computed(() => account.value?.phone_masked || '')

function goPick() {
  router.push({ name: 'BarberMemberSearch', query: { redirect: 'balance-ledger' } })
}

function signed(cents) {
  const n = Number(cents || 0)
  return `${n > 0 ? '+' : ''}${yuan(n)}`
}

async function markNotified(id) {
  marking.value = id
  try {
    await markBarberLedgerNotified(id)
    showToast({ message: '已补登记告知', position: 'top' })
    await fetchList()
  } finally {
    marking.value = 0
  }
}

async function loadAccount() {
  if (!accountId.value) return
  try {
    const res = await getBarberAccount(accountId.value)
    account.value = res.data
  } catch {
    // 账户详情失败不影响流水展示，标题回落为「未命名账户」
  }
}

async function fetchList() {
  if (!accountId.value) return
  loading.value = true
  try {
    const res = await getBarberBalanceLedgerList({
      page: 1,
      page_size: 50,
      account_id: accountId.value,
    })
    list.value = res.data.list || []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  loadAccount()
  fetchList()
})
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
}
.customer {
  margin-top: 8px;
}
.loading {
  padding: 32px 0;
  text-align: center;
}
.amount {
  font-size: 12px;
  line-height: 1.6;
  text-align: right;
}
.after {
  color: #969799;
}
</style>
