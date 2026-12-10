import { createRouter, createWebHistory } from 'vue-router'
import Layout from '@/layout/Layout.vue'
import { useAppStore } from '@/stores/app'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/Login.vue'),
    meta: { title: '登录' },
  },
  {
    path: '/',
    component: Layout,
    // 根路径不写静态 redirect：落点由守卫 resolveLandingPath() 按权限选择
    // （统计报表优先 → 菜单顺序首个有权限的可见叶子 → 403），见
    // openspec/changes/fix-default-landing-and-menu-order。
    children: [
      // 仪表盘：登录后默认落点，恒排菜单首位（openspec/changes/dashboard-landing）。
      // 分组带 redirect 以满足 menu-grouping 的可达性约束；叶子 path 用绝对路径，
      // 与其它分组一致的寻址约定。
      {
        path: 'dashboard',
        // flat：单页分组在侧边栏直接渲染成一级菜单项（见 Layout.vue 的 menus 渲染）
        meta: { title: '概览', icon: 'Odometer', flat: true },
        redirect: '/dashboard',
        children: [
          {
            path: '/dashboard',
            name: 'Dashboard',
            component: () => import('@/views/dashboard/index.vue'),
            meta: { title: '仪表盘', icon: 'Odometer', permission: 'dashboard:view' },
          },
        ],
      },
      // 理发店业务：按功能域分为五个分组（openspec/changes/barber-menu-regroup）
      // 分组容器只承担菜单归类，叶子的 path 写成绝对路径，保证 /barber/xxx 寻址与权限码零变更。
      // 新增理发店页面时按功能域归入下面某个分组，不得再建「理发店」大分组（护栏限制单组 ≤6 叶子）。
      //
      // 老入口 /barber 的重定向别名：不是菜单项（Layout 只渲染有 children 的分组），
      // meta.standalone 仅用于豁免「叶子禁止裸挂顶层」的护栏。
      {
        path: 'barber',
        redirect: '/barber/member',
        meta: { title: '理发店', icon: 'Scissor', standalone: true },
      },
      {
        path: 'barber/customer',
        meta: { title: '客户', icon: 'UserFilled' },
        redirect: '/barber/member',
        children: [
          {
            path: '/barber/member',
            name: 'BarberMember',
            component: () => import('@/views/barber/member/index.vue'),
            meta: { title: '客户档案', icon: 'User', permission: 'members:view' },
          },
          {
            // 详情页是成员列表的下钻页，不进菜单（Layout 按 meta.hidden 过滤）
            path: '/barber/member/:id',
            name: 'BarberMemberDetail',
            component: () => import('@/views/barber/member/detail.vue'),
            meta: { title: '成员详情', icon: 'Document', permission: 'members:view', hidden: true },
          },
        ],
      },
      {
        path: 'barber/trade',
        meta: { title: '交易', icon: 'Money' },
        redirect: '/barber/order',
        children: [
          {
            path: '/barber/order',
            name: 'BarberOrder',
            component: () => import('@/views/barber/order/index.vue'),
            meta: { title: '订单', icon: 'List', permission: 'orders:view' },
          },
          {
            path: '/barber/consume',
            name: 'BarberConsume',
            component: () => import('@/views/barber/consume/index.vue'),
            meta: { title: '一次消费', icon: 'ShoppingCart', permission: 'orders:view' },
          },
          {
            path: '/barber/stored-value',
            name: 'BarberStoredValue',
            component: () => import('@/views/barber/stored-value/index.vue'),
            meta: { title: '储值与次卡充值', icon: 'Wallet', permission: 'recharges:view' },
          },
          {
            path: '/barber/card',
            name: 'BarberCard',
            component: () => import('@/views/barber/card/index.vue'),
            meta: { title: '次卡', icon: 'Ticket', permission: 'cards:view' },
          },
          {
            path: '/barber/points',
            name: 'BarberPoints',
            component: () => import('@/views/barber/points/index.vue'),
            meta: { title: '积分', icon: 'Star', permission: 'points_ledgers:view' },
          },
        ],
      },
      {
        path: 'barber/service',
        meta: { title: '服务', icon: 'Scissor' },
        redirect: '/barber/service-item',
        children: [
          {
            path: '/barber/haircut',
            name: 'BarberHaircut',
            component: () => import('@/views/barber/haircut/index.vue'),
            meta: { title: '理发记录', icon: 'Camera', permission: 'haircut_records:view' },
          },
          {
            path: '/barber/service-item',
            name: 'BarberServiceItem',
            component: () => import('@/views/barber/service-item/index.vue'),
            meta: { title: '服务项目', icon: 'Goods', permission: 'service_items:view' },
          },
        ],
      },
      {
        path: 'barber/data',
        meta: { title: '数据', icon: 'DataAnalysis' },
        redirect: '/barber/report',
        children: [
          {
            path: '/barber/report',
            name: 'BarberReport',
            component: () => import('@/views/barber/report/index.vue'),
            meta: { title: '统计报表', icon: 'TrendCharts', permission: 'reports:view' },
          },
          {
            path: '/barber/import',
            name: 'BarberImport',
            component: () => import('@/views/barber/import/index.vue'),
            meta: { title: '存量导入', icon: 'Upload', permission: 'import_batches:view' },
          },
        ],
      },
      {
        path: 'barber/settings',
        meta: { title: '设置', icon: 'Setting' },
        redirect: '/barber/store-config',
        children: [
          {
            path: '/barber/store-config',
            name: 'BarberStoreConfig',
            component: () => import('@/views/barber/store-config/index.vue'),
            meta: { title: '门店配置', icon: 'Setting', permission: 'store_config:view' },
          },
          {
            path: '/barber/staff',
            name: 'BarberStaff',
            component: () => import('@/views/barber/staff/index.vue'),
            meta: { title: '员工管理', icon: 'UserFilled', permission: 'staff:view' },
          },
        ],
      },
      {
        // 系统管理分组：纯容器，无 component/name，仅承载子路由（见 menu-grouping D1/D2）
        path: 'system',
        meta: { title: '系统管理', icon: 'Setting' },
        // 系统管理下没有「首页」叶子（path: ''），故用 redirect 兜底直达 /system 的访问
        // 不被 404——满足 menu-grouping ESLint 规则「分组可达」要求。
        redirect: '/system/user',
        children: [
          {
            // 部门管理暂无业务接入（理发店无多级组织），入口隐藏、路由保留可直达，
            // 见 openspec/changes/hide-department-management；恢复只需去掉 meta.hidden。
            path: 'dept',
            name: 'SystemDept',
            component: () => import('@/views/system/dept/index.vue'),
            meta: {
              title: '部门管理',
              icon: 'OfficeBuilding',
              permission: 'departments:view',
              hidden: true,
            },
          },
          {
            path: 'user',
            name: 'SystemUser',
            component: () => import('@/views/system/user/index.vue'),
            meta: { title: '用户管理', icon: 'User', permission: 'users:view' },
          },
          {
            path: 'role',
            name: 'SystemRole',
            component: () => import('@/views/system/role/index.vue'),
            meta: { title: '角色管理', icon: 'UserFilled', permission: 'roles:view' },
          },
          {
            path: 'permission',
            name: 'SystemPermission',
            component: () => import('@/views/system/permission/index.vue'),
            meta: { title: '权限管理', icon: 'Key', permission: 'permissions:view' },
          },
          {
            path: 'dict',
            name: 'SystemDict',
            component: () => import('@/views/system/dict/index.vue'),
            meta: { title: '字典管理', icon: 'Collection', permission: 'dict:view' },
          },
          {
            path: 'log',
            name: 'SystemLog',
            component: () => import('@/views/system/log/index.vue'),
            meta: { title: '操作日志', icon: 'Document', permission: 'logs:view' },
          },
        ],
      },
      // 【gen:route】
    ],
  },
  {
    path: '/403',
    name: 'Forbidden',
    component: () => import('@/views/ErrorPage.vue'),
    meta: { title: '无权限', code: 403 },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/ErrorPage.vue'),
    meta: { title: '页面不存在', code: 404 },
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 落地页解析：仪表盘优先；无仪表盘权限时按菜单顺序取第一个有权限的可见叶子。
//
// 候选来自路由表本身（children 顺序即菜单顺序），MUST NOT 另建「首页候选」清单——
// 新增模块后回退顺序自动跟随菜单。
//
// 这里刻意不给 reports:view 留特判：仪表盘分组排在首位，有报表权限的账号必然
// 也有 dashboard:view（报表是仪表盘之外的深度分析），特判永远不会命中；
// 留着反而破坏「菜单顺序第一个」这条唯一规则。见
// openspec/changes/dashboard-landing。
function resolveLandingPath() {
  const appStore = useAppStore()
  if (appStore.hasPermission('dashboard:view')) return '/dashboard'

  const root = router.options.routes.find((r) => r.path === '/')
  for (const group of (root && root.children) || []) {
    for (const leaf of group.children || []) {
      if (leaf.meta && leaf.meta.hidden) continue
      const code = leaf.meta && leaf.meta.permission
      if (code && appStore.hasPermission(code)) return leaf.path
    }
  }
  return '/403'
}

// 路由守卫
router.beforeEach((to, from, next) => {
  // 系统名称优先取后端配置，路由守卫早于 store 初始化时用产品名兜底
  const appStore = useAppStore()
  const systemName = appStore.systemName || 'LFD CRM'
  document.title = (to.meta.title ? to.meta.title + ' - ' : '') + systemName
  const token = localStorage.getItem('token')

  // 白名单：登录页与错误页无条件放行。必须放在权限判断之前，
  // 否则 /403 页面本身会因「无权限」再次被重定向到 /403，形成死循环（见 design D5）。
  if (to.path === '/login' || to.path === '/403') {
    if (to.path === '/login' && token) {
      next('/')
    } else {
      next()
    }
    return
  }

  // 未登录访问受保护路由 → 登录页
  if (!token) {
    next('/login')
    return
  }

  // 根路径（登录默认落点）：按权限解析，报表优先，一个可用页面都没有才进 403。
  // 只接管 '/' 本身；主动访问无权限的具体路由仍走下面的 403 分支。
  if (to.path === '/') {
    next(resolveLandingPath())
    return
  }

  // 已登录访问声明了权限码的路由 → 无权限则进 403
  const required = to.meta && to.meta.permission
  if (required && !appStore.hasPermission(required)) {
    next('/403')
    return
  }

  next()
})

export default router
