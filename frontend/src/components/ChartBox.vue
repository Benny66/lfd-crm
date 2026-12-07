<template>
  <div class="chart-box" :style="{ height: height + 'px' }">
    <el-empty v-if="empty" :image-size="64" description="暂无数据" />
    <!-- 图表容器独立于空态节点：echarts 会直接往容器里插 canvas，
         若和 el-empty 共用同一个受 Vue 管理的节点，空态切换时会触发 insertBefore 崩溃。 -->
    <div v-show="!empty" ref="el" class="chart-inner" />
  </div>
</template>

<script setup>
/**
 * 轻量图表容器：按需引入 echarts 以减少打包体积。
 *
 * 只封装报表用到的三类图（柱/折线/饼），option 由父组件拼装。
 * 容器尺寸变化时自动 resize（侧边栏折叠、窗口缩放都会触发）。
 */
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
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
let chart = null
let observer = null

async function render() {
  if (!el.value) return
  if (props.empty) {
    if (chart) chart.clear()
    return
  }
  // 等 v-show 的 display 生效、容器拿到真实宽高后再初始化，否则 echarts 会按 0 尺寸绘制。
  await nextTick()
  if (!el.value) return
  if (!chart) chart = echarts.init(el.value)
  chart.setOption(props.option || {}, true)
  chart.resize()
}

onMounted(() => {
  render()
  observer = new ResizeObserver(() => chart && chart.resize())
  if (el.value) observer.observe(el.value)
})

watch(() => props.option, render, { deep: true })
watch(() => props.empty, render)

onBeforeUnmount(() => {
  if (observer) observer.disconnect()
  if (chart) {
    chart.dispose()
    chart = null
  }
})
</script>

<style scoped>
.chart-box {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}
.chart-inner {
  width: 100%;
  height: 100%;
}
.chart-box:deep(canvas) {
  max-width: 100%;
}
</style>
