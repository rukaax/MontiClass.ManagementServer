-- =====================================================================
-- 003：指令回执闭环 + 长期降采样 + 保留策略
-- 适用采样频率：单台 10 秒一条（每天 8640 行、每月约 26 万行）
-- =====================================================================

-- ---------------------------------------------------------------------
-- 1. 指令回执
--    command_id 对应下发 payload 里的 id，设备用 cmd_ack 回传
-- ---------------------------------------------------------------------
ALTER TABLE actuator_logs ADD COLUMN IF NOT EXISTS command_id TEXT;
ALTER TABLE actuator_logs ADD COLUMN IF NOT EXISTS ack_at     TIMESTAMPTZ;
ALTER TABLE actuator_logs ADD COLUMN IF NOT EXISTS latency_ms INTEGER;
ALTER TABLE actuator_logs ADD COLUMN IF NOT EXISTS error      TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS uq_actuator_logs_cmd
  ON actuator_logs (device_id, command_id)
  WHERE command_id IS NOT NULL;

-- ---------------------------------------------------------------------
-- 2. 分钟级降采样表
--    原始数据保留 RETAIN_DAYS 天后删除，更早的图表查询落到这张表
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS reports_1m (
    device_id   TEXT NOT NULL,
    bucket      TIMESTAMPTZ NOT NULL,
    light1      DOUBLE PRECISION,
    light2      DOUBLE PRECISION,
    light1_adc  DOUBLE PRECISION,
    light2_adc  DOUBLE PRECISION,
    aqi         DOUBLE PRECISION,
    temperature DOUBLE PRECISION,
    humidity    DOUBLE PRECISION,
    presence    DOUBLE PRECISION,
    fan_rpm     DOUBLE PRECISION,
    samples     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (device_id, bucket)
);
CREATE INDEX IF NOT EXISTS idx_reports_1m_bucket ON reports_1m (bucket DESC);

-- ---------------------------------------------------------------------
-- 3. 说明
--    降采样与清理由后端定时任务执行（store.AggregateAndRetain），
--    启动时跑一次，之后每 6 小时一次：
--      · 把「昨天 00:00 之前 2 天」的原始数据聚合进 reports_1m（幂等）
--      · 删除 RETAIN_DAYS 之前的原始数据
-- =====================================================================
