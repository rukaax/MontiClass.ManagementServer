package api

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"monticlass/backend/internal/config"
	"monticlass/backend/internal/mqtt"
	"monticlass/backend/internal/store"
)

type Server struct {
	cfg *config.Config
	st  *store.Store
	ing *mqtt.Ingestor
}

func New(cfg *config.Config, st *store.Store, ing *mqtt.Ingestor) *Server {
	return &Server{cfg: cfg, st: st, ing: ing}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(s.accessLog)
	r.Use(s.cors)

	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		ok(w, map[string]string{"status": "up", "time": time.Now().Format(time.RFC3339)})
	})
	r.Get("/api/public/config", s.handlePublicConfig)
	r.Get("/api/openapi.json", s.handleOpenAPI)
	r.Get("/api/docs", s.handleSwaggerUI)
	r.Handle("/api/docs/assets/*", http.StripPrefix("/api/docs/assets/", s.swaggerAssetsHandler()))

	r.Post("/api/app/token", s.handleAppToken)

	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", s.handleLogin)
		r.Get("/oidc/start", s.handleOIDCStart)
		r.Get("/oidc/callback", s.handleOIDCCallback)
	})

	r.Post("/api/device/ai-decision", s.handleDeviceAIDecision)

	r.Group(func(r chi.Router) {
		r.Use(s.auth)
		r.Get("/api/auth/me", s.handleMe)
		r.Put("/api/auth/password", s.handleChangePassword)

		r.Get("/api/overview", s.handleOverview)
		r.Get("/api/devices", s.handleListDevices)
		r.Get("/api/devices/{id}", s.handleGetDevice)
		r.Get("/api/devices/{id}/latest", s.handleLatest)
		r.Get("/api/devices/{id}/series", s.handleSeries)
		r.Get("/api/devices/{id}/actuator", s.handleGetActuator)
		r.Get("/api/devices/{id}/actuator/logs", s.handleActuatorLogs)
		r.Get("/api/reports", s.handleReports)
		r.Get("/api/alarms", s.handleAlarms)
		r.Get("/api/logs/operation", s.handleOperationLogs)
		r.Get("/api/thresholds", s.handleListThresholds)
		r.Post("/api/users/me", s.handleUpdateSelf)

		r.Get("/api/ai/status", s.handleAIStatus)
		r.Post("/api/ai/chat", s.handleAIChat)
		r.Post("/api/ai/chat/stream", s.handleAIChatStream)
		r.Get("/api/ai/conversations", s.handleListAIConversations)
		r.Get("/api/ai/conversations/{id}", s.handleGetAIConversation)
		r.Delete("/api/ai/conversations/{id}", s.handleDeleteAIConversation)

		r.Group(func(r chi.Router) {
			r.Use(s.requireWrite)
			r.Put("/api/devices/{id}/actuator", s.handlePutActuator)
			r.Put("/api/devices/{id}/thresholds", s.handlePutDeviceThresholds)
			r.Put("/api/thresholds", s.handleUpsertThreshold)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin)
			r.Post("/api/devices", s.handleCreateDevice)
			r.Put("/api/devices/{id}", s.handleUpdateDevice)
			r.Delete("/api/devices/{id}", s.handleDeleteDevice)
			r.Delete("/api/thresholds/{id}", s.handleDeleteThreshold)
			r.Get("/api/oidc", s.handleGetOIDC)
			r.Get("/api/users", s.handleListUsers)
			r.Put("/api/oidc", s.handleSaveOIDC)
			r.Post("/api/users", s.handleCreateUser)
			r.Put("/api/users/{id}", s.handleUpdateUser)
			r.Delete("/api/users/{id}", s.handleDeleteUser)
			r.Get("/api/ai/config", s.handleGetAIConfig)
			r.Put("/api/ai/config", s.handlePutAIConfig)
			r.Get("/api/settings/{key}", s.handleGetSetting)
			r.Put("/api/settings/{key}", s.handleSetSetting)
		})
	})

	// SPA：找不到的路径一律回 index.html
	r.NotFound(s.serveSPA)
	return r
}

func (s *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(w, http.StatusNotFound, "接口不存在")
		return
	}
	clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if clean == "." || clean == "" {
		clean = "index.html"
	}
	full := filepath.Join(s.cfg.StaticDir, clean)
	if st, err := os.Stat(full); err == nil && !st.IsDir() {
		http.ServeFile(w, r, full)
		return
	}
	idx := filepath.Join(s.cfg.StaticDir, "index.html")
	if _, err := os.Stat(idx); err != nil {
		fail(w, http.StatusNotFound, "前端产物不存在，请先执行前端构建")
		return
	}
	http.ServeFile(w, r, idx)
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			slog.Info("http", "method", r.Method, "path", r.URL.Path,
				"status", ww.Status(), "ms", time.Since(start).Milliseconds())
		}
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (s.cfg.CORSOrigin == "*" || s.cfg.CORSOrigin == origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------- 响应封装 ----------------

func ok(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
}

func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": status, "message": msg})
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return strings.Split(ip, ",")[0]
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
