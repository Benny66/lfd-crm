<template>
  <el-container class="layout-container">
    <!-- 侧边栏 -->
    <el-aside :width="isCollapse ? '64px' : '200px'" class="aside">
      <div class="logo">
        <!-- 深色底（#001529）上深藏青字标会「隐身」，故品牌图统一放在白色圆角 chip 上；
             展开态用横向字标，折叠态（64px）字标不可辨认，改用方形标志 -->
        <span class="logo-chip" :class="{ 'logo-chip--collapsed': isCollapse }">
          <img
            v-if="isCollapse && appStore.logoMarkAvailable"
            :src="appStore.logoMark"
            class="logo-mark"
            alt="logo"
            @error="appStore.markLogoFailed()"
          />
          <img
            v-else-if="appStore.logoAvailable"
            :src="appStore.logo"
            class="logo-img"
            alt="logo"
            @error="appStore.markLogoFailed()"
          />
          <span v-else class="logo-fallback">
            {{ isCollapse ? (systemName || 'B').charAt(0) : systemName }}
          </span>
        </span>
      </div>
      <el-menu
        :default-active="$route.path"
        :collapse="isCollapse"
        router
        background-color="#001529"
        text-color="#a6adb4"
        active-text-color="#ffffff"
        class="menu"
      >
        <template v-for="group in menus" :key="group.path">
          <!-- meta.flat 的分组是「一级入口」：只有一个页面、点开一层反而啰嗦，
               直接渲染成顶层菜单项（目前仅仪表盘使用，见 dashboard-landing）。 -->
          <el-menu-item v-if="group.flat && group.children.length === 1" :index="group.children[0].path">
            <el-icon><component :is="group.children[0].icon" /></el-icon>
            <template #title>{{ group.children[0].title }}</template>
          </el-menu-item>
          <el-sub-menu v-else :index="group.path">
            <template #title>
              <el-icon><component :is="group.icon" /></el-icon>
              <span>{{ group.title }}</span>
            </template>
            <el-menu-item
              v-for="item in group.children"
              :key="item.path"
              :index="item.path"
            >
              <el-icon><component :is="item.icon" /></el-icon>
              <template #title>{{ item.title }}</template>
            </el-menu-item>
          </el-sub-menu>
        </template>
      </el-menu>
      <!-- 零可见菜单时的空态兜底，避免侧边栏一片空白（见 design D9） -->
      <el-empty
        v-if="menus.length === 0"
        :image-size="60"
        description="暂无可见菜单"
        class="menu-empty"
      />
    </el-aside>

    <el-container>
      <!-- 演示环境横幅（demo-environment spec）：数据随时可能重置，必须让人一眼看到 -->
      <div v-if="appStore.demoMode" class="demo-banner">
        {{ appStore.demoNotice || '演示环境 · 数据仅用于功能演示' }}
      </div>
      <!-- 顶栏 -->
      <el-header class="header">
        <div class="header-left">
          <el-icon class="collapse-btn" @click="isCollapse = !isCollapse">
            <Fold v-if="!isCollapse" />
            <Expand v-else />
          </el-icon>
          <span class="page-title">{{ $route.meta.title || '' }}</span>
        </div>
        <div class="header-right">
          <el-dropdown @command="handleCommand">
            <span class="user-info">
              <el-avatar :size="28" style="margin-right: 8px">
                {{ (userInfo?.real_name || userInfo?.username || 'U').charAt(0) }}
              </el-avatar>
              {{ userInfo?.real_name || userInfo?.username }}
              <el-icon><ArrowDown /></el-icon>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="password" :disabled="demoAdminLocked">
                  {{ demoAdminLocked ? '修改密码（演示环境已锁定）' : '修改密码' }}
                </el-dropdown-item>
                <el-dropdown-item divided command="logout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <!-- 内容区 -->
      <el-main class="main">
        <router-view />
        <PageGuideButton />
        <AppFooter />
      </el-main>
    </el-container>

    <!-- 修改密码弹窗 -->
    <el-dialog v-model="passwordDialog" title="修改密码" width="420px">
      <el-form :model="passwordForm" label-width="80px">
        <el-form-item label="原密码">
          <el-input v-model="passwordForm.old_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="新密码">
          <el-input v-model="passwordForm.new_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="确认密码">
          <el-input v-model="passwordForm.confirm_password" type="password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordDialog = false">取消</el-button>
        <el-button type="primary" @click="handleChangePassword">确定</el-button>
      </template>
    </el-dialog>
  </el-container>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import { changePassword } from '@/api'
import AppFooter from '@/components/AppFooter.vue'
import PageGuideButton from '@/components/PageGuideButton.vue'

const router = useRouter()
const appStore = useAppStore()

const isCollapse = ref(false)
const userInfo = computed(() => appStore.userInfo)
const systemName = computed(() => appStore.systemName || 'LFD CRM')

// 菜单从路由声明派生（单一数据源），按两级分组渲染（见 menu-grouping design D1/D3）。
// 派生顺序：先按 meta.permission 过滤每组叶子（缺省可见、isAdmin 直通），再丢弃叶子数为 0
// 的分组——空分组不留空壳标题。新增业务模块只需在 router/index.js 注册分组+叶子路由。
const menus = computed(() => {
  const root = router.options.routes.find((r) => r.path === '/')
  const groups = (root && root.children) || []
  const result = []
  for (const group of groups) {
    // 只渲染分组（有 children 的节点）；裸叶子由 ESLint 规则禁止挂顶层
    if (!Array.isArray(group.children) || group.children.length === 0) continue
    const leaves = group.children
      .filter((item) => {
        // meta.hidden：下钻页（如成员详情）只走路由不进菜单
        if (item.meta && item.meta.hidden) return false
        const code = item.meta && item.meta.permission
        return !code || appStore.hasPermission(code)
      })
      .map((item) => ({
        // 子 path 以 / 开头时视为绝对路径（分组容器只作菜单归类，不参与拼接，
        // 见 barber-menu-regroup：重构分组不得改变既有 URL）；
        // 相对 path 仍按「父 path + 子 path」拼出完整 URL（如 system + user = /system/user）
        path: (item.path || '').startsWith('/')
          ? item.path
          : '/' + [group.path, item.path || ''].filter(Boolean).join('/'),
        title: item.meta && item.meta.title,
        icon: item.meta && item.meta.icon,
      }))
    if (leaves.length === 0) continue // 空分组整组丢弃
    result.push({
      path: '/' + (group.path || '').replace(/^\//, ''),
      title: group.meta && group.meta.title,
      icon: group.meta && group.meta.icon,
      flat: !!(group.meta && group.meta.flat),
      children: leaves,
    })
  }
  return result
})

const passwordDialog = ref(false)
// 演示环境下内置超管的改密入口置灰：后端也会拦，但让用户点了才知道是坏体验
const demoAdminLocked = computed(() => appStore.demoMode && appStore.isAdmin)
const passwordForm = ref({
  old_password: '',
  new_password: '',
  confirm_password: '',
})

function handleCommand(command) {
  if (command === 'logout') {
    handleLogout()
  } else if (command === 'password') {
    passwordDialog.value = true
    passwordForm.value = { old_password: '', new_password: '', confirm_password: '' }
  }
}

function handleLogout() {
  appStore.logout()
  router.push('/login')
}

async function handleChangePassword() {
  if (!passwordForm.value.old_password || !passwordForm.value.new_password) {
    ElMessage.warning('请填写完整信息')
    return
  }
  if (passwordForm.value.new_password !== passwordForm.value.confirm_password) {
    ElMessage.warning('两次输入的新密码不一致')
    return
  }
  const res = await changePassword({
    old_password: passwordForm.value.old_password,
    new_password: passwordForm.value.new_password,
  })
  if (res.code === 200) {
    ElMessage.success('密码修改成功，请重新登录')
    passwordDialog.value = false
    handleLogout()
  }
}

onMounted(() => {
  appStore.fetchSystemInfo()
})
</script>

<style scoped>
.layout-container {
  height: 100%;
}
.aside {
  background-color: #001529;
  transition: width 0.3s;
  /* 纵向「固定 Logo 区 + 可滚动菜单区」：不再用 overflow: hidden 裁掉溢出的菜单 */
  display: flex;
  flex-direction: column;
}
.logo {
  /* 不参与伸缩，保持顶栏 60px 对齐 */
  flex: 0 0 60px;
  height: 60px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 12px;
  color: #fff;
  font-size: 18px;
  font-weight: bold;
  white-space: nowrap;
  /* 折叠动画期间由 Logo 自己收敛横向溢出，避免溢出到右侧内容区 */
  overflow: hidden;
}
/* 白色圆角底：为深藏青/红色的字标在 #001529 深底上提供对比底，避免「隐身」 */
.logo-chip {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 4px 10px;
  border-radius: 8px;
  background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
  max-width: 100%;
  /* 折叠动画期间横向收敛，避免 chip 被压变形 */
  min-width: 0;
}
/* 折叠态：只放方形标志，内边距收窄成正方形 chip */
.logo-chip--collapsed {
  padding: 4px;
}
.logo-img {
  height: 30px;
  width: auto;
  max-width: 100%;
  object-fit: contain;
  display: block;
}
.logo-mark {
  width: 28px;
  height: 28px;
  object-fit: contain;
  display: block;
}
.logo-fallback {
  color: #1d2e48;
  font-size: 15px;
  font-weight: 700;
  line-height: 1.2;
}
.menu {
  border-right: none;
  /* 菜单区独占剩余高度并成为唯一纵向滚动容器。
     min-height: 0 是 flex 子项能真正收缩、从而触发内部滚动的关键（缺省 min-height: auto 会让菜单按内容撑破 aside）。 */
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  /* 细滚动条：宽 6px、滑块半透明浅色、轨道透明，适配 #001529 深色底 */
  scrollbar-width: thin;
  scrollbar-color: rgba(255, 255, 255, 0.25) transparent;
}
.menu::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}
.menu::-webkit-scrollbar-track {
  background-color: transparent;
}
.menu::-webkit-scrollbar-thumb {
  background-color: rgba(255, 255, 255, 0.25);
  border-radius: 3px;
}
.menu::-webkit-scrollbar-thumb:hover {
  background-color: rgba(255, 255, 255, 0.4);
}
/* 折叠态无需滚动槽补偿：折叠时菜单只剩单行图标项（子菜单为 teleport 弹层，不占菜单区高度），
   正常视口下不溢出即无滚动条；且 aside 的 64px/200px 宽度由 :width 绑定决定、滚动条在 aside 内部，
   故滚动条出现/消失不会引起侧边栏外框宽度抖动。 */
.menu-empty {
  padding: 24px 0;
}
/* 演示环境横幅：细条、warning 色，不挤压内容区高度 */
.demo-banner {
  flex: 0 0 auto;
  height: 28px;
  line-height: 28px;
  padding: 0 16px;
  font-size: 12px;
  color: #8a5a00;
  background-color: #fdf6e3;
  border-bottom: 1px solid #f3e1b0;
}
.header {
  background-color: #fff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  box-shadow: 0 1px 4px rgba(0, 21, 41, 0.08);
  padding: 0 16px;
}
.header-left {
  display: flex;
  align-items: center;
}
.collapse-btn {
  font-size: 20px;
  cursor: pointer;
  margin-right: 16px;
}
.page-title {
  font-size: 16px;
  font-weight: 500;
}
.user-info {
  display: flex;
  align-items: center;
  cursor: pointer;
  outline: none;
}
.main {
  background-color: #f5f7fa;
  padding: 16px;
  overflow: auto;
}
</style>
