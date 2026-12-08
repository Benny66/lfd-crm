<template>
  <nav class="tab-bar">
    <button
      v-for="item in leftItems"
      :key="item.name"
      type="button"
      class="tab-item"
      :class="{ active: isActive(item) }"
      @click="go(item)"
    >
      <van-icon :name="item.icon" size="22" />
      <span class="tab-label">{{ item.label }}</span>
    </button>

    <!-- 中间凸起按钮：开单是店员最高频动作，固定在拇指自然落点。
         无 orders:create 的角色（发型师）没有开单权，按钮转为「记一笔」并落到理发记录。 -->
    <button type="button" class="tab-item tab-center" :class="{ active: centerActive }" @click="goCenter">
      <span class="center-circle">
        <van-icon :name="centerIcon" size="24" />
      </span>
      <span class="tab-label">{{ centerLabel }}</span>
    </button>

    <button
      v-for="item in rightItems"
      :key="item.name"
      type="button"
      class="tab-item"
      :class="{ active: isActive(item) }"
      @click="go(item)"
    >
      <van-icon :name="item.icon" size="22" />
      <span class="tab-label">{{ item.label }}</span>
    </button>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()

const leftItems = [
  { name: 'Home', path: '/', label: '首页', icon: 'wap-home-o' },
  { name: 'BarberMemberSearch', path: '/barber/members', label: '客户', icon: 'friends-o' },
]
const rightItems = [
  { name: 'BarberOrders', path: '/barber/orders', label: '订单', icon: 'orders-o' },
  { name: 'Mine', path: '/mine', label: '我的', icon: 'user-o' },
]

// 开单权决定中间按钮的语义与目标；写权限判断只认权限码，不认角色名。
const canCreateOrder = computed(() => appStore.hasPermission('orders:create'))
const centerLabel = computed(() => (canCreateOrder.value ? '开单' : '记一笔'))
const centerIcon = computed(() => (canCreateOrder.value ? 'cashier-o' : 'records'))

// 客户 tab 与中间按钮共用 /barber/members，用 redirect 参数区分：
// 带 redirect 说明是「按流程进来选客户」，此时高亮中间按钮而不是客户 tab。
const centerActive = computed(
  () => route.name === 'BarberMemberSearch' && !!route.query.redirect && canCreateOrder.value,
)

function isActive(item) {
  if (item.name === 'BarberMemberSearch') {
    return route.name === item.name && !route.query.redirect
  }
  return route.name === item.name
}

function go(item) {
  if (route.name === item.name && !route.query.redirect) return
  router.push(item.path)
}

function goCenter() {
  router.push({
    name: 'BarberMemberSearch',
    query: { redirect: canCreateOrder.value ? 'checkout' : 'haircut' },
  })
}
</script>

<style scoped>
.tab-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 100;
  display: flex;
  align-items: flex-end;
  height: 56px;
  padding-bottom: env(safe-area-inset-bottom);
  background: #fff;
  box-shadow: 0 -1px 6px rgba(0, 0, 0, 0.06);
}

.tab-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  height: 52px;
  padding: 0;
  border: 0;
  background: transparent;
  color: #969799;
  font-size: 11px;
  line-height: 1;
}

.tab-item.active {
  color: var(--van-primary-color, #1989fa);
}

.tab-label {
  font-size: 11px;
}

/* 中间凸起：让圆心上浮 14px，视觉上从导航条里「长出来」 */
.tab-center {
  position: relative;
  height: 56px;
  color: #646566;
}

.center-circle {
  position: absolute;
  top: -18px;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 46px;
  height: 46px;
  border-radius: 50%;
  background: var(--van-primary-color, #1989fa);
  color: #fff;
  box-shadow: 0 4px 12px rgba(25, 137, 250, 0.4);
}

.tab-center.active .center-circle {
  filter: brightness(0.92);
}

.tab-center .tab-label {
  position: absolute;
  bottom: 3px;
  font-size: 10px;
}
</style>
