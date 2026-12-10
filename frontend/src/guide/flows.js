// 操作指引内容表（静态，前端维护）
// 改文案只改这里；新增流程按同样结构追加即可。
// GUIDE_VERSION 变化后，所有账号的「已看过」记录失效，会重新自动引导一次。
export const GUIDE_VERSION = 1

// 流程 permission 支持字符串或数组：数组表示「任一满足」。
// 步骤 permission 可选：缺该权限时该步被跳过（例如导出按钮仅在 orders:export 下渲染）。
export const GUIDE_FLOWS = [
  {
    key: 'order-payment',
    title: '开单与收款',
    desc: '从一次消费开单，到订单页核对、改单与退款',
    permission: 'orders:view',
    auto: true,
    steps: [
      // 首步落在仪表盘：新账号登录后本来就在这一页，引导不该把人从落点拽走。
      // 没有 dashboard:view 的账号（如发型师）该步自动跳过，仍从开单开始。
      {
        route: '/dashboard',
        target: 'dashboard-kpi',
        title: '每天先看仪表盘',
        desc: '今日单数、实收与待支付在这里一眼看完，下面是近 7 日走势。',
        placement: 'bottom',
        permission: 'dashboard:view',
      },
      {
        route: '/barber/consume',
        target: 'consume-header',
        title: '从「一次消费」开单',
        desc: '顾客到店后在这里开单：选顾客、加服务项目，一单可以拆成多次支付。',
        placement: 'bottom',
      },
      {
        route: '/barber/consume',
        target: 'consume-services',
        title: '添加服务项目',
        desc: '点「添加项目」选项目与发型师，数量和金额都在这一行改。',
        placement: 'top',
      },
      {
        route: '/barber/consume',
        target: 'consume-payments',
        title: '拆分支付方式',
        desc: '现金、微信、储值余额可以混着付：点一个方式加一行，填各自金额。',
        placement: 'bottom',
      },
      {
        route: '/barber/consume',
        target: 'consume-submit',
        title: '确认消费',
        desc: '核对合计无误后点这里提交，提交后才真正落账。',
        placement: 'top',
      },
      {
        route: '/barber/order',
        target: 'order-filter',
        title: '在订单页查这笔单',
        desc: '按手机号后四位或状态筛选，刚提交的单在「已完成」里。',
        placement: 'bottom',
      },
      {
        route: '/barber/order',
        target: 'order-export',
        title: '导出对账',
        desc: '要交给财务或自己核账时，按当前筛选条件导出 Excel。',
        placement: 'bottom',
        permission: 'orders:export',
      },
      {
        route: '/barber/order',
        target: 'order-actions',
        title: '改单与退款',
        desc: '点「详情」可整单退款或部分退；点「编辑消费」补录支付方式。',
        placement: 'top',
      },
    ],
  },
  {
    key: 'member-profile',
    title: '客户建档',
    desc: '新客登记、查重与批量导入导出',
    permission: 'members:view',
    steps: [
      {
        route: '/barber/member',
        target: 'member-search',
        title: '先搜，避免重复建档',
        desc: '按姓名或手机号后四位搜一下，老顾客直接进详情，不要重复建。',
        placement: 'bottom',
      },
      {
        route: '/barber/member',
        target: 'member-create',
        title: '新客登记',
        desc: '手机号必填，填完自动带出会员信息；来源渠道用来区分线上线下。',
        placement: 'bottom',
        permission: 'accounts:create',
      },
      {
        route: '/barber/member',
        target: 'member-io',
        title: '批量导入与导出',
        desc: '老店搬家先下模板、填好再导入；导出的表可以当回访名单。',
        placement: 'bottom',
      },
      {
        route: '/barber/member',
        target: 'member-table',
        title: '从列表进详情',
        desc: '点「详情」看消费记录、余额、次卡与积分，办卡充值都在详情里。',
        placement: 'top',
      },
    ],
  },
  {
    key: 'recharge-card',
    title: '充值与次卡',
    desc: '储值充值、余额调整、次卡购买与核销',
    permission: ['recharges:view', 'cards:view'],
    steps: [
      {
        route: '/barber/stored-value',
        target: 'recharge-create',
        title: '充值录入',
        desc: '收到钱后在这里录一笔，选顾客、金额与支付方式，余额实时增加。',
        placement: 'bottom',
        permission: 'recharges:create',
      },
      {
        route: '/barber/stored-value',
        target: 'recharge-adjust',
        title: '手工调整余额',
        desc: '录错金额或做活动赠送时用这里，必须填原因，方便以后对账。',
        placement: 'bottom',
        permission: 'recharges:adjust',
      },
      {
        route: '/barber/stored-value',
        target: 'recharge-table',
        title: '充值记录与余额流水',
        desc: '上面切「充值记录」「余额流水」：谁充了多少、消费扣了多少都在这里。',
        placement: 'top',
      },
      {
        route: '/barber/card',
        target: 'card-create',
        title: '购买次卡',
        desc: '顾客买「剪发 10 次卡」这类套餐时在这里开卡，选项目与次数。',
        placement: 'bottom',
        permission: 'cards:create',
      },
      {
        route: '/barber/card',
        target: 'card-table',
        title: '次卡核销与记录',
        desc: '顾客每次来划一次，剩余次数与有效期都在这张表里看。',
        placement: 'top',
        permission: 'cards:view',
      },
    ],
  },
  {
    key: 'report-reading',
    title: '统计报表',
    desc: '看营业额、客流与项目结构',
    permission: 'reports:view',
    steps: [
      {
        route: '/barber/report',
        target: 'report-range',
        title: '先选时间范围',
        desc: '默认今日；看趋势切「本周」「本月」，需要具体区间选「自定义」。',
        placement: 'bottom',
      },
      {
        route: '/barber/report',
        target: 'report-compare',
        title: '对比上期',
        desc: '勾上后指标旁会显示与上一个等长周期的涨跌，判断生意更直观。',
        placement: 'bottom',
      },
      {
        route: '/barber/report',
        target: 'report-kpi',
        title: '关键指标',
        desc: '营业额、订单数、客单价、新客数都在顶部，先看这四个就够。',
        placement: 'bottom',
      },
      {
        route: '/barber/report',
        target: 'report-tabs',
        title: '切换报表',
        desc: '下面按维度拆开：项目、发型师、支付方式、会员、客流，点标签切换。',
        placement: 'bottom',
      },
    ],
  },
]

/** 流程是否对该账号开放（permission 为数组时任一满足） */
export function flowAllowed(flow, hasPermission) {
  if (!flow) return false
  const p = flow.permission
  if (!p) return true
  if (Array.isArray(p)) return p.some((code) => hasPermission(code))
  return hasPermission(p)
}

/** 按权限裁剪后的可播放步骤 */
export function playableSteps(flow, hasPermission) {
  if (!flow) return []
  return flow.steps.filter((s) => !s.permission || hasPermission(s.permission))
}
