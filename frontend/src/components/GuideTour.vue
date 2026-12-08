<template>
  <Teleport to="body">
    <div class="guide-root">
      <!-- 压暗遮罩：四块拼接挖洞，比超小半径 box-shadow 稳定（超大 spread 会被浏览器丢弃）。
           高亮区不吃点击，避免误触真实业务控件 -->
      <div v-for="(m, i) in masks" :key="'mask-' + i" class="guide-mask" :style="m"></div>

      <div v-if="rect" class="guide-spotlight" :style="spotlightStyle"></div>

      <!-- 全屏透明层：点任意空白处 = 下一步 -->
      <div class="guide-click-catcher" @click="onBackdropClick"></div>

      <!-- 手指：位于目标外侧，指尖朝向目标 -->
      <div v-if="rect" class="guide-finger" :style="fingerStyle">
        <span class="guide-finger__inner" v-html="FINGER_SVG"></span>
      </div>

      <!-- 气泡 -->
      <div
        v-if="rect"
        ref="bubbleRef"
        class="guide-bubble"
        :class="{ 'guide-bubble--hidden': !bubbleReady }"
        :style="bubbleStyle"
        role="dialog"
        aria-modal="true"
        :aria-label="step ? step.title : '操作指引'"
      >
        <div class="guide-bubble__head">
          <span class="guide-bubble__flow">{{ flow.title }}</span>
          <span class="guide-bubble__progress">{{ index + 1 }} / {{ seq.length }}</span>
        </div>
        <p class="guide-bubble__title">{{ step && step.title }}</p>
        <p class="guide-bubble__desc">{{ step && step.desc }}</p>
        <div class="guide-bubble__foot">
          <el-button link size="small" class="guide-skip" @click="onSkip">跳过</el-button>
          <span class="guide-bubble__spacer"></span>
          <el-button v-if="index > 0" size="small" @click="prev">上一步</el-button>
          <el-button type="primary" size="small" @click="next">
            {{ isLast ? '完成' : '下一步' }}
          </el-button>
        </div>
      </div>

      <!-- 跨页等待：目标还没渲染出来时的轻提示（无遮罩，不阻断操作） -->
      <div v-if="!rect" class="guide-waiting">正在切换到对应页面…</div>
    </div>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { playableSteps } from '@/guide/flows'
import { FINGER_SVG } from '@/guide/icons'

const props = defineProps({
  flow: { type: Object, required: true },
  startIndex: { type: Number, default: 0 },
})
const emit = defineEmits(['finish', 'exit', 'active'])

const appStore = useAppStore()
const router = useRouter()
const route = useRoute()

const hasPermission = (code) => appStore.hasPermission(code)
const index = ref(0)
const seq = computed(() => playableSteps(props.flow, hasPermission))
const step = computed(() => seq.value[index.value] || null)
const isLast = computed(() => index.value >= seq.value.length - 1)

const rect = ref(null)
const bubbleReady = ref(false)
const bubblePos = ref({ left: 0, top: 0 })
const fingerPos = ref({ left: 0, top: 0, rotate: 0 })
const bubbleRef = ref(null)

const GAP = 44 // 气泡与目标之间的间距，需要容下 32px 的手指
const FINGER = 32
const EDGE = 4

const masks = computed(() => {
  const r = rect.value
  if (!r) return []
  const vw = window.innerWidth
  const vh = window.innerHeight
  const x1 = Math.max(0, r.left - 4)
  const y1 = Math.max(0, r.top - 4)
  const x2 = Math.min(vw, r.left + r.width + 4)
  const y2 = Math.min(vh, r.top + r.height + 4)
  const midH = Math.max(0, y2 - y1)
  return [
    { left: '0px', top: '0px', width: '100%', height: `${y1}px` },
    { left: '0px', top: `${y2}px`, width: '100%', height: `${Math.max(0, vh - y2)}px` },
    { left: '0px', top: `${y1}px`, width: `${x1}px`, height: `${midH}px` },
    { left: `${x2}px`, top: `${y1}px`, width: `${Math.max(0, vw - x2)}px`, height: `${midH}px` },
  ]
})

const spotlightStyle = computed(() =>
  rect.value
    ? {
        left: `${rect.value.left - 4}px`,
        top: `${rect.value.top - 4}px`,
        width: `${rect.value.width + 8}px`,
        height: `${rect.value.height + 8}px`,
      }
    : {}
)

const bubbleStyle = computed(() => ({
  left: `${bubblePos.value.left}px`,
  top: `${bubblePos.value.top}px`,
}))

const fingerStyle = computed(() => ({
  left: `${fingerPos.value.left}px`,
  top: `${fingerPos.value.top}px`,
  transform: `rotate(${fingerPos.value.rotate}deg)`,
}))

let alive = true
let pollTimer = null
let rafId = 0
let selfNavigate = false
let stopAfterEach = null

const clamp = (v, min, max) => Math.min(Math.max(v, min), max)
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

function waitForTarget(target, timeout = 2500) {
  return new Promise((resolve) => {
    const started = Date.now()
    const tick = () => {
      if (!alive) return resolve(null)
      const el = document.querySelector(`[data-tour="${target}"]`)
      if (el) return resolve(el)
      if (Date.now() - started >= timeout) return resolve(null)
      pollTimer = setTimeout(tick, 50)
    }
    tick()
  })
}

async function showStep(i) {
  if (!alive) return
  if (i < 0 || i >= seq.value.length) {
    emit('finish')
    return
  }
  index.value = i
  rect.value = null
  bubbleReady.value = false
  const target = seq.value[i]

  if (route.path !== target.route) {
    selfNavigate = true
    try {
      await router.push(target.route)
    } catch {
      /* 被守卫拦下（如无权限）时按目标缺失处理 */
    } finally {
      selfNavigate = false
    }
  }

  const el = await waitForTarget(target.target)
  if (!alive) return
  if (!el) {
    // 锚点缺失或页面未渲染：跳过该步，不中断整个会话
    if (i < seq.value.length - 1) await showStep(i + 1)
    else emit('finish')
    return
  }

  el.scrollIntoView({ block: 'center', behavior: 'auto' })
  await nextTick()
  await sleep(30) // 等一帧布局稳定
  if (!alive) return
  const r = el.getBoundingClientRect()
  rect.value = { top: r.top, left: r.left, width: r.width, height: r.height }
  await nextTick()
  layout()
  bubbleReady.value = true
}

function layout() {
  const r = rect.value
  const bubble = bubbleRef.value
  if (!r || !bubble) return

  const bw = bubble.offsetWidth || 320
  const bh = bubble.offsetHeight || 160
  const vw = window.innerWidth
  const vh = window.innerHeight
  const space = {
    top: r.top,
    bottom: vh - r.top - r.height,
    left: r.left,
    right: vw - r.left - r.width,
  }
  const needV = bh + GAP
  const needH = bw + GAP
  const opposite = { top: 'bottom', bottom: 'top', left: 'right', right: 'left' }
  const fits = (p) =>
    p === 'top' || p === 'bottom' ? space[p] >= needV : space[p] >= needH

  let p = (step.value && step.value.placement) || 'bottom'
  if (!fits(p)) {
    if (fits(opposite[p])) p = opposite[p]
    else if (p === 'top' || p === 'bottom') p = space.bottom >= space.top ? 'bottom' : 'top'
    else p = space.right >= space.left ? 'right' : 'left'
  }

  const cx = r.left + r.width / 2
  const cy = r.top + r.height / 2
  let left
  let top
  if (p === 'bottom') {
    left = cx - bw / 2
    top = r.top + r.height + GAP
  } else if (p === 'top') {
    left = cx - bw / 2
    top = r.top - GAP - bh
  } else if (p === 'right') {
    left = r.left + r.width + GAP
    top = cy - bh / 2
  } else {
    left = r.left - GAP - bw
    top = cy - bh / 2
  }
  // 两侧都不够时保底：clamp 到视口内，宁可遮住目标也不出界
  bubblePos.value = {
    left: clamp(left, 12, Math.max(12, vw - bw - 12)),
    top: clamp(top, 12, Math.max(12, vh - bh - 12)),
  }

  // 手指贴目标外侧边缘，指尖朝向目标
  let fx
  let fy
  let rotate
  if (p === 'bottom') {
    fx = cx - FINGER / 2
    fy = r.top + r.height + EDGE
    rotate = 0
  } else if (p === 'top') {
    fx = cx - FINGER / 2
    fy = r.top - FINGER - EDGE
    rotate = 180
  } else if (p === 'right') {
    fx = r.left + r.width + EDGE
    fy = cy - FINGER / 2
    rotate = -90
  } else {
    fx = r.left - FINGER - EDGE
    fy = cy - FINGER / 2
    rotate = 90
  }
  fingerPos.value = { left: fx, top: fy, rotate }
}

function onViewportChange() {
  if (rafId) return
  rafId = requestAnimationFrame(() => {
    rafId = 0
    if (!rect.value || !step.value) return
    const el = document.querySelector(`[data-tour="${step.value.target}"]`)
    if (!el) return
    const r = el.getBoundingClientRect()
    rect.value = { top: r.top, left: r.left, width: r.width, height: r.height }
    layout()
  })
}

function onRouteChange(to) {
  if (selfNavigate) return
  if (!step.value) return
  if (to.path !== step.value.route) emit('exit')
}

function onKeydown(e) {
  if (e.key === 'Escape') {
    e.preventDefault()
    emit('exit')
  } else if (e.key === 'ArrowRight') {
    e.preventDefault()
    next()
  } else if (e.key === 'ArrowLeft') {
    e.preventDefault()
    prev()
  }
}

function next() {
  if (isLast.value) emit('finish')
  else showStep(index.value + 1)
}

function prev() {
  if (index.value > 0) showStep(index.value - 1)
}

function onBackdropClick() {
  next()
}

// 「跳过」按已读处理：用户明确不想再被自动打断
function onSkip() {
  emit('finish')
}

onMounted(() => {
  emit('active', true)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
  window.addEventListener('keydown', onKeydown)
  stopAfterEach = router.afterEach(onRouteChange)
  const start = clamp(props.startIndex, 0, Math.max(seq.value.length - 1, 0))
  showStep(start)
})

onBeforeUnmount(() => {
  alive = false
  if (pollTimer) clearTimeout(pollTimer)
  if (rafId) cancelAnimationFrame(rafId)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
  window.removeEventListener('keydown', onKeydown)
  if (stopAfterEach) stopAfterEach()
  emit('active', false)
})
</script>

<style scoped>
.guide-root {
  position: fixed;
  inset: 0;
  z-index: 3000;
  pointer-events: none;
}

.guide-mask {
  position: fixed;
  z-index: 3000;
  background: rgba(0, 0, 0, 0.45);
  pointer-events: none;
}

.guide-spotlight {
  position: fixed;
  z-index: 3000;
  border-radius: 8px;
  border: 2px solid rgba(64, 158, 255, 0.95);
  pointer-events: none;
  transition:
    left 0.16s ease,
    top 0.16s ease,
    width 0.16s ease,
    height 0.16s ease;
}

.guide-click-catcher {
  position: fixed;
  inset: 0;
  z-index: 3001;
  background: transparent;
  cursor: pointer;
  pointer-events: auto;
}

.guide-finger {
  position: fixed;
  z-index: 3002;
  width: 32px;
  height: 32px;
  color: #fa8c16;
  pointer-events: none;
  filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.35));
}

.guide-finger__inner {
  display: block;
  width: 100%;
  height: 100%;
  animation: guide-bob 1.4s ease-in-out infinite;
}

@keyframes guide-bob {
  0%,
  100% {
    transform: translateY(0);
  }
  50% {
    transform: translateY(-6px);
  }
}

.guide-bubble {
  position: fixed;
  z-index: 3003;
  width: 320px;
  max-width: calc(100vw - 24px);
  box-sizing: border-box;
  padding: 14px 16px 12px;
  background: #fff;
  border-radius: 12px;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.18);
  pointer-events: auto;
}

.guide-bubble--hidden {
  visibility: hidden;
}

.guide-bubble__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.guide-bubble__flow {
  font-size: 12px;
  color: #909399;
}

.guide-bubble__progress {
  font-size: 12px;
  color: #909399;
  font-variant-numeric: tabular-nums;
}

.guide-bubble__title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 600;
  color: #1f2d3d;
}

.guide-bubble__desc {
  margin: 0 0 12px;
  font-size: 13px;
  line-height: 1.6;
  color: #5c6670;
}

.guide-bubble__foot {
  display: flex;
  align-items: center;
  gap: 8px;
}

.guide-bubble__spacer {
  flex: 1;
}

.guide-skip {
  color: #909399;
}

.guide-waiting {
  position: fixed;
  left: 50%;
  bottom: 48px;
  transform: translateX(-50%);
  z-index: 3002;
  padding: 8px 16px;
  border-radius: 16px;
  background: rgba(0, 0, 0, 0.65);
  color: #fff;
  font-size: 13px;
}
</style>
