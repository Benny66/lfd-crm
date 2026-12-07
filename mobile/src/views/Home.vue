<template>
  <div class="home-page">
    <van-nav-bar :title="systemName">
      <template #left>
        <!-- 28px 方形槽位放横向字标会缩成一条，改用方形标志 -->
        <van-image
          v-if="appStore.logoMarkAvailable"
          :src="appStore.logoMark || appStore.logo"
          width="28"
          height="28"
          fit="contain"
        />
      </template>
    </van-nav-bar>

    <div class="welcome">
      <!-- 60px 小尺寸槽位同理用方形标志；用圆角方形而非正圆，避免圆形裁掉剪刀的两端 -->
      <van-image
        v-if="appStore.logoMarkAvailable"
        :radius="12"
        width="60"
        height="60"
        :src="appStore.logoMark || appStore.logo"
        @error="appStore.markLogoFailed()"
      />
      <div v-else class="avatar-fallback">
        {{ (userInfo?.real_name || userInfo?.username || 'U').charAt(0) }}
      </div>
      <div class="welcome-text">
        <div class="name">{{ userInfo?.real_name || userInfo?.username || '未登录' }}</div>
        <div class="desc">欢迎使用{{ systemName }}移动端</div>
      </div>
    </div>

    <van-cell-group inset title="理发店">
      <van-cell title="新客登记" icon="add-o" is-link to="/barber/register" />
      <van-cell title="成员查档" icon="search" is-link to="/barber/members" />
      <van-cell title="储值充值" icon="balance-o" is-link to="/barber/members?redirect=recharge" />
      <van-cell title="购买次卡" icon="coupon-o" is-link to="/barber/members?redirect=buy-card" />
      <van-cell title="余额流水" icon="orders-o" is-link to="/barber/members?redirect=balance-ledger" />
    </van-cell-group>

    <van-cell-group inset title="常用功能">
      <van-cell title="我的信息" icon="user-o" is-link to="/mine" />
      <van-cell title="关于系统" icon="info-o" :value="'v1.0.0'" />
    </van-cell-group>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
const userInfo = computed(() => appStore.userInfo)
const systemName = computed(() => appStore.systemName || 'LFD CRM')

onMounted(() => {
  appStore.fetchSystemInfo()
})
</script>

<style scoped>
.home-page {
  min-height: 100%;
}
.welcome {
  display: flex;
  align-items: center;
  padding: 24px 16px;
  background: #fff;
  margin-bottom: 16px;
}
.avatar-fallback {
  width: 60px;
  height: 60px;
  line-height: 60px;
  border-radius: 50%;
  background: #1989fa;
  color: #fff;
  font-size: 24px;
  text-align: center;
}
.welcome-text {
  margin-left: 16px;
}
.name {
  font-size: 18px;
  font-weight: bold;
}
.desc {
  color: #999;
  font-size: 13px;
  margin-top: 4px;
}
</style>
