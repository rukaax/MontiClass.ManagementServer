# MontiClass ManagementServer

MontiClass 教室环境监测平台的管理服务端，Go 后端 + Vue 3 前端单仓管理。

当前主分支 `main` 是 Go + Vue 版本；旧 Node + Vue 代码保留在
`Monticlass.Managementserver-V1` 分支。

## 功能

- 设备管理、在线状态、最近上报
- 环境数据：温度、湿度、AQI、气压、两路光照、人体、风扇转速
- 历史报表、图表、报警日志、操作日志
- 执行器下发：舵机、风扇、三路 LED、蜂鸣器
- ESP32 自动控制阈值下发与云端阈值规则同步
- AI 助手：读取实时/历史数据，生成执行器/阈值提案，确认后下发
- AI 模型配置保存到数据库，可在 Web 管理页维护
- MQTT 内置 broker、WebSocket 接入、WSS 反代
- 单设备自动锁定 UI

## 目录

```text
backend/    Go 服务端、迁移、MQTT、AI Agent
frontend/   Vue 3 + TypeScript + MDUI 管理端
docs/       ESP32 接入与部署说明
dev.sh      本地一键启动脚本
```

## 环境要求

- Go 1.23+
- Node.js 20+、pnpm 9+
- PostgreSQL
- Redis
- MQTT broker（也可使用内置 broker）

## 控制模式

云端「下发配置」页可以选择自动控制、手动控制或 AI 决策。下发执行器数值时会强制
ESP32 进入手动控制；AI 决策模式会持久化到设备 NVS，由设备按设定间隔自动调用平台
大模型并应用执行器。

## 本地开发

```bash
cp backend/.env.example backend/.env
# 编辑 backend/.env，至少填写 PG_URL、JWT_SECRET、MQTT/Redis 配置

cd frontend && pnpm install && pnpm build
cd ..
bash dev.sh
```

默认监听 `http://127.0.0.1:8081`。

单独启动：

```bash
cd backend
go run ./cmd/server
```

前端开发：

```bash
cd frontend
pnpm dev
```

## 数据库

```bash
cd backend
go run ./cmd/migrate
```

迁移脚本位于 `backend/migrations/`，按文件名顺序执行且幂等。

## AI 模型配置

AI 模型**不再通过环境变量配置**。部署后由管理员在 Web 页面填写：

```text
系统设置 → AI 模型
```

配置写入数据库 `settings` 表（`ai_config`），API Key 使用由 `JWT_SECRET`
派生的 AES-GCM 密钥加密。需要保持 `JWT_SECRET` 稳定，否则需要重新填写 Key。

设备端本地 WebUI 的「AI 决策」也使用同一份数据库配置。

## 发布

GitHub Actions 在每次 push 到 `main` 时自动：

1. 构建前端
2. 编译 linux/amd64 与 linux/arm64 后端
3. 打包
4. 创建 GitHub Release

版本从 **V2.0.0** 开始；每次自动递增一个小版本：

```text
V2.0.0 → V2.1.0 → V2.2.0 ...
```

工作流文件：`.github/workflows/release.yml`。

## 旧版本

旧 Node + Vue 管理端已归档到分支：

- `Monticlass.Managementserver-V1`

## License

MIT
