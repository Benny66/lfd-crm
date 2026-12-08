<template>
  <router-view />
  <!-- 底部导航只出现在 tab 根页面；二级页面靠 meta.tabRoot 自然隐藏 -->
  <TabBar v-if="showTabBar" />
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import TabBar from '@/components/TabBar.vue'

const route = useRoute()
const showTabBar = computed(() => route.meta?.tabRoot === true)
</script>
