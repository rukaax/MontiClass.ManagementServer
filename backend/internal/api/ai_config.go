package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"monticlass/backend/internal/model"
)

const aiConfigSettingKey = "ai_config"

type aiRuntimeConfig struct {
	BaseURL string
	Model   string
	APIKey  string
	Timeout time.Duration
}

func (c aiRuntimeConfig) configured() bool {
	return c.BaseURL != "" && c.Model != "" && c.APIKey != ""
}

type storedAIConfig struct {
	BaseURL   string    `json:"base_url"`
	Model     string    `json:"model"`
	APIKeyEnc string    `json:"api_key_enc"`
	UpdatedAt time.Time `json:"updated_at"`
}

type aiConfigPublic struct {
	BaseURL    string     `json:"base_url"`
	Model      string     `json:"model"`
	HasKey     bool       `json:"has_key"`
	APIKeyMask string     `json:"api_key_masked"`
	Configured bool       `json:"configured"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

func (s *Server) aiSecretKey() []byte {
	sum := sha256.Sum256([]byte("monticlass-ai:" + s.cfg.JWTSecret))
	return sum[:]
}

func (s *Server) encryptAISecret(plain string) (string, error) {
	block, err := aes.NewCipher(s.aiSecretKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

func (s *Server) decryptAISecret(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.aiSecretKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("AI 密钥数据损坏")
	}
	nonce, body := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return "", fmt.Errorf("AI 密钥解密失败，JWT_SECRET 是否变更？")
	}
	return string(plain), nil
}

func (s *Server) readStoredAIConfig(ctx context.Context) (storedAIConfig, error) {
	var out storedAIConfig
	raw, err := s.st.GetSetting(ctx, aiConfigSettingKey)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("AI 配置格式错误")
	}
	return out, nil
}

func (s *Server) loadAIConfig(ctx context.Context) (aiRuntimeConfig, error) {
	stored, err := s.readStoredAIConfig(ctx)
	if err != nil {
		return aiRuntimeConfig{}, fmt.Errorf("AI 模型尚未配置，请先在「系统设置 → AI 模型」中填写")
	}
	key, err := s.decryptAISecret(stored.APIKeyEnc)
	if err != nil {
		return aiRuntimeConfig{}, err
	}
	cfg := aiRuntimeConfig{
		BaseURL: strings.TrimSpace(stored.BaseURL),
		Model:   strings.TrimSpace(stored.Model),
		APIKey:  strings.TrimSpace(key),
		Timeout: 60 * time.Second,
	}
	if !cfg.configured() {
		return aiRuntimeConfig{}, fmt.Errorf("AI 模型尚未配置，请先在「系统设置 → AI 模型」中填写")
	}
	return cfg, nil
}

func maskAISecret(key string) string {
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "••••"
	}
	return key[:4] + strings.Repeat("•", len(key)-8) + key[len(key)-4:]
}

func (s *Server) publicAIConfig(ctx context.Context) aiConfigPublic {
	stored, err := s.readStoredAIConfig(ctx)
	if err != nil {
		return aiConfigPublic{}
	}
	key, _ := s.decryptAISecret(stored.APIKeyEnc)
	var updated *time.Time
	if !stored.UpdatedAt.IsZero() {
		updated = &stored.UpdatedAt
	}
	return aiConfigPublic{
		BaseURL: stored.BaseURL, Model: stored.Model,
		HasKey: key != "", APIKeyMask: maskAISecret(key),
		Configured: stored.BaseURL != "" && stored.Model != "" && key != "",
		UpdatedAt:  updated,
	}
}

func (s *Server) handleGetAIConfig(w http.ResponseWriter, r *http.Request) {
	ok(w, s.publicAIConfig(r.Context()))
}

func (s *Server) handlePutAIConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string `json:"base_url"`
		Model   string `json:"model"`
		APIKey  string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	in.APIKey = strings.TrimSpace(in.APIKey)
	if in.BaseURL == "" || in.Model == "" {
		fail(w, http.StatusBadRequest, "Base URL 与模型名称不能为空")
		return
	}
	u, err := url.Parse(in.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		fail(w, http.StatusBadRequest, "Base URL 必须是 http:// 或 https:// 地址")
		return
	}

	stored, _ := s.readStoredAIConfig(r.Context())
	enc := stored.APIKeyEnc
	if in.APIKey != "" {
		enc, err = s.encryptAISecret(in.APIKey)
		if err != nil {
			fail(w, http.StatusInternalServerError, "加密 API Key 失败")
			return
		}
	}
	if enc == "" {
		fail(w, http.StatusBadRequest, "首次配置必须填写 API Key")
		return
	}
	if err := s.st.SetSetting(r.Context(), aiConfigSettingKey, map[string]any{
		"base_url": in.BaseURL, "model": in.Model, "api_key_enc": enc, "updated_at": time.Now(),
	}); err != nil {
		fail(w, http.StatusInternalServerError, "保存失败："+err.Error())
		return
	}
	if u := userFrom(r); u != nil {
		s.st.InsertOperationLog(r.Context(), model.OperationLog{
			Username: u.Username, Action: "ai.config", Target: aiConfigSettingKey, IP: clientIP(r),
		})
	}
	ok(w, s.publicAIConfig(r.Context()))
}
