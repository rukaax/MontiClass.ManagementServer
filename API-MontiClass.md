### 读取传感器

```
curl http://192.168.1.88/api/status
```

返回示例：

```
{
  "light": 63,
  "light2": 35,
  "air": 78,
  "airRaw": 1180,
  "airMv": 951,
  "airBaseline": 1128,
  "airReady": true,
  "temperature": 25.6,
  "humidity": 58,
  "presence": true,
  "provisioning": false,
  "connected": true,
  "rtcNow": "2026-10-19T23:40:26",
  "rtcValid": true,
  "ntpServer": "ntp.aliyun.com",
  "apSsid": "",
  "ip": "192.168.1.88"
}
```

其中：

- `light` / `light2`：两路光照百分比
- `air`：AQI 估算值，传感器未预热时为 `null`
- `temperature` / `humidity`：DHT 数据，无效时为 `null`
- `presence`：是否检测到人体
- `airReady`：MQ135 是否已预热并建立基线



### 读取执行器

```
curl http://192.168.1.88/api/actuator
```

返回示例：

```
{
  "ready": true,
  "angle": 90,
  "manual": false,
  "fanReady": true,
  "fanRunning": true,
  "fanManual": false,
  "fanDirection": 1,
  "fanSpeed": 42,
  "lightingReady": true,
  "lightingManual": false,
  "led1Brightness": 64,
  "led2Brightness": 48,
  "led3Brightness": 56,
  "buzzerEnabled": true
}
```



### 控制执行器

POST 参数必须使用表单格式 `application/x-www-form-urlencoded`，不要直接发送 JSON。

舵机转到 120°：

```
curl -X POST \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "servo_angle=120" \
  http://192.168.1.88/api/actuator
```

风扇正转 60%：

```
curl -X POST \
  -d "fan_direction=1&fan_speed=60" \
  http://192.168.1.88/api/actuator
```

风扇反转 40%：

```
curl -X POST \
  -d "fan_direction=-1&fan_speed=40" \
  http://192.168.1.88/api/actuator
```

停止风扇：

```
curl -X POST \
  -d "fan_direction=0&fan_speed=0" \
  http://192.168.1.88/api/actuator
```

控制三路 LED，范围均为 `0～100`：

```
curl -X POST \
  -d "led1_brightness=20&led2_brightness=50&led3_brightness=80" \
  http://192.168.1.88/api/actuator
```

开启或关闭蜂鸣器：

```
curl -X POST -d "buzzer_enabled=1" http://192.168.1.88/api/actuator
curl -X POST -d "buzzer_enabled=0" http://192.168.1.88/api/actuator
```

也可以一次控制多个设备：

```
curl -X POST \
  -d "servo_angle=90&fan_direction=1&fan_speed=50&led1_brightness=30&led2_brightness=40&led3_brightness=50&buzzer_enabled=1" \
  http://192.168.1.88/api/actuator
```

成功返回：

```
{
  "ok": true,
  "message": "舵机已转到 90 度；风扇正转 50%；LED 亮度 30/40/50%；蜂鸣器已启用"
}
```

### 恢复自动控制

```
# 全部恢复自动
curl -X POST -d "mode=auto" http://192.168.1.88/api/actuator

# 仅舵机
curl -X POST -d "mode=servo_auto" http://192.168.1.88/api/actuator

# 仅风扇
curl -X POST -d "mode=fan_auto" http://192.168.1.88/api/actuator

# 仅照明
curl -X POST -d "mode=lighting_auto" http://192.168.1.88/api/actuator
```



### Python 调用

```
import requests

ESP32 = "http://192.168.1.88"

# 读取传感器
sensor = requests.get(f"{ESP32}/api/status", timeout=3).json()
print("温度:", sensor["temperature"])
print("湿度:", sensor["humidity"])
print("有人:", sensor["presence"])

# 控制执行器
response = requests.post(
    f"{ESP32}/api/actuator",
    data={
        "servo_angle": 90,
        "fan_direction": 1,
        "fan_speed": 60,
        "led1_brightness": 30,
        "led2_brightness": 50,
        "led3_brightness": 70,
        "buzzer_enabled": 1,
    },
    timeout=3,
)
response.raise_for_status()
print(response.json())

# 确认执行器当前状态
actuator = requests.get(f"{ESP32}/api/actuator", timeout=3).json()
print(actuator)
```

