import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'mdui/mdui.css'
import 'mdui'
// Font Awesome 本地化，避免依赖 CDN
import './assets/fontawesome/css/all.min.css'
import './style.css'
import App from './App.vue'
import { router } from './router'
import { useAuth } from './stores/auth'
import { setColorScheme, setTheme } from 'mdui'

// 在挂载前应用保存的主题，避免首屏闪白 / 闪紫
const savedTheme = localStorage.getItem('mc_theme')
if (savedTheme === 'dark' || savedTheme === 'light') setTheme(savedTheme)
setColorScheme(localStorage.getItem('mc_color') || '#2f6fed')

const app = createApp(App)
app.use(createPinia())

// 兜底：任何未捕获异常都贴到屏幕底部，避免"页面一片空白且无从排查"
function showFatal(msg: string) {
  if (import.meta.env.PROD && !msg) return
  let box = document.getElementById('mc-fatal')
  if (!box) {
    box = document.createElement('pre')
    box.id = 'mc-fatal'
    Object.assign(box.style, {
      position: 'fixed', left: '0', right: '0', bottom: '0', maxHeight: '35vh',
      overflow: 'auto', margin: '0', padding: '10px 14px', zIndex: '99999',
      background: '#b71c1c', color: '#fff', font: '12px/1.6 monospace', whiteSpace: 'pre-wrap',
    })
    document.body.appendChild(box)
  }
  box.textContent += msg + '\n'
}

// ResizeObserver 的告警是浏览器与图表库协同时的已知噪音，不影响功能
function isNoise(msg: string) {
  return msg.includes('ResizeObserver loop')
}

window.addEventListener('error', (e) => {
  const msg = e.message || 'unknown'
  if (!isNoise(msg)) showFatal('[error] ' + msg)
})
window.addEventListener('unhandledrejection', (e: PromiseRejectionEvent) => {
  const r: any = e.reason
  showFatal('[promise] ' + (r?.message || String(r)))
})
app.config.errorHandler = (err: any) => showFatal('[vue] ' + (err?.message || String(err)))

const auth = useAuth()
auth.init().finally(() => {
  app.use(router)
  app.mount('#app')
})
