package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"

	"monticlass/backend/internal/model"
)

type ctxKey string

const ctxUser ctxKey = "user"

type Claims struct {
	UserID      int64    `json:"uid"`
	Username    string   `json:"usr"`
	Role        string   `json:"role"`
	Permissions []string `json:"perm"`
	Source      string   `json:"src,omitempty"` // web / sso / app
	jwt.RegisteredClaims
}

func (s *Server) issueToken(u *model.User, source string) (string, time.Time, error) {
	exp := time.Now().Add(s.cfg.JWTTTL)
	claims := Claims{
		UserID:      u.ID,
		Username:    u.Username,
		Role:        u.Role,
		Permissions: u.Permissions,
		Source:      source,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprint(u.ID),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "monticlass",
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.cfg.JWTSecret))
	return tok, exp, err
}

func (s *Server) parseToken(raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// auth 校验 Bearer Token，并把用户信息放进 context。
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			fail(w, http.StatusUnauthorized, "缺少访问令牌")
			return
		}
		claims, err := s.parseToken(strings.TrimPrefix(raw, "Bearer "))
		if err != nil {
			fail(w, http.StatusUnauthorized, "令牌无效或已过期")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func userFrom(r *http.Request) *Claims {
	c, _ := r.Context().Value(ctxUser).(*Claims)
	return c
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if u == nil || u.Role != "admin" {
			fail(w, http.StatusForbidden, "需要管理员权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireWrite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if u == nil || (u.Role != "admin" && u.Role != "operator") {
			fail(w, http.StatusForbidden, "无权执行该操作")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	u, err := s.st.FindUser(r.Context(), in.Username)
	if err != nil || u.Disabled {
		fail(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		fail(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	tok, exp, err := s.issueToken(u, "web")
	if err != nil {
		fail(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}

	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		UserID: &u.ID, Username: u.Username, Action: "auth.login",
		Target: u.Username, IP: clientIP(r),
	})

	ok(w, map[string]any{"token": tok, "expires_at": exp, "user": u})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := userFrom(r)
	u, err := s.st.FindUserByID(r.Context(), c.UserID)
	if err != nil {
		fail(w, http.StatusNotFound, "用户不存在")
		return
	}
	ok(w, u)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	c := userFrom(r)
	var in struct {
		Old string `json:"old_password"`
		New string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.New) < 6 {
		fail(w, http.StatusBadRequest, "新密码至少 6 位")
		return
	}
	u, err := s.st.FindUserByID(r.Context(), c.UserID)
	if err != nil {
		fail(w, http.StatusNotFound, "用户不存在")
		return
	}
	if u.PasswordHash != "" {
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Old)) != nil {
			fail(w, http.StatusBadRequest, "原密码错误")
			return
		}
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.New), bcrypt.DefaultCost)
	if err := s.st.UpdateUser(r.Context(), *u, string(hash)); err != nil {
		fail(w, http.StatusInternalServerError, "修改失败")
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		UserID: &u.ID, Username: u.Username, Action: "user.password", Target: u.Username, IP: clientIP(r),
	})
	ok(w, map[string]string{"status": "ok"})
}

// ---------------- 安卓 App：内置密钥换短期 JWT ----------------

func (s *Server) handleAppToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Key == "" {
		fail(w, http.StatusBadRequest, "缺少密钥")
		return
	}

	raw, err := s.st.GetSetting(r.Context(), "android_connector")
	if err != nil {
		fail(w, http.StatusBadRequest, "服务端未配置 App 连接器")
		return
	}
	var cfg struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.Key == "" || !subtleCompare(cfg.Key, in.Key) {
		fail(w, http.StatusUnauthorized, "密钥无效")
		return
	}

	fake := &model.User{
		ID: 0, Username: "android-app", DisplayName: "安卓 App",
		Role: "operator", Permissions: []string{"app"},
	}
	tok, exp, err := s.issueToken(fake, "app")
	if err != nil {
		fail(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: "android-app", Action: "auth.app_token", Target: "android", IP: clientIP(r),
	})
	ok(w, map[string]any{"token": tok, "expires_at": exp, "role": "operator"})
}

func subtleCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// ---------------- OIDC（含 ID Token 签名校验） ----------------

func (s *Server) oauth2Config(ctx context.Context, c model.OIDCConfig) (*oauth2.Config, *oidc.Provider, error) {
	p, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, nil, err
	}
	scopes := strings.Fields(c.Scopes)
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	return &oauth2.Config{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  c.RedirectURL,
		Scopes:       scopes,
	}, p, nil
}

func (s *Server) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.GetOIDC(r.Context())
	if err != nil || !c.Enabled || c.Issuer == "" {
		fail(w, http.StatusBadRequest, "未启用 OIDC 登录")
		return
	}
	oc, _, err := s.oauth2Config(r.Context(), c)
	if err != nil {
		fail(w, http.StatusBadGateway, "无法获取 OIDC 配置："+err.Error())
		return
	}

	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	state := hex.EncodeToString(buf)

	// PKCE：Kanidm / Keycloak 等会强制要求 code_challenge，
	// 缺了它换 token 时会报 "token.CodeChallenge: empty"
	codeVerifier := oauth2.GenerateVerifier()
	_ = s.st.RDB.Set(r.Context(), "mc:oidc:state:"+state, codeVerifier, 10*time.Minute).Err()

	http.Redirect(w, r, oc.AuthCodeURL(state, oauth2.S256ChallengeOption(codeVerifier)), http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	if code == "" || state == "" {
		fail(w, http.StatusBadRequest, "缺少 code/state")
		return
	}

	// state 一次性校验，同时取出 code_verifier
	codeVerifier, err := s.st.RDB.GetDel(r.Context(), "mc:oidc:state:"+state).Result()
	if err != nil || codeVerifier == "" {
		fail(w, http.StatusBadRequest, "state 无效或已过期")
		return
	}

	c, err := s.st.GetOIDC(r.Context())
	if err != nil || !c.Enabled {
		fail(w, http.StatusBadRequest, "未启用 OIDC")
		return
	}
	oc, provider, err := s.oauth2Config(r.Context(), c)
	if err != nil {
		fail(w, http.StatusBadGateway, "OIDC 发现失败："+err.Error())
		return
	}

	tok, err := oc.Exchange(r.Context(), code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		fail(w, http.StatusBadGateway, "换取 token 失败："+err.Error()+
			"（若提示 client_secret 无效，检查密钥；若提示 CodeChallenge empty，确认已升级到带 PKCE 的版本）")
		return
	}
	rawID, _ := tok.Extra("id_token").(string)
	if rawID == "" {
		fail(w, http.StatusBadGateway, "IdP 未返回 id_token，请确认 scope 含 openid")
		return
	}

	// 校验签名、aud、exp、iss —— 这一步之前是缺失的
	verifier := provider.Verifier(&oidc.Config{ClientID: c.ClientID})
	idToken, err := verifier.Verify(r.Context(), rawID)
	if err != nil {
		fail(w, http.StatusUnauthorized, "ID Token 校验失败："+err.Error())
		return
	}

	var claims struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil || claims.Sub == "" {
		fail(w, http.StatusUnauthorized, "ID Token 载荷无效")
		return
	}
	name := claims.Name
	if name == "" {
		name = claims.PreferredUsername
	}

	u, err := s.st.UpsertOIDCUser(r.Context(), claims.Sub, claims.Email, name)
	if err != nil {
		fail(w, http.StatusInternalServerError, "建档失败")
		return
	}
	if u.Disabled {
		fail(w, http.StatusForbidden, "账号已被禁用")
		return
	}

	jt, _, err := s.issueToken(u, "sso")
	if err != nil {
		fail(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		UserID: &u.ID, Username: u.Username, Action: "auth.oidc", Target: claims.Email, IP: clientIP(r),
	})

	http.Redirect(w, r, fmt.Sprintf("/#/sso/callback?token=%s", jt), http.StatusFound)
}
