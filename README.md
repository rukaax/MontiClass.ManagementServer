# MontiClass.Managementserver

> 智能教室环境监测与调节系统的**管理服务端**：ESP32 数据采集上报、可视化看板、历史查询、设备 Token 管理，以及可直连教室设备的 AI 环境助手。

[![License: CC BY-NC-SA 4.0](https://img.shields.io/badge/License-CC%20BY--NC--SA%204.0-lightgrey.svg)](https://creativecommons.org/licenses/by-nc-sa/4.0/)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883.svg)](https://vuejs.org/)
[![TypeScript](https://img.shields.io/badge/TypeScript-5.3-3178c6.svg)](https://www.typescriptlang.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-13%2B-336791.svg)](https://www.postgresql.org/)

---

## 简介

MontiClass 是一套面向教室场景的环境监测与自动调节方案。本仓库为其中的管理服务端，负责：

- 接收并存储 ESP32 上报的环境数据（光照、AQI、温湿度、人体存在）
- 提供 Web 管理界面：实时仪表盘、历史记录（支持起止日期）、趋势图表
- 管理设备上报 Token 与管理员账号
- 提供 AI 环境助手：通过自然语言查询环境，并由管理员下发设备控制指令

前端页面与服务端 API **共用同一端口**，既可本机/内网部署，也可部署到 Vercel Serverless。

## 相关仓库

| 仓库 | 说明 |
| --- | --- |
| [MontiClass.Managementserver](https://github.com/rukaax/MontiClass.Managementserver)（本仓库） | 管理服务端：Web 界面 + API + 数据库 |
| [rukaax/MontiClass](https://github.com/rukaax/MontiClass) | 客户端：ESP32 固件，负责传感器采集、执行器控制与数据上报 |

---

## 功能特性

- **设备上报**：ESP32 通过设备 Token 上报数据，支持自动建表与幂等迁移
- **实时仪表盘**：光照、AQI、温湿度、人体存在等指标实时展示
- **历史记录**：按设备与**可选起止日期**查询、分页浏览、导出 CSV；未选日期时自动进入实时模式
- **趋势图表**：按小时/天聚合统计，支持原始数据时间线绘制
- **设备管理**：查看已接入设备、脱敏查看设备 Token、随机轮换 Token（明文仅显示一次）
- **账号安全**：管理员密码 bcrypt 哈希存储，JWT 鉴权，支持在线修改密码
- **角色权限**：`admin` 全权限，`viewer` 只读
- **AI 环境助手**：OpenAI 兼容接口 + 工具调用，可直接读取与调节教室设备
- **AI Key 加密**：API Key 使用 AES-256-GCM 加密后存入数据库，界面仅显示脱敏值

---

## 技术栈

| 层 | 技术 |
| --- | --- |
| 前端 | Vue 3、TypeScript、Vite、Pinia、Vue Router、Tailwind CSS、Lucide、ECharts |
| 后端 | Node.js、Express、TypeScript（tsx）、jsonwebtoken |
| 数据库 | PostgreSQL（pgcrypto 提供 bcrypt） |
| 部署 | 本机 Node 进程 / Vercel Serverless |

## 架构

```
┌──────────────┐    POST /api/reports     ┌──────────────────────────────┐
│ ESP32 固件   │ ─────── Bearer Token ───▶ │  MontiClass.Managementserver │
│ (rukaax/     │                           │  Express API + Vue 3 SPA     │
│  MontiClass) │ ◀── 浏览器直连内网 IP ─── │  PostgreSQL                  │
└──────────────┘    /api/status, actuator  └──────────────────────────────┘
        ▲                                              ▲
        └──────────── 管理员浏览器（AI 助手页）────────┘
```

- 环境数据由 ESP32 主动上报到服务端
- AI 助手与执行器控制由**浏览器直连教室内的 ESP32**（需与服务端/浏览器处于同一内网）

---

## 目录结构

```
.
├── api/index.ts            # Vercel Serverless 入口（冷启动自动迁移）
├── server/
│   ├── app.ts              # Express 应用与路由挂载
│   ├── server.ts           # 统一入口（开发用 Vite 中间件 / 生产托管 dist）
│   ├── db/                 # 连接池与幂等迁移
│   ├── middleware/         # JWT 鉴权、设备 Token 鉴权
│   ├── routes/             # auth / reports / settings / ai
│   ├── services/           # 业务与 SQL、AI 调用
│   └── lib/crypto.ts       # API Key 加解密（AES-256-GCM）
├── src/
│   ├── views/              # 仪表盘、历史、图表、AI 助手、设置、登录
│   ├── layouts/            # 侧边栏与移动端底部导航
│   ├── api/client.ts       # 前端 API 客户端
│   ├── lib/device.ts       # 浏览器直连 ESP32 的封装与工具执行
│   ├── stores/             # Pinia（鉴权、主题）
│   └── router/
├── schema.sql              # 数据库初始化脚本
├── vercel.json             # Serverless 重写规则
└── .env.example
```

---

## 快速开始

### 1. 环境要求

- Node.js 20+
- PostgreSQL 13+
- pnpm（仓库含 `pnpm-lock.yaml`）

### 2. 安装依赖

```bash
pnpm install
```

### 3. 配置环境变量

```bash
cp .env.example .env
```

按需修改 `.env`：

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `PORT` | 否 | 服务端口，默认 `3001` |
| `NODE_ENV` | 否 | `development` / `production` |
| `CORS_ORIGIN` | 否 | 允许的前端来源，多个用逗号分隔 |
| `DATABASE_URL` | **是** | PostgreSQL 连接串 |
| `JWT_SECRET` | **是** | JWT 签名密钥，务必修改 |
| `INITIAL_DEVICE_TOKEN` | 否 | 首次启动写入数据库的设备上报 Token |
| `AI_SECRET` | 否 | 加密 AI API Key 的密钥；未设置时回退 `JWT_SECRET`。**修改后已保存的 Key 需重新填写** |

### 4. 初始化数据库

创建数据库后二选一：

```bash
# 方式 A：手动导入
createdb esp32_classroom
psql -d esp32_classroom -f schema.sql

# 方式 B：直接启动服务，迁移会自动执行（幂等，可重复运行）
```

服务启动时会自动建表、写入初始设备 Token 与默认管理员。

### 5. 启动开发服务

```bash
pnpm dev
```

访问 <http://localhost:3001/>，API 位于 <http://localhost:3001/api>。

默认管理员账号：**admin / admin** —— 首次登录后请立即在「设置」页修改密码。

### 6. 生产构建与运行

```bash
pnpm build     # vue-tsc 类型检查 + Vite 构建
pnpm start     # NODE_ENV=production tsx server/server.ts，托管 dist/
```

### 常用脚本

| 命令 | 说明 |
| --- | --- |
| `pnpm dev` | 启动统一开发服务（nodemon，修改 `server/`、`api/` 自动重启） |
| `pnpm client:dev` | 仅启动 Vite 前端 |
| `pnpm build` | 类型检查并构建前端 |
| `pnpm start` | 生产模式启动 |
| `pnpm check` | 仅运行 `vue-tsc` 类型检查 |
| `pnpm lint` / `pnpm lint:fix` | ESLint 检查 / 自动修复 |

---

## 数据模型

| 表 | 用途 |
| --- | --- |
| `device_reports` | 环境数据上报记录（光照百分比与 ADC 原始值、AQI、温湿度、人体存在、上报/接收时间） |
| `app_settings` | 可热更新的应用配置（如设备上报 Token） |
| `users` | 管理员/只读账号，密码为 pgcrypto bcrypt 哈希，含 `role` |
| `ai_config` | 单行 AI 模型配置：Base URL、模型名、加密后的 API Key |

完整定义见 [schema.sql](schema.sql)。

---

## API 概览

**鉴权方式**

- 设备上报：请求头 `Authorization: Bearer <设备 Token>`
- 管理端：请求头 `Authorization: Bearer <JWT>`（登录后获取）

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| `POST` | `/api/reports` | 设备 Token | 上报一条环境数据 |
| `GET` | `/api/reports/latest` | JWT | 最新一条数据，可传 `device_id` |
| `GET` | `/api/reports/history` | JWT | 分页历史：`device_id`、`start`、`end`、`page`、`size` |
| `GET` | `/api/reports/stats` | JWT | 聚合统计：`metric`、`granularity=hour\|day`、`start`、`end` |
| `GET` | `/api/reports/timeline` | JWT | 原始数据点，用于图表绘制 |
| `POST` | `/api/auth/login` | 公开 | 登录，返回 JWT、用户名与角色 |
| `GET` | `/api/settings/token` | JWT | 脱敏查看设备 Token |
| `PUT` | `/api/settings/token` | admin | 手动设置设备 Token（至少 6 字符） |
| `POST` | `/api/settings/token/rotate` | admin | 随机轮换 Token，明文仅返回一次 |
| `POST` | `/api/settings/password` | admin | 修改密码（需校验当前密码） |
| `GET` | `/api/settings/devices` | JWT | 已接入设备列表（含最近上报时间、条数） |
| `GET` | `/api/ai/config` | JWT | 查看 AI 配置（Key 脱敏） |
| `PUT` | `/api/ai/config` | admin | 保存 AI 配置（`base_url`、`model`、`api_key`，Key 留空则不变） |
| `POST` | `/api/ai/chat` | JWT | AI 对话；仅 admin 会获得设备控制工具 |
| `GET` | `/api/health` | 公开 | 健康检查 |

### 设备上报示例

```bash
curl -X POST http://localhost:3001/api/reports \
  -H "Authorization: Bearer esp32-classroom-token-2026" \
  -H "Content-Type: application/json" \
  -d '{
    "device_id": "classroom-01",
    "light1": 63,
    "light2": 35,
    "light1_adc": 2580,
    "light2_adc": 1430,
    "aqi": 78,
    "temperature": 25.6,
    "humidity": 58,
    "presence": true
  }'
```

---

## AI 环境助手

### 配置模型

以管理员登录，进入「设置 → AI 模型配置」，填写任意 **OpenAI 兼容**的 Chat Completions 接口：

```
Base URL: https://api.deepseek.com/v1     # 或 /chat/completions 完整地址
模型名称: deepseek-chat
API Key:  sk-...
```

API Key 以 AES-256-GCM 加密后存入 `ai_config` 表，界面仅返回脱敏值。

### 使用方式

1. 打开「AI 助手」页，**手动填写 ESP32 的内网 IP**（如 `192.168.1.88`），点击连接
2. 连接成功后展示当前传感器与执行器状态
3. 用自然语言描述需求，AI 会调用工具并直接请求设备

AI 可调用的工具：读取传感器、读取执行器状态、舵机角度、风扇方向与转速、三路 LED 亮度、蜂鸣器开关、恢复自动模式。设备接口定义见 [API-MontiClass.md](API-MontiClass.md)。

### 权限

| 角色 | AI 查询 | AI 控制设备 |
| --- | --- | --- |
| `admin` | ✅ | ✅ |
| `viewer` | ✅ | ❌（服务端不下发控制工具） |

### 注意事项

- AI 助手页由**浏览器直连** `http://<ESP32 IP>`，浏览器需与设备处于同一内网
- ESP32 固件需允许跨域（CORS），否则浏览器会拦截请求
- 若页面通过 HTTPS 打开，访问 `http://` 设备属于混合内容，会被浏览器拦截；内网使用建议走 HTTP
- AI 控制结果以设备实际返回为准，请谨慎操作执行器

---

## 部署

### 内网 / 本机

```bash
pnpm build
NODE_ENV=production pnpm start
```

### Vercel Serverless

- [api/index.ts](api/index.ts) 是唯一 Serverless 入口，[vercel.json](vercel.json) 将 `/api/*` 重写到该入口，其余路径回落到 SPA
- 需配置 `DATABASE_URL`、`JWT_SECRET` 等环境变量；冷启动会自动执行幂等迁移
- 若使用 Vercel，ESP32 上报需要服务端公网可达；而 AI 助手的设备直连仍要求浏览器处于教室内网

---

## 安全建议

- 首次部署后立即修改 `admin` 默认密码，并更换 `JWT_SECRET`、`INITIAL_DEVICE_TOKEN`
- `.env` 与真实密钥不要提交到版本库
- 设备 Token 泄露时在「设置」页立即轮换
- 生产环境请按需收紧 `CORS_ORIGIN`（当前实现为放开，便于内网开发）

---

## 贡献

欢迎提交 Issue 与 Pull Request。提交前请确保 `pnpm check` 与 `pnpm build` 通过，并遵循现有代码风格。

## 许可证

本项目基于 **[CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/deed.zh)**（Creative Commons Attribution-NonCommercial-ShareAlike 4.0 International）协议开源：

- **署名**：使用时需注明来源与作者
- **非商业性使用**：不得用于商业目的
- **相同方式共享**：修改后的作品需以相同协议分发

商业授权请联系仓库作者。完整协议文本见本仓库 [LICENSE](LICENSE)，或访问 <https://creativecommons.org/licenses/by-nc-sa/4.0/legalcode.zh-hans>。

## 致谢

- 客户端固件：[rukaax/MontiClass](https://github.com/rukaax/MontiClass)
- UI 图标：[Lucide](https://lucide.dev/)；图表：[Apache ECharts](https://echarts.apache.org/)
