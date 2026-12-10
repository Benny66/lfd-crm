<template>
  <!-- 表格与列表的空态：插画 + 一行说明，替掉 Element 默认的裸「暂无数据」 -->
  <div class="empty-block">
    <img class="empty-block__img" :src="src" :width="size" :height="size" :alt="description" />
    <p class="empty-block__text">{{ description }}</p>
    <slot />
  </div>
</template>

<script setup>
import { computed } from 'vue'

// 与 H5 EmptyState.vue 共用同一批素材（backend/static 托管，见 brand-visual-assets）
const IMAGES = {
  appointment: '/static/empty-appointment.png',
  member: '/static/empty-member.png',
  ledger: '/static/empty-ledger.png',
  forbidden: '/static/empty-forbidden.png',
}

const props = defineProps({
  type: { type: String, default: 'appointment' },
  description: { type: String, default: '暂无数据' },
  size: { type: Number, default: 96 },
})

const src = computed(() => IMAGES[props.type] || IMAGES.appointment)
</script>

<style scoped>
.empty-block {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 32px 16px;
  gap: 10px;
}

.empty-block__img {
  /* 线稿是深藏青单色，压低不透明度让它退到文字后面，不抢表格表头的视线 */
  opacity: 0.55;
  filter: grayscale(1);
}

.empty-block__text {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary, #909399);
}
</style>
