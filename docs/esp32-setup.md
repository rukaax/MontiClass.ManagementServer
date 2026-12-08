# ESP32 接入说明

本文档面向固件开发，描述设备如何接入 MontiClass 平台：连接参数、主题契约、报文格式、指令回执，以及一份可直接跑的参考实现。

---

## 1. 整体链路

```
ESP32 ──MQTT/TCP 1883──▶ 内置 Broker ──▶ 后端(Go) ──▶ Redis(30天热) + PostgreSQL(全量)
   │                                              │
   └──浏览器 ──MQTT/WS 8083──▶ 同一 Broker ◀──────┘
```

后端进程本身就是一个 MQTT Broker，**不需要单独部署 EMQX**。设备连 `TCP 1883`，网页连 `WS 8083`。

---

## 2. 连接参数

| 项目 | 值 | 获取方式 |
|---|---|---|
| Broker 地址 | 部署机器的 IP 或域名 | — |
| 端口 | `1883`（TCP） | `.env` 的 `BROKER_TCP` |
| 用户名 | **设备 ID**，例如 `esp32s3-01` | 自定义，全局唯一 |
| 密码 | 统一接入密钥 | 页面「MQTT 配置」可复制，或 `.env` 的 `BROKER_PASS` |
| ClientID | 建议与设备 ID 一致 | 同一 Broker 上不能重复 |
| KeepAlive | 60 秒 | — |
| QoS | 上报 1，在线状态 1 | — |

**用户名必须等于设备 ID**。Broker 按用户名做主题隔离：用户 `esp32s3-01` 只能读写 `mc/esp32s3-01/#`，越权发布会被静默丢弃（不会报错，所以别靠“发布成功”判断，服务端收不到就是被拦了）。

---

## 3. 主题契约

| 主题 | 方向 | QoS | Retain | 说明 |
|---|---|---|---|---|
| `mc/{id}/report` | 设备 → 平台 | 1 | 否 | 环境数据，建议 10 秒一条 |
| `mc/{id}/actuator` | 设备 → 平台 | 1 | 否 | 执行器当前状态，状态变化时发 |
| `mc/{id}/online` | 设备 → 平台 | 1 | **是** | `1` 在线 / `0` 离线，配合遗嘱消息 |
| `mc/{id}/cmd_ack` | 设备 → 平台 | 1 | 否 | 指令执行回执 |
| `mc/{id}/cmd` | 平台 → 设备 | 1 | 否 | 下发控制指令，设备需订阅 |

主题前缀 `mc` 可通过 `MQTT_PREFIX` 调整。

---

## 4. 报文格式

### 4.1 上报环境数据 `mc/{id}/report`

```json
{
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
}
```

| 字段 | 类型 | 单位 | 必填 | 说明 |
|---|---|---|---|---|
| `device_id` | string | — | 是 | 与 MQTT 用户名一致 |
| `ts` | string | ISO8601 | 是 | 采集时间，带时区；无此时后端用接收时间 |
| `light1` | number | % | 否 | 主光照百分比 0–100 |
| `light2` | number | % | 否 | 辅光照百分比 |
| `light1_adc` | int | — | 否 | 原始 ADC 值，便于校准排查 |
| `light2_adc` | int | — | 否 | 同上 |
| `aqi` | int | — | 否 | 空气质量指数 0–500 |
| `temperature` | number | ℃ | 否 | 温度 |
| `humidity` | number | % | 否 | 相对湿度 0–100 |
| `pressure` | number | hPa | 否 | 大气压，建议保留 1 位小数（如 1013.2） |
| `presence` | bool | — | 否 | 人体存在 |
| `fan_rpm` | int | rpm | 否 | 风扇实测转速 |

缺字段用 `null` 或直接省略，后端按 `NULL` 存，不会报错。气压用 BMP280 / BME280 时，芯片输出单位是 Pa，除以 100 得到 hPa 再上报。

### 4.2 上报执行器状态 `mc/{id}/actuator`

```json
{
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
}
```

| 字段 | 类型 | 范围 | 说明 |
|---|---|---|---|
| `led1` `led2` `led3` | int | 0–100 | 三路灯光亮度百分比 |
| `fan_percent` | int | 0–100 | 风扇目标占空比 |
| `fan_rpm` | int | — | 实测转速，无传感器可不填 |
| `servo_angle` | int | 0–180 | 舵机角度 |
| `buzzer` | bool | — | 蜂鸣器 |
| `manual` | bool | — | 是否手动模式（自动控制时置 false） |

### 4.3 在线状态 `mc/{id}/online`

```json
"1"
```

纯字符串，**retained = true**。连上后发 `1`，断开前发 `0`，同时把 `0` 配成遗嘱消息（LWT），这样拔电也能被平台感知。

平台侧的在线判定是 Redis 里 30 秒的活跃键：**10 秒一条上报时，连丢 3 条就会显示离线**。

### 4.4 接收指令 `mc/{id}/cmd`

```json
{
  "id": "m3k9x2",
  "ts": "2026-12-08T01:20:03+08:00",
  "led1": 64,
  "led2": 48,
  "led3": 56,
  "fan_percent": 42,
  "servo_angle": 90,
  "buzzer": false
}
```

字段全部可选，只下发发生变化的项。`id` 是平台生成的指令 ID，**必须原样带回回执**，否则前端会一直显示“等待回执”。

### 4.5 指令回执 `mc/{id}/cmd_ack`

```json
{ "id": "m3k9x2", "ok": true, "ts": "2026-12-08T01:20:03+08:00" }
```

失败时：

```json
{ "id": "m3k9x2", "ok": false, "err": "servo timeout", "ts": "..." }
```

收到回执后，平台把该条控制记录从 `已下发` 更新为 `已确认` 或 `执行失败`，并记录端到端延迟。

---

## 5. 参考实现（Arduino / PlatformIO）

依赖：`pubsubclient`、`ArduinoJson`。

```cpp
#include <WiFi.h>
#include <PubSubClient.h>
#include <ArduinoJson.h>

// ============ 按实际修改 ============
const char* WIFI_SSID = "classroom";
const char* WIFI_PASS = "wifi-password";

const char* MQTT_HOST = "192.168.23.171";   // 平台所在机器
const int   MQTT_PORT = 1883;

const char* DEVICE_ID = "esp32s3-01";       // 必须等于用户名
const char* MQTT_PASS = "在 MQTT 配置页复制";

const uint32_t REPORT_MS = 10000;           // 10 秒一条
// ===================================

WiFiClient net;
PubSubClient mqtt(net);
uint32_t lastReport = 0;

String topic(const char* suffix) {
  return String("mc/") + DEVICE_ID + "/" + suffix;
}

void publishAck(const char* id, bool ok, const char* err = nullptr) {
  JsonDocument doc;
  doc["id"] = id;
  doc["ok"] = ok;
  if (err) doc["err"] = err;
  doc["ts"] = "2026-12-08T01:20:03+08:00";  // 有时间同步的话用真实时间
  String out;
  serializeJson(doc, out);
  mqtt.publish(topic("cmd_ack").c_str(), out.c_str(), false);
}

void onCommand(char* t, byte* payload, unsigned int len) {
  JsonDocument doc;
  if (deserializeJson(doc, payload, len)) return;

  const char* id = doc["id"] | "";
  bool ok = true;
  const char* err = nullptr;

  // 逐项执行，任何一个失败就把 ok 置 false
  if (doc.containsKey("led1"))      ledcWrite(0, doc["led1"].as<int>() * 255 / 100);
  if (doc.containsKey("led2"))      ledcWrite(1, doc["led2"].as<int>() * 255 / 100);
  if (doc.containsKey("led3"))      ledcWrite(2, doc["led3"].as<int>() * 255 / 100);
  if (doc.containsKey("fan_percent")) ledcWrite(3, doc["fan_percent"].as<int>() * 255 / 100);
  if (doc.containsKey("servo_angle")) servoWrite(doc["servo_angle"].as<int>());
  if (doc.containsKey("buzzer"))    digitalWrite(BUZZER_PIN, doc["buzzer"].as<bool>());

  publishAck(id, ok, err);
}

void connectMqtt() {
  while (!mqtt.connected()) {
    // 遗嘱：掉线时自动把 online 置 0
    if (mqtt.connect(DEVICE_ID, DEVICE_ID, MQTT_PASS,
                     topic("online").c_str(), 1, true, "0")) {
      mqtt.publish(topic("online").c_str(), "1", true);
      mqtt.subscribe(topic("cmd").c_str(), 1);
    } else {
      delay(3000);
    }
  }
}

void report() {
  JsonDocument doc;
  doc["device_id"]  = DEVICE_ID;
  doc["ts"]         = "2026-12-08T01:20:00+08:00";
  doc["light1"]     = readLightPercent(0);
  doc["light2"]     = readLightPercent(1);
  doc["light1_adc"] = analogRead(LIGHT1_PIN);
  doc["light2_adc"] = analogRead(LIGHT2_PIN);
  doc["aqi"]        = readAqi();
  doc["temperature"]= readTemp();
  doc["humidity"]   = readHum();
  doc["pressure"]   = readPressure();   // BMP280/BME280，Pa / 100 = hPa
  doc["presence"]   = digitalRead(PIR_PIN);
  doc["fan_rpm"]    = readRpm();

  String out;
  serializeJson(doc, out);
  mqtt.publish(topic("report").c_str(), out.c_str());
}

void setup() {
  // ... 传感器与 PWM 初始化 ...
  WiFi.begin(WIFI_SSID, WIFI_PASS);
  while (WiFi.status() != WL_CONNECTED) delay(500);

  mqtt.setServer(MQTT_HOST, MQTT_PORT);
  mqtt.setBufferSize(512);       // 默认 256，报文稍大就会被截断
  mqtt.setKeepAlive(60);
  mqtt.setCallback(onCommand);
}

void loop() {
  if (!mqtt.connected()) connectMqtt();
  mqtt.loop();

  if (millis() - lastReport > REPORT_MS) {
    lastReport = millis();
    report();
  }
}
```

### 几个必须注意的点

1. **`setBufferSize(512)`**：PubSubClient 默认 256 字节，上报报文超过这个长度会被静默丢弃，表现为“发了但平台没数据”。
2. **时间戳**：没有 RTC/NTP 时，把 `ts` 字段留空，后端会用接收时间补，不要填一个错误的固定值。
3. **ClientID 冲突**：两台设备用同一个 ClientID 会互相踢下线，务必用设备 ID。
4. **重连退避**：断网时不要裸 `while` 死循环重连，加 3 秒延迟，否则 WiFi 模块会卡死。
5. **回执必回**：`cmd_ack` 不回，前端会显示“已下发，但设备未在 6 秒内回执”，看起来像指令没生效。

---

## 6. 常见问题

| 现象 | 原因 | 排查 |
|---|---|---|
| 连不上，服务端日志无记录 | 端口没放行 / 密码错 | `telnet IP 1883`；核对 `BROKER_PASS` |
| 连上了但没数据 | 发布被 ACL 拦 | 用户名是否等于 `device_id`；主题是否 `mc/{用户名}/...` |
| 平台有数据但缺字段 | JSON 超出缓冲区被截断 | 调大 `setBufferSize` |
| 设备列表显示离线 | 30 秒内没有上报 | 上报周期是否大于 30 秒；检查是否卡在重连 |
| 指令下发后一直“等待回执” | 没发 `cmd_ack` 或 `id` 没带回 | 检查 `onCommand` 里的 `publishAck` |
| 前端实时不动但数据在涨 | 浏览器连不上 WS | 8083 端口是否放行；「MQTT 配置」页看浏览器连接状态 |

---

## 7. 安全建议

- 内置 Broker 只提供**明文** TCP/WS。放到公网时，用 Nginx/OpenResty 在 8083 前加 TLS（`wss://`），或者干脆只在内网使用。
- `BROKER_PASS` 是全局共享密钥，泄露后所有设备都能接入。轮换方式：改 `.env` 里的 `BROKER_PASS` → 重启 → 更新所有设备固件。
- 设备固件里不要硬编码明文密钥后把固件公开；至少做到一台一密（需要外部 Broker 的 per-client 凭据功能）。
- 不要用 `BROKER_ENABLED=false` 之后又忘记配 `MQTT_PASS`，那会让后端连不上自己的 Broker，页面显示“轮询模式”。

---

## 8. 上报频率与容量

按 10 秒一条计算：

| 项目 | 单台 | 3 台 |
|---|---|---|
| 每天行数 | 8,640 | 25,920 |
| 每月行数 | 约 26 万 | 约 78 万 |
| Redis 30 天热数据 | 约 26 万点 / 45 MB | 约 78 万点 / 135 MB |

PostgreSQL 保留全部原始数据，不做清理；Redis 只存最近 30 天，超出的老数据查询会自动落到 PostgreSQL。所以上报频率提高到 5 秒也不会丢数据，只是存储涨得快一些。

---

## 9. 走域名接入（wss://…/mqtt）—— 设备在公网/教室时用这个

如果设备不能直连服务器的 `1883`（比如服务器在云上、只开了 443），就走 **MQTT over WebSocket + TLS**，由 Nginx 终结 TLS 后反代到内置 broker：

```
ESP32 ──wss://monticlass.rukaax.top/mqtt──▶ Nginx(443) ──▶ broker WS :8083
```

### 9.1 服务端准备

Nginx 在该域名的 server 块里加（与其它 location 同级，不要嵌套）：

```nginx
location /mqtt {
    proxy_pass http://127.0.0.1:8083/;     # 末尾斜杠：把 /mqtt 改写成 /
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_read_timeout 3600s;
    proxy_send_timeout 3600s;
}
```

验证：`curl -i https://你的域名/mqtt` 返回 **400** 即通路正常（没带 Upgrade 头才会 400）。

> **不要**把 `/mqtt-dev` 反代到 `127.0.0.1:1883`。1883 是裸 MQTT TCP，不是 WebSocket；给它加 `Upgrade` 头也不会变成 WebSocket。要再开一个设备用路径，照抄上面的 `proxy_pass http://127.0.0.1:8083/;`，只改 `location` 名。

### 9.2 固件：PubSubClient 不支持 WebSocket

`PubSubClient` 只能走裸 TCP。要连 `wss://` 有三条路：

| 方案 | 适用 | 说明 |
|---|---|---|
| **ESP-IDF `esp-mqtt`** | 新工程首选 | 原生支持 WS/WSS，配置项即可 |
| **`espMqttClient`（Arduino）** | 留在 Arduino 框架 | API 与 PubSubClient 接近，支持 WS/WSS |
| `WebSocketsClient` + `PubSubClient` 桥接 | 不想换库 | 自己写一层 stream 适配，代码量大 |

#### ESP-IDF（推荐）

```ini
# sdkconfig / menuconfig
CONFIG_MQTT_TRANSPORT_WEBSOCKET=y
CONFIG_MQTT_TRANSPORT_SSL=y
CONFIG_MQTT_PROTOCOL_311=y
```

```c
esp_mqtt_client_config_t cfg = {
    .broker.address.uri = "wss://monticlass.rukaax.top/mqtt",
    .broker.verification.certificate = pem_start,   // 根证书，见下
    .credentials.username = "esp32s3-01",           // 必须等于设备 ID
    .credentials.authentication.password = "你的 BROKER_PASS",
    .session.keepalive = 60,
    .network.reconnect_timeout_ms = 5000,
};
esp_mqtt_client_handle_t c = esp_mqtt_client_init(&cfg);
esp_mqtt_client_register_event(c, ESP_EVENT_ANY_ID, mqtt_event_handler, NULL);
esp_mqtt_client_start(c);
esp_mqtt_client_publish(c, "mc/esp32s3-01/report", payload, 0, 1, 0);
```

#### Arduino + espMqttClient

```cpp
#include <espMqttClient.h>

espMqttClientAsync::Client mqtt;

void onMqttConnect(bool) {
  mqtt.subscribe("mc/esp32s3-01/cmd", 1);
  mqtt.publish("mc/esp32s3-01/online", "1", 1, true);
}

void setup() {
  mqtt.setLastWill("mc/esp32s3-01/online", "0", 1, true);
  mqtt.setKeepAlive(60);
  mqtt.setCredentials("esp32s3-01", "你的 BROKER_PASS");
  mqtt.setServer("monticlass.rukaax.top", 443, true);   // true = TLS
  mqtt.setClientId("esp32s3-01");
  mqtt.onConnect(onMqttConnect);
  mqtt.onMessage(onMqttMessage);
  mqtt.connect();
}
```

> 如果串口日志出现 `esp-tls: couldn't get hostname for :monticlass.rukaax.top/mqtt` 或 `... :wss://...`，说明你把**路径或完整 URL 当成了 hostname** 传进去。hostname 只能是 `monticlass.rukaax.top`；`/mqtt` 必须放到 WebSocket 的 path 字段，不能拼在域名后面。`esp_mqtt_client_config_t` 用 `.broker.address.uri` 时才接受完整 URI；用 `.broker.address.hostname` 时只能填 `monticlass.rukaax.top`，路径放到 `.broker.address.path = "/mqtt-dev"`，传输层选 `MQTT_TRANSPORT_OVER_WSS`，端口 443。

> `espMqttClient` 的 `setServer(host, port, tls)` 走的是 **根路径 `/`**。本项目 Nginx 把 `/mqtt` 改写成 `/`，所以设备必须连 **`wss://域名/mqtt`**；如果你想让设备直接连根路径，就把 Nginx 的 `location /mqtt` 改成 `location /mqtt/` 之外的其它映射，或让固件库支持自定义 path（`espMqttClient` 支持 `setServer(path)` 重载：`mqtt.setServer("/mqtt", "monticlass.rukaax.top", 443, true)`）。

### 9.3 TLS 证书校验的三个坑

1. **必须先同步时间**：TLS 握手要校验证书有效期，设备开机后先连 WiFi、再 `configTime()` 同步 SNTP，否则报 `certificate is not yet valid`。
2. **烧录根证书**：把 `fullchain.pem` 里的根 CA 转成 C 数组（`xxd -i` 或 `openssl`），传给 `esp_mqtt_client_config_t.broker.verification.certificate`。不想校验可以 `CONFIG_MQTT_SKIP_PUBLISH_IF_CONN_FAIL` + 关闭校验，但**不要在生产环境关校验**。
3. **SNI**：用域名而不是 IP 连接，Nginx 才能选对证书。

### 9.4 两种接入方式对比

| | 裸 TCP `:1883` | `wss://域名/mqtt` |
|---|---|---|
| 端口 | 1883（需放行） | 443（复用现有） |
| 加密 | 无 | TLS |
| 固件库 | PubSubClient 即可 | 需支持 WS 的库 |
| 适用 | 设备与服务器同网段 | 公网 / 只开 443 的环境 |

主题、报文格式、ACL 规则两种方式**完全一致**，只是传输层不同。
