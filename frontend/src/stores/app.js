import { defineStore } from 'pinia'
import { getSystemInfo } from '@/api'
import {
  DEFAULT_PRIMARY,
  applyThemeVars,
  clearThemeVars,
  deriveThemeVars,
  extractDominantColor,
} from '@/utils/colorExtract'

// BRAND_CACHE_VERSION 缓存结构版本。deriveThemeVars 的输出结构或算法变化时 +1，
// 让老缓存整体失效——design D5 只覆盖了「换 logo 自动失效」，管不到基座升级后
// 旧缓存把旧算法算出的色值钉死在本地。
const BRAND_CACHE_VERSION = 'v2'

// brandCacheKey 把 logo URL 编进缓存 key：换 logo 文件名即自动失效重算（design D5）。
function brandCacheKey(logoUrl) {
  return `brand_theme_${BRAND_CACHE_VERSION}_${logoUrl}`
}

// readBrandCache / writeBrandCache：无痕模式下 localStorage 读写会直接抛错，
// 故统一 try-catch 静默降级——缓存不可用只影响「少算一次」，不影响主题注入。
function readBrandCache(key) {
  try {
    const raw = localStorage.getItem(key)
    return raw ? JSON.parse(raw) : null
  } catch (e) {
    return null
  }
}

function writeBrandCache(key, vars) {
  try {
    localStorage.setItem(key, JSON.stringify(vars))
  } catch (e) {
    // 配额满或存储被禁用：放弃缓存，下次重新提取
  }
}

export const useAppStore = defineStore('app', {
  state: () => ({
    userInfo: JSON.parse(localStorage.getItem('userInfo') || 'null'),
    permissions: JSON.parse(localStorage.getItem('permissions') || '[]'),
    systemName: localStorage.getItem('systemName') || '',
    subtitle: localStorage.getItem('subtitle') || '',
    logo: localStorage.getItem('logo') || '',
    // 方形标志（折叠态侧边栏、小尺寸方形槽位用）；为空时回退 logo
    logoMark: localStorage.getItem('logoMark') || '',
    footer: localStorage.getItem('footer') || '',
    loginBg: localStorage.getItem('loginBg') || '',
    loginBgMobile: localStorage.getItem('loginBgMobile') || '',
    // 演示环境标识（demo-environment spec）：由 /api/system/info 下发。
    // 缓存到 localStorage 只为首屏横幅不闪；fetchSystemInfo 每次启动都会刷新真值。
    demoMode: localStorage.getItem('demoMode') === '1',
    demoNotice: localStorage.getItem('demoNotice') || '',
    // logo 加载失败标记（如 config 配了但 backend/static 下文件不存在）。
    // 刻意不持久化：补上文件后刷新即可恢复，无需清缓存。
    logoFailed: false,
  }),
  getters: {
    isLoggedIn: (state) => !!state.userInfo && !!localStorage.getItem('token'),
    isAdmin: (state) => !!state.userInfo?.is_admin,
    // 所有 logo 展示点共用同一个判断，避免每个组件各存一份失败状态
    logoAvailable: (state) => !!state.logo && !state.logoFailed,
    // 方形标志可用性：未配置时回退到横向 logo（后端也会做同样回退，这里兜 localStorage 老缓存）
    logoMarkAvailable: (state) => !!(state.logoMark || state.logo) && !state.logoFailed,
  },
  actions: {
    setUserInfo(userInfo) {
      this.userInfo = userInfo
      localStorage.setItem('userInfo', JSON.stringify(userInfo))
    },
    setPermissions(permissions) {
      this.permissions = permissions
      localStorage.setItem('permissions', JSON.stringify(permissions))
    },
    setSystemName(name) {
      this.systemName = name
      localStorage.setItem('systemName', name)
    },
    setSubtitle(subtitle) {
      this.subtitle = subtitle
      localStorage.setItem('subtitle', subtitle)
    },
    setLogo(logo) {
      this.logo = logo
      localStorage.setItem('logo', logo)
    },
    setLogoMark(logoMark) {
      this.logoMark = logoMark
      localStorage.setItem('logoMark', logoMark)
    },
    setFooter(footer) {
      this.footer = footer
      localStorage.setItem('footer', footer)
    },
    setLoginBg(loginBg) {
      this.loginBg = loginBg
      localStorage.setItem('loginBg', loginBg)
    },
    setLoginBgMobile(loginBgMobile) {
      this.loginBgMobile = loginBgMobile
      localStorage.setItem('loginBgMobile', loginBgMobile)
    },
    // 演示环境开关：写 localStorage 是为了刷新时横幅不闪，真值仍以接口为准
    setDemoMode(demoMode) {
      this.demoMode = !!demoMode
      localStorage.setItem('demoMode', demoMode ? '1' : '0')
    },
    setDemoNotice(demoNotice) {
      this.demoNotice = demoNotice || ''
      localStorage.setItem('demoNotice', this.demoNotice)
    },
    // 任一展示点加载失败即标记，其余展示点随之回退到文字，不再产生破图
    markLogoFailed() {
      this.logoFailed = true
    },
    hasPermission(code) {
      if (this.isAdmin) return true
      return this.permissions.includes(code)
    },
    // applyBrandTheme 注入全站主题变量（brand-color-single-source）。
    //
    // 取值优先级：后端下发的 primary_color → 本地从 logo 提取（兜底老后端）→ 默认主色。
    // 后端值优先不是为了省事：PC 与 H5 必须同色，两边各自采样迟早会差一点。
    async applyBrandTheme(logoUrl, primaryColor, dangerColor) {
      // 整条链路兜底：本 action 被 fetchSystemInfo 以「即发即忘」方式调用（不 await，
      // 免得图片加载拖慢品牌信息渲染），故必须自己吞掉所有异常——否则会产生
      // unhandled rejection，且主题变量停在半注入状态。
      try {
        // 危险色单独注入：Element 的 danger 不在 deriveThemeVars 的主色派生里，
        // 且它固定不随 logo 变化（退出/删除/退款必须一直是红）
        const danger = String(dangerColor || '').trim()
        if (/^#[0-9a-fA-F]{6}$/.test(danger)) {
          applyThemeVars({ '--el-color-danger': danger })
        }

        // 后端已算好：直接用，跳过本地 Canvas 采样与缓存
        const injected = String(primaryColor || '').trim()
        if (/^#[0-9a-fA-F]{6}$/.test(injected)) {
          applyThemeVars(deriveThemeVars(injected))
          return
        }

        // 老后端（无 primary_color）：退回本地提取
        if (!logoUrl) {
          applyThemeVars(deriveThemeVars(DEFAULT_PRIMARY))
          return
        }

        // 命中缓存：直接注入，不重复做 Canvas 提取
        const cacheKey = brandCacheKey(logoUrl)
        const cached = readBrandCache(cacheKey)
        if (cached) {
          applyThemeVars(cached)
          return
        }

        const primary = await extractDominantColor(logoUrl)
        // 提取失败（纯灰 / 全透明 / 加载失败）落到默认主色：变量空着会让组件用内置蓝
        const vars = deriveThemeVars(primary || DEFAULT_PRIMARY)
        applyThemeVars(vars)
        writeBrandCache(cacheKey, vars)
      } catch (e) {
        // 兜底也失败时不静默留白：至少把默认主色注入上
        try {
          applyThemeVars(deriveThemeVars(DEFAULT_PRIMARY))
        } catch (_) {
          clearThemeVars()
        }
      }
    },
    async fetchSystemInfo() {
      try {
        const res = await getSystemInfo()
        if (res.code === 200 && res.data) {
          const { name, subtitle, logo, logo_mark, favicon, footer, login_bg, login_bg_mobile, demo_mode, demo_notice, primary_color, danger_color } = res.data
          this.setSystemName(name || 'LFD CRM')
          this.setSubtitle(subtitle || '')
          this.setLogo(logo || '')
          this.setLogoMark(logo_mark || '')
          this.setFooter(footer || '')
          this.setLoginBg(login_bg || '')
          this.setLoginBgMobile(login_bg_mobile || '')
          this.setDemoMode(!!demo_mode)
          this.setDemoNotice(demo_notice || '')
          // 品牌色派生必须在拿到 logo 之后：无 logo / 提取失败都回退默认蓝色
          this.applyBrandTheme(logo || '', primary_color, danger_color)
          // 运行时动态设置浏览器标签图标（favicon 跟随 config，而非编译期写死）
          if (favicon) {
            let link = document.querySelector('link[rel="icon"]')
            if (!link) {
              link = document.createElement('link')
              link.rel = 'icon'
              document.head.appendChild(link)
            }
            link.href = favicon
          }
        }
      } catch (e) {
        // 静默失败，使用默认值
      }
    },
    logout() {
      this.userInfo = null
      this.permissions = []
      localStorage.removeItem('token')
      localStorage.removeItem('userInfo')
      localStorage.removeItem('permissions')
    },
  },
})
