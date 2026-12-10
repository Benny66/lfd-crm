<template>
  <div class="page">
    <van-nav-bar title="成员详情" left-text="返回" left-arrow @click-left="router.back()" />

    <van-loading v-if="loading" class="loading" size="24px">加载中</van-loading>

    <template v-else-if="member">
      <!-- 禁忌红色强提示：必须在页面顶部高亮，店员开单前必须看到 -->
      <van-notice-bar
        v-if="tabooTags.length"
        class="taboo"
        color="#fff"
        background="var(--van-danger-color)"
        :text="`禁忌：${tabooTags.join('、')}`"
      />

      <van-cell-group inset title="成员">
        <van-cell title="姓名" :value="member.name" />
        <van-cell title="关系" :value="relationLabel(member.relation)" />
        <van-cell title="到店次数" :value="String(member.visit_count || 0)" />
        <van-cell title="累计消费" :value="`${yuan(member.total_spent_cents)} 元`" />
        <van-cell title="最近到店" :value="fmtTime(member.last_visit_at)" />
      </van-cell-group>

      <van-cell-group inset title="账户">
        <van-cell title="称呼" :value="account?.title || '-'" />
        <van-cell title="手机号" :value="account?.phone_masked || '-'" />
        <van-cell title="储值本金" :value="`${yuan(account?.principal_balance_cents)} 元`" />
        <van-cell title="赠送金" :value="`${yuan(account?.gift_balance_cents)} 元`" />
        <van-cell title="积分" :value="String(account?.points_balance ?? 0)" />
      </van-cell-group>

      <!-- 同一账户下的成员可直接切换查看（储值与积分在账户层共享） -->
      <van-cell-group v-if="siblings.length > 1" inset title="账户成员">
        <van-cell
          v-for="m in siblings"
          :key="m.id"
          :title="`${m.name}（${relationLabel(m.relation)}）`"
          is-link
          @click="switchMember(m.id)"
        >
          <template #right-icon>
            <van-tag v-if="m.id === member.id" type="primary">当前</van-tag>
          </template>
        </van-cell>
      </van-cell-group>

      <van-cell-group inset title="偏好">
        <van-cell title="发型" :value="toArray(pref.hairstyle_tags).join('、') || '-'" />
        <van-cell title="长度" :value="lengthPrefLabel(pref.length_pref)" />
        <van-cell title="染发" :value="toArray(pref.color_tags).join('、') || '-'" />
        <van-cell title="染发备注" :value="pref.color_note || '-'" />
        <van-cell title="时间偏好" :value="toArray(pref.time_prefs).join('、') || '-'" />
        <van-cell title="服务偏好" :value="toArray(pref.service_prefs).join('、') || '-'" />
        <van-cell title="备注" :value="pref.note || '-'" />
      </van-cell-group>

      <van-tabs v-model:active="activeTab" class="tabs">
        <van-tab title="余额流水">
          <van-cell-group inset>
            <van-cell
              v-for="l in balanceLedgers"
              :key="l.id"
              :title="balanceChangeLabel(l.change_type)"
              :label="`${l.ledger_no} · ${fmtTime(l.created_at)}`"
              :value="`${yuan(l.principal_change_cents)} / ${yuan(l.gift_change_cents)}`"
            />
          </van-cell-group>
          <EmptyState v-if="!balanceLedgers.length" type="ledger" description="暂无余额流水" />
        </van-tab>
        <van-tab title="订单">
          <van-cell-group inset>
            <van-cell
              v-for="o in orders"
              :key="o.id"
              :title="orderStatusLabel(o.status)"
              :label="`${o.order_no} · ${fmtTime(o.paid_at)}`"
              :value="`${yuan(o.paid_cents)} 元 / ${o.points_earned} 分`"
            />
          </van-cell-group>
          <EmptyState v-if="!orders.length" type="appointment" description="暂无订单" />
        </van-tab>
        <van-tab title="理发记录">
          <div class="haircut-list">
            <div v-for="h in haircuts" :key="h.id" class="haircut-item">
              <van-image v-if="h.cover_url" :src="h.cover_url" fit="cover" class="hc-cover" />
              <div v-else class="hc-cover hc-empty">无照片</div>
              <div class="hc-body">
                <div class="hc-date">{{ h.service_date }}</div>
                <div class="hc-sub">{{ h.service_item_text || '-' }} · {{ h.stylist_name || '未指定' }}</div>
                <div class="hc-tags">
                  <van-tag v-for="t in h.style_tags" :key="t" plain class="hc-tag">{{ t }}</van-tag>
                  <span v-if="!h.style_tags || !h.style_tags.length" class="hc-muted">无标签</span>
                </div>
              </div>
            </div>
            <EmptyState v-if="!haircuts.length" type="appointment" description="暂无理发记录" />
            <div class="hc-action">
              <van-button block type="primary" plain icon="photograph" @click="goHaircut">拍照记录</van-button>
            </div>
          </div>
        </van-tab>
        <van-tab title="积分流水">
          <van-cell-group inset>
            <van-cell
              v-for="p in pointsLedgers"
              :key="p.id"
              :title="pointsChangeLabel(p.change_type)"
              :label="`${pointsSourceLabel(p.source)} · ${fmtTime(p.created_at)}`"
              :value="String(p.amount)"
            />
          </van-cell-group>
          <EmptyState v-if="!pointsLedgers.length" type="ledger" description="暂无积分流水" />
        </van-tab>
      </van-tabs>

      <!-- 充值必须在客户档案里就能发起：此前只能返回首页→储值充值→重新选一次客户 -->
      <div class="action-bar">
        <van-button v-if="canRecharge" class="ab-btn" plain type="primary" @click="goRecharge">
          充值
        </van-button>
        <van-button class="ab-btn" type="primary" @click="goCheckout">开单结算</van-button>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import {
  getBarberBalanceLedgerList,
  getBarberMember,
  getBarberHaircutList,
  getBarberMemberList,
  getBarberOrderList,
  getBarberPointsLedgerList,
} from '@/api'
import {
  fmtTime,
  balanceChangeLabel,
  lengthPrefLabel,
  orderStatusLabel,
  pointsChangeLabel,
  pointsSourceLabel,
  relationLabel,
  toArray,
  yuan,
} from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const canRecharge = computed(() => appStore.hasPermission('recharges:create'))

const loading = ref(false)
const member = ref(null)
const account = ref(null)
const pref = ref({})
const activeTab = ref(0)
const balanceLedgers = ref([])
const pointsLedgers = ref([])
const orders = ref([])
const haircuts = ref([])
const siblings = ref([])

const tabooTags = computed(() => toArray(pref.value?.taboo_tags))

async function fetchDetail() {
  loading.value = true
  try {
    const res = await getBarberMember(route.params.id)
    member.value = res.data.member
    account.value = res.data.account
    pref.value = res.data.preference || {}
    const [balance, points, orderList, haircutList, memberList] = await Promise.all([
      getBarberBalanceLedgerList({ page: 1, page_size: 30, account_id: res.data.account.id }),
      getBarberPointsLedgerList({ page: 1, page_size: 30, account_id: res.data.account.id }),
      getBarberOrderList({ page: 1, page_size: 30, member_id: res.data.member.id }),
      getBarberHaircutList({ page: 1, page_size: 30, member_id: res.data.member.id }),
      // 同账户成员列表走 members?account_id=，无需手机号二次验证
      getBarberMemberList({ page: 1, page_size: 50, account_id: res.data.account.id }),
    ])
    balanceLedgers.value = balance.data.list || []
    pointsLedgers.value = points.data.list || []
    orders.value = orderList.data.list || []
    haircuts.value = haircutList.data.list || []
    siblings.value = memberList.data.list || []
  } finally {
    loading.value = false
  }
}

function switchMember(id) {
  if (id === member.value?.id) return
  router.push({ name: 'BarberMemberDetail', params: { id } })
}

function goHaircut() {
  router.push({
    name: 'BarberHaircutCreate',
    query: { member_id: member.value.id, member_name: member.value.name },
  })
}

function goCheckout() {
  // from 存在 = 处于一次性开单流程：用 replace 让结算页不占历史，返回直接落到来源 tab。
  const target = {
    name: 'BarberCheckout',
    query: { member_id: member.value.id, from: route.query.from },
  }
  if (route.query.from) router.replace(target)
  else router.push(target)
}

// 充值走账户 + 经办成员：带上 member_id，充值页不必再让店员选一次经办人
function goRecharge() {
  router.push({
    name: 'BarberRecharge',
    query: { account_id: account.value.id, member_id: member.value.id },
  })
}

onMounted(fetchDetail)

// 同路由切换成员时组件会被复用，必须监听 id 重新拉数据。
watch(
  () => route.params.id,
  () => {
    activeTab.value = 0
    fetchDetail()
  },
)
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
  padding-bottom: 72px;
}
.loading {
  padding: 32px 0;
  text-align: center;
}
.taboo {
  font-weight: 600;
}
.tabs {
  margin-top: 12px;
}
.haircut-list {
  padding: 8px 0 16px;
}
.haircut-item {
  display: flex;
  gap: 12px;
  padding: 12px 16px;
  background: #fff;
  margin: 8px 16px;
  border-radius: 8px;
}
.hc-cover {
  width: 72px;
  height: 72px;
  border-radius: 6px;
  flex: 0 0 72px;
  overflow: hidden;
}
.hc-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  background: #f2f3f5;
  color: #969799;
  font-size: 12px;
}
.hc-body {
  flex: 1;
  min-width: 0;
}
.hc-date {
  font-weight: 600;
  font-size: 14px;
}
.hc-sub {
  color: #646566;
  font-size: 13px;
  margin-top: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hc-tags {
  margin-top: 6px;
}
.hc-tag {
  margin-right: 6px;
}
.hc-muted {
  color: #c8c9cc;
  font-size: 12px;
}
.hc-action {
  padding: 8px 16px;
}
.action-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  display: flex;
  gap: 10px;
  padding: 12px 16px;
  background: #fff;
}
.ab-btn {
  flex: 1;
}
</style>
