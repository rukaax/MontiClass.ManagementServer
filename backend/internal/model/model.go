package model

import (
	"encoding/json"
	"time"
)

// Report 一条环境采样。指针字段用于区分「没有数据」与「值为 0」。
type Report struct {
	DeviceID    string    `json:"device_id"`
	TS          time.Time `json:"ts"`
	Light1      *float64  `json:"light1"`
	Light2      *float64  `json:"light2"`
	Light1ADC   *int      `json:"light1_adc"`
	Light2ADC   *int      `json:"light2_adc"`
	AQI         *int      `json:"aqi"`
	Temperature *float64  `json:"temperature"`
	Humidity    *float64  `json:"humidity"`
	Pressure    *float64  `json:"pressure"`
	Presence    *bool     `json:"presence"`
	FanRPM      *int      `json:"fan_rpm"`
}

type Device struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Location  string     `json:"location"`
	Model     string     `json:"model"`
	Firmware  string     `json:"firmware"`
	Online    bool       `json:"online"`
	LastSeen  *time.Time `json:"last_seen"`
	CreatedAt time.Time  `json:"created_at"`
}

type DeviceStatus struct {
	Device
	Latest   *Report        `json:"latest"`
	Actuator *ActuatorState `json:"actuator"`
}

// ActuatorState 执行器当前状态（设备上报 or 平台下发后的结果）
type ActuatorState struct {
	DeviceID   string    `json:"device_id"`
	TS         time.Time `json:"ts"`
	LED1       *int      `json:"led1"`
	LED2       *int      `json:"led2"`
	LED3       *int      `json:"led3"`
	FanPercent *int      `json:"fan_percent"`
	FanRPM     *int      `json:"fan_rpm"`
	ServoAngle *int      `json:"servo_angle"`
	Buzzer     *bool     `json:"buzzer"`
	Manual     bool      `json:"manual"`
	AIDecision bool      `json:"ai_decision"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ActuatorCommand 下发指令，字段全部可选，只下发需要变更的部分
type ActuatorCommand struct {
	ID         string            `json:"id"`
	TS         time.Time         `json:"ts"`
	LED1       *int              `json:"led1,omitempty"`
	LED2       *int              `json:"led2,omitempty"`
	LED3       *int              `json:"led3,omitempty"`
	FanPercent *int              `json:"fan_percent,omitempty"`
	ServoAngle *int              `json:"servo_angle,omitempty"`
	Buzzer     *bool             `json:"buzzer,omitempty"`
	Mode       string            `json:"mode,omitempty"`
	Thresholds *DeviceThresholds `json:"thresholds,omitempty"`
}

// DeviceThresholds 是 ESP32 本地自动控制策略；字段名与固件 cmd 报文一致。
type DeviceThresholds struct {
	Outdoor      *float64 `json:"outdoor,omitempty"`       // 室外开灯阈值 %
	Hold         *float64 `json:"hold,omitempty"`          // 室内目标光照 %
	AQI          *float64 `json:"aqi,omitempty"`           // AQI 上限
	Temperature  *float64 `json:"temperature,omitempty"`   // 温度上限 ℃
	Humidity     *float64 `json:"humidity,omitempty"`      // 湿度上限 %
	FanTimeout   *uint32  `json:"fan_timeout,omitempty"`   // 无人关风扇延时 s
	LightTimeout *uint32  `json:"light_timeout,omitempty"` // 无人关灯延时 s
	Start        *string  `json:"start,omitempty"`         // 自动调光开始 HH:MM
	End          *string  `json:"end,omitempty"`           // 自动调光结束 HH:MM
}

type ActuatorLog struct {
	ID        int64                  `json:"id"`
	DeviceID  string                 `json:"device_id"`
	TS        time.Time              `json:"ts"`
	Source    string                 `json:"source"`
	Operator  string                 `json:"operator"`
	Command   map[string]interface{} `json:"command"`
	Result    string                 `json:"result"` // sent / acked / failed
	CommandID string                 `json:"command_id,omitempty"`
	AckAt     *time.Time             `json:"ack_at,omitempty"`
	LatencyMS *int                   `json:"latency_ms,omitempty"`
	Error     string                 `json:"error,omitempty"`
}

// CommandAck 设备对下发指令的回执，主题 mc/{device}/cmd_ack
type CommandAck struct {
	ID  string    `json:"id"`
	OK  bool      `json:"ok"`
	Err string    `json:"err,omitempty"`
	TS  time.Time `json:"ts,omitempty"`
}

type AlarmLog struct {
	ID           int64     `json:"id"`
	DeviceID     string    `json:"device_id"`
	Metric       string    `json:"metric"`
	Level        string    `json:"level"`
	Value        *float64  `json:"value"`
	ThresholdMin *float64  `json:"threshold_min"`
	ThresholdMax *float64  `json:"threshold_max"`
	Message      string    `json:"message"`
	Resolved     bool      `json:"resolved"`
	TS           time.Time `json:"ts"`
}

type OperationLog struct {
	ID       int64                  `json:"id"`
	UserID   *int64                 `json:"user_id"`
	Username string                 `json:"username"`
	Action   string                 `json:"action"`
	Target   string                 `json:"target"`
	Detail   map[string]interface{} `json:"detail"`
	IP       string                 `json:"ip"`
	TS       time.Time              `json:"ts"`
}

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"display_name"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	Permissions  []string  `json:"permissions"`
	Disabled     bool      `json:"disabled"`
	OIDCSubject  *string   `json:"oidc_subject,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Threshold struct {
	ID          int64     `json:"id"`
	Metric      string    `json:"metric"`
	MinValue    *float64  `json:"min_value"`
	MaxValue    *float64  `json:"max_value"`
	DurationSec int       `json:"duration_sec"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type OIDCConfig struct {
	Enabled      bool   `json:"enabled"`
	Issuer       string `json:"issuer"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"-"`
	RedirectURL  string `json:"redirect_url"`
	Scopes       string `json:"scopes"`
}

// AIConversation AI 对话会话。
type AIConversation struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	MessageCount int       `json:"message_count"`
}

// AIChatMessage 一条持久化对话消息；proposals 保存 AI 生成的待确认配置。
type AIChatMessage struct {
	ID             int64           `json:"id"`
	ConversationID int64           `json:"conversation_id"`
	Role           string          `json:"role"`
	Content        string          `json:"content"`
	Reasoning      string          `json:"reasoning"`
	Proposals      json.RawMessage `json:"proposals,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}
