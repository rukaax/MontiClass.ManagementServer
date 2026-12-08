package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"monticlass/backend/internal/model"
)

// AI Agent：只读环境数据和生成配置提案，绝不直接执行。
// 前端拿到 proposal 后弹窗确认，再调用现有的执行器/阈值接口。

type aiInMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatRequest struct {
	Messages []aiInMessage `json:"messages"`
	DeviceID string        `json:"device_id"`
}

type aiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type aiAssistantReply struct {
	Content   string
	Reasoning string
	ToolCalls []aiToolCall
}

type AIProposal struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"` // actuator | thresholds
	DeviceID string         `json:"device_id"`
	Title    string         `json:"title"`
	Summary  []string       `json:"summary"`
	Payload  map[string]any `json:"payload"`
}

type aiChatResponse struct {
	Message   string       `json:"message"`
	Proposals []AIProposal `json:"proposals"`
}

func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	pub := s.publicAIConfig(r.Context())
	ok(w, map[string]any{
		"configured": pub.Configured,
		"model":      pub.Model,
		"base_url":   pub.BaseURL,
	})
}

// handleDeviceAIDecision 供 ESP32 本地 WebUI 调用：设备用 MQTT 密钥鉴权，
// 后端把当前状态发给大模型，返回一组完整的执行器设置。该接口本身就是“AI 决策”模式，
// 不需要用户弹窗确认，因此只在设备本地页面主动触发/开关打开时调用。
func (s *Server) handleDeviceAIDecision(w http.ResponseWriter, r *http.Request) {
	aiCfg, err := s.loadAIConfig(r.Context())
	if err != nil {
		fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	if s.cfg.BrokerPass == "" {
		fail(w, http.StatusServiceUnavailable, "设备鉴权密钥未配置")
		return
	}
	deviceID := strings.TrimSpace(r.Header.Get("X-Device-ID"))
	deviceKey := r.Header.Get("X-Device-Key")
	if deviceID == "" || subtle.ConstantTimeCompare([]byte(deviceKey), []byte(s.cfg.BrokerPass)) != 1 {
		fail(w, http.StatusUnauthorized, "设备鉴权失败")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var in struct {
		State       any    `json:"state"`
		Instruction string `json:"instruction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	stateJSON, _ := json.Marshal(in.State)
	instruction := strings.TrimSpace(in.Instruction)
	if instruction == "" {
		instruction = "根据当前环境选择最合适的执行器状态，兼顾舒适、节能和安静。"
	}
	system := fmt.Sprintf(`你是教室环境的自动控制器。你会收到当前传感器、执行器状态和当前时间（%s）。
请结合时间判断场景：白天优先自然采光与通风，傍晚/夜间避免过亮和噪音，无人时倾向关闭。
只返回一个 JSON 对象，不要 Markdown，不要额外文字。必须包含全部字段：
{"led1":0-100,"led2":0-100,"led3":0-100,"fan_percent":0-100,"servo_angle":0-180,"buzzer":true/false,"reason":"不超过40字的中文理由"}
三路灯光应保持一致或按需微调；风扇与灯光状态会同步到所有执行器。`, time.Now().Format("2006-01-02 15:04:05 Monday"))
	user := fmt.Sprintf("设备时间与状态：%s\n用户要求：%s", string(stateJSON), instruction)
	reply, err := s.callAI(r.Context(), aiCfg, []map[string]any{
		{"role": "system", "content": system},
		{"role": "user", "content": user},
	}, nil)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	act, reason, err := parseDeviceAIDecision(reply.Content)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	ok(w, map[string]any{"actuator": act, "reason": reason})
}

func parseDeviceAIDecision(text string) (map[string]any, string, error) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, "", fmt.Errorf("AI 返回内容不是 JSON")
	}
	var v struct {
		LED1       *int   `json:"led1"`
		LED2       *int   `json:"led2"`
		LED3       *int   `json:"led3"`
		FanPercent *int   `json:"fan_percent"`
		ServoAngle *int   `json:"servo_angle"`
		Buzzer     *bool  `json:"buzzer"`
		Reason     string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &v); err != nil {
		return nil, "", fmt.Errorf("AI 返回 JSON 解析失败")
	}
	if v.LED1 == nil || v.LED2 == nil || v.LED3 == nil || v.FanPercent == nil ||
		v.ServoAngle == nil || v.Buzzer == nil {
		return nil, "", fmt.Errorf("AI 返回缺少执行器字段")
	}
	for _, n := range []int{*v.LED1, *v.LED2, *v.LED3, *v.FanPercent} {
		if n < 0 || n > 100 {
			return nil, "", fmt.Errorf("AI 返回的亮度/转速超出 0-100")
		}
	}
	if *v.ServoAngle < 0 || *v.ServoAngle > 180 {
		return nil, "", fmt.Errorf("AI 返回的舵机角度超出 0-180")
	}
	return map[string]any{
		"led1": *v.LED1, "led2": *v.LED2, "led3": *v.LED3,
		"fan_percent": *v.FanPercent, "servo_angle": *v.ServoAngle, "buzzer": *v.Buzzer,
	}, v.Reason, nil
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	aiCfg, err := s.loadAIConfig(r.Context())
	if err != nil {
		fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req aiChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	history := sanitizeAIMessages(req.Messages)
	if len(history) == 0 {
		fail(w, http.StatusBadRequest, "消息不能为空")
		return
	}

	devices, err := s.st.ListDevices(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, "读取设备失败")
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" && len(devices) > 0 {
		deviceID = devices[0].ID
	}
	deviceName := deviceID
	for _, d := range devices {
		if d.ID == deviceID {
			deviceName = d.Name
			if deviceName == "" {
				deviceName = d.ID
			}
			break
		}
	}

	u := userFrom(r)
	canWrite := u != nil && (u.Role == "admin" || u.Role == "operator")
	tools := aiToolDefinitions(canWrite)
	messages := []map[string]any{{
		"role":    "system",
		"content": aiSystemPrompt(canWrite, deviceID, deviceName),
	}}
	for _, m := range history {
		messages = append(messages, map[string]any{"role": m.Role, "content": m.Content})
	}

	proposals := make([]AIProposal, 0, 2)
	seq := 0
	lastContent := ""
	for turn := 0; turn < 8; turn++ {
		reply, err := s.callAI(r.Context(), aiCfg, messages, tools)
		if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
		if strings.TrimSpace(reply.Content) != "" {
			lastContent = strings.TrimSpace(reply.Content)
		}
		if len(reply.ToolCalls) == 0 {
			if lastContent == "" {
				lastContent = "已处理。"
			}
			returnJSON(w, aiChatResponse{Message: lastContent, Proposals: proposals})
			return
		}

		calls := make([]map[string]any, 0, len(reply.ToolCalls))
		for _, tc := range reply.ToolCalls {
			calls = append(calls, map[string]any{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Function.Name,
					"arguments": tc.Function.Arguments,
				},
			})
		}
		messages = append(messages, map[string]any{
			"role": "assistant", "content": nullableString(reply.Content), "tool_calls": calls,
		})

		for _, tc := range reply.ToolCalls {
			var args map[string]any
			if tc.Function.Arguments != "" {
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			}
			result, proposal, toolErr := s.runAITool(r.Context(), deviceID, canWrite, &seq, tc.Function.Name, args)
			if toolErr != nil {
				result = jsonString(map[string]any{"ok": false, "error": toolErr.Error()})
			}
			messages = append(messages, map[string]any{
				"role": "tool", "tool_call_id": tc.ID, "content": result,
			})
			if proposal != nil {
				proposals = append(proposals, *proposal)
			}
		}
	}
	if lastContent == "" {
		lastContent = "工具调用次数过多，请换一种说法再试。"
	}
	returnJSON(w, aiChatResponse{Message: lastContent, Proposals: proposals})
}

func nullableString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func returnJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": v})
}

func sanitizeAIMessages(in []aiInMessage) []aiInMessage {
	out := make([]aiInMessage, 0, len(in))
	for _, m := range in {
		role := strings.TrimSpace(m.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		if len(content) > 4000 {
			content = content[:4000]
		}
		out = append(out, aiInMessage{Role: role, Content: content})
	}
	if len(out) > 20 {
		out = out[len(out)-20:]
	}
	return out
}

func aiSystemPrompt(canWrite bool, deviceID, deviceName string) string {
	permission := "当前用户有执行器/阈值下发权限，可以生成配置提案。"
	if !canWrite {
		permission = "当前用户是只读用户，不能修改任何配置；只能查询和给建议，不要调用 propose 类工具。"
	}
	return fmt.Sprintf(`你是 MontiClass 智能教室环境助手。当前时间：%s。
当前设备：%s（%s）。这是一个单设备 IoT 平台。
你可以使用工具读取当前环境、历史数据、云端阈值，并在有权限时生成执行器或自动控制阈值配置提案。

规则：
1. 需要事实时先调用工具，不要编造传感器数据或设备状态。
2. 任何执行器/阈值修改都必须调用 propose_actuator_config 或 propose_thresholds_config 生成提案。
3. 工具只生成提案，不会执行。网页会把 proposal 展示给用户，由用户点“确认下发”后真正调用设备接口。
4. 用户明确说“不用确认/直接执行/跳过确认”时，仍然生成提案；系统会根据用户本次设置决定是否弹窗。
5. 参数范围：LED/风扇 0-100；舵机 0-180；AQI 0-500；温度 0-60℃；湿度 0-100%%；延时 1-86400 秒；时间 HH:MM。
6. 不要声称已经执行成功，除非工具结果明确表示已执行。提案一律表述为“待你确认”。
7. 回答简洁、中文，必要时列出关键数据。

%s`, time.Now().Format("2006-01-02 15:04:05"), deviceName, deviceID, permission)
}

func (s *Server) callAI(ctx context.Context, cfg aiRuntimeConfig, messages []map[string]any, tools []map[string]any) (*aiAssistantReply, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if !strings.HasSuffix(base, "/chat/completions") {
		base += "/chat/completions"
	}
	body := map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"temperature": 0.2,
		"max_tokens":  1200,
	}
	if len(tools) > 0 {
		body["tools"] = tools
		body["tool_choice"] = "auto"
	}
	payload, _ := json.Marshal(body)
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, base, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("AI 请求创建失败")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("AI 模型请求超时")
		}
		return nil, fmt.Errorf("无法连接 AI 模型：%v", err)
	}
	defer resp.Body.Close()
	var raw bytes.Buffer
	_, _ = raw.ReadFrom(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text := strings.TrimSpace(raw.String())
		if len(text) > 400 {
			text = text[:400]
		}
		return nil, fmt.Errorf("AI 模型调用失败（HTTP %d）：%s", resp.StatusCode, text)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string       `json:"content"`
				ToolCalls []aiToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw.Bytes(), &parsed); err != nil {
		return nil, fmt.Errorf("AI 模型返回格式错误")
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("AI 模型返回内容为空")
	}
	return &aiAssistantReply{
		Content:   parsed.Choices[0].Message.Content,
		ToolCalls: parsed.Choices[0].Message.ToolCalls,
	}, nil
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func aiNumber(args map[string]any, key string) (float64, bool) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

func aiString(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func aiBool(args map[string]any, key string) (bool, bool) {
	v, ok := args[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func (s *Server) runAITool(ctx context.Context, deviceID string, canWrite bool, seq *int, name string, args map[string]any) (string, *AIProposal, error) {
	switch name {
	case "get_current_environment":
		return s.aiCurrentEnvironment(ctx, deviceID)
	case "get_historical_environment":
		return s.aiHistoricalEnvironment(ctx, deviceID, args)
	case "get_thresholds":
		return s.aiThresholds(ctx), nil, nil
	case "propose_actuator_config":
		if !canWrite {
			return "", nil, fmt.Errorf("只读用户不能修改执行器")
		}
		p, err := aiActuatorProposal(deviceID, args, seq)
		if err != nil {
			return "", nil, err
		}
		return jsonString(map[string]any{"ok": true, "proposal_id": p.ID, "message": "已生成执行器配置提案，等待用户确认"}), p, nil
	case "propose_thresholds_config":
		if !canWrite {
			return "", nil, fmt.Errorf("只读用户不能修改阈值")
		}
		p, err := aiThresholdsProposal(deviceID, args, seq)
		if err != nil {
			return "", nil, err
		}
		return jsonString(map[string]any{"ok": true, "proposal_id": p.ID, "message": "已生成自动控制阈值提案，等待用户确认"}), p, nil
	default:
		return "", nil, fmt.Errorf("未知工具：%s", name)
	}
}

func (s *Server) aiCurrentEnvironment(ctx context.Context, deviceID string) (string, *AIProposal, error) {
	list, err := s.st.ListDevices(ctx)
	if err != nil {
		return "", nil, err
	}
	var dev *model.Device
	for i := range list {
		if list[i].ID == deviceID {
			dev = &list[i]
			break
		}
	}
	if dev == nil && len(list) > 0 {
		dev = &list[0]
	}
	if dev == nil {
		return jsonString(map[string]any{"ok": false, "error": "暂无设备"}), nil, nil
	}
	latest, _ := s.st.Latest(ctx, dev.ID)
	act, _ := s.st.GetActuator(ctx, dev.ID)
	ths, _ := s.st.ListThresholds(ctx)
	return jsonString(map[string]any{
		"ok": true, "device": dev, "latest": latest, "actuator": act, "thresholds": ths,
	}), nil, nil
}

func (s *Server) aiHistoricalEnvironment(ctx context.Context, deviceID string, args map[string]any) (string, *AIProposal, error) {
	metric, ok := aiString(args, "metric")
	if !ok || metric == "" {
		return "", nil, fmt.Errorf("metric 不能为空")
	}
	units := map[string]string{
		"temperature": "℃", "humidity": "%", "aqi": "AQI", "pressure": "hPa",
		"light1": "%", "light2": "%", "fan_rpm": "rpm", "presence": "",
	}
	unit, valid := units[metric]
	if !valid {
		return "", nil, fmt.Errorf("不支持的指标：%s", metric)
	}
	hours := 24.0
	if v, ok := aiNumber(args, "hours"); ok {
		hours = v
	}
	if hours < 1 {
		hours = 1
	}
	if hours > 168 {
		hours = 168
	}
	to := time.Now()
	from := to.Add(-time.Duration(hours * float64(time.Hour)))
	points, source, validMetric := s.st.Series(ctx, deviceID, metric, from, to, 120)
	if !validMetric {
		return "", nil, fmt.Errorf("不支持的指标：%s", metric)
	}
	vals := make([]float64, 0, len(points))
	for _, p := range points {
		if p.V != nil {
			vals = append(vals, *p.V)
		}
	}
	var min, max, sum float64
	if len(vals) > 0 {
		min, max = vals[0], vals[0]
		for _, v := range vals {
			sum += v
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}
	avg := 0.0
	if len(vals) > 0 {
		avg = sum / float64(len(vals))
	}
	return jsonString(map[string]any{
		"ok": true, "device_id": deviceID, "metric": metric, "unit": unit,
		"hours": hours, "source": source, "count": len(vals),
		"min": min, "max": max, "avg": math.Round(avg*10) / 10, "points": points,
	}), nil, nil
}

func (s *Server) aiThresholds(ctx context.Context) string {
	rows, err := s.st.ListThresholds(ctx)
	if err != nil {
		return jsonString(map[string]any{"ok": false, "error": err.Error()})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Metric < rows[j].Metric })
	return jsonString(map[string]any{"ok": true, "thresholds": rows})
}

func nextProposalID(kind string, seq *int) string {
	(*seq)++
	return fmt.Sprintf("%s-%d-%d", kind, time.Now().UnixNano(), *seq)
}

func aiActuatorProposal(deviceID string, args map[string]any, seq *int) (*AIProposal, error) {
	payload := map[string]any{}
	summary := make([]string, 0, 5)
	if v, ok := aiNumber(args, "led1"); ok {
		if v < 0 || v > 100 {
			return nil, fmt.Errorf("led1 必须在 0-100")
		}
		payload["led1"] = int(v + 0.5)
		summary = append(summary, fmt.Sprintf("主灯 LED1：%d%%", int(v+0.5)))
	}
	if v, ok := aiNumber(args, "led2"); ok {
		if v < 0 || v > 100 {
			return nil, fmt.Errorf("led2 必须在 0-100")
		}
		payload["led2"] = int(v + 0.5)
		summary = append(summary, fmt.Sprintf("辅灯 LED2：%d%%", int(v+0.5)))
	}
	if v, ok := aiNumber(args, "led3"); ok {
		if v < 0 || v > 100 {
			return nil, fmt.Errorf("led3 必须在 0-100")
		}
		payload["led3"] = int(v + 0.5)
		summary = append(summary, fmt.Sprintf("氛围灯 LED3：%d%%", int(v+0.5)))
	}
	if v, ok := aiNumber(args, "fan_percent"); ok {
		if v < 0 || v > 100 {
			return nil, fmt.Errorf("fan_percent 必须在 0-100")
		}
		payload["fan_percent"] = int(v + 0.5)
		summary = append(summary, fmt.Sprintf("风扇：%d%%", int(v+0.5)))
	}
	if v, ok := aiNumber(args, "servo_angle"); ok {
		if v < 0 || v > 180 {
			return nil, fmt.Errorf("servo_angle 必须在 0-180")
		}
		payload["servo_angle"] = int(v + 0.5)
		summary = append(summary, fmt.Sprintf("舵机：%d°", int(v+0.5)))
	}
	if v, ok := aiBool(args, "buzzer"); ok {
		payload["buzzer"] = v
		if v {
			summary = append(summary, "蜂鸣器：开启")
		} else {
			summary = append(summary, "蜂鸣器：关闭")
		}
	}
	if len(payload) == 0 {
		return nil, fmt.Errorf("至少需要一个执行器字段")
	}
	return &AIProposal{
		ID: nextProposalID("actuator", seq), Kind: "actuator", DeviceID: deviceID,
		Title: "执行器配置", Summary: summary, Payload: payload,
	}, nil
}

func aiThresholdsProposal(deviceID string, args map[string]any, seq *int) (*AIProposal, error) {
	payload := map[string]any{}
	summary := make([]string, 0, 9)
	addNum := func(key, label, unit string, min, max float64) error {
		v, ok := aiNumber(args, key)
		if !ok {
			return fmt.Errorf("%s 不能为空", key)
		}
		if v < min || v > max {
			return fmt.Errorf("%s 超出范围", key)
		}
		payload[key] = v
		summary = append(summary, fmt.Sprintf("%s：%.1f%s", label, v, unit))
		return nil
	}
	if err := addNum("outdoor", "室外开灯阈值", "%", 0, 100); err != nil {
		return nil, err
	}
	if err := addNum("hold", "室内目标光照", "%", 0, 100); err != nil {
		return nil, err
	}
	if err := addNum("aqi", "AQI 上限", "", 0, 500); err != nil {
		return nil, err
	}
	if err := addNum("temperature", "温度上限", "℃", 0, 60); err != nil {
		return nil, err
	}
	if err := addNum("humidity", "湿度上限", "%", 0, 100); err != nil {
		return nil, err
	}
	if err := addNum("fan_timeout", "无人关风扇延时", "s", 1, 86400); err != nil {
		return nil, err
	}
	if err := addNum("light_timeout", "无人关灯延时", "s", 1, 86400); err != nil {
		return nil, err
	}
	start, ok := aiString(args, "start")
	if !ok || start == "" {
		return nil, fmt.Errorf("start 不能为空")
	}
	end, ok := aiString(args, "end")
	if !ok || end == "" {
		return nil, fmt.Errorf("end 不能为空")
	}
	for _, t := range []string{start, end} {
		if _, err := time.Parse("15:04", t); err != nil {
			return nil, fmt.Errorf("时间格式应为 HH:MM")
		}
	}
	// 设备端这两个字段是整型秒，避免 JSON 里出现 60.0 导致 uint32 解码失败。
	payload["fan_timeout"] = int(payload["fan_timeout"].(float64) + 0.5)
	payload["light_timeout"] = int(payload["light_timeout"].(float64) + 0.5)
	payload["start"] = start
	payload["end"] = end
	summary = append(summary, fmt.Sprintf("自动调光：%s - %s", start, end))
	return &AIProposal{
		ID: nextProposalID("thresholds", seq), Kind: "thresholds", DeviceID: deviceID,
		Title: "ESP32 自动控制阈值", Summary: summary, Payload: payload,
	}, nil
}

func aiToolDefinitions(canWrite bool) []map[string]any {
	tools := []map[string]any{
		aiTool("get_current_environment", "读取当前设备、最新环境数据、执行器状态和云端阈值", map[string]any{
			"type": "object", "properties": map[string]any{}, "required": []string{},
		}),
		aiTool("get_historical_environment", "读取指定指标的历史数据与 min/max/avg，默认最近 24 小时", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"metric": map[string]any{
					"type":        "string",
					"enum":        []string{"temperature", "humidity", "aqi", "pressure", "light1", "light2", "fan_rpm", "presence"},
					"description": "指标",
				},
				"hours": map[string]any{"type": "number", "description": "最近多少小时，1-168", "default": 24},
			},
			"required": []string{"metric"},
		}),
		aiTool("get_thresholds", "读取云端报警阈值配置", map[string]any{
			"type": "object", "properties": map[string]any{}, "required": []string{},
		}),
	}
	if !canWrite {
		return tools
	}
	tools = append(tools,
		aiTool("propose_actuator_config", "生成执行器配置提案；不会执行，等待用户确认", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"led1":        map[string]any{"type": "number", "description": "主灯 0-100%"},
				"led2":        map[string]any{"type": "number", "description": "辅灯 0-100%"},
				"led3":        map[string]any{"type": "number", "description": "氛围灯 0-100%"},
				"fan_percent": map[string]any{"type": "number", "description": "风扇 0-100%"},
				"servo_angle": map[string]any{"type": "number", "description": "舵机 0-180°"},
				"buzzer":      map[string]any{"type": "boolean", "description": "蜂鸣器"},
			},
			"required": []string{},
		}),
		aiTool("propose_thresholds_config", "生成 ESP32 自动控制阈值提案；不会执行，等待用户确认", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"outdoor":       map[string]any{"type": "number", "description": "室外开灯阈值 %"},
				"hold":          map[string]any{"type": "number", "description": "室内目标光照 %"},
				"aqi":           map[string]any{"type": "number", "description": "AQI 上限"},
				"temperature":   map[string]any{"type": "number", "description": "温度上限 ℃"},
				"humidity":      map[string]any{"type": "number", "description": "湿度上限 %"},
				"fan_timeout":   map[string]any{"type": "number", "description": "无人关风扇延时秒"},
				"light_timeout": map[string]any{"type": "number", "description": "无人关灯延时秒"},
				"start":         map[string]any{"type": "string", "description": "自动调光开始 HH:MM"},
				"end":           map[string]any{"type": "string", "description": "自动调光结束 HH:MM"},
			},
			"required": []string{"outdoor", "hold", "aqi", "temperature", "humidity", "fan_timeout", "light_timeout", "start", "end"},
		}),
	)
	return tools
}

func aiTool(name, description string, params map[string]any) map[string]any {
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name": name, "description": description, "parameters": params,
		},
	}
}
