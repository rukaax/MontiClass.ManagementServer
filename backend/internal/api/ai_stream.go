package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// SSE 流式对话：保存历史、流式转发 token、折叠展示模型 reasoning_content，
// 工具调用仍走同一个 Agent 循环，提案由前端确认后下发。

type aiStreamRequest struct {
	ConversationID int64  `json:"conversation_id"`
	Message        string `json:"message"`
	DeviceID       string `json:"device_id"`
}

type aiConversationDetail struct {
	Conversation any `json:"conversation"`
	Messages     any `json:"messages"`
}

func (s *Server) handleListAIConversations(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if u == nil {
		fail(w, http.StatusUnauthorized, "未登录")
		return
	}
	list, err := s.st.ListAIConversations(r.Context(), u.UserID, 50)
	if err != nil {
		fail(w, http.StatusInternalServerError, "读取对话历史失败")
		return
	}
	ok(w, list)
}

func (s *Server) handleGetAIConversation(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if u == nil || id <= 0 {
		fail(w, http.StatusBadRequest, "无效的会话")
		return
	}
	conv, err := s.st.GetAIConversation(r.Context(), u.UserID, id)
	if err != nil {
		fail(w, http.StatusNotFound, "对话不存在")
		return
	}
	messages, err := s.st.ListAIMessages(r.Context(), u.UserID, id, 100)
	if err != nil {
		fail(w, http.StatusInternalServerError, "读取对话消息失败")
		return
	}
	ok(w, aiConversationDetail{Conversation: conv, Messages: messages})
}

func (s *Server) handleDeleteAIConversation(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if u == nil || id <= 0 {
		fail(w, http.StatusBadRequest, "无效的会话")
		return
	}
	if err := s.st.DeleteAIConversation(r.Context(), u.UserID, id); err != nil {
		fail(w, http.StatusInternalServerError, "删除失败")
		return
	}
	ok(w, map[string]string{"status": "deleted"})
}

func truncateTitle(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) > 42 {
		r = r[:42]
	}
	return string(r)
}

func (s *Server) handleAIChatStream(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if u == nil {
		fail(w, http.StatusUnauthorized, "未登录")
		return
	}
	aiCfg, err := s.loadAIConfig(r.Context())
	if err != nil {
		fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req aiStreamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		fail(w, http.StatusBadRequest, "消息不能为空")
		return
	}
	if len(req.Message) > 4000 {
		req.Message = req.Message[:4000]
	}

	ctx := r.Context()
	conversationID := req.ConversationID
	if conversationID <= 0 {
		conversationID, err = s.st.CreateAIConversation(ctx, u.UserID, truncateTitle(req.Message))
		if err != nil {
			fail(w, http.StatusInternalServerError, "创建对话失败")
			return
		}
	} else if _, err := s.st.GetAIConversation(ctx, u.UserID, conversationID); err != nil {
		fail(w, http.StatusNotFound, "对话不存在")
		return
	}

	if err := s.st.AppendAIMessage(ctx, conversationID, "user", req.Message, "", nil); err != nil {
		fail(w, http.StatusInternalServerError, "保存消息失败")
		return
	}

	history, err := s.st.ListAIMessages(ctx, u.UserID, conversationID, 40)
	if err != nil {
		fail(w, http.StatusInternalServerError, "读取上下文失败")
		return
	}

	devices, _ := s.st.ListDevices(ctx)
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" && len(devices) > 0 {
		deviceID = devices[0].ID
	}
	deviceName := deviceID
	for _, d := range devices {
		if d.ID == deviceID {
			if d.Name != "" {
				deviceName = d.Name
			}
			break
		}
	}

	canWrite := u.Role == "admin" || u.Role == "operator"
	tools := aiToolDefinitions(canWrite)
	messages := []map[string]any{{"role": "system", "content": aiSystemPrompt(canWrite, deviceID, deviceName)}}
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		messages = append(messages, map[string]any{"role": m.Role, "content": m.Content})
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	sendEvent := func(event string, v any) {
		payload, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
		if flusher != nil {
			flusher.Flush()
		}
	}
	sendEvent("meta", map[string]any{
		"conversation_id": conversationID, "model": aiCfg.Model,
	})

	var allContent, allReasoning, toolTrace strings.Builder
	proposals := make([]AIProposal, 0, 2)
	seq := 0
	lastContent := ""
	for turn := 0; turn < 8; turn++ {
		reply, err := s.callAIStream(ctx, aiCfg, messages, tools, func(reasoningDelta, contentDelta string) {
			if reasoningDelta != "" {
				allReasoning.WriteString(reasoningDelta)
				sendEvent("reasoning", map[string]string{"delta": reasoningDelta})
			}
			if contentDelta != "" {
				allContent.WriteString(contentDelta)
				sendEvent("token", map[string]string{"delta": contentDelta})
			}
		})
		if err != nil {
			sendEvent("error", map[string]string{"message": err.Error()})
			return
		}
		if strings.TrimSpace(reply.Content) != "" {
			lastContent = strings.TrimSpace(reply.Content)
		}
		if len(reply.ToolCalls) == 0 {
			break
		}

		calls := make([]map[string]any, 0, len(reply.ToolCalls))
		for _, tc := range reply.ToolCalls {
			calls = append(calls, map[string]any{
				"id": tc.ID, "type": "function",
				"function": map[string]any{"name": tc.Function.Name, "arguments": tc.Function.Arguments},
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
			sendEvent("tool", map[string]any{"name": tc.Function.Name, "status": "running"})
			result, proposal, toolErr := s.runAITool(ctx, deviceID, canWrite, &seq, tc.Function.Name, args)
			if toolErr != nil {
				result = jsonString(map[string]any{"ok": false, "error": toolErr.Error()})
				toolTrace.WriteString(fmt.Sprintf("\n[工具] %s ✗ %s", tc.Function.Name, toolErr.Error()))
				sendEvent("tool", map[string]any{"name": tc.Function.Name, "status": "error", "message": toolErr.Error()})
			} else {
				toolTrace.WriteString(fmt.Sprintf("\n[工具] %s ✓", tc.Function.Name))
				sendEvent("tool", map[string]any{"name": tc.Function.Name, "status": "done"})
			}
			messages = append(messages, map[string]any{
				"role": "tool", "tool_call_id": tc.ID, "content": result,
			})
			if proposal != nil {
				proposals = append(proposals, *proposal)
				sendEvent("proposal", map[string]any{"proposal": proposal})
			}
		}
	}

	final := strings.TrimSpace(allContent.String())
	if final == "" {
		final = lastContent
	}
	if final == "" && len(proposals) > 0 {
		final = "已生成配置提案，请确认。"
	}
	reasoning := strings.TrimSpace(allReasoning.String())
	if trace := strings.TrimSpace(toolTrace.String()); trace != "" {
		if reasoning != "" {
			reasoning += "\n"
		}
		reasoning += trace
	}
	if err := s.st.AppendAIMessage(ctx, conversationID, "assistant", final, reasoning, proposals); err != nil {
		sendEvent("error", map[string]string{"message": "保存回复失败"})
		return
	}
	sendEvent("done", map[string]any{
		"conversation_id": conversationID,
		"message":         final,
		"reasoning":       reasoning,
		"proposals":       proposals,
	})
}

// callAIStream 调用 OpenAI 兼容的流式 Chat Completions，并聚合 tool_calls。
func (s *Server) callAIStream(ctx context.Context, cfg aiRuntimeConfig, messages []map[string]any, tools []map[string]any, onDelta func(reasoning, content string)) (*aiAssistantReply, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if !strings.HasSuffix(base, "/chat/completions") {
		base += "/chat/completions"
	}
	body := map[string]any{
		"model": cfg.Model, "messages": messages, "temperature": 0.2,
		"max_tokens": 1600, "stream": true,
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
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("AI 模型请求超时")
		}
		return nil, fmt.Errorf("无法连接 AI 模型：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		text := strings.TrimSpace(buf.String())
		if len(text) > 400 {
			text = text[:400]
		}
		return nil, fmt.Errorf("AI 模型调用失败（HTTP %d）：%s", resp.StatusCode, text)
	}

	var content, reasoning strings.Builder
	toolCalls := map[int]*aiToolCall{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			if data == "[DONE]" {
				break
			}
			continue
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return nil, fmt.Errorf("AI 模型返回错误：%s", chunk.Error.Message)
		}
		for _, choice := range chunk.Choices {
			d := choice.Delta
			if d.ReasoningContent != "" || d.Reasoning != "" {
				r := d.ReasoningContent
				if r == "" {
					r = d.Reasoning
				}
				reasoning.WriteString(r)
				if onDelta != nil {
					onDelta(r, "")
				}
			}
			if d.Content != "" {
				content.WriteString(d.Content)
				if onDelta != nil {
					onDelta("", d.Content)
				}
			}
			for _, tc := range d.ToolCalls {
				item := toolCalls[tc.Index]
				if item == nil {
					item = &aiToolCall{Type: "function"}
					toolCalls[tc.Index] = item
				}
				if tc.ID != "" {
					item.ID = tc.ID
				}
				if tc.Type != "" {
					item.Type = tc.Type
				}
				if tc.Function.Name != "" {
					item.Function.Name = tc.Function.Name
				}
				item.Function.Arguments += tc.Function.Arguments
			}
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		return nil, fmt.Errorf("读取 AI 流失败：%v", err)
	}
	indices := make([]int, 0, len(toolCalls))
	for idx := range toolCalls {
		indices = append(indices, idx)
	}
	// 按 index 排序，保证工具调用顺序稳定。
	for i := 0; i < len(indices); i++ {
		for j := i + 1; j < len(indices); j++ {
			if indices[j] < indices[i] {
				indices[i], indices[j] = indices[j], indices[i]
			}
		}
	}
	calls := make([]aiToolCall, 0, len(indices))
	for _, idx := range indices {
		calls = append(calls, *toolCalls[idx])
	}
	return &aiAssistantReply{Content: content.String(), Reasoning: reasoning.String(), ToolCalls: calls}, nil
}
