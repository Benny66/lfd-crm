<template>
  <div class="mine-page">
    <van-nav-bar title="我的" left-arrow @click-left="$router.back()" />

    <div class="profile">
      <!-- 头像不再用 Vant 官方 demo 的猫图：没有头像就用姓名首字，至少是「这个店的人」 -->
      <div class="avatar">{{ avatarText }}</div>
      <div class="profile-info">
        <div class="name">{{ userInfo?.real_name || userInfo?.username || '未登录' }}</div>
        <div class="desc">{{ userInfo?.email || '' }}</div>
      </div>
    </div>

    <van-cell-group inset title="账号">
      <van-cell
        title="修改密码"
        icon="lock"
        is-link
        :value="demoAdminLocked ? '演示环境已锁定' : ''"
        @click="onPasswordCell"
      />
      <div v-if="appStore.demoMode" class="demo-tip">
        {{ appStore.demoNotice || '演示环境 · 数据仅用于功能演示' }}
      </div>
    </van-cell-group>

    <div class="logout-btn">
      <van-button round block type="danger" @click="handleLogout">退出登录</van-button>
    </div>

    <van-dialog
      v-model:show="passwordDialog"
      title="修改密码"
      show-cancel-button
      :before-close="beforePasswordClose"
      @confirm="handleChangePassword"
    >
      <div class="dialog-body">
        <van-field v-model="passwordForm.old_password" type="password" label="原密码" placeholder="请输入原密码" />
        <van-field v-model="passwordForm.new_password" type="password" label="新密码" placeholder="请输入新密码" />
      </div>
    </van-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showConfirmDialog, showToast } from 'vant'
import { useAppStore } from '@/stores/app'
import { changePassword } from '@/api'

const router = useRouter()
const appStore = useAppStore()
const userInfo = computed(() => appStore.userInfo)
// 演示环境下内置超管不可改密（后端 services.assertUserMutable 同规则拦下）
const demoAdminLocked = computed(() => appStore.demoMode && appStore.isAdmin)

// 姓名首字做头像；没有姓名时用问号，不显示别人的照片
const avatarText = computed(() =>
  (userInfo.value?.real_name || userInfo.value?.username || '?').slice(0, 1),
)

const passwordDialog = ref(false)
const passwordForm = reactive({ old_password: '', new_password: '' })

// 校验不过就不关弹窗：此前只弹一个 toast，弹窗照样关闭、输入内容全丢
// 演示环境点了不给开弹窗，直接说明原因，避免填完才被后端拒绝
function onPasswordCell() {
  if (demoAdminLocked.value) {
    showToast('演示环境已锁定内置管理员账号')
    return
  }
  passwordDialog.value = true
}

function beforePasswordClose(action) {
  if (action !== 'confirm') return true
  if (!passwordForm.old_password || !passwordForm.new_password) {
    showToast('请填写完整信息')
    return false
  }
  return true
}

async function handleChangePassword() {
  // before-close 只拦「关不关」，拦不住 confirm 事件本身，所以这里必须再校验一次，
  // 否则空表单会把空密码发给后端，用户看到的是后端的参数校验报错。
  if (!passwordForm.old_password || !passwordForm.new_password) {
    showToast('请填写完整信息')
    return
  }
  const res = await changePassword({
    old_password: passwordForm.old_password,
    new_password: passwordForm.new_password,
  })
  if (res.code === 200) {
    showToast('密码修改成功，请重新登录')
    appStore.logout()
    router.push('/login')
  }
}

// 退出是不可逆动作（尤其店员在别人手机上登录），必须二次确认
async function handleLogout() {
  try {
    await showConfirmDialog({
      title: '退出登录',
      message: '退出后需要重新输入账号密码，确定退出吗？',
    })
  } catch {
    return
  }
  appStore.logout()
  router.push('/login')
}
</script>

<style scoped>
.demo-tip {
  padding: 6px 16px;
  font-size: 12px;
  color: #8a5a00;
  background-color: #fdf6e3;
}
.mine-page {
  min-height: 100%;
  /* 底部导航是 fixed 的，tab 根页需要给它留出高度 + iOS 安全区 */
  padding-bottom: calc(72px + env(safe-area-inset-bottom));
}
.profile {
  display: flex;
  align-items: center;
  padding: 24px 16px;
  background: #fff;
  margin-bottom: 16px;
}
.avatar {
  width: 70px;
  height: 70px;
  border-radius: 50%;
  background: rgba(0, 0, 0, 0.04);
  color: var(--van-primary-color);
  font-size: 28px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
}
.profile-info {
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
.logout-btn {
  margin: 32px 16px;
}
.dialog-body {
  padding: 16px;
}
</style>
