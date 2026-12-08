<template>
  <div v-if="showButton" class="page-guide" :class="{ 'page-guide--busy': active }">
    <el-tooltip content="本页指引" placement="left" :show-after="300">
      <button
        type="button"
        class="page-guide__btn"
        :disabled="active"
        aria-label="本页指引"
        @click="startCurrentPage"
      >
        <span class="page-guide__icon" v-html="FINGER_SVG"></span>
      </button>
    </el-tooltip>
  </div>

  <GuideTour
    v-if="tourFlow"
    :flow="tourFlow"
    :start-index="startIndex"
    @finish="onFinish"
    @exit="onExit"
    @active="onActive"
  />
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { GUIDE_FLOWS, flowAllowed, playableSteps } from '@/guide/flows'
import { resolveUserId, isDone, markDone, hasAutoStartedThisLoad, markAutoStartedThisLoad } from '@/guide/storage'
import { FINGER_SVG } from '@/guide/icons'
import GuideTour from '@/components/GuideTour.vue'

const appStore = useAppStore()
const route = useRoute()

const hasPermission = (code) => appStore.hasPermission(code)

const tourFlow = ref(null)
const startIndex = ref(0)
const active = ref(false)

// 当前页所属流程：按声明顺序取第一条「有权限且步骤里含当前路径」的流程。
// 找不到就不渲染按钮——系统管理等页面右下角保持干净。
const currentFlow = computed(() => {
  for (const flow of GUIDE_FLOWS) {
    if (!flowAllowed(flow, hasPermission)) continue
    const steps = playableSteps(flow, hasPermission)
    if (steps.some((s) => s.route === route.path)) return flow
  }
  return null
})

const showButton = computed(() => !!currentFlow.value)

function computeStartIndex(flow, path) {
  const steps = playableSteps(flow, hasPermission)
  const i = steps.findIndex((s) => s.route === path)
  return i < 0 ? 0 : i
}

function startCurrentPage() {
  if (!currentFlow.value || active.value) return
  startIndex.value = computeStartIndex(currentFlow.value, route.path)
  tourFlow.value = currentFlow.value
}

function onFinish() {
  if (tourFlow.value) {
    const uid = resolveUserId(appStore.userInfo)
    if (uid) markDone(uid)
    ElMessage.success('引导已完成，可在右下角「本页指引」随时重看')
  }
  tourFlow.value = null
}

function onExit() {
  tourFlow.value = null
}

function onActive(value) {
  active.value = !!value
}

let autoTimer = null

onMounted(() => {
  autoTimer = setTimeout(() => {
    autoTimer = null
    if (tourFlow.value) return
    const uid = resolveUserId(appStore.userInfo)
    if (!uid) return
    if (isDone(uid)) return
    if (hasAutoStartedThisLoad()) return
    // 取声明顺序中第一条「未显式关闭自动启动且当前账号有权限」的流程。
    // 不能只筛 auto === true：无权订单页的账号（如只看报表）会被永久跳过自动引导。
    const flow = GUIDE_FLOWS.find((f) => f.auto !== false && flowAllowed(f, hasPermission))
    if (!flow) return
    markAutoStartedThisLoad()
    startIndex.value = 0
    tourFlow.value = flow
  }, 400)
})

onBeforeUnmount(() => {
  if (autoTimer) clearTimeout(autoTimer)
})
</script>

<style scoped>
.page-guide {
  position: fixed;
  right: 24px;
  bottom: 88px;
  z-index: 900;
}

.page-guide__btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  padding: 0;
  border: 1px solid #dcdfe6;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.12);
  cursor: pointer;
  opacity: 0.65;
  transition:
    opacity 0.18s ease,
    transform 0.18s ease,
    box-shadow 0.18s ease;
}

.page-guide__btn:hover,
.page-guide__btn:focus-visible {
  opacity: 1;
  transform: translateY(-2px);
  box-shadow: 0 6px 16px rgba(0, 0, 0, 0.18);
}

.page-guide__btn:disabled {
  cursor: not-allowed;
  opacity: 0.3;
}

.page-guide__icon {
  display: block;
  width: 22px;
  height: 22px;
  color: #409eff;
}
</style>
