package broker

import (
	"bytes"
	"log/slog"
	"strings"

	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
)

// Broker 内嵌 MQTT 服务器：省掉 EMQX 的部署与配置。
// 设备连 tcp://host:1883，浏览器连 ws://host:8083/。
type Broker struct {
	srv *mqtt.Server
}

func Start(tcpAddr, wsAddr, pass string) (*Broker, error) {
	s := mqtt.New(&mqtt.Options{})

	if pass != "" {
		if err := s.AddHook(&authHook{pass: pass}, nil); err != nil {
			return nil, err
		}
	} else {
		slog.Warn("内置 MQTT 未设置密码，任何客户端都能连接（仅建议内网使用）")
	}

	if tcpAddr != "" {
		if err := s.AddListener(listeners.NewTCP("mc-tcp", tcpAddr, nil)); err != nil {
			return nil, err
		}
	}
	if wsAddr != "" {
		if err := s.AddListener(listeners.NewWebsocket("mc-ws", wsAddr, nil)); err != nil {
			return nil, err
		}
	}

	go func() {
		if err := s.Serve(); err != nil {
			slog.Error("内置 MQTT 退出", "err", err)
		}
	}()
	return &Broker{srv: s}, nil
}

func (b *Broker) Close() {
	if b != nil && b.srv != nil {
		_ = b.srv.Close()
	}
}

// ---------------- 认证与 ACL ----------------

type authHook struct {
	mqtt.HookBase
	pass string
}

func (h *authHook) ID() string { return "monticlass-auth" }

func (h *authHook) Provides(b byte) bool {
	return bytes.Contains([]byte{mqtt.OnConnectAuthenticate, mqtt.OnACLCheck}, []byte{b})
}

// OnConnectAuthenticate 所有客户端共用一个密钥，用户名用来区分身份：
// backend（后端）、web（浏览器）、其余视为设备 ID。
func (h *authHook) OnConnectAuthenticate(_ *mqtt.Client, pk packets.Packet) bool {
	return bytes.Equal(pk.Connect.Password, []byte(h.pass))
}

// OnACLCheck 设备只能读写自己主题，web 只读，backend 全通。
func (h *authHook) OnACLCheck(cl *mqtt.Client, topic string, write bool) bool {
	user := string(cl.Properties.Username)
	if user == "backend" {
		return true
	}
	if user == "web" {
		return !write
	}
	parts := strings.Split(topic, "/")
	if len(parts) < 3 || parts[0] != "mc" {
		return false
	}
	// $share/group/mc/{id}/... 这类共享订阅交给后端用，设备不允许
	if strings.HasPrefix(parts[0], "$") {
		return false
	}
	return parts[1] == user
}
