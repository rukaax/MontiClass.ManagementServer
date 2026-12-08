package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"monticlass/backend/internal/config"
)

func TestAIProposals(t *testing.T) {
	seq := 0
	p, err := aiActuatorProposal("dev1", map[string]any{"led1": 60, "fan_percent": 40}, &seq)
	if err != nil {
		t.Fatal(err)
	}
	if p.Payload["led1"] != 60 || p.Payload["fan_percent"] != 40 {
		t.Fatalf("unexpected actuator payload: %#v", p.Payload)
	}
	q, err := aiThresholdsProposal("dev1", map[string]any{
		"outdoor": 55, "hold": 45, "aqi": 90, "temperature": 28, "humidity": 50,
		"fan_timeout": 60.0, "light_timeout": 90.0, "start": "17:30", "end": "06:30",
	}, &seq)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.Payload["fan_timeout"].(int); !ok {
		t.Fatalf("fan_timeout should be int, got %T", q.Payload["fan_timeout"])
	}
	if q.Payload["start"] != "17:30" || q.Payload["end"] != "06:30" {
		t.Fatalf("bad times: %#v", q.Payload)
	}
	if strings.Contains(aiSystemPrompt(true, "dev1", "教室"), "%!") {
		t.Fatal("system prompt contains fmt artifact")
	}
}

func TestCallAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("bad auth header: %s", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": "需要读取当前环境",
				"tool_calls": []any{map[string]any{
					"id": "call1", "type": "function",
					"function": map[string]any{"name": "get_current_environment", "arguments": "{}"},
				}},
			}}},
		})
	}))
	defer srv.Close()
	s := &Server{}
	reply, err := s.callAI(context.Background(), aiRuntimeConfig{
		BaseURL: srv.URL, APIKey: "test-key", Model: "test-model", Timeout: 5 * time.Second,
	}, []map[string]any{{"role": "user", "content": "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.ToolCalls) != 1 || reply.ToolCalls[0].Function.Name != "get_current_environment" {
		t.Fatalf("unexpected reply: %#v", reply)
	}
}

func TestAISecretRoundTrip(t *testing.T) {
	s := &Server{cfg: &config.Config{JWTSecret: "test-secret"}}
	enc, err := s.encryptAISecret("sk-test-123456")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := s.decryptAISecret(enc)
	if err != nil {
		t.Fatal(err)
	}
	if dec != "sk-test-123456" {
		t.Fatalf("round trip mismatch: %q", dec)
	}
}

func TestParseDeviceAIDecision(t *testing.T) {
	act, reason, err := parseDeviceAIDecision(`prefix {"led1":60,"led2":60,"led3":60,"fan_percent":40,"servo_angle":90,"buzzer":false,"reason":"保持舒适"} suffix`)
	if err != nil {
		t.Fatal(err)
	}
	if act["led1"] != 60 || act["fan_percent"] != 40 || reason != "保持舒适" {
		t.Fatalf("unexpected: %#v %q", act, reason)
	}
}

func TestCallAIStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, line := range []string{
			`data: {"choices":[{"delta":{"reasoning_content":"先想一下"}}]}`,
			`data: {"choices":[{"delta":{"content":"你好"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call1","type":"function","function":{"name":"get_current_environment","arguments":"{}"}}]}}]}`,
			`data: [DONE]`,
		} {
			_, _ = w.Write([]byte(line + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()
	s := &Server{}
	var reasoning, content strings.Builder
	reply, err := s.callAIStream(context.Background(), aiRuntimeConfig{
		BaseURL: srv.URL, APIKey: "test-key", Model: "test-model", Timeout: 5 * time.Second,
	}, []map[string]any{{"role": "user", "content": "hi"}}, nil, func(r, c string) {
		reasoning.WriteString(r)
		content.WriteString(c)
	})
	if err != nil {
		t.Fatal(err)
	}
	if reasoning.String() != "先想一下" || content.String() != "你好" {
		t.Fatalf("deltas: reasoning=%q content=%q", reasoning.String(), content.String())
	}
	if len(reply.ToolCalls) != 1 || reply.ToolCalls[0].Function.Name != "get_current_environment" {
		t.Fatalf("unexpected tool calls: %#v", reply.ToolCalls)
	}
}
