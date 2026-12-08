package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"time"

	"monticlass/backend/internal/config"
	"monticlass/backend/internal/model"
	"monticlass/backend/internal/store"
)

// 生成演示数据，方便在没有硬件/MQTT Broker 时查看界面效果。
// 数据写入 device=demo-01，可用 SQL 清理：
//
//	DELETE FROM reports WHERE device_id='demo-01';
//	DELETE FROM devices WHERE id='demo-01';
//	redis-cli --scan --pattern 'mc:*:demo-01*' | xargs -r redis-cli del
func main() {
	device := flag.String("device", "demo-01", "演示设备 ID")
	count := flag.Int("n", 60, "生成条数")
	interval := flag.Duration("i", 10*time.Second, "采样间隔（默认 10 秒）")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置错误: %v", err)
	}
	ctx := context.Background()
	st, err := store.New(ctx, cfg.PgURL, cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB, cfg.HotDays)
	if err != nil {
		log.Fatalf("连接存储失败: %v", err)
	}
	defer st.Close()

	now := time.Now()
	batch := make([]model.Report, 0, *count)
	for i := *count - 1; i >= 0; i-- {
		ts := now.Add(-time.Duration(i) * *interval)
		t := 24 + 3*math.Sin(float64(i)/9) + rand.Float64()*0.4
		h := 55 + 8*math.Sin(float64(i)/13) + rand.Float64()*2
		p := 1013 + 6*math.Sin(float64(i)/17) + rand.Float64()*0.8
		aqi := 70 + 25*math.Sin(float64(i)/11) + rand.Float64()*5
		l1 := 60 + 25*math.Sin(float64(i)/7)
		l2 := 45 + 20*math.Sin(float64(i)/8)
		adc1 := int(l1 / 100 * 4095)
		adc2 := int(l2 / 100 * 4095)
		aqiInt := int(aqi)
		fan := 900 + int(400*math.Sin(float64(i)/10))
		presence := true

		batch = append(batch, model.Report{
			DeviceID: *device, TS: ts,
			Light1: f(l1), Light2: f(l2), Light1ADC: &adc1, Light2ADC: &adc2,
			AQI: &aqiInt, Temperature: f(t), Humidity: f(h), Pressure: f(p),
			Presence: &presence, FanRPM: &fan,
		})
	}

	if err := st.SaveReports(ctx, batch); err != nil {
		log.Fatalf("写入失败: %v", err)
	}
	_ = st.UpsertDevice(ctx, model.Device{
		ID: *device, Name: "演示教室", Location: "演示用途，可删除", Model: "virtual",
	})
	_ = st.UpsertActuator(ctx, model.ActuatorState{
		DeviceID: *device, TS: now,
		LED1: i(64), LED2: i(48), LED3: i(56),
		FanPercent: i(42), FanRPM: i(1180), ServoAngle: i(90), Buzzer: b(false),
	})
	fmt.Printf("已写入 %d 条演示数据 → %s（间隔 %s）\n", len(batch), *device, *interval)
}

func f(v float64) *float64 { return &v }
func i(v int) *int         { return &v }
func b(v bool) *bool       { return &v }
