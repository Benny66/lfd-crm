<template>
  <div class="dashboard-page">
    <!-- 今日三指标：数字口径与订单页「今日汇总」完全一致（同一后端函数），
         两边对不上就是 bug，不是「不同页面算法不同」。 -->
    <!-- data-tour：新账号首次登录的引导从这组指标开始（见 guide/flows.js） -->
    <div class="metric-grid" data-tour="dashboard-kpi">
      <div class="metric-card">
        <div class="metric-label">今日单数</div>
        <div class="metric-value">
          {{ data.today.order_count }}<span class="metric-unit">单</span>
        </div>
        <div class="metric-note">今日已支付与部分退款的订单</div>
      </div>
      <div class="metric-card">
        <div class="metric-label">今日实收</div>
        <div class="metric-value">
          {{ yuan(data.today.paid_cents) }}<span class="metric-unit">元</span>
        </div>
        <div class="metric-note">按实收累加，含部分退款单的原始实收</div>
      </div>
      <div class="metric-card is-clickable" role="button" tabindex="0" @click="goPending" @keyup.enter="goPending">
        <div class="metric-label">待支付</div>
        <div class="metric-value">
          {{ data.today.pending_count }}<span class="metric-unit">单</span>
        </div>
        <div class="metric-note">
          <template v-if="data.today.pending_count > 0">点击去订单页处理 →</template>
          <template v-else>今日没有挂账订单</template>
        </div>
      </div>
    </div>

    <el-card shadow="never" class="chart-card">
      <template #header>
        <div class="card-header">
          <span>近 7 日经营趋势</span>
          <span class="chart-hint">实收（元）· 含今天，逐日 0 点归集</span>
          <el-button size="small" :icon="Refresh" :loading="loading" @click="load">刷新</el-button>
        </div>
      </template>

      <el-alert
        v-if="error"
        :title="error"
        type="error"
        show-icon
        :closable="false"
        class="error-alert"
      >
        <el-button size="small" type="primary" plain @click="load">重试</el-button>
      </el-alert>

      <div v-loading="loading">
        <ChartBox :option="trendOption" :empty="isEmptyTrend" :height="280" />
        <div class="trend-summary">
          7 日合计 {{ yuan(trendTotal) }} 元 · {{ trendOrders }} 单
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
/**
 * 仪表盘（openspec/changes/dashboard-landing）。
 *
 * 这一页是登录后的默认落点，也是「没有报表权限的岗位」唯一能看到经营数字的地方——
 * 所以它不复用报表接口（报表要 reports:view），只取今日三指标与近 7 日趋势。
 */
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Refresh } from '@element-plus/icons-vue'
import ChartBox from '@/components/ChartBox.vue'
import { getDashboardOverview } from '@/api'
import { yuan } from '@/utils/barber'

const router = useRouter()

const loading = ref(false)
const error = ref('')
const data = ref({
  today: { order_count: 0, paid_cents: 0, pending_count: 0 },
  trend: [],
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await getDashboardOverview()
    data.value = res.data || data.value
  } catch (e) {
    // 全局拦截器会 toast，这里额外留一条可重试的页内提示：
    // 仪表盘是落点页，失败后只剩空白比报错更糟。
    error.value = e?.message || '仪表盘数据加载失败'
  } finally {
    loading.value = false
  }
}

const isEmptyTrend = computed(() => !data.value.trend.some((p) => p.order_count > 0 || p.paid_cents > 0))
const trendTotal = computed(() => data.value.trend.reduce((sum, p) => sum + p.paid_cents, 0))
const trendOrders = computed(() => data.value.trend.reduce((sum, p) => sum + p.order_count, 0))

const trendOption = computed(() => {
  const points = data.value.trend || []
  return {
    grid: { left: 8, right: 16, top: 32, bottom: 8, containLabel: true },
    tooltip: {
      trigger: 'axis',
      formatter: (items) => {
        const p = points[items[0]?.dataIndex] || {}
        return `${p.date}<br/>实收 ${yuan(p.paid_cents)} 元 · ${p.order_count} 单`
      },
    },
    xAxis: {
      type: 'category',
      data: points.map((p) => (p.date || '').slice(5)), // MM-DD
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      axisLabel: { formatter: (v) => `${v}` },
      splitLine: { lineStyle: { type: 'dashed' } },
    },
    series: [
      {
        name: '实收',
        type: 'line',
        smooth: true,
        symbolSize: 6,
        data: points.map((p) => +(p.paid_cents / 100).toFixed(2)),
        areaStyle: { opacity: 0.12 },
        itemStyle: { color: '#409eff' },
      },
    ],
  }
})

function goPending() {
  // 不做 query 预填：订单页目前不读筛选 query，带了也不会生效（见 design 第七节）。
  router.push('/barber/order')
}

onMounted(load)
</script>

<style scoped>
.dashboard-page { display: flex; flex-direction: column; gap: 16px; }
.metric-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.metric-card {
  border: 1px solid #ebeef5;
  border-radius: 8px;
  padding: 14px 16px;
  background: #fff;
}
.metric-card.is-clickable { cursor: pointer; transition: border-color 0.2s, box-shadow 0.2s; }
.metric-card.is-clickable:hover { border-color: #409eff; box-shadow: 0 2px 10px rgb(64 158 255 / 12%); }
.metric-label { color: #909399; font-size: 13px; }
.metric-value { font-size: 26px; font-weight: 600; color: #303133; margin-top: 8px; line-height: 1.2; }
.metric-unit { font-size: 12px; color: #909399; margin-left: 4px; font-weight: 400; }
.metric-note { font-size: 12px; color: #b1b3b8; margin-top: 6px; }
.card-header { display: flex; align-items: center; gap: 8px; }
.card-header > span:first-child { font-size: 15px; font-weight: 600; white-space: nowrap; }
/* 窄屏下标题不换行、说明文字截断：否则卡片头会把「近 7 日经营趋势」拆成一竖列 */
.chart-hint {
  font-size: 12px;
  color: #b1b3b8;
  margin-right: auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.trend-summary { font-size: 13px; color: #606266; margin-top: 8px; }
.error-alert { margin-bottom: 12px; display: flex; align-items: center; }

@media (max-width: 900px) {
  .metric-grid { grid-template-columns: 1fr; }
}
</style>
