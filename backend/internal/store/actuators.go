package store

import (
	"context"
	"encoding/json"

	"monticlass/backend/internal/model"
)

const actuatorCols = `device_id, ts, led1, led2, led3, fan_percent, fan_rpm, servo_angle,
                      buzzer, manual, ai_decision, updated_at`

func (s *Store) GetActuator(ctx context.Context, device string) (*model.ActuatorState, error) {
	var a model.ActuatorState
	err := s.PG.QueryRow(ctx, `SELECT `+actuatorCols+` FROM actuator_states WHERE device_id = $1`, device).
		Scan(&a.DeviceID, &a.TS, &a.LED1, &a.LED2, &a.LED3, &a.FanPercent, &a.FanRPM,
			&a.ServoAngle, &a.Buzzer, &a.Manual, &a.AIDecision, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UpsertActuator 设备上报的执行器状态或下发后的预期状态。
// 用 COALESCE 保证「只上报了部分字段」时不会把其他字段清空。
func (s *Store) UpsertActuator(ctx context.Context, a model.ActuatorState) error {
	_, err := s.PG.Exec(ctx, `
	  INSERT INTO actuator_states
	    (device_id, ts, led1, led2, led3, fan_percent, fan_rpm, servo_angle, buzzer, manual,
	     ai_decision, updated_at)
	  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, now())
	  ON CONFLICT (device_id) DO UPDATE SET
	    ts = EXCLUDED.ts,
	    led1 = COALESCE(EXCLUDED.led1, actuator_states.led1),
	    led2 = COALESCE(EXCLUDED.led2, actuator_states.led2),
	    led3 = COALESCE(EXCLUDED.led3, actuator_states.led3),
	    fan_percent = COALESCE(EXCLUDED.fan_percent, actuator_states.fan_percent),
	    fan_rpm = COALESCE(EXCLUDED.fan_rpm, actuator_states.fan_rpm),
	    servo_angle = COALESCE(EXCLUDED.servo_angle, actuator_states.servo_angle),
	    buzzer = COALESCE(EXCLUDED.buzzer, actuator_states.buzzer),
	    manual = EXCLUDED.manual,
	    ai_decision = EXCLUDED.ai_decision,
	    updated_at = now()`,
		a.DeviceID, a.TS, a.LED1, a.LED2, a.LED3, a.FanPercent, a.FanRPM,
		a.ServoAngle, a.Buzzer, a.Manual, a.AIDecision)
	return err
}

func (s *Store) InsertActuatorLog(ctx context.Context, l model.ActuatorLog) error {
	b, _ := json.Marshal(l.Command)
	_, err := s.PG.Exec(ctx, `
	  INSERT INTO actuator_logs (device_id, ts, source, operator, command, result, command_id)
	  VALUES ($1, now(), $2, $3, $4, $5, NULLIF($6,''))`,
		l.DeviceID, l.Source, l.Operator, b, l.Result, l.CommandID)
	return err
}

// AckCommand 处理设备回执：sent → acked / failed，并记录端到端延迟。
// 找不到对应 command_id 时静默忽略（重复回执或过期指令）。
func (s *Store) AckCommand(ctx context.Context, device string, ack model.CommandAck) (bool, error) {
	res := "acked"
	if !ack.OK {
		res = "failed"
	}
	tag, err := s.PG.Exec(ctx, `
	  UPDATE actuator_logs
	     SET result = $3,
	         ack_at = now(),
	         latency_ms = GREATEST(0, (EXTRACT(EPOCH FROM (now() - ts)) * 1000)::int),
	         error = NULLIF($4,'')
	   WHERE device_id = $1 AND command_id = $2`,
		device, ack.ID, res, ack.Err)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ListActuatorLogs(ctx context.Context, device string, limit int) ([]model.ActuatorLog, error) {
	rows, err := s.PG.Query(ctx, `
	  SELECT id, device_id, ts, source, operator, command, result,
	         COALESCE(command_id,''), ack_at, latency_ms, COALESCE(error,'')
	    FROM actuator_logs
	   WHERE ($1 = '' OR device_id = $1)
	   ORDER BY ts DESC LIMIT $2`, device, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.ActuatorLog, 0, limit)
	for rows.Next() {
		var l model.ActuatorLog
		var raw []byte
		if err := rows.Scan(&l.ID, &l.DeviceID, &l.TS, &l.Source, &l.Operator, &raw, &l.Result,
			&l.CommandID, &l.AckAt, &l.LatencyMS, &l.Error); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &l.Command)
		out = append(out, l)
	}
	return out, rows.Err()
}
