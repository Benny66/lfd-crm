<template>
  <van-empty
    class="brand-empty"
    :image="src"
    :description="description"
    :image-size="size"
  >
    <!-- 空状态里常带一个引导按钮（如「去选择客户」），插槽原样透传 -->
    <slot />
  </van-empty>
</template>

<script setup>
import { computed } from 'vue'

// 插画由后端 /static/ 托管，与登录背景图同一套静态资源策略（brand-visual-assets）：
// 换图 = 替换 backend/static 下的文件 + 重启后端，不需要重新构建 H5。
const IMAGES = {
  // 日历 + 闹钟：与时间相关的空（空预约、空订单、暂无记录）
  appointment: '/static/empty-appointment.png',
  // 档案卡 + 放大镜：找不到人、没有可选项
  member: '/static/empty-member.png',
  // 钱包 + 账单：流水、余额、积分
  ledger: '/static/empty-ledger.png',
  // 门 + 锁：无权限、资源已不存在
  forbidden: '/static/empty-forbidden.png',
}

const props = defineProps({
  type: { type: String, default: 'appointment' },
  description: { type: String, default: '' },
  size: { type: [Number, String], default: 120 },
})

const src = computed(() => IMAGES[props.type] || IMAGES.appointment)
</script>

<style scoped>
.brand-empty :deep(.van-empty__image) {
  /* 线稿插画在大面积白底上会显轻，给一点底部留白让文案不贴图 */
  margin-bottom: 4px;
}
</style>
