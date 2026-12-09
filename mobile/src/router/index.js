import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/Login.vue'),
  },
  {
    path: '/',
    name: 'Home',
    component: () => import('@/views/Home.vue'),
    meta: { tabRoot: true },
  },
  {
    path: '/mine',
    name: 'Mine',
    component: () => import('@/views/Mine.vue'),
    meta: { tabRoot: true },
  },
  // ==================== 理发店店员端（openspec/changes/barber-core）====================
  {
    path: '/barber/register',
    name: 'BarberRegister',
    component: () => import('@/views/barber/Register.vue'),
  },
  {
    path: '/barber/members',
    name: 'BarberMemberSearch',
    component: () => import('@/views/barber/MemberSearch.vue'),
    meta: { tabRoot: true },
  },
  {
    path: '/barber/orders',
    name: 'BarberOrders',
    component: () => import('@/views/barber/Orders.vue'),
    meta: { tabRoot: true },
  },
  {
    path: '/barber/orders/:id',
    name: 'BarberOrderDetail',
    component: () => import('@/views/barber/OrderDetail.vue'),
  },
  {
    path: '/barber/members/:id',
    name: 'BarberMemberDetail',
    component: () => import('@/views/barber/MemberDetail.vue'),
  },
  {
    path: '/barber/checkout',
    name: 'BarberCheckout',
    component: () => import('@/views/barber/Checkout.vue'),
  },
  {
    path: '/barber/recharge',
    name: 'BarberRecharge',
    component: () => import('@/views/barber/Recharge.vue'),
  },
  {
    path: '/barber/buy-card',
    name: 'BarberBuyCard',
    component: () => import('@/views/barber/BuyCard.vue'),
  },
  {
    path: '/barber/haircut/create',
    name: 'BarberHaircutCreate',
    component: () => import('@/views/barber/HaircutRecord.vue'),
  },
  {
    path: '/barber/balance-ledger',
    name: 'BarberBalanceLedger',
    component: () => import('@/views/barber/BalanceLedger.vue'),
  },
]

const router = createRouter({
  // history base 取自 vite base（import.meta.env.BASE_URL）：
  //   build 时 = '/m/'（与产物静态资源前缀一致，后端在 /m/ 子路径托管）
  //   dev    时 = '/'（直接访问 http://localhost:5174/）
  // base 是 vite.config.js 里的唯一配置点，此处禁止手写死值以免两处漂移。
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach((to, from, next) => {
  const token = localStorage.getItem('token')
  if (to.path === '/login') {
    if (token) {
      next('/')
    } else {
      next()
    }
  } else {
    if (!token) {
      next('/login')
    } else {
      next()
    }
  }
})

export default router
