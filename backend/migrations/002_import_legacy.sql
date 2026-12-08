-- =====================================================================
-- 从旧库导入历史数据（只在第一次迁移时执行一次）
-- 旧表 device_reports 存在时自动搬运；不存在则跳过，不会报错。
-- =====================================================================
DO $$
DECLARE
    moved BIGINT;
BEGIN
    IF to_regclass('public.device_reports') IS NULL THEN
        RAISE NOTICE '旧表 device_reports 不存在，跳过导入';
        RETURN;
    END IF;

    INSERT INTO reports (device_id, ts, light1, light2, light1_adc, light2_adc,
                         aqi, temperature, humidity, presence)
    SELECT device_id,
           reported_at,
           light1, light2, light1_adc, light2_adc,
           aqi, temperature, humidity, presence
      FROM device_reports
     WHERE device_id IS NOT NULL
    ON CONFLICT (device_id, ts) DO NOTHING;

    GET DIAGNOSTICS moved = ROW_COUNT;
    RAISE NOTICE '旧库导入完成，新增 % 行', moved;

    -- 让 devices 表里有历史数据的设备也出现
    INSERT INTO devices (id, name, last_seen)
    SELECT device_id, device_id, MAX(reported_at)
      FROM device_reports
     GROUP BY device_id
    ON CONFLICT (id) DO UPDATE SET last_seen = GREATEST(devices.last_seen, EXCLUDED.last_seen);
END $$;
