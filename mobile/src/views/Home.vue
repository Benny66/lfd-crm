<template>
  <div class="home-page">
    <!-- 演示环境横幅（demo-environment spec）：首页是落地页，必须先让人知道数据是演示数据 -->
    <div v-if="appStore.demoMode" class="demo-banner">
      {{ appStore.demoNotice || '演示环境 · 数据仅用于功能演示' }}
    </div>
    <header class="hero">
      <div class="hero-top">
        <div class="hero-text">
          <div class="hello">你好，{{ userName }}</div>
          <div class="store">{{ systemName }} · {{ todayText }}</div>
        </div>
        <span v-if="appStore.logoMarkAvailable" class="hero-logo">
          <van-image :src="appStore.logoMark || appStore.logo" width="34" height="34" fit="contain" />
        </span>
      </div>

      <div class="overview" data-anchor="home-overview">
        <div class="metric">
          <div class="metric-value">{{ summaryLoading ? '—' : summary.order_count }}</div>
          <div class="metric-label">今日单数</div>
        </div>
        <div class="metric">
          <div class="metric-value">¥{{ summaryLoading ? '—' : yuan(summary.paid_cents) }}</div>
          <div class="metric-label">今日实收</div>
        </div>
        <div class="metric">
          <div class="metric-value">{{ summaryLoading ? '—' : summary.pending_count }}</div>
          <div class="metric-label">待支付</div>
        </div>
      </div>
    </header>

    <section class="grid" data-anchor="home-grid">
      <button
        v-for="a in actions"
        :key="a.key"
        type="button"
        class="grid-item"
        @click="router.push(a.to)"
      >
        <span class="grid-icon" :style="{ background: a.bg, color: a.color }">
          <van-icon :name="a.icon" size="24" />
        </span>
        <span class="grid-label">{{ a.label }}</span>
      </button>
    </section>

    <section class="recent" data-anchor="home-recent">
      <div class="section-head">
        <span class="section-title">今日订单</span>
        <span class="section-more" @click="router.push('/barber/orders')">查看全部</span>
      </div>

      <div v-if="recentLoading" class="state">加载中…</div>
      <EmptyState v-else-if="!recent.length" type="appointment" description="今天还没有开单" :size="96">
        <van-button
          v-if="canCreateOrder"
          size="small"
          type="primary"
          class="state-btn"
          @click="startOrder"
        >
          去开单
        </van-button>
      </EmptyState>
      <div v-else class="cards">
        <div v-for="o in recent" :key="o.id" class="card" @click="openMember(o)">
          <div class="card-main">
            <div class="card-title">{{ o.member_name || '未命名成员' }}</div>
            <div class="card-sub">
              {{ o.stylist_name || '未指定' }} · {{ formatTime(o.paid_at || o.created_at) }}
            </div>
          </div>
          <div class="card-side">
            <div class="card-amount">¥{{ yuan(o.paid_cents) }}</div>
            <van-tag :type="orderStatusTag(o.status)" plain>{{ orderStatusLabel(o.status) }}</van-tag>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ACTION_PALETTE } from '@/utils/palette'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { getBarberOrderList, getTodaySummary } from '@/api'
import {
  dateRangeParam,
  fmtTime as formatTime,
  orderStatusLabel,
  orderStatusTag,
  yuan,
} from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const router = useRouter()
const appStore = useAppStore()

const userInfo = computed(() => appStore.userInfo)
const userName = computed(() => userInfo.value?.real_name || userInfo.value?.username || '店员')
const systemName = computed(() => appStore.systemName || 'LFD CRM')
const todayText = computed(() => {
  const d = new Date()
  const week = ['日', '一', '二', '三', '四', '五', '六'][d.getDay()]
  return `${d.getMonth() + 1}月${d.getDate()}日 周${week}`
})

const summary = ref({ order_count: 0, paid_cents: 0, pending_count: 0 })
const summaryLoading = ref(true)
const recent = ref([])
const recentLoading = ref(true)

const canCreateOrder = computed(() => appStore.hasPermission('orders:create'))

// 宫格只放用户真能进的入口：无权限的项直接不渲染，避免点进去撞 403。
const ALL_ACTIONS = [
  {
    key: 'checkout',
    label: '开单',
    icon: 'cashier-o',
    permission: 'orders:create',
    ...ACTION_PALETTE.checkout,
    to: { name: 'BarberMemberSearch', query: { redirect: 'checkout' } },
  },
  {
    key: 'members',
    label: '客户查档',
    icon: 'search',
    permission: 'members:view',
    ...ACTION_PALETTE.members,
    to: '/barber/members',
  },
  {
    key: 'register',
    label: '新客登记',
    icon: 'add-o',
    permission: 'members:create',
    ...ACTION_PALETTE.register,
    to: '/barber/register',
  },
  {
    key: 'recharge',
    label: '储值充值',
    icon: 'balance-o',
    permission: 'recharges:create',
    ...ACTION_PALETTE.recharge,
    to: { name: 'BarberMemberSearch', query: { redirect: 'recharge' } },
  },
  {
    key: 'haircut',
    label: '记一笔',
    icon: 'records',
    permission: 'haircut_records:create',
    ...ACTION_PALETTE.haircut,
    to: { name: 'BarberMemberSearch', query: { redirect: 'haircut' } },
  },
  {
    key: 'orders',
    label: '全部订单',
    icon: 'orders-o',
    permission: 'orders:view',
    ...ACTION_PALETTE.orders,
    to: '/barber/orders',
  },
]

// 宫格渲染用户真正有权进入的全部入口：此前 slice(0,4) 会把「记一笔」「全部订单」
// 静默截掉，超管也看不到自己有的功能。宫格是 2 列网格，6 项自然排成 3 行。
const actions = computed(() => ALL_ACTIONS.filter((a) => appStore.hasPermission(a.permission)))

async function loadSummary() {
  summaryLoading.value = true
  try {
    const res = await getTodaySummary()
    summary.value = res.data || { order_count: 0, paid_cents: 0, pending_count: 0 }
  } catch (e) {
    // 概览失败只降级为「—」，不影响首页其余内容
    summary.value = { order_count: 0, paid_cents: 0, pending_count: 0 }
  } finally {
    summaryLoading.value = false
  }
}

async function loadRecent() {
  recentLoading.value = true
  try {
    const { start, end } = dateRangeParam(1)
    const res = await getBarberOrderList({ page: 1, page_size: 5, start, end })
    recent.value = res.data?.list || []
  } catch (e) {
    recent.value = []
  } finally {
    recentLoading.value = false
  }
}

function openMember(order) {
  if (!order.member_id) return
  router.push({ name: 'BarberMemberDetail', params: { id: order.member_id } })
}

function startOrder() {
  router.push({ name: 'BarberMemberSearch', query: { redirect: 'checkout' } })
}

onMounted(() => {
  loadSummary()
  loadRecent()
})
</script>

<style scoped>
.demo-banner {
  padding: 6px 16px;
  font-size: 12px;
  color: #8a5a00;
  background-color: #fdf6e3;
  border-bottom: 1px solid #f3e1b0;
}
.home-page {
  min-height: 100%;
  padding-bottom: calc(72px + env(safe-area-inset-bottom));
  background: #f7f8fa;
}

.hero {
  padding: 20px 16px 16px;
  background: linear-gradient(160deg, var(--brand-from, #1f6feb) 0%, var(--brand-to, #0d3b8c) 100%);
  color: #fff;
}

.hero-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.hero-logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  /* 深色方形标志直接压在蓝色渐变上会糊成一团，给一层白底提对比 */
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.92);
}

.hello {
  font-size: 20px;
  font-weight: 600;
}

.store {
  margin-top: 4px;
  font-size: 12px;
  opacity: 0.85;
}

.overview {
  display: flex;
  gap: 8px;
  margin-top: 18px;
}

.metric {
  flex: 1;
  padding: 12px 8px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.16);
  text-align: center;
}

.metric-value {
  font-size: 19px;
  font-weight: 600;
  line-height: 1.2;
}

.metric-label {
  margin-top: 4px;
  font-size: 11px;
  opacity: 0.9;
}

.grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 10px;
  padding: 14px 16px 4px;
}

.grid-item {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 64px;
  padding: 0 14px;
  border: 0;
  border-radius: 14px;
  background: #fff;
  text-align: left;
}

.grid-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 12px;
}

.grid-label {
  font-size: 15px;
  font-weight: 500;
  color: #323233;
}

.recent {
  padding: 12px 16px 0;
}

.section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding: 4px 2px 10px;
}

.section-title {
  font-size: 15px;
  font-weight: 600;
  color: #323233;
}

.section-more {
  font-size: 12px;
  color: #969799;
}

.state {
  padding: 28px 0;
  border-radius: 14px;
  background: #fff;
  color: #969799;
  font-size: 13px;
  text-align: center;
}

.state-btn {
  display: block;
  margin: 12px auto 0;
}

.cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.card {
  display: flex;
  align-items: center;
  justify-content: space-between;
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
</style>
