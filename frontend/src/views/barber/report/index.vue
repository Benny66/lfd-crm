<template>
  <div class="report-page">
    <!-- 统一筛选条：五张表共用区间口径，避免各页各算一套 -->
    <el-card shadow="never" class="filter-card">
      <div class="filter-bar">
        <el-radio-group v-model="range" size="small" data-tour="report-range" @change="onRangeChange">
          <el-radio-button value="today">今日</el-radio-button>
          <el-radio-button value="week">本周</el-radio-button>
          <el-radio-button value="month">本月</el-radio-button>
          <el-radio-button value="last_month">上月</el-radio-button>
          <el-radio-button value="custom">自定义</el-radio-button>
        </el-radio-group>

        <el-date-picker
          v-if="range === 'custom'"
          v-model="customRange"
          type="daterange"
          size="small"
          value-format="YYYY-MM-DD"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          style="width: 240px"
          @change="load()"
        />

        <el-checkbox v-model="compare" size="small" data-tour="report-compare" @change="load()">对比上期</el-checkbox>

        <span class="range-hint">
          {{ meta.from }} ~ {{ meta.to }}
          <span v-if="meta.compare === 'prev'" class="compare-hint">（对比上期）</span>
        </span>

        <el-button size="small" :icon="Refresh" :loading="loading" @click="load(true)">刷新</el-button>
      </div>
    </el-card>

    <el-tabs v-model="activeTab" class="report-tabs" data-tour="report-tabs" @tab-change="onTabChange">
      <el-tab-pane v-for="tab in TABS" :key="tab.key" :label="tab.label" :name="tab.key">
        <div v-loading="loading">
          <!-- 卡片指标：value 为 null 表示「数据源未上线/未实现」 -->
          <div class="card-grid" :data-tour="tab.key === activeTab ? 'report-kpi' : null">
            <div v-for="c in current.summary" :key="c.key" class="metric-card">
              <el-tooltip :content="c.definition" placement="top" :show-after="200">
                <div class="metric-label">
                  {{ c.label }}
                  <el-icon class="metric-help"><QuestionFilled /></el-icon>
                </div>
              </el-tooltip>
              <div class="metric-value" :class="{ 'is-null': c.value === null }">
                <template v-if="c.value === null">暂不可用</template>
                <template v-else>{{ formatNumber(c.value) }}<span class="metric-unit">{{ c.unit }}</span></template>
              </div>
              <div v-if="c.note" class="metric-note">{{ c.note }}</div>
              <div v-else-if="c.compare_rate !== undefined && c.compare_rate !== null" class="metric-compare">
                环比
                <span :class="c.compare_rate >= 0 ? 'up' : 'down'">
                  {{ c.compare_rate >= 0 ? '+' : '' }}{{ formatNumber(c.compare_rate) }}%
                </span>
              </div>
            </div>
          </div>

          <!-- 图表区 -->
          <el-row v-if="activeTab === 'customers'" :gutter="16">
            <el-col :md="8" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>生命周期分布</template>
                <ChartBox :option="pieOption(current.sections.lifecycle, (v) => lifecycleLabelMap[v] || v)" :empty="isEmpty(current.sections.lifecycle)" :height="260" />
              </el-card>
            </el-col>
            <el-col :md="8" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>来源渠道分布</template>
                <ChartBox :option="pieOption(current.sections.source_channel, (v) => sourceChannelLabel(Number(v)))" :empty="isEmpty(current.sections.source_channel)" :height="260" />
              </el-card>
            </el-col>
            <el-col :md="8" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>会员等级分布</template>
                <ChartBox :option="pieOption(current.sections.member_level, (v) => levelLabel(Number(v)))" :empty="isEmpty(current.sections.member_level)" :height="260" />
              </el-card>
            </el-col>
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>消费时段分布（订单数）</template>
                <ChartBox :option="barOption(hourLabels, current.sections.hour_distribution, '订单数')" :empty="isEmpty(current.sections.hour_distribution)" :height="280" />
              </el-card>
            </el-col>
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>项目消费 Top10</template>
                <ChartBox :option="barOption(current.sections.top_items?.map((i) => i.name) || [], current.sections.top_items?.map((i) => i.amount_cents / 100) || [], '金额（元）')" :empty="!current.sections.top_items?.length" :height="280" />
              </el-card>
            </el-col>
          </el-row>

          <template v-else-if="activeTab === 'store'">
            <el-row :gutter="16">
              <el-col :span="24">
                <el-card shadow="never" class="chart-card">
                  <template #header>营业趋势</template>
                  <ChartBox :option="lineOption(current.sections.trend)" :empty="!current.sections.trend?.length" :height="300" />
                </el-card>
              </el-col>
              <el-col :md="12" :sm="24">
                <el-card shadow="never" class="chart-card">
                  <template #header>项目结构（占比）</template>
                  <ChartBox :option="pieOption(toShareMap(current.sections.item_structure), null, 'amount_cents')" :empty="!current.sections.item_structure?.length" :height="300" />
                </el-card>
              </el-col>
              <el-col :md="12" :sm="24">
                <el-card shadow="never" class="chart-card">
                  <template #header>支付方式结构</template>
                  <ChartBox :option="pieOption(current.sections.pay_method, (v) => payMethodLabel(Number(v)))" :empty="isEmpty(current.sections.pay_method)" :height="300" />
                </el-card>
              </el-col>
              <el-col :span="24">
                <el-card shadow="never" class="chart-card">
                  <template #header>发型师业绩</template>
                  <ChartBox :option="barOption(current.sections.stylists?.map((s) => s.stylist_name || `员工${s.stylist_id}`) || [], current.sections.stylists?.map((s) => s.revenue_yuan) || [], '业绩（元）')" :empty="!current.sections.stylists?.length" :height="300" />
                </el-card>
              </el-col>
            </el-row>
          </template>

          <el-row v-else-if="activeTab === 'new'" :gutter="16">
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>新客渠道分布</template>
                <ChartBox :option="barOption(current.sections.channels?.map((c) => sourceChannelLabel(c.channel)) || [], current.sections.channels?.map((c) => c.count) || [], '人数')" :empty="!current.sections.channels?.length" :height="300" />
              </el-card>
            </el-col>
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>首单金额分档</template>
                <ChartBox :option="pieOption(current.sections.first_amount_buckets)" :empty="isEmpty(current.sections.first_amount_buckets)" :height="300" />
              </el-card>
            </el-col>
            <el-col :span="24">
              <el-card shadow="never" class="chart-card">
                <template #header>首访时段分布</template>
                <ChartBox :option="barOption(hourLabels, current.sections.first_hour, '人数')" :empty="isEmpty(current.sections.first_hour)" :height="280" />
              </el-card>
            </el-col>
          </el-row>

          <el-row v-else-if="activeTab === 'churn'" :gutter="16">
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>流失前最后项目</template>
                <ChartBox :option="pieOption(current.sections.last_item)" :empty="isEmpty(current.sections.last_item)" :height="300" />
              </el-card>
            </el-col>
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>流失前满意度分布</template>
                <ChartBox :option="pieOption(current.sections.satisfaction, (v) => (Number(v) ? `${v} 星` : '未评价'))" :empty="isEmpty(current.sections.satisfaction)" :height="300" />
              </el-card>
            </el-col>
          </el-row>

          <el-row v-else-if="activeTab === 'predictions'" :gutter="16">
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>按项目类别分布（预测对象）</template>
                <ChartBox :option="pieOption(current.sections.item_distribution, (v) => v || '未填分类')" :empty="isEmpty(current.sections.item_distribution)" :height="300" />
              </el-card>
            </el-col>
            <el-col :md="12" :sm="24">
              <el-card shadow="never" class="chart-card">
                <template #header>预测口径</template>
                <div class="hint-block">
                  <p>V1 规则：预测间隔 = w × 个人平均间隔 + (1 − w) × 项目基准间隔，w = min(n−1, 5)/5。</p>
                  <p>项目基准：剪发 45 天 / 烫染 90 天 / 护理 60 天。</p>
                  <p>预测区间：预测日期 ± max(7, 0.3 × 间隔)；置信度按样本数（&lt;3 低 / 3–5 中 / ≥6 高）。</p>
                  <p>准确率回溯与可视化调参属 P1，本轮未实现。</p>
                </div>
              </el-card>
            </el-col>
          </el-row>

          <!-- 明细表 -->
          <el-card shadow="never" class="table-card">
            <template #header>
              <div class="table-header">
                <span>{{ activeTabMeta.listTitle }}</span>
                <el-tag size="small" type="info" effect="plain">共 {{ tableTotal }} 条</el-tag>
              </div>
            </template>
            <el-table :data="tableRows" size="small" border empty-text="暂无数据">
              <el-table-column
                v-for="col in activeTabMeta.columns"
                :key="col.prop"
                :prop="col.prop"
                :label="col.label"
                :width="col.width"
                :min-width="col.minWidth"
                :formatter="col.formatter"
                show-overflow-tooltip
              />
            </el-table>
            <el-pagination
              v-if="current.list.total > current.list.page_size"
              class="pager"
              layout="total, prev, pager, next"
              :total="current.list.total"
              :page-size="current.list.page_size"
              :current-page="current.list.page"
              @current-change="onPageChange"
            />
          </el-card>
        </div>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
/**
 * 统计报表（PRD 3.8）：客户 / 店铺 / 新用户 / 流失 / 下次到店预测 五张表。
 *
 * 口径由后端统一计算（backend/services/barber_report_service.go），前端只负责
 * 展示与「暂不可用」的显式标注——后端返回 value: null 的指标一律显示为不可用，
 * 不用 0 冒充，避免把「没数据」读成「为零」。
 */
import { computed, onMounted, reactive, ref } from 'vue'
import { Refresh, QuestionFilled } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import ChartBox from '@/components/ChartBox.vue'
import {
  getBarberCustomerReport,
  getBarberStoreReport,
  getBarberNewCustomerReport,
  getBarberChurnReport,
  getBarberPredictionReport,
} from '@/api'
import { levelLabel, payMethodLabel, sourceChannelLabel } from '@/utils/barber'

const TABS = [
  { key: 'customers', label: '客户统计' },
  { key: 'store', label: '店铺统计' },
  { key: 'new', label: '新用户统计' },
  { key: 'churn', label: '客户流失统计' },
  { key: 'predictions', label: '预测下次到店' },
]

const FETCHERS = {
  customers: getBarberCustomerReport,
  store: getBarberStoreReport,
  new: getBarberNewCustomerReport,
  churn: getBarberChurnReport,
  predictions: getBarberPredictionReport,
}

const activeTab = ref('customers')
const range = ref('month')
const customRange = ref([])
const compare = ref(true)
const loading = ref(false)
const meta = reactive({ from: '-', to: '-', compare: 'none' })

const emptyEnv = () => ({
  summary: [],
  sections: {},
  list: { items: [], total: 0, page: 1, page_size: 20 },
  meta: { from: '-', to: '-' },
})

const store = reactive({
  customers: emptyEnv(),
  store: emptyEnv(),
  new: emptyEnv(),
  churn: emptyEnv(),
  predictions: emptyEnv(),
})

const pageState = reactive({ customers: 1, store: 1, new: 1, churn: 1, predictions: 1 })
const loaded = reactive({})

const current = computed(() => store[activeTab.value])
// 店铺统计没有独立明细分页，发型师业绩表直接取 sections 里的聚合结果
const tableRows = computed(() => {
  if (activeTab.value === 'store') return current.value.sections.stylists || []
  return current.value.list.items
})
// 店铺统计的明细来自聚合区，没有分页 total，条数按行数展示
const tableTotal = computed(() =>
  activeTab.value === 'store' ? tableRows.value.length : current.value.list.total,
)
const activeTabMeta = computed(() => TABLES[activeTab.value])

const hourLabels = Array.from({ length: 24 }, (_, i) => `${String(i).padStart(2, '0')}:00`)
const lifecycleLabelMap = {
  normal: '正常',
  sleeping: '沉睡',
  lost: '已流失',
  never: '未到店',
}

// ==================== 明细表列定义 ====================
const money = (_r, _c, v) => `¥${Number(v || 0).toFixed(2)}`

const TABLES = {
  customers: {
    listTitle: '客户明细',
    columns: [
      { prop: 'name', label: '姓名', width: 100 },
      { prop: 'account_title', label: '账户', minWidth: 120 },
      { prop: 'lifecycle_label', label: '生命周期', width: 96 },
      { prop: 'last_visit', label: '上次到店', width: 110 },
      { prop: 'predict_date', label: '预测下次', width: 110 },
      { prop: 'confidence', label: '置信度', width: 88, formatter: (_r, _c, v) => confLabel(v) },
      { prop: 'total_spent_yuan', label: '累计消费', width: 110, formatter: money },
      { prop: 'visit_count', label: '到店次数', width: 90 },
    ],
  },
  store: {
    listTitle: '发型师业绩明细',
    columns: [
      { prop: 'stylist_name', label: '发型师', width: 120 },
      { prop: 'revenue_yuan', label: '业绩', width: 120, formatter: money },
      { prop: 'order_count', label: '订单数', width: 90 },
      { prop: 'aov_yuan', label: '客单价', width: 110, formatter: money },
      { prop: 'repeat_rate', label: '复购率', width: 100, formatter: (_r, _c, v) => `${Number(v || 0).toFixed(1)}%` },
      { prop: 'avg_satisfaction', label: '平均满意度', width: 110, formatter: (_r, _c, v) => (v === null || v === undefined ? '暂无' : `${v} 星`) },
    ],
  },
  new: {
    listTitle: '新客名单（含未二访提醒）',
    columns: [
      { prop: 'name', label: '姓名', width: 110 },
      { prop: 'source_channel', label: '来源渠道', width: 110, formatter: (_r, _c, v) => sourceChannelLabel(v) },
      { prop: 'first_visit', label: '首访日期', width: 110 },
      { prop: 'family_new', label: '家庭成员新增', width: 120, formatter: (_r, _c, v) => (v ? '是' : '否') },
      { prop: 'risk_flag', label: '提醒', minWidth: 140 },
    ],
  },
  churn: {
    listTitle: '风险账户名单（按账户去重）',
    columns: [
      { prop: 'account_title', label: '账户', minWidth: 140 },
      { prop: 'members', label: '成员', minWidth: 160, formatter: (_r, _c, v) => (Array.isArray(v) ? v.join('、') : '') },
      { prop: 'level', label: '状态', width: 100, formatter: (_r, _c, v) => (v === 'lost' ? '已流失' : '沉睡') },
      { prop: 'days_since_last', label: '距上次到店（天）', width: 150, formatter: (_r, _c, v) => Number(v || 0).toFixed(0) },
    ],
  },
  predictions: {
    listTitle: '预测明细',
    columns: [
      { prop: 'name', label: '姓名', width: 100 },
      { prop: 'last_visit', label: '上次到店', width: 110 },
      { prop: 'predict_date', label: '预测日期', width: 110 },
      { prop: 'range_start', label: '区间起', width: 110 },
      { prop: 'range_end', label: '区间止', width: 110 },
      { prop: 'prob_30', label: '30 天概率', width: 100, formatter: (_r, _c, v) => `${Number(v || 0).toFixed(1)}%` },
      { prop: 'confidence', label: '置信度', width: 88, formatter: (_r, _c, v) => confLabel(v) },
      { prop: 'sample_count', label: '样本数', width: 80 },
      { prop: 'interval', label: '预测间隔（天）', width: 130 },
      { prop: 'basis', label: '依据', width: 96, formatter: (_r, _c, v) => basisLabel(v) },
    ],
  },
}

function confLabel(v) {
  return { high: '高', medium: '中', low: '低' }[v] || '-'
}
function basisLabel(v) {
  return { personal: '个人间隔', blended: '加权融合', category: '项目基准' }[v] || '-'
}

// ==================== 请求 ====================
function buildParams(page = 1) {
  const params = {
    range: range.value,
    compare: compare.value ? 'prev' : 'none',
    page,
    page_size: 20,
  }
  if (range.value === 'custom') {
    if (!customRange.value || customRange.value.length !== 2) return null
    params.from = customRange.value[0]
    params.to = customRange.value[1]
  }
  return params
}

async function load(refresh = false) {
  const params = buildParams(pageState[activeTab.value])
  if (!params) return
  if (refresh) params.refresh = '1'
  loading.value = true
  try {
    const res = await FETCHERS[activeTab.value](params)
    store[activeTab.value] = res.data
    loaded[activeTab.value] = true
    meta.from = res.data.meta.from
    meta.to = res.data.meta.to
    meta.compare = res.data.meta.compare
  } catch (e) {
    ElMessage.error(e?.response?.data?.message || '报表加载失败')
  } finally {
    loading.value = false
  }
}

function onRangeChange() {
  if (range.value !== 'custom') {
    pageState[activeTab.value] = 1
    load()
  }
}

function onTabChange() {
  if (!loaded[activeTab.value]) load()
  else {
    meta.from = current.value.meta.from
    meta.to = current.value.meta.to
    meta.compare = current.value.meta.compare
  }
}

function onPageChange(page) {
  pageState[activeTab.value] = page
  load()
}

// ==================== 图表 option ====================
function isEmpty(obj) {
  if (!obj) return true
  if (Array.isArray(obj)) return obj.length === 0
  return Object.keys(obj).length === 0
}

function toShareMap(list) {
  const out = {}
  ;(list || []).forEach((i) => { out[i.name] = i.amount_cents / 100 })
  return out
}

// labelFn 支持传函数，也支持直接传 { 原值: 展示名 } 的映射对象；
// 早期有的调用点传的是映射对象，按函数调用会在有数据时抛错并拖垮整块面板。
function resolveLabel(labelFn, key) {
  if (typeof labelFn === 'function') return labelFn(key)
  if (labelFn && typeof labelFn === 'object' && labelFn[key] !== undefined) return labelFn[key]
  return key
}

function pieOption(map, labelFn, valueKey) {
  const entries = Object.entries(map || {})
  return {
    tooltip: { trigger: 'item' },
    legend: { bottom: 0, type: 'scroll' },
    series: [
      {
        type: 'pie',
        radius: ['38%', '62%'],
        center: ['50%', '45%'],
        data: entries.map(([k, v]) => ({
          name: resolveLabel(labelFn, k),
          value: valueKey ? v[valueKey] : v,
        })),
        label: { formatter: '{b}: {c}' },
      },
    ],
  }
}

function barOption(labels, values, name) {
  return {
    tooltip: { trigger: 'axis' },
    grid: { left: 48, right: 16, top: 24, bottom: 56 },
    xAxis: { type: 'category', data: labels, axisLabel: { interval: 0, rotate: labels.length > 8 ? 30 : 0 } },
    yAxis: { type: 'value' },
    series: [{ name, type: 'bar', data: values || [], barMaxWidth: 28 }],
  }
}

function lineOption(trend) {
  return {
    tooltip: { trigger: 'axis' },
    grid: { left: 48, right: 16, top: 24, bottom: 40 },
    xAxis: { type: 'category', data: (trend || []).map((i) => i.date) },
    yAxis: { type: 'value', name: '元' },
    series: [{ type: 'line', smooth: true, areaStyle: {}, data: (trend || []).map((i) => i.amount) }],
  }
}

function formatNumber(v) {
  const n = Number(v)
  if (Number.isNaN(n)) return v
  return Number.isInteger(n) ? n.toLocaleString() : n.toFixed(2)
}

onMounted(() => load())
</script>

<style scoped>
.report-page { padding: 4px; }
.filter-card { margin-bottom: 12px; }
.filter-bar { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.range-hint { color: #909399; font-size: 13px; }
.compare-hint { color: #b1b3b8; }
.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 12px;
  margin-bottom: 16px;
}
.metric-card {
  border: 1px solid #ebeef5;
  border-radius: 8px;
  padding: 12px 14px;
  background: #fff;
}
.metric-label { color: #909399; font-size: 13px; display: flex; align-items: center; gap: 4px; }
.metric-help { font-size: 12px; color: #c0c4cc; }
.metric-value { font-size: 22px; font-weight: 600; color: #303133; margin-top: 8px; }
.metric-value.is-null { font-size: 15px; color: #b1b3b8; font-weight: 500; }
.metric-unit { font-size: 12px; color: #909399; margin-left: 4px; font-weight: 400; }
.metric-note { font-size: 12px; color: #b1b3b8; margin-top: 6px; }
.metric-compare { font-size: 12px; color: #909399; margin-top: 6px; }
.metric-compare .up { color: #67c23a; }
.metric-compare .down { color: #f56c6c; }
.chart-card { margin-bottom: 16px; }
.table-card { margin-top: 4px; }
.table-header { display: flex; align-items: center; gap: 8px; }
.pager { margin-top: 12px; justify-content: flex-end; }
.hint-block { color: #606266; font-size: 13px; line-height: 1.9; }
.hint-block p { margin: 0; }
</style>
