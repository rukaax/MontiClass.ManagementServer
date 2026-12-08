<template>
  <div class="page">
    <PageHead title="MQTT 配置" sub="配置内置 Broker 与浏览器实时连接参数">
      <mdui-button variant="outlined" @click="$router.push('/devices/guide')">
        <i slot="icon" class="fa-solid fa-book-open"></i>设备接入指引
      </mdui-button>
    </PageHead>

    <div class="split-even">
      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-tower-broadcast"></i>内置 Broker</div>
            <div class="card-sub">由服务端 .env 决定，改完重启进程生效</div>
          </div>
        </div>

        <div class="stack">
          <div>
            <div class="field-label">TCP 端口（设备）</div>
            <div class="copy-line">{{ host }}:{{ info.tcp_port }}<button @click="copy(`${host}:${info.tcp_port}`)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">WebSocket 端口（浏览器）</div>
            <div class="copy-line">{{ wsUrl }}<button @click="copy(wsUrl)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">主题前缀</div>
            <div class="copy-line">{{ info.prefix }}<button @click="copy(info.prefix)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">设备接入密钥</div>
            <div class="copy-line">
              {{ info.password || '未设置' }}
              <button v-if="info.password" @click="copy(info.password)"><i class="fa-regular fa-copy"></i></button>
            </div>
          </div>
        </div>

        <div class="hint mt">
          <i class="fa-solid fa-circle-info"></i>
          <span>
            想换回外部 EMQX：把 <code class="inline">BROKER_ENABLED=false</code>，再配置
            <code class="inline">MQTT_URL / MQTT_USER / MQTT_PASS</code> 后重启。
          </span>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-globe"></i>浏览器实时连接</div>
            <div class="card-sub">保存到 mqtt_public，刷新页面后生效</div>
          </div>
        </div>

        <div class="stack">
          <mdui-text-field
            label="WebSocket 地址"
            helper="填 auto 表示自动使用当前域名 + 8083 端口；反代后可填 wss://域名/mqtt"
            :value="mqtt.url"
            @input="mqtt.url = ($event.target as any).value"
          ></mdui-text-field>
          <mdui-text-field
            label="用户名"
            helper="web 为只读账号，只能订阅上报与状态"
            :value="mqtt.username"
            @input="mqtt.username = ($event.target as any).value"
          ></mdui-text-field>
          <mdui-text-field
            label="密码"
            type="password"
            toggle-password
            :value="mqtt.password"
            @input="mqtt.password = ($event.target as any).value"
          ></mdui-text-field>
        </div>

        <div class="card-foot">
          <span class="tiny muted">保存后刷新页面生效</span>
          <div class="spacer"></div>
          <mdui-button variant="text" @click="mqtt.url = 'auto'">
            <i slot="icon" class="fa-solid fa-wand-magic-sparkles"></i>使用 auto
          </mdui-button>
          <mdui-button variant="filled" :loading="saving" @click="save">
            <i slot="icon" class="fa-solid fa-floppy-disk"></i>保存
          </mdui-button>
        </div>
      </div>
    </div>

    <div class="card flush section-gap">
      <div class="card-head" style="padding: 18px 18px 0; margin-bottom: 12px">
        <div>
          <div class="card-title"><i class="fa-solid fa-diagram-project"></i>主题与权限</div>
          <div class="card-sub">设备只能读写自己 ID 下的主题，越权发布会被静默丢弃</div>
        </div>
        <div class="spacer"></div>
        <span class="badge muted">QoS 1</span>
      </div>

      <div class="table-wrap flush" style="border-left: 0; border-right: 0; border-bottom: 0; border-radius: 0">
        <table class="data">
          <thead><tr><th>主题</th><th>方向</th><th>Retain</th><th>谁可以</th></tr></thead>
          <tbody>
            <tr><td class="mono">mc/{id}/report</td><td><span class="badge info">设备 → 平台</span></td><td>否</td><td>设备写 · backend / web 读</td></tr>
            <tr><td class="mono">mc/{id}/actuator</td><td><span class="badge info">设备 → 平台</span></td><td>否</td><td>设备写 · backend / web 读</td></tr>
            <tr><td class="mono">mc/{id}/online</td><td><span class="badge info">设备 → 平台</span></td><td>是</td><td>设备写 · backend / web 读</td></tr>
            <tr><td class="mono">mc/{id}/cmd_ack</td><td><span class="badge info">设备 → 平台</span></td><td>否</td><td>设备写 · backend 读</td></tr>
            <tr><td class="mono">mc/{id}/cmd</td><td><span class="badge warn">平台 → 设备</span></td><td>否</td><td>backend 写 · 设备读</td></tr>
          </tbody>
        </table>
      </div>
      <div class="tiny muted" style="padding: 12px 18px">设备用户名必须等于自己的 ID，否则只能读写自己的主题。</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { snackbar } from 'mdui'
import { api } from '../../api'
import PageHead from '../../components/PageHead.vue'

const host = ref(location.hostname || '127.0.0.1')
const wsUrl = computed(() => `${location.protocol === 'https:' ? 'wss' : 'ws'}://${host.value}:8083/`)
const info = reactive({ tcp_port: '1883', prefix: 'mc', password: '' })
const mqtt = reactive({ url: 'auto', username: 'web', password: '' })
const saving = ref(false)

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    snackbar({ message: '已复制' })
  } catch {
    snackbar({ message: '复制失败，请手动选择' })
  }
}

async function save() {
  saving.value = true
  try {
    await api.put('/api/settings/mqtt_public', {
      url: mqtt.url || 'auto', username: mqtt.username, password: mqtt.password,
    })
    snackbar({ message: '已保存，刷新页面后生效' })
  } catch (e: any) {
    snackbar({ message: e?.message || '保存失败' })
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  try {
    const cfg = await api.get<any>('/api/public/config')
    const m = cfg?.mqtt_public || {}
    mqtt.url = m.url || 'auto'
    mqtt.username = m.username || 'web'
    mqtt.password = m.password || ''
    info.password = m.password || ''
    if (cfg?.broker) {
      info.tcp_port = String(cfg.broker.tcp_port || 1883)
      info.prefix = cfg.broker.prefix || 'mc'
    }
  } catch {
    /* 忽略 */
  }
})
</script>
