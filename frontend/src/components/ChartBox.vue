<template>
  <div ref="el" class="chart-box" :style="{ height: height + 'px' }">
    <el-empty v-if="empty" :image-size="64" description="暂无数据" />
  </div>
</template>

<script setup>
/**
 * 轻量图表容器：按需引入 echarts 以减少打包体积。
 *
 * 只封装报表用到的三类图（柱/折线/饼），option 由父组件拼装。
 * 容器尺寸变化时自动 resize（侧边栏折叠、窗口缩放都会触发）。
 */
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import {
  GridComponent,
  LegendComponent,
  TitleComponent,
  TooltipComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([
  BarChart,
  LineChart,
  PieChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  TitleComponent,
  CanvasRenderer,
])

const props = defineProps({
  option: { type: Object, default: () => ({}) },
  height: { type: Number, default: 300 },
  empty: { type: Boolean, default: false },
})

const el = ref(null)
const chart = shallowRef(null)
let observer = null

function render() {
  if (!el.value || props.empty) return
  if (!chart.value) {
    chart.value = echarts.init(el.value)
  }
  chart.value.setOption(props.option, true)
}

onMounted(() => {
  render()
  observer = new ResizeObserver(() => chart.value && chart.value.resize())
  if (el.value) observer.observe(el.value)
})

watch(() => props.option, render, { deep: true })
watch(() => props.empty, (v) => { if (!v) render() })

onBeforeUnmount(() => {
  if (observer) observer.disconnect()
  if (chart.value) {
    chart.value.dispose()
    chart.value = null
  }
})
</script>

<style scoped>
.chart-box {
  width: 100%;
}
.chart-box:deep(canvas) {
  max-width: 100%;
}
</style>
