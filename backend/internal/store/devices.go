package store

import (
	"context"
	"time"

	"monticlass/backend/internal/model"
)

const deviceCols = `id, name, location, model, firmware, online, last_seen, created_at`

func (s *Store) ListDevices(ctx context.Context) ([]model.Device, error) {
	rows, err := s.PG.Query(ctx, `SELECT `+deviceCols+` FROM devices ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]model.Device, 0, 8)
	for rows.Next() {
		var d model.Device
		if err := rows.Scan(&d.ID, &d.Name, &d.Location, &d.Model, &d.Firmware,
			&d.Online, &d.LastSeen, &d.CreatedAt); err != nil {
			return nil, err
		}
		// 在线判定以 Redis 心跳为准，比 PG 里的布尔值实时
		if n, _ := s.RDB.Exists(ctx, keySeen(d.ID)).Result(); n > 0 {
			d.Online = true
			if ms, err := s.RDB.Get(ctx, keySeen(d.ID)).Int64(); err == nil {
				t := time.UnixMilli(ms)
				d.LastSeen = &t
			}
		} else {
			d.Online = false
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (s *Store) GetDevice(ctx context.Context, id string) (*model.Device, error) {
	var d model.Device
	err := s.PG.QueryRow(ctx, `SELECT `+deviceCols+` FROM devices WHERE id = $1`, id).
		Scan(&d.ID, &d.Name, &d.Location, &d.Model, &d.Firmware, &d.Online, &d.LastSeen, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	if n, _ := s.RDB.Exists(ctx, keySeen(id)).Result(); n > 0 {
		d.Online = true
	}
	return &d, nil
}

func (s *Store) UpsertDevice(ctx context.Context, d model.Device) error {
	_, err := s.PG.Exec(ctx, `
	  INSERT INTO devices (id, name, location, model, firmware)
	  VALUES ($1,$2,$3,$4,$5)
	  ON CONFLICT (id) DO UPDATE SET
	    name = COALESCE(NULLIF(EXCLUDED.name,''), devices.name),
	    location = COALESCE(NULLIF(EXCLUDED.location,''), devices.location),
	    model = COALESCE(NULLIF(EXCLUDED.model,''), devices.model),
	    firmware = COALESCE(NULLIF(EXCLUDED.firmware,''), devices.firmware)`,
		d.ID, d.Name, d.Location, d.Model, d.Firmware)
	return err
}

func (s *Store) DeleteDevice(ctx context.Context, id string) error {
	_, err := s.PG.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	return err
}

type Overview struct {
	Devices      int `json:"devices"`
	Online       int `json:"online"`
	TodayReports int `json:"today_reports"`
	ActiveAlarms int `json:"active_alarms"`
}

func (s *Store) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	if err := s.PG.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&o.Devices); err != nil {
		return o, err
	}
	if err := s.PG.QueryRow(ctx, `SELECT count(*) FROM alarm_logs WHERE resolved = FALSE`).Scan(&o.ActiveAlarms); err != nil {
		return o, err
	}
	if err := s.PG.QueryRow(ctx,
		`SELECT count(*) FROM reports WHERE ts >= date_trunc('day', now())`).Scan(&o.TodayReports); err != nil {
		return o, err
	}
	ids, err := s.RDB.SMembers(ctx, keyDevices).Result()
	if err == nil {
		for _, id := range ids {
			if n, _ := s.RDB.Exists(ctx, keySeen(id)).Result(); n > 0 {
				o.Online++
			}
		}
	}
	return o, nil
}
