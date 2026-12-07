<template>
  <div class="page">
    <van-nav-bar title="余额流水" left-text="返回" left-arrow @click-left="router.back()" />

    <van-search
      v-model="accountId"
      type="number"
      placeholder="输入账户ID查询"
      show-action
      @search="fetchList"
    >
      <template #action>
        <div @click="fetchList">查询</div>
      </template>
    </van-search>

    <!-- 余额流水必须按账户查：从首页直接进来时没有账户，先引导选客户 -->
    <van-empty v-if="!accountId" description="请先选择客户">
      <van-button round type="primary" @click="goPick">去选择客户</van-button>
    </van-empty>

    <van-loading v-else-if="loading" class="loading" size="24px">加载中</van-loading>

    <van-empty v-else-if="!list.length" description="暂无余额流水" />

    <!-- 后端按时间倒序返回，前端不做二次排序 -->
    <van-cell-group v-else inset>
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
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getBarberBalanceLedgerList, markBarberLedgerNotified } from '@/api'
import { balanceChangeLabel, fmtTime, yuan } from '@/utils/barber'

const route = useRoute()
const router = useRouter()
const accountId = ref(String(route.query.account_id || ''))
const list = ref([])
const loading = ref(false)
const marking = ref(0)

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

async function fetchList() {
  if (!accountId.value) return
  loading.value = true
  try {
    const res = await getBarberBalanceLedgerList({
      page: 1,
      page_size: 50,
      account_id: Number(accountId.value),
    })
    list.value = res.data.list || []
  } finally {
    loading.value = false
  }
}

onMounted(fetchList)
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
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
