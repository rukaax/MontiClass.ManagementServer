-- =====================================================================
-- 005：上报新增大气压 pressure（hPa）
--   设备侧可选字段，老设备不传时保持 NULL，不影响原有上报。
-- =====================================================================

ALTER TABLE reports ADD COLUMN IF NOT EXISTS pressure DOUBLE PRECISION;

COMMENT ON COLUMN reports.pressure IS '大气压，单位 hPa';
