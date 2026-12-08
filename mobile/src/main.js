import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'

// 函数式组件（showToast / showConfirmDialog）不在模板里，unplugin-vue-components
// 的 VantResolver 不会为它们注入样式，必须显式引入，否则弹窗、toast 会失去
// 遮罩与卡片布局，直接以裸文本贴在页面上。新增函数式组件时同步补一行。
import 'vant/es/toast/style'
import 'vant/es/dialog/style'

import './assets/styles/global.css'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)
app.use(router)
app.mount('#app')
