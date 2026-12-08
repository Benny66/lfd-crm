<template>
  <div class="page">
    <van-nav-bar title="订单" />

    <div class="range">
      <button
        v-for="r in RANGES"
        :key="r.days"
        type="button"
        class="range-item"
        :class="{ active: range === r.days }"
        @click="switchRange(r.days)"
      >
        {{ r.label }}
      </button>
    </div>

    <div v-if="!loading && !list.length" class="empty">
      {{ range === 1 ? '今天还没有订单' : '最近 7 天还没有订单' }}
    </div>

    <van-list
      v-model:loading="loading"
      :finished="finished"
      :finished-text="list.length ? '没有更多了' : ''"
      :immediate-check="false"
      @load="loadMore"
    >
      <div v-for="o in list" :key="o.id" class="card" @click="openMember(o)">
        <div class="card-main">
          <div class="card-title">{{ o.member_name || '未命名成员' }}</div>
          <div class="card-sub">
            {{ fmtTime(o.paid_at || o.created_at) }} · {{ o.stylist_name || '未指定' }}
          </div>
          <div class="card-no">{{ o.order_no }}</div>
        </div>
        <div class="card-side">
          <div class="card-amount">¥{{ yuan(o.paid_cents) }}</div>
          <van-tag :type="orderStatusTag(o.status)" plain>{{ orderStatusLabel(o.status) }}</van-tag>
        </div>
      </div>
    </van-list>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { getBarberOrderList } from '@/api'
import { dateRangeParam, fmtTime, orderStatusLabel, orderStatusTag, yuan } from '@/utils/barber'

const RANGES = [
  { days: 1, label: '今日' },
  { days: 7, label: '近 7 天' },
]

const router = useRouter()
const range = ref(1)
const list = ref([])
const loading = ref(false)
const finished = ref(false)
let page = 1
const PAGE_SIZE = 20

async function fetchPage() {
  loading.value = true
  try {
    const { start, end } = dateRangeParam(range.value)
    const res = await getBarberOrderList({ page, page_size: PAGE_SIZE, start, end })
    const rows = res.data?.list || []
    list.value = page === 1 ? rows : list.value.concat(rows)
    const total = res.data?.total ?? list.value.length
    finished.value = list.value.length >= total || rows.length < PAGE_SIZE
  } catch (e) {
    // 失败时结束本次加载，避免 van-list 无限重试；用户可切换区间重新拉取
    finished.value = true
  } finally {
    loading.value = false
  }
}

function loadMore() {
  if (finished.value) return
  page += 1
  fetchPage()
}

function reset() {
  page = 1
  list.value = []
  finished.value = false
  loading.value = false
}

function switchRange(days) {
  if (range.value === days) return
  range.value = days
  reset()
  fetchPage()
}

function openMember(order) {
  if (!order.member_id) return
  router.push({ name: 'BarberMemberDetail', params: { id: order.member_id } })
}

onMounted(() => {
  // 首页与订单页共用，首屏直接拉第一页；van-list 的 load 只在滚动到底时触发
  fetchPage()
})
</script>

<style scoped>
.page {
  min-height: 100%;
  padding-bottom: calc(72px + env(safe-area-inset-bottom));
  background: #f7f8fa;
}

.range {
  display: flex;
  gap: 8px;
  padding: 12px 16px;
}

.range-item {
  flex: 1;
  height: 36px;
  border: 0;
  border-radius: 18px;
  background: #fff;
  color: #646566;
  font-size: 14px;
}

.range-item.active {
  background: var(--van-primary-color, #1989fa);
  color: #fff;
}

.card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0 16px 8px;
  padding: 12px 14px;
  border-radius: 14px;
  background: #fff;
}

.card-title {
  font-size: 15px;
  font-weight: 500;
  color: #323233;
}

.card-sub {
  margin-top: 4px;
  font-size: 12px;
  color: #969799;
}

.card-no {
  margin-top: 2px;
  font-size: 11px;
  color: #c8c9cc;
}

.card-side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}

.card-amount {
  font-size: 15px;
  font-weight: 600;
  color: #323233;
}

.empty {
  padding: 48px 0;
  color: #969799;
  font-size: 13px;
  text-align: center;
}
</style>
