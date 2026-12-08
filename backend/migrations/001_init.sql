-- =====================================================================
-- MontiClass 初始化脚本（PostgreSQL 14+）
--   psql "postgresql://.../monticlass" -f migrations/001_init.sql
-- 全部语句幂等，可重复执行。
-- =====================================================================
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------------------------------------------------------------------
-- 设备
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS devices (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL DEFAULT '',
    location    TEXT NOT NULL DEFAULT '',
    model       TEXT NOT NULL DEFAULT '',
    firmware    TEXT NOT NULL DEFAULT '',
    online      BOOLEAN NOT NULL DEFAULT FALSE,
    last_seen   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- 环境数据上报（冷数据，7 天以内主要从 Redis 读）
--   相比旧库新增 fan_rpm；数值统一用 double precision，避免 numeric 转换成本
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS reports (
    id           BIGSERIAL PRIMARY KEY,
    device_id    TEXT NOT NULL,
    ts           TIMESTAMPTZ NOT NULL,
    light1       DOUBLE PRECISION,
    light2       DOUBLE PRECISION,
    light1_adc   INTEGER,
    light2_adc   INTEGER,
    aqi          INTEGER,
    temperature  DOUBLE PRECISION,
    humidity     DOUBLE PRECISION,
    pressure     DOUBLE PRECISION,
    presence     BOOLEAN,
    fan_rpm      INTEGER,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (device_id, ts)
);
CREATE INDEX IF NOT EXISTS idx_reports_device_ts ON reports (device_id, ts DESC);
CREATE INDEX IF NOT EXISTS idx_reports_ts        ON reports (ts DESC);

-- ---------------------------------------------------------------------
-- 执行器当前状态（每设备一行，UPSERT）
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS actuator_states (
    device_id   TEXT PRIMARY KEY,
    ts          TIMESTAMPTZ NOT NULL DEFAULT now(),
    led1        SMALLINT,
    led2        SMALLINT,
    led3        SMALLINT,
    fan_percent SMALLINT,
    fan_rpm     INTEGER,
    servo_angle SMALLINT,
    buzzer      BOOLEAN,
    manual      BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- 执行器控制记录（谁在什么时候下发了什么）
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS actuator_logs (
    id         BIGSERIAL PRIMARY KEY,
    device_id  TEXT NOT NULL,
    ts         TIMESTAMPTZ NOT NULL DEFAULT now(),
    source     TEXT NOT NULL DEFAULT 'web',      -- web / mqtt / schedule
    operator   TEXT NOT NULL DEFAULT '',
    command    JSONB NOT NULL,
    result     TEXT NOT NULL DEFAULT 'sent'      -- sent / acked / failed
);
CREATE INDEX IF NOT EXISTS idx_actuator_logs_ts ON actuator_logs (ts DESC);

-- ---------------------------------------------------------------------
-- 报警日志
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS alarm_logs (
    id            BIGSERIAL PRIMARY KEY,
    device_id     TEXT NOT NULL,
    metric        TEXT NOT NULL,
    level         TEXT NOT NULL DEFAULT 'warn',  -- info / warn / critical
    value         DOUBLE PRECISION,
    threshold_min DOUBLE PRECISION,
    threshold_max DOUBLE PRECISION,
    message       TEXT NOT NULL DEFAULT '',
    resolved      BOOLEAN NOT NULL DEFAULT FALSE,
    ts            TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_alarm_logs_ts ON alarm_logs (ts DESC);

-- ---------------------------------------------------------------------
-- 操作日志（用户 & 系统动作）
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS operation_logs (
    id       BIGSERIAL PRIMARY KEY,
    user_id  BIGINT,
    username TEXT NOT NULL DEFAULT '',
    action   TEXT NOT NULL,
    target   TEXT NOT NULL DEFAULT '',
    detail   JSONB,
    ip       TEXT NOT NULL DEFAULT '',
    ts       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_operation_logs_ts ON operation_logs (ts DESC);

-- ---------------------------------------------------------------------
-- 用户与权限
--   role: admin 全部 / operator 可下发与运维 / viewer 只读
--   permissions 存放细粒度授权，如 ["device:write","user:read"]
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL DEFAULT '',
    display_name  TEXT NOT NULL DEFAULT '',
    email         TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'viewer',
    permissions   JSONB NOT NULL DEFAULT '[]'::jsonb,
    disabled      BOOLEAN NOT NULL DEFAULT FALSE,
    oidc_subject  TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- 报警阈值
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS thresholds (
    id           BIGSERIAL PRIMARY KEY,
    metric       TEXT UNIQUE NOT NULL,
    min_value    DOUBLE PRECISION,
    max_value    DOUBLE PRECISION,
    duration_sec INTEGER NOT NULL DEFAULT 0,     -- 持续超过多少秒才报警
    enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- 系统设置（连接器等可热更新的配置）
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- OIDC SSO 配置（单行）
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS oidc_config (
    id            SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    issuer        TEXT NOT NULL DEFAULT '',
    client_id     TEXT NOT NULL DEFAULT '',
    client_secret TEXT NOT NULL DEFAULT '',
    redirect_url  TEXT NOT NULL DEFAULT '',
    scopes        TEXT NOT NULL DEFAULT 'openid profile email',
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO oidc_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- ---------------------------------------------------------------------
-- 初始化数据
-- ---------------------------------------------------------------------
INSERT INTO users (username, password_hash, display_name, role, permissions)
VALUES ('admin', crypt('admin', gen_salt('bf', 10)), '系统管理员', 'admin',
        '["*"]'::jsonb)
ON CONFLICT (username) DO NOTHING;

INSERT INTO thresholds (metric, min_value, max_value, duration_sec, enabled) VALUES
    ('temperature', 5,   35,  30, TRUE),
    ('humidity',    20,  80,  30, TRUE),
    ('aqi',         0,   150, 10, TRUE),
    ('light1',      0,   100, 10, FALSE),
    ('light2',      0,   100, 10, FALSE),
    ('fan_rpm',     0,   3000, 10, FALSE)
ON CONFLICT (metric) DO NOTHING;

INSERT INTO settings (key, value) VALUES
    ('mqtt_public', '{"url":"auto","username":"web","password":""}'::jsonb),
    ('app_public',  '{"site_name":"MontiClass","refresh_ms":5000}'::jsonb)
ON CONFLICT (key) DO NOTHING;

INSERT INTO devices (id, name, location, model)
VALUES ('classroom-01', '智能教室 01', '教学楼 A-301', 'ESP32-S3')
ON CONFLICT (id) DO NOTHING;
