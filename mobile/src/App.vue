<template>
  <router-view />
  <!-- 底部导航只出现在 tab 根页面；二级页面靠 meta.tabRoot 自然隐藏 -->
  <TabBar v-if="showTabBar" />
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import TabBar from '@/components/TabBar.vue'
import { useAppStore } from '@/stores/app'

const route = useRoute()
const showTabBar = computed(() => route.meta?.tabRoot === true)

// 品牌信息（名称/logo/主题色）在这里拉，而不是各页面 onMounted：
// 之前只有登录页和首页拉，从分享链接或刷新直接进 /mine、/barber/orders 时
// 主题变量从未注入，按钮回落 Vant 默认蓝红——这正是「风格割裂」的第二个来源。
const appStore = useAppStore()
onMounted(() => {
  appStore.fetchSystemInfo()
})
</script>
