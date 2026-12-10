<template>
  <div class="page">
    <van-nav-bar title="订单详情" left-text="返回" left-arrow @click-left="router.back()" />

    <van-loading v-if="loading" class="loading" size="24px">加载中</van-loading>

    <template v-else-if="order">
      <!-- 待支付单是最该被看见的状态：店员按这一屏就知道还差多少钱 -->
      <div class="amount-hero" :class="{ pending: order.status === 1 }">
        <div class="hero-label">{{ order.status === 1 ? '待收' : '实收' }}</div>
        <div class="hero-value">
          ¥{{ yuan(order.status === 1 ? order.receivable_cents : order.paid_cents) }}
        </div>
        <van-tag :type="statusTag" plain>{{ orderStatusLabel(order.status) }}</van-tag>
      </div>

      <van-cell-group inset title="订单">
        <van-cell title="订单号" :value="order.order_no" />
        <van-cell title="开单时间" :value="fmtTime(order.created_at)" />
        <van-cell title="支付时间" :value="fmtTime(order.paid_at)" />
        <van-cell title="发型师" :value="detail.stylist_name || '未指定'" />
        <van-cell title="订单来源" :value="sourceLabel(order.order_source)" />
        <van-cell v-if="order.remark" title="备注" :value="order.remark" />
      </van-cell-group>

      <van-cell-group inset title="客户">
        <van-cell title="消费成员" :value="member?.name || `成员 #${order.member_id}`" />
        <van-cell title="账户" :value="accountTitle" />
        <van-cell title="手机号" :value="account?.phone_masked || '-'" />
      </van-cell-group>

      <van-cell-group inset title="项目明细">
        <van-cell
          v-for="it in detail.items || []"
          :key="it.id"
          :title="`${it.item_name || '项目'} × ${it.qty}`"
          :label="it.discount_cents ? `原价 ${yuan(it.subtotal_cents)} 元，优惠 ${yuan(it.discount_cents)} 元` : ''"
          :value="`${yuan(it.subtotal_cents - it.discount_cents)} 元`"
        />
        <van-cell title="应收合计" :value="`${yuan(order.receivable_cents)} 元`" />
        <van-cell v-if="order.discount_cents" title="优惠合计" :value="`-${yuan(order.discount_cents)} 元`" />
      </van-cell-group>

      <van-cell-group inset title="支付拆分">
        <van-cell
          v-for="p in detail.payments || []"
          :key="p.id"
          :title="payMethodLabel(p.method)"
          :label="p.method === 6 ? cardLabel(p.card_id) : ''"
          :value="`${yuan(p.amount_cents)} 元`"
        />
        <div v-if="!(detail.payments || []).length" class="cell-empty">尚无支付记录</div>
      </van-cell-group>

      <van-cell-group v-if="(detail.refunds || []).length" inset title="退款记录">
        <van-cell
          v-for="r in detail.refunds"
          :key="r.id"
          :title="`${yuan(r.amount_cents)} 元`"
          :label="`${fmtTime(r.created_at)}${r.reason ? ' · ' + r.reason : ''}`"
        />
      </van-cell-group>

      <!-- 行操作：看得到单就得能动手 -->
      <div class="action-bar">
        <van-button block plain type="primary" @click="openMember">查看客户</van-button>
        <van-button
          v-if="canRefund && canRefundThisOrder && !appStore.demoMode"
          block
          type="danger"
          plain
          :loading="refunding"
          @click="onRefund"
        >
          整单退款
        </van-button>
      </div>
    </template>

    <EmptyState v-else type="forbidden" description="订单不存在或已被删除" />
  </div>
</template>

<script setup>
/**
 * 移动端订单详情（PRD 订单模块的补充页）。
 *
 * 存在理由：订单列表只能看到「谁、多少钱」，退单、核对项目、找客户都得另开 PC。
 * 这一页把「看单 → 找人 → 退款」收在同一个手势范围内。
 */
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showConfirmDialog, showToast } from 'vant'
import { getBarberMember, getBarberOrder, refundBarberOrder } from '@/api'
import { useAppStore } from '@/stores/app'
import { fmtTime, orderStatusLabel, payMethodLabel, yuan } from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()

const loading = ref(true)
const refunding = ref(false)
const order = ref(null)
const detail = ref({})
const member = ref(null)
const account = ref(null)

const canRefund = computed(() => appStore.hasPermission('orders:refund'))
// 只有真收过钱的单才谈退款：待支付与已取消的单走「取消/改单」而不是退款
const canRefundThisOrder = computed(() => [2, 5].includes(order.value?.status))
const accountTitle = computed(() => account.value?.title || member.value?.name || '')

const statusTag = computed(() => {
  const map = { 1: 'warning', 2: 'success', 3: 'default', 4: 'default', 5: 'warning' }
  return map[order.value?.status] || 'default'
})

function sourceLabel(v) {
  return { 1: '到店', 2: '线上', 3: '转介绍' }[v] || '未知'
}

// 次卡支付显示「卡号 · 项目」，让店员知道扣的是哪张卡
function cardLabel(cardId) {
  const brief = detail.value?.card_briefs?.[cardId]
  if (!brief) return cardId ? `次卡 #${cardId}` : ''
  return `${brief.card_no} · ${brief.item_name}`
}

async function load() {
  loading.value = true
  try {
    const res = await getBarberOrder(route.params.id)
    detail.value = res.data || {}
    order.value = detail.value.order || null
    if (order.value?.member_id) {
      // 成员接口返回 {member, account}，两段都要用
      const m = await getBarberMember(order.value.member_id)
      member.value = m?.data?.member || null
      account.value = m?.data?.account || null
    }
  } catch (e) {
    showToast(e?.response?.data?.message || '订单加载失败')
    order.value = null
  } finally {
    loading.value = false
  }
}

function openMember() {
  if (!order.value?.member_id) return
  router.push(`/barber/members/${order.value.member_id}`)
}

async function onRefund() {
  try {
    await showConfirmDialog({
      title: '整单退款',
      message: `将退回 ¥${yuan(order.value.paid_cents)}，储值与积分按原路回滚，确定继续？`,
      confirmButtonText: '确认退款',
      confirmButtonColor: 'var(--van-danger-color)',
    })
  } catch {
    return
  }
  refunding.value = true
  try {
    await refundBarberOrder(order.value.id, { reason: '店员端整单退款' })
    showToast('已退款')
    await load()
  } catch (e) {
    showToast(e?.response?.data?.message || '退款失败')
  } finally {
    refunding.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.page {
  min-height: 100vh;
  padding-bottom: 24px;
  background: #f7f8fa;
}

.loading {
  padding-top: 80px;
  text-align: center;
}

.amount-hero {
  padding: 20px 16px 18px;
  background: linear-gradient(135deg, #1f2d5a, #2f4b8f);
  color: #fff;
}

.amount-hero.pending {
  background: linear-gradient(135deg, #a35b00, #d98a1f);
}

.hero-label {
  font-size: 13px;
  opacity: 0.8;
}

.hero-value {
  margin: 4px 0 8px;
  font-size: 32px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.cell-empty {
  padding: 14px 16px;
  color: #969799;
  font-size: 13px;
}

.action-bar {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px;
}
</style>
