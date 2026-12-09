-- 设备执行器状态增加 AI 决策模式标记
ALTER TABLE actuator_states
    ADD COLUMN IF NOT EXISTS ai_decision BOOLEAN NOT NULL DEFAULT false;
