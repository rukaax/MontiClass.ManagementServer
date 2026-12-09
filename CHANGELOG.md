# Changelog

## V2.6.0 — 2026-12-10

### 模式状态反馈

- `actuator_states` 增加 `ai_decision` 字段（迁移 `007_actuator_ai_state.sql`）
- ESP32 执行器状态上报包含 `ai_decision`
- 云端下发配置页首次加载/同步时按设备实际状态回填自动/手动/AI 模式
- 云端 AI 模式状态下，设备本地页面与云端状态保持一致
- 修复 AI HTTPS 请求占用 HTTP 服务 socket 导致的本地 WebUI 连接重置
- 提高 LWIP socket 上限并限制 HTTP 服务并发连接

## V2.4.0 — 2026-12-10

### 控制模式

- 云端「下发配置」页新增控制模式：自动控制 / 手动控制 / AI 决策
- 云端下发执行器数值时自动携带 `mode=manual`，ESP32 强制全部执行器进入手动
- 仅下发模式时支持 `auto`、`manual`、`ai` 及单路自动模式
- 后端 `ActuatorCommand` 增加 `mode` 字段与校验
- ESP32 收到云端执行器配置后，即使只配置一路，也会把舵机/风扇/灯光整体切到手动
- ESP32 AI 决策模式持久化到 NVS，后台任务按配置间隔自动执行
- ESP32 本地「AI 决策」开关/间隔改为设备端配置，云端和本地共用同一状态
- 本地 AI 决策配置接口：
  - `GET /api/ai-decision/config`
  - `POST /api/ai-decision/config`

## V2.1.0 — 2026-12-09

### AI 对话

- 新增 AI 对话历史持久化：`ai_conversations` / `ai_messages` 表
- 对话按用户隔离，支持历史列表、打开旧对话、删除会话
- AI 回复保存思考过程（`reasoning_content`）和配置提案
- 新增 SSE 流式接口 `POST /api/ai/chat/stream`
- 前端改为 fetch + ReadableStream 消费 SSE：
  - 回复 token 实时显示
  - 工具调用状态实时显示
  - 模型思考过程折叠展示，点击「思考过程」展开
  - 历史对话加载时保留思考过程和提案标记
- 思考过程依赖模型返回 `reasoning_content`，建议使用 `deepseek-reasoner` 等模型
- 数据库迁移：`backend/migrations/006_ai_chat.sql`

### 仓库与 CI

- 主分支调整为 `main`，自动发布工作流改为监听 `main`
- 旧 Node + Vue 代码继续保留在 `Monticlass.Managementserver-V1`

## V2.0.0 — 2026-12-09

首个 Go + Vue 单仓发布版本。旧的 Node + Vue 管理端已归档到
`Monticlass.Managementserver-V1` 分支，主分支 `main` 切换为 Go + Vue。

### 架构与仓库

- 管理端迁移为 Go 后端 + Vue 3 前端单仓结构，源码位于项目根目录
- 删除旧 Node/Express + Vue 根目录代码
- 新增根 `.gitignore`，忽略本地密钥、构建产物、依赖和旧目录
- 新增 GitHub Actions 自动构建与 Release，版本从 V2.0.0 开始按小版本递增

### 后端

- Go 1.23 服务端：PostgreSQL + Redis + Paho MQTT
- JWT 登录、管理员/操作员/只读角色权限
- 设备、上报、报警、执行器、阈值、操作日志 API
- 内置 MQTT broker 与 WebSocket 接入
- 历史数据冷热分层、动态分桶、CSV/图表数据接口
- 新增气压指标及数据库迁移
- 新增执行器状态、命令回执、延迟统计
- 新增 ESP32 自动控制阈值下发接口
- 阈值规则与自动控制策略同步：AQI/温度/湿度上限保持同一来源
- 新增 AI Agent：
  - 读取当前环境、历史数据、云端阈值
  - 执行器/阈值配置提案
  - 前端确认后调用现有接口，不直接执行
  - 只读用户不开放写工具
- 新增设备端 AI 决策接口：设备用 MQTT 密钥鉴权，返回完整执行器配置
- AI 模型配置改为数据库存储，Web 管理页维护，API Key AES-GCM 加密
- 设备端 AI 决策提示词加入当前时间与昼夜场景判断

### 前端

- Vue 3 + TypeScript + MDUI + ECharts
- 实时概览、图表、历史、执行器、日志、设备接入
- 单设备自动锁定，移除“全部设备”选择
- 新增气压指标卡片、趋势与历史列
- 新增 AI 助手聊天页：
  - 环境/历史问答
  - 执行器/阈值提案
  - 默认弹窗展示修改后配置，确认/取消后下发
  - 支持“不用确认/直接执行”或关闭确认开关
- 新增 AI 模型配置页（管理员）
- 阈值页新增 ESP32 自动控制策略卡片
- AQI/温度/湿度跟随阈值规则，策略下发时反向同步规则

### ESP32 客户端配套

- 本地 WebUI 合并为「系统设置」：自动控制、手动控制、AI 决策
- 手动控制保留每路自动/手动切换
- 新增本地 AI 决策：上报传感器、执行器、RTC 时间，平台大模型返回后直接应用
- AI 决策总开关联动全部执行器，间隔可配置（10–3600 秒）
- LED PWM 500ms 缓升/缓降
- MQTT WSS 地址解析、GTS 交叉签名根证书固定
- 上报风扇转速
- 平台阈值指令写入 NVS 并回执

### 已知事项

- 仓库主分支为 `main`
- AI 功能需要在 Web 端配置模型后启用
