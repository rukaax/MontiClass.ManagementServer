package mqtt

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"monticlass/backend/internal/config"
	"monticlass/backend/internal/model"
	"monticlass/backend/internal/store"
)

// 主题约定（全部 JSON）：
//
//	mc/{device}/report    设备 -> 平台，环境数据
//	mc/{device}/actuator  设备 -> 平台，执行器状态
//	mc/{device}/online    设备 -> 平台，retained 在线标记
//	mc/{device}/cmd       平台 -> 设备，控制指令
type Ingestor struct {
	st     *store.Store
	cfg    *config.Config
	client paho.Client

	mu        sync.Mutex
	buf       []model.Report
	stop      chan struct{}
	closeOnce sync.Once
}

func New(st *store.Store, cfg *config.Config) *Ingestor {
	return &Ingestor{st: st, cfg: cfg, buf: make([]model.Report, 0, 256), stop: make(chan struct{})}
}

func (i *Ingestor) Start(ctx context.Context) error {
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)

	opts := paho.NewClientOptions().
		AddBroker(i.cfg.MQTTURL).
		SetClientID("monticlass-backend-" + hex.EncodeToString(suffix)).
		SetUsername(i.cfg.MQTTUser).
		SetPassword(i.cfg.MQTTPass).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetCleanSession(true)

	opts.SetConnectionLostHandler(func(_ paho.Client, err error) {
		slog.Warn("MQTT 连接断开", "err", err)
	})
	opts.SetOnConnectHandler(func(c paho.Client) {
		slog.Info("MQTT 已连接", "broker", i.cfg.MQTTURL)
		i.subscribe(c)
	})

	i.client = paho.NewClient(opts)
	tok := i.client.Connect()
	if !tok.WaitTimeout(15 * time.Second) {
		return fmt.Errorf("MQTT 连接超时")
	}
	if err := tok.Error(); err != nil {
		return fmt.Errorf("MQTT 连接失败: %w", err)
	}

	go i.loop()
	return nil
}

func (i *Ingestor) subscribe(c paho.Client) {
	p := i.cfg.MQTTPrefix
	// 共享订阅：多个后端实例时消息只投给其中一个
	reportTopic := fmt.Sprintf("$share/backend/%s/+/report", p)
	if err := i.sub(c, reportTopic, 1, i.onReport); err != nil {
		slog.Error("订阅上报主题失败", "err", err)
	}
	if err := i.sub(c, fmt.Sprintf("%s/+/actuator", p), 1, i.onActuator); err != nil {
		slog.Error("订阅执行器主题失败", "err", err)
	}
	if err := i.sub(c, fmt.Sprintf("%s/+/online", p), 1, i.onOnline); err != nil {
		slog.Error("订阅在线主题失败", "err", err)
	}
	// 指令回执走普通订阅（不是共享订阅），否则多实例时回执可能投给没有该记录的实例
	if err := i.sub(c, fmt.Sprintf("%s/+/cmd_ack", p), 1, i.onCmdAck); err != nil {
		slog.Error("订阅回执主题失败", "err", err)
	}
}

func (i *Ingestor) onCmdAck(_ paho.Client, m paho.Message) {
	device := deviceFromTopic(m.Topic(), i.cfg.MQTTPrefix)
	var ack model.CommandAck
	if err := json.Unmarshal(m.Payload(), &ack); err != nil || ack.ID == "" {
		slog.Warn("回执解析失败", "topic", m.Topic())
		return
	}
	hit, err := i.st.AckCommand(context.Background(), device, ack)
	if err != nil {
		slog.Error("回执落库失败", "err", err)
		return
	}
	if !hit {
		slog.Warn("收到未知指令回执", "device", device, "cmd", ack.ID)
	}
}

func (i *Ingestor) sub(c paho.Client, topic string, qos byte, h paho.MessageHandler) error {
	tok := c.Subscribe(topic, qos, h)
	if !tok.WaitTimeout(10 * time.Second) {
		return fmt.Errorf("订阅 %s 超时", topic)
	}
	return tok.Error()
}

func (i *Ingestor) onReport(_ paho.Client, m paho.Message) {
	device := deviceFromTopic(m.Topic(), i.cfg.MQTTPrefix)
	if device == "" {
		return
	}
	var r model.Report
	if err := json.Unmarshal(m.Payload(), &r); err != nil {
		slog.Warn("上报 JSON 解析失败", "topic", m.Topic(), "err", err)
		return
	}
	if r.DeviceID == "" {
		r.DeviceID = device
	}
	if r.TS.IsZero() {
		r.TS = time.Now()
	}
	// 设备时钟跑偏时用服务端时间兜底，避免污染唯一索引
	if r.TS.After(time.Now().Add(5*time.Minute)) || r.TS.Before(time.Now().Add(-24*time.Hour)) {
		r.TS = time.Now()
	}

	i.mu.Lock()
	i.buf = append(i.buf, r)
	full := len(i.buf) >= 200
	i.mu.Unlock()

	if full {
		i.flush()
	}
}

func (i *Ingestor) onActuator(_ paho.Client, m paho.Message) {
	device := deviceFromTopic(m.Topic(), i.cfg.MQTTPrefix)
	var a model.ActuatorState
	if err := json.Unmarshal(m.Payload(), &a); err != nil {
		slog.Warn("执行器 JSON 解析失败", "err", err)
		return
	}
	if a.DeviceID == "" {
		a.DeviceID = device
	}
	if a.TS.IsZero() {
		a.TS = time.Now()
	}
	if err := i.st.UpsertActuator(context.Background(), a); err != nil {
		slog.Error("写入执行器状态失败", "err", err)
	}
}

func (i *Ingestor) onOnline(_ paho.Client, m paho.Message) {
	device := deviceFromTopic(m.Topic(), i.cfg.MQTTPrefix)
	if device == "" {
		return
	}
	if strings.TrimSpace(string(m.Payload())) == "1" {
		_ = i.st.MarkSeen(context.Background(), device)
	}
}

func (i *Ingestor) loop() {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			i.flush()
		case <-i.stop:
			i.flush()
			return
		}
	}
}

func (i *Ingestor) flush() {
	i.mu.Lock()
	if len(i.buf) == 0 {
		i.mu.Unlock()
		return
	}
	batch := i.buf
	i.buf = make([]model.Report, 0, 256)
	i.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := i.st.SaveReports(ctx, batch); err != nil {
		slog.Error("批量写入失败", "rows", len(batch), "err", err)
	}

	// 每台设备只对最后一条做阈值评估，避免重复查阈值
	last := make(map[string]model.Report, 4)
	for _, r := range batch {
		last[r.DeviceID] = r
	}
	for _, r := range last {
		i.st.EvaluateAlarms(ctx, r)
	}
}

// PublishCommand 向设备下发指令。
func (i *Ingestor) PublishCommand(device string, cmd model.ActuatorCommand) error {
	if i.client == nil || !i.client.IsConnected() {
		return fmt.Errorf("MQTT 未连接")
	}
	b, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	topic := fmt.Sprintf("%s/%s/cmd", i.cfg.MQTTPrefix, device)
	tok := i.client.Publish(topic, 1, false, b)
	if !tok.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("下发超时")
	}
	return tok.Error()
}

func (i *Ingestor) Close() {
	i.closeOnce.Do(func() {
		close(i.stop)
		if i.client != nil && i.client.IsConnected() {
			i.client.Disconnect(300)
		}
	})
}

func deviceFromTopic(topic, prefix string) string {
	parts := strings.Split(topic, "/")
	if len(parts) < 3 || parts[0] != prefix {
		return ""
	}
	return parts[1]
}
