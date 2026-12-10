import { defineStore } from 'pinia'
import { getSystemInfo } from '@/api'

// miniapp 端全局 store（与 frontend/mobile 的 stores/app.js 同构）
//
// 多端铁律（AGENTS.md §1 多端统一）：
//   - stores/ 目录（复数，由 eslint flat config 护栏）
//   - @ 别名指向 src/（vite.config.js 已配置）
//   - 后端字段 JSON tag 沿用 snake_case 透传
//
// 持久化用 uni.getStorageSync / uni.setStorageSync（小程序无 localStorage）。
// token 由 stores/app.js 统一管理（setToken 写入），utils/request.js 从 storage 读取。
// 与后端 services.DefaultPrimaryColor / services.DangerColor 同值：
// 接口拿不到时的兜底，保证按钮永远有品牌色而不是系统默认色。
const DEFAULT_PRIMARY_COLOR = '#1f6feb'
const DEFAULT_DANGER_COLOR = '#d64545'

export const useAppStore = defineStore('app', {
  state: () => ({
    systemName: uni.getStorageSync('systemName') || '',
    logo: uni.getStorageSync('logo') || '',
    // 方形标志（navbar / 小尺寸方形槽位用）；为空时回退 logo
    logoMark: uni.getStorageSync('logoMark') || '',
    token: uni.getStorageSync('token') || '',
    userInfo: uni.getStorageSync('userInfo') ? JSON.parse(uni.getStorageSync('userInfo')) : null,
    permissions: uni.getStorageSync('permissions') ? JSON.parse(uni.getStorageSync('permissions')) : [],
    // logo 加载失败标记（如 config 配了但后端 static 下文件不存在）。不持久化。
    // 演示环境标识（demo-environment spec）：与 PC/H5 同构承接，避免 system/info
    // 字段成为「后端下发、前端无人消费」的死配置（brand-config 护栏会报错）。
    // 小程序当前只有 index/login 两页且无破坏性写入口，故暂不渲染提示；
    // 后续加「我的」页时直接用 demoMode / demoNotice 即可。
    demoMode: uni.getStorageSync('demoMode') === '1',
    demoNotice: uni.getStorageSync('demoNotice') || '',
    // 品牌色（brand-color-single-source）：小程序没有 DOM，做不了 canvas 取色，
    // 只能消费后端从 logo 采样后下发的值。缓存到 storage 是为了冷启动首屏不闪默认色。
    primaryColor: uni.getStorageSync('primaryColor') || DEFAULT_PRIMARY_COLOR,
    dangerColor: uni.getStorageSync('dangerColor') || DEFAULT_DANGER_COLOR,
    logoFailed: false,
  }),
  getters: {
    isLoggedIn: (state) => !!state.token && !!state.userInfo,
    isAdmin: (state) => !!state.userInfo?.is_admin,
    // logo 展示点共用判断，失败后回退文字
    logoAvailable: (state) => !!state.logo && !state.logoFailed,
    // 方形标志可用性：未配置时回退横向 logo
    logoMarkAvailable: (state) => !!(state.logoMark || state.logo) && !state.logoFailed,
  },
  actions: {
    setToken(token) {
      this.token = token
      uni.setStorageSync('token', token)
    },
    setDemoMode(demoMode) {
      this.demoMode = !!demoMode
      uni.setStorageSync('demoMode', demoMode ? '1' : '0')
    },
    setDemoNotice(demoNotice) {
      this.demoNotice = demoNotice || ''
      uni.setStorageSync('demoNotice', this.demoNotice)
    },
    setUserInfo(userInfo) {
      this.userInfo = userInfo
      uni.setStorageSync('userInfo', JSON.stringify(userInfo))
    },
    setPermissions(permissions) {
      this.permissions = permissions
      uni.setStorageSync('permissions', JSON.stringify(permissions))
    },
    setSystemName(name) {
      this.systemName = name
      uni.setStorageSync('systemName', name)
    },
    setLogo(logo) {
      this.logo = logo
      uni.setStorageSync('logo', logo)
    },
    setLogoMark(logoMark) {
      this.logoMark = logoMark
      uni.setStorageSync('logoMark', logoMark)
    },
    setBrandColors(primaryColor, dangerColor) {
      if (primaryColor) {
        this.primaryColor = primaryColor
        uni.setStorageSync('primaryColor', primaryColor)
      }
      if (dangerColor) {
        this.dangerColor = dangerColor
        uni.setStorageSync('dangerColor', dangerColor)
      }
    },
    markLogoFailed() {
      this.logoFailed = true
    },
    async fetchSystemInfo() {
      try {
        const res = await getSystemInfo()
        if (res.code === 200 && res.data) {
          // 解构消费 GetSystemInfo 返回的全部字段（brand-config guard 强制）。
          // miniapp 实际只使用 name（→ systemName）与 logo；favicon / login_bg 等
          // 字段对 miniapp 端「忽略不报错」（小程序无浏览器标签概念）。
          // eslint-disable-next-line no-unused-vars
          const { name, subtitle, logo, logo_mark, favicon, footer, login_bg, login_bg_mobile, demo_mode, demo_notice, primary_color, danger_color } = res.data
          this.setSystemName(name || 'LFD CRM')
          this.setLogo(logo || '')
          this.setLogoMark(logo_mark || '')
          this.setDemoMode(!!demo_mode)
          this.setDemoNotice(demo_notice || '')
          // 品牌色：后端下发优先，缺失时保留 storage 里的上次值
          this.setBrandColors(primary_color, danger_color)
        }
      } catch (e) {
        // 静默失败，使用默认值
      }
    },
    logout() {
      this.token = ''
      this.userInfo = null
      this.permissions = []
      uni.removeStorageSync('token')
      uni.removeStorageSync('userInfo')
      uni.removeStorageSync('permissions')
    },
  },
})
