package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr      string
	PgURL     string
	RedisAddr string
	RedisPass string
	RedisDB   int

	MQTTURL    string
	MQTTUser   string
	MQTTPass   string
	MQTTPrefix string

	// 内置 MQTT broker（省掉 EMQX）。关掉后可继续用外部 broker。
	BrokerEnabled bool
	BrokerTCP     string
	BrokerWS      string
	BrokerPass    string

	JWTSecret string
	JWTTTL    time.Duration

	// 热数据保留天数，Redis 里超过这个时间的数据会被裁剪
	HotDays int

	CORSOrigin string
	StaticDir  string
}

func Load() (*Config, error) {
	// .env 不再只认当前目录：从 cwd 逐级向上，再找可执行文件所在目录。
	// 只接受含 PG_URL 的文件，避免误加载同名但无关的 .env
	for _, p := range envCandidates() {
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), "PG_URL=") {
			continue
		}
		_ = godotenv.Load(p)
		break
	}

	c := &Config{
		Addr:       env("APP_ADDR", ":8081"),
		PgURL:      env("PG_URL", ""),
		RedisAddr:  env("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPass:  env("REDIS_PASS", ""),
		RedisDB:    envInt("REDIS_DB", 0),
		MQTTURL:    env("MQTT_URL", "tcp://127.0.0.1:1883"),
		MQTTUser:   env("MQTT_USER", "backend"),
		MQTTPass:   env("MQTT_PASS", ""),
		MQTTPrefix: env("MQTT_PREFIX", "mc"),

		BrokerEnabled: envBool("BROKER_ENABLED", true),
		BrokerTCP:     env("BROKER_TCP", ":1883"),
		BrokerWS:      env("BROKER_WS", ":8083"),
		BrokerPass:    env("BROKER_PASS", ""),
		JWTSecret:     env("JWT_SECRET", ""),
		JWTTTL:        time.Duration(envInt("JWT_TTL_HOURS", 12)) * time.Hour,
		HotDays:       envInt("HOT_DAYS", 30),
		CORSOrigin:    env("CORS_ORIGIN", "*"),
		StaticDir:     env("STATIC_DIR", "./web"),
	}

	if c.PgURL == "" {
		return nil, fmt.Errorf("PG_URL 未设置")
	}
	if c.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET 未设置（建议 openssl rand -hex 32）")
	}
	if c.HotDays <= 0 {
		c.HotDays = 30
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// envCandidates 依次尝试的 .env 位置，保证从任意目录启动都能读到配置
func envCandidates() []string {
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	out := []string{
		filepath.Join(cwd, ".env"),
		filepath.Join(exeDir, ".env"),
		filepath.Join(exeDir, "..", ".env"),
		filepath.Join(cwd, "..", ".env"),
		filepath.Join(cwd, "..", "..", ".env"),
	}
	return out
}

// ResolveStatic 找到真正存在 index.html 的静态目录。
// 启动目录不确定时（systemd、容器、任意 cwd）也能正确托管前端。
func ResolveStatic(dir string) (string, []string) {
	tried := make([]string, 0, 12)
	hasIndex := func(p string) bool {
		st, err := os.Stat(filepath.Join(p, "index.html"))
		return err == nil && !st.IsDir()
	}

	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)

	add := func(p string) bool {
		p = filepath.Clean(p)
		for _, t := range tried {
			if t == p {
				return false
			}
		}
		tried = append(tried, p)
		return hasIndex(p)
	}

	if dir != "" {
		if filepath.IsAbs(dir) {
			if add(dir) {
				return filepath.Clean(dir), tried
			}
		} else {
			if add(filepath.Join(cwd, dir)) {
				return filepath.Clean(filepath.Join(cwd, dir)), tried
			}
			if add(filepath.Join(exeDir, dir)) {
				return filepath.Clean(filepath.Join(exeDir, dir)), tried
			}
		}
	}

	// 兜底：从 cwd 和可执行文件目录分别向上找 frontend/dist、dist、web
	for _, base := range []string{cwd, filepath.Dir(cwd), exeDir, filepath.Dir(exeDir)} {
		for _, sub := range []string{"frontend/dist", "dist", "web", "../frontend/dist"} {
			p := filepath.Join(base, sub)
			if add(p) {
				return filepath.Clean(p), tried
			}
		}
	}
	return "", tried
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(k string, def bool) bool {
	v := strings.ToLower(os.Getenv(k))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}
