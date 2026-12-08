package store

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"monticlass/backend/internal/model"
)

const seenTTL = 30 * time.Second

// SaveReports 双写：Redis（热，保留 7 天）+ PostgreSQL（全量冷存）。
// Redis 侧用管道批量提交，PG 侧用 batch 保证同一采样只写一次。
func (s *Store) SaveReports(ctx context.Context, rs []model.Report) error {
	if len(rs) == 0 {
		return nil
	}

	pipe := s.RDB.Pipeline()
	for i := range rs {
		r := rs[i]
		ms := r.TS.UnixMilli()
		b, err := json.Marshal(r)
		if err != nil {
			continue
		}
		pipe.ZAdd(ctx, keyReports(r.DeviceID), redis.Z{Score: float64(ms), Member: b})
		pipe.Set(ctx, keyLatest(r.DeviceID), b, time.Duration(s.HotDays+1)*24*time.Hour)
		pipe.Set(ctx, keySeen(r.DeviceID), ms, seenTTL)
		pipe.SAdd(ctx, keyDevices, r.DeviceID)
	}
	// 只保留热窗口内的点，早于窗口的直接裁掉
	cutoffMS := s.HotCutoff().UnixMilli()
	for _, d := range uniqueDevices(rs) {
		pipe.ZRemRangeByScore(ctx, keyReports(d), "-inf", strconv.FormatInt(cutoffMS, 10))
		pipe.Expire(ctx, keyReports(d), time.Duration(s.HotDays+1)*24*time.Hour)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}

	batch := &pgx.Batch{}
	const q = `INSERT INTO reports
	  (device_id, ts, light1, light2, light1_adc, light2_adc, aqi, temperature, humidity, pressure, presence, fan_rpm)
	  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	  ON CONFLICT (device_id, ts) DO NOTHING`
	for _, r := range rs {
		batch.Queue(q, r.DeviceID, r.TS, r.Light1, r.Light2, r.Light1ADC, r.Light2ADC,
			r.AQI, r.Temperature, r.Humidity, r.Pressure, r.Presence, r.FanRPM)
	}
	br := s.PG.SendBatch(ctx, batch)
	defer br.Close()
	for range rs {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}

	// 设备表只做轻量更新，避免每秒都打一次 UPDATE
	last := rs[len(rs)-1]
	_, _ = s.PG.Exec(ctx,
		`INSERT INTO devices (id, name, online, last_seen) VALUES ($1, $1, TRUE, $2)
		 ON CONFLICT (id) DO UPDATE SET online = TRUE, last_seen = EXCLUDED.last_seen`,
		last.DeviceID, last.TS)
	return nil
}

func uniqueDevices(rs []model.Report) []string {
	m := make(map[string]struct{}, len(rs))
	out := make([]string, 0, len(m))
	for _, r := range rs {
		if _, ok := m[r.DeviceID]; ok {
			continue
		}
		m[r.DeviceID] = struct{}{}
		out = append(out, r.DeviceID)
	}
	return out
}

// Latest 优先读 Redis，缺失时回落到 PG。
func (s *Store) Latest(ctx context.Context, device string) (*model.Report, error) {
	b, err := s.RDB.Get(ctx, keyLatest(device)).Bytes()
	if err == nil {
		var r model.Report
		if json.Unmarshal(b, &r) == nil {
			return &r, nil
		}
	}
	return s.latestPG(ctx, device)
}

func (s *Store) latestPG(ctx context.Context, device string) (*model.Report, error) {
	const q = `SELECT device_id, ts, light1, light2, light1_adc, light2_adc, aqi,
	                  temperature, humidity, pressure, presence, fan_rpm
	             FROM reports WHERE device_id = $1 ORDER BY ts DESC LIMIT 1`
	r, err := scanReport(s.PG.QueryRow(ctx, q, device))
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func scanReport(row pgx.Row) (model.Report, error) {
	var r model.Report
	err := row.Scan(&r.DeviceID, &r.TS, &r.Light1, &r.Light2, &r.Light1ADC, &r.Light2ADC,
		&r.AQI, &r.Temperature, &r.Humidity, &r.Pressure, &r.Presence, &r.FanRPM)
	return r, err
}

func scanReports(rows pgx.Rows) ([]model.Report, error) {
	defer rows.Close()
	out := make([]model.Report, 0, 256)
	for rows.Next() {
		var r model.Report
		if err := rows.Scan(&r.DeviceID, &r.TS, &r.Light1, &r.Light2, &r.Light1ADC, &r.Light2ADC,
			&r.AQI, &r.Temperature, &r.Humidity, &r.Pressure, &r.Presence, &r.FanRPM); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const reportCols = `device_id, ts, light1, light2, light1_adc, light2_adc, aqi,
                    temperature, humidity, pressure, presence, fan_rpm`

// Range 按时间范围取点：热窗口走 Redis，超出窗口的部分走 PG，边界处去重合并。
func (s *Store) Range(ctx context.Context, device string, from, to time.Time) ([]model.Report, string) {
	cutoff := s.HotCutoff()
	out := make([]model.Report, 0, 512)
	source := "pg"

	if from.Before(cutoff) {
		end := to
		if end.After(cutoff) {
			end = cutoff
		}
		if rows, err := s.rangePG(ctx, device, from, end); err == nil {
			out = append(out, rows...)
		}
	}

	if !to.Before(cutoff) {
		start := from
		if start.Before(cutoff) {
			start = cutoff
		}
		if rows, err := s.rangeRedis(ctx, device, start, to); err == nil {
			out = append(out, rows...)
			source = "redis"
			if from.Before(cutoff) {
				source = "redis+pg"
			}
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].TS.Before(out[j].TS) })
	// 边界重复点去重
	dedup := out[:0]
	var lastTS time.Time
	for _, r := range out {
		if r.TS.Equal(lastTS) {
			continue
		}
		dedup = append(dedup, r)
		lastTS = r.TS
	}
	return dedup, source
}

func (s *Store) rangePG(ctx context.Context, device string, from, to time.Time) ([]model.Report, error) {
	// PostgreSQL 保存全量原始数据，任何时间范围都直接查这张表
	q := `SELECT ` + reportCols + ` FROM reports
	       WHERE device_id = $1 AND ts >= $2 AND ts < $3 ORDER BY ts ASC`
	rows, err := s.PG.Query(ctx, q, device, from, to)
	if err != nil {
		return nil, err
	}
	return scanReports(rows)
}

func (s *Store) rangeRedis(ctx context.Context, device string, from, to time.Time) ([]model.Report, error) {
	vals, err := s.RDB.ZRangeByScore(ctx, keyReports(device), &redis.ZRangeBy{
		Min: strconv.FormatInt(from.UnixMilli(), 10),
		Max: strconv.FormatInt(to.UnixMilli(), 10),
	}).Result()
	if err != nil {
		return nil, err
	}
	out := make([]model.Report, 0, len(vals))
	for _, v := range vals {
		var r model.Report
		if json.Unmarshal([]byte(v), &r) == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

// History 分页读历史（PG 全量，故任何时间段都可用）。
func (s *Store) History(ctx context.Context, device string, from, to *time.Time, page, size int) ([]model.Report, int64, error) {
	where := `WHERE ($1 = '' OR device_id = $1)`
	args := []any{device}
	if from != nil {
		args = append(args, *from)
		where += ` AND ts >= $` + strconv.Itoa(len(args))
	}
	if to != nil {
		args = append(args, *to)
		where += ` AND ts < $` + strconv.Itoa(len(args))
	}

	var total int64
	if err := s.PG.QueryRow(ctx, `SELECT count(*) FROM reports `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, size, (page-1)*size)
	q := `SELECT ` + reportCols + ` FROM reports ` + where +
		` ORDER BY ts DESC LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	rows, err := s.PG.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := scanReports(rows)
	return list, total, err
}

type Point struct {
	T int64    `json:"t"`
	V *float64 `json:"v"`
}

var metricColumns = map[string]string{
	"light1": "light1", "light2": "light2", "light1_adc": "light1_adc",
	"light2_adc": "light2_adc", "aqi": "aqi", "temperature": "temperature",
	"humidity": "humidity", "pressure": "pressure", "presence": "(presence::int)", "fan_rpm": "fan_rpm",
}

// Series 给图表用：返回 {t,v} 序列，点数超过 maxPoints 时按时间桶取均值。
func (s *Store) Series(ctx context.Context, device, metric string, from, to time.Time, maxPoints int) ([]Point, string, bool) {
	if _, ok := metricColumns[metric]; !ok {
		return nil, "", false
	}
	list, source := s.Range(ctx, device, from, to)

	pts := make([]Point, 0, len(list))
	for i := range list {
		r := list[i]
		var v *float64
		switch metric {
		case "light1":
			v = r.Light1
		case "light2":
			v = r.Light2
		case "aqi":
			if r.AQI != nil {
				f := float64(*r.AQI)
				v = &f
			}
		case "temperature":
			v = r.Temperature
		case "humidity":
			v = r.Humidity
		case "pressure":
			v = r.Pressure
		case "fan_rpm":
			if r.FanRPM != nil {
				f := float64(*r.FanRPM)
				v = &f
			}
		case "light1_adc":
			if r.Light1ADC != nil {
				f := float64(*r.Light1ADC)
				v = &f
			}
		case "light2_adc":
			if r.Light2ADC != nil {
				f := float64(*r.Light2ADC)
				v = &f
			}
		case "presence":
			if r.Presence != nil {
				f := 0.0
				if *r.Presence {
					f = 1
				}
				v = &f
			}
		}
		pts = append(pts, Point{T: r.TS.UnixMilli(), V: v})
	}

	if maxPoints > 0 && len(pts) > maxPoints {
		pts = downsample(pts, maxPoints)
	}
	return pts, source, true
}

func downsample(pts []Point, maxPoints int) []Point {
	bucket := int64((pts[len(pts)-1].T - pts[0].T) / int64(maxPoints))
	if bucket <= 0 {
		bucket = 1000
	}
	out := make([]Point, 0, maxPoints)
	var curT int64
	var sum float64
	var n int
	flush := func() {
		if n > 0 {
			avg := sum / float64(n)
			out = append(out, Point{T: curT, V: &avg})
		}
		sum, n = 0, 0
	}
	curT = pts[0].T / bucket * bucket
	for _, p := range pts {
		b := p.T / bucket * bucket
		if b != curT {
			flush()
			curT = b
		}
		if p.V != nil {
			sum += *p.V
			n++
		}
	}
	flush()
	return out
}
