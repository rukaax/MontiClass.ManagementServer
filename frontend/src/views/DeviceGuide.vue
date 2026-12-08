<template>
  <div class="page">
    <PageHead title="设备接入" sub="ESP32 连上内置 Broker 即可，无需单独部署 EMQX">
      <mdui-button variant="outlined" @click="copyAll">
        <i slot="icon" class="fa-regular fa-copy"></i>复制连接参数
      </mdui-button>
    </PageHead>

    <div class="grid cols-3">
      <div class="card">
        <div class="metric-top"><span class="metric-icon" style="color: var(--primary)"><i class="fa-solid fa-plug"></i></span>第 1 步</div>
        <div style="font-size: 15px; font-weight: 650; margin-top: 12px">连接内置 Broker</div>
        <div class="card-sub">TCP {{ host }}:{{ tcpPort }}，用户名填设备 ID，密码用页面里的接入密钥。</div>
      </div>
      <div class="card">
        <div class="metric-top"><span class="metric-icon" style="color: var(--c-aqi)"><i class="fa-solid fa-arrow-up"></i></span>第 2 步</div>
        <div style="font-size: 15px; font-weight: 650; margin-top: 12px">按主题上报</div>
        <div class="card-sub">每 10 秒向 <span class="mono">{{ prefix }}/{id}/report</span> 发一条 JSON；执行器状态发到 actuator。</div>
      </div>
      <div class="card">
        <div class="metric-top"><span class="metric-icon" style="color: var(--c-light)"><i class="fa-solid fa-arrow-down"></i></span>第 3 步</div>
        <div style="font-size: 15px; font-weight: 650; margin-top: 12px">订阅控制指令</div>
        <div class="card-sub">订阅 <span class="mono">{{ prefix }}/{id}/cmd</span> 并回执到 cmd_ack，页面就能看到端到端延迟。</div>
      </div>
    </div>

    <div class="split section-gap">
      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-server"></i>连接参数</div>
            <div class="card-sub">这些值由服务端 .env 决定，设备侧直接照抄</div>
          </div>
          <div class="spacer"></div>
          <span class="badge" :class="brokerEnabled ? 'ok' : 'warn'">{{ brokerEnabled ? '内置 Broker 已启用' : '内置 Broker 未启用' }}</span>
        </div>

        <div class="stack">
          <div>
            <div class="field-label">TCP 地址</div>
            <div class="copy-line">{{ host }}:{{ tcpPort }}<button title="复制" @click="copy(`${host}:${tcpPort}`)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">WebSocket 地址（浏览器用）</div>
            <div class="copy-line">{{ wsUrl }}<button title="复制" @click="copy(wsUrl)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">用户名 / ClientID</div>
            <div class="copy-line">{{ deviceExample }}<button title="复制" @click="copy(deviceExample)"><i class="fa-regular fa-copy"></i></button></div>
          </div>
          <div>
            <div class="field-label">接入密钥</div>
            <div class="copy-line">
              {{ pass || '未设置' }}
              <button v-if="pass" title="复制" @click="copy(pass)"><i class="fa-regular fa-copy"></i></button>
            </div>
          </div>
        </div>

        <div class="hint warn mt">
          <i class="fa-solid fa-shield-halved"></i>
          <span>用户名必须等于设备 ID。Broker 按用户名做主题隔离，越权发布会被静默丢弃，所以不要用「发布成功」判断数据是否入库。</span>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div>
            <div class="card-title"><i class="fa-solid fa-diagram-project"></i>主题契约</div>
            <div class="card-sub">前缀 {{ prefix }} 可通过 MQTT_PREFIX 调整</div>
          </div>
        </div>

        <div class="table-wrap">
          <table class="data">
            <thead><tr><th>方向</th><th>主题</th><th>说明</th></tr></thead>
            <tbody>
              <tr><td><span class="badge info">上报</span></td><td class="mono">{{ prefix }}/{id}/report</td><td>环境数据</td></tr>
              <tr><td><span class="badge info">上报</span></td><td class="mono">{{ prefix }}/{id}/actuator</td><td>执行器状态</td></tr>
              <tr><td><span class="badge info">上报</span></td><td class="mono">{{ prefix }}/{id}/online</td><td>retained 1 / 0</td></tr>
              <tr><td><span class="badge info">上报</span></td><td class="mono">{{ prefix }}/{id}/cmd_ack</td><td>指令回执</td></tr>
              <tr><td><span class="badge warn">下发</span></td><td class="mono">{{ prefix }}/{id}/cmd</td><td>平台 → 设备</td></tr>
            </tbody>
          </table>
        </div>

        <div class="tiny muted" style="margin-top: 12px; line-height: 1.8">
          在线状态由 Redis 30 秒活跃键判定：10 秒一条上报时，连丢 3 条就会显示离线。
          建议同时把 <code class="inline">online=0</code> 配成 MQTT 遗嘱消息（LWT）。
        </div>
      </div>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-code"></i>报文示例</div>
          <div class="card-sub">字段缺省即按 NULL 存，不会报错；数值单位见下方注释</div>
        </div>
        <div class="spacer"></div>
        <div class="segmented">
          <button v-for="s in samples" :key="s.key" :class="{ active: sample === s.key }" @click="sample = s.key">
            {{ s.label }}
          </button>
        </div>
      </div>
      <pre class="code">{{ currentSample }}</pre>
    </div>

    <div class="card section-gap">
      <div class="card-head">
        <div>
          <div class="card-title"><i class="fa-solid fa-microchip"></i>ESP32 片段</div>
          <div class="card-sub">Arduino / PubSubClient 的最小接入代码</div>
        </div>
        <div class="spacer"></div>
        <button class="text-btn" @click="copy(espSample)"><i class="fa-regular fa-copy"></i>复制代码</button>
      </div>
      <pre class="code">{{ espSample }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { snackbar } from 'mdui'
import { api } from '../api'
import PageHead from '../components/PageHead.vue'

const host = ref(location.hostname || '127.0.0.1')
const tcpPort = ref('1883')
const pass = ref('')
const prefix = ref('mc')
const brokerEnabled = ref(true)
const deviceExample = 'esp32s3-01'

const sample = ref('report')
const samples = [
  { key: 'report', label: '环境上报' },
  { key: 'actuator', label: '执行器状态' },
  { key: 'cmd', label: '下发指令' },
  { key: 'ack', label: '指令回执' },
]

const wsUrl = computed(() => `${location.protocol === 'https:' ? 'wss' : 'ws'}://${host.value}:8083/`)
const wssUrl = computed(() => `${location.protocol === 'https:' ? 'wss' : 'ws'}://${host.value}/mqtt`)

const reportSample = `{
  "device_id": "esp32s3-01",
  "ts": "2026-12-08T01:20:00+08:00",
  "light1": 63.5,
  "light2": 35.0,
  "light1_adc": 1180,
  "light2_adc": 1100,
  "aqi": 78,
  "temperature": 25.6,
  "humidity": 58.0,
  "pressure": 1013.2,
  "presence": true,
  "fan_rpm": 1200
}`

const actuatorSample = `{
  "device_id": "esp32s3-01",
  "ts": "2026-12-08T01:20:00+08:00",
  "led1": 64,
  "led2": 48,
  "led3": 56,
  "fan_percent": 42,
  "fan_rpm": 1200,
  "servo_angle": 90,
  "buzzer": false,
  "manual": false
}`

const cmdSample = `{
  "id": "m3k9x2",
  "ts": "2026-12-08T01:20:03+08:00",
  "led1": 64,
  "led2": 48,
  "led3": 56,
  "fan_percent": 42,
  "servo_angle": 90,
  "buzzer": false
}`

const ackSample = `{
  "id": "m3k9x2",
  "ok": true,
  "ts": "2026-12-08T01:20:03+08:00"
}`

const currentSample = computed(() => {
  switch (sample.value) {
    case 'actuator': return actuatorSample
    case 'cmd': return cmdSample
    case 'ack': return ackSample
    default: return reportSample
  }
})

const espSample = computed(() => `const char* MQTT_HOST = "${host.value}";
const int   MQTT_PORT = ${tcpPort.value};
const char* MQTT_USER = "${deviceExample}";   // 必须等于设备 ID
const char* MQTT_PASS = "${pass.value || '<接入密钥>'}";

client.setServer(MQTT_HOST, MQTT_PORT);
client.connect(MQTT_USER, MQTT_USER, MQTT_PASS);

// payload 示例（pressure 单位 hPa）：
// {"device_id":"${deviceExample}","temperature":25.6,"humidity":58.0,"pressure":1013.2}
// 上线 / 遗嘱
client.publish("${prefix.value}/${deviceExample}/online", "1", true);
client.publish("${prefix.value}/${deviceExample}/report", payload, false);

// 订阅下发
client.subscribe("${prefix.value}/${deviceExample}/cmd", 1);`)

async function copy(text: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    snackbar({ message: '已复制' })
  } catch {
    snackbar({ message: '复制失败，请手动选择' })
  }
}

function copyAll() {
  copy(`host=${host.value}\nport=${tcpPort.value}\nusername=${deviceExample}\npassword=${pass.value}`)
}

onMounted(async () => {
  try {
    const cfg = await api.get<any>('/api/public/config')
    const m = cfg?.mqtt_public || {}
    if (m.password) pass.value = m.password
    if (cfg?.broker) {
      brokerEnabled.value = cfg.broker.enabled !== false
      tcpPort.value = String(cfg.broker.tcp_port || 1883)
      prefix.value = cfg.broker.prefix || 'mc'
    }
  } catch {
    /* 忽略 */
  }
})
</script>
