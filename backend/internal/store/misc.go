package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"monticlass/backend/internal/model"
)

// ---------------- 阈值 ----------------

const thresholdCols = `id, metric, min_value, max_value, duration_sec, enabled, updated_at`

func (s *Store) ListThresholds(ctx context.Context) ([]model.Threshold, error) {
	rows, err := s.PG.Query(ctx, `SELECT `+thresholdCols+` FROM thresholds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Threshold, 0, 8)
	for rows.Next() {
		var t model.Threshold
		if err := rows.Scan(&t.ID, &t.Metric, &t.MinValue, &t.MaxValue,
			&t.DurationSec, &t.Enabled, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpsertThreshold(ctx context.Context, t model.Threshold) error {
	_, err := s.PG.Exec(ctx, `
	  INSERT INTO thresholds (metric, min_value, max_value, duration_sec, enabled, updated_at)
	  VALUES ($1,$2,$3,$4,$5, now())
	  ON CONFLICT (metric) DO UPDATE SET
	    min_value = EXCLUDED.min_value,
	    max_value = EXCLUDED.max_value,
	    duration_sec = EXCLUDED.duration_sec,
	    enabled = EXCLUDED.enabled,
	    updated_at = now()`,
		t.Metric, t.MinValue, t.MaxValue, t.DurationSec, t.Enabled)
	return err
}

func (s *Store) DeleteThreshold(ctx context.Context, id int64) error {
	_, err := s.PG.Exec(ctx, `DELETE FROM thresholds WHERE id = $1`, id)
	return err
}

// ---------------- 设置 ----------------

func (s *Store) GetSetting(ctx context.Context, key string) (json.RawMessage, error) {
	var raw []byte
	err := s.PG.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, key).Scan(&raw)
	return json.RawMessage(raw), err
}

func (s *Store) SetSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.PG.Exec(ctx, `
	  INSERT INTO settings (key, value, updated_at) VALUES ($1,$2,now())
	  ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, b)
	return err
}

// ---------------- OIDC ----------------

func (s *Store) GetOIDC(ctx context.Context) (model.OIDCConfig, error) {
	var c model.OIDCConfig
	err := s.PG.QueryRow(ctx, `
	  SELECT enabled, issuer, client_id, client_secret, redirect_url, scopes
	    FROM oidc_config WHERE id = 1`).
		Scan(&c.Enabled, &c.Issuer, &c.ClientID, &c.ClientSecret, &c.RedirectURL, &c.Scopes)
	return c, err
}

func (s *Store) SaveOIDC(ctx context.Context, c model.OIDCConfig) error {
	_, err := s.PG.Exec(ctx, `
	  UPDATE oidc_config SET enabled=$1, issuer=$2, client_id=$3, client_secret=$4,
	         redirect_url=$5, scopes=$6, updated_at=now() WHERE id=1`,
		c.Enabled, c.Issuer, c.ClientID, c.ClientSecret, c.RedirectURL, c.Scopes)
	return err
}

// ---------------- 日志 ----------------

func (s *Store) InsertOperationLog(ctx context.Context, l model.OperationLog) {
	b, _ := json.Marshal(l.Detail)
	_, _ = s.PG.Exec(ctx, `
	  INSERT INTO operation_logs (user_id, username, action, target, detail, ip)
	  VALUES ($1,$2,$3,$4,$5,$6)`, l.UserID, l.Username, l.Action, l.Target, b, l.IP)
}

func (s *Store) ListOperationLogs(ctx context.Context, limit int) ([]model.OperationLog, error) {
	rows, err := s.PG.Query(ctx, `
	  SELECT id, user_id, username, action, target, detail, ip, ts
	    FROM operation_logs ORDER BY ts DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.OperationLog, 0, limit)
	for rows.Next() {
		var l model.OperationLog
		var raw []byte
		if err := rows.Scan(&l.ID, &l.UserID, &l.Username, &l.Action, &l.Target, &raw, &l.IP, &l.TS); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &l.Detail)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ListAlarms(ctx context.Context, device string, limit int) ([]model.AlarmLog, error) {
	rows, err := s.PG.Query(ctx, `
	  SELECT id, device_id, metric, level, value, threshold_min, threshold_max, message, resolved, ts
	    FROM alarm_logs WHERE ($1 = '' OR device_id = $1)
	   ORDER BY ts DESC LIMIT $2`, device, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AlarmLog, 0, limit)
	for rows.Next() {
		var a model.AlarmLog
		if err := rows.Scan(&a.ID, &a.DeviceID, &a.Metric, &a.Level, &a.Value,
			&a.ThresholdMin, &a.ThresholdMax, &a.Message, &a.Resolved, &a.TS); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------------- 报警评估 ----------------
// 规则：值越界后必须连续持续 duration_sec 秒才落一条报警；
// 恢复时把该设备的未解决报警标记为已恢复。状态存在 Redis，重启不丢。

func metricValue(r model.Report, metric string) *float64 {
	switch metric {
	case "temperature":
		return r.Temperature
	case "humidity":
		return r.Humidity
	case "pressure":
		return r.Pressure
	case "light1":
		return r.Light1
	case "light2":
		return r.Light2
	case "aqi":
		if r.AQI != nil {
			v := float64(*r.AQI)
			return &v
		}
	case "fan_rpm":
		if r.FanRPM != nil {
			v := float64(*r.FanRPM)
			return &v
		}
	}
	return nil
}

func (s *Store) EvaluateAlarms(ctx context.Context, r model.Report) {
	ths, err := s.ListThresholds(ctx)
	if err != nil {
		return
	}
	for _, t := range ths {
		if !t.Enabled {
			continue
		}
		v := metricValue(r, t.Metric)
		if v == nil {
			continue
		}
		breach := (t.MaxValue != nil && *v > *t.MaxValue) || (t.MinValue != nil && *v < *t.MinValue)
		stateKey := fmt.Sprintf("mc:alarm:%s:%s", r.DeviceID, t.Metric)
		firedKey := stateKey + ":fired"

		if breach {
			set, _ := s.RDB.SetNX(ctx, stateKey, time.Now().UnixMilli(), 24*time.Hour).Result()
			if set {
				continue // 本轮刚开始越界，等持续时间满足
			}
			startMS, _ := s.RDB.Get(ctx, stateKey).Int64()
			if time.Since(time.UnixMilli(startMS)) < time.Duration(t.DurationSec)*time.Second {
				continue
			}
			// 每次越界只落一条
			if ok, _ := s.RDB.SetNX(ctx, firedKey, 1, 24*time.Hour).Result(); !ok {
				continue
			}
			level := "warn"
			if t.MaxValue != nil && *v > *t.MaxValue*1.2 {
				level = "critical"
			}
			msg := fmt.Sprintf("%s 越界：当前 %.1f", t.Metric, *v)
			_, _ = s.PG.Exec(ctx, `
			  INSERT INTO alarm_logs (device_id, metric, level, value, threshold_min, threshold_max, message)
			  VALUES ($1,$2,$3,$4,$5,$6,$7)`,
				r.DeviceID, t.Metric, level, *v, t.MinValue, t.MaxValue, msg)
		} else {
			if n, _ := s.RDB.Del(ctx, firedKey).Result(); n > 0 {
				_, _ = s.PG.Exec(ctx, `
				  UPDATE alarm_logs SET resolved = TRUE
				   WHERE device_id = $1 AND metric = $2 AND resolved = FALSE`, r.DeviceID, t.Metric)
			}
			s.RDB.Del(ctx, stateKey)
		}
	}
}
