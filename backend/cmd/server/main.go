package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"monticlass/backend/internal/api"
	"monticlass/backend/internal/broker"
	"monticlass/backend/internal/config"
	"monticlass/backend/internal/mqtt"
	"monticlass/backend/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("配置错误", "err", err)
		os.Exit(1)
	}

	// 静态目录自动探测，避免"前端产物不存在"取决于从哪个目录启动
	if dir, tried := config.ResolveStatic(cfg.StaticDir); dir != "" {
		cfg.StaticDir = dir
	} else {
		slog.Warn("没找到前端产物，仅提供 API", "tried", tried)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	st, err := store.New(ctx, cfg.PgURL, cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB, cfg.HotDays)
	if err != nil {
		slog.Error("存储初始化失败", "err", err)
		os.Exit(1)
	}
	defer st.Close()
	slog.Info("数据库已连接", "hot_days", cfg.HotDays)

	// 内置 MQTT broker：一个进程同时提供 API + MQTT
	if cfg.BrokerEnabled {
		br, err := broker.Start(cfg.BrokerTCP, cfg.BrokerWS, cfg.BrokerPass)
		if err != nil {
			slog.Error("内置 MQTT 启动失败（端口可能被占用）", "err", err)
		} else {
			defer br.Close()
			if cfg.MQTTUser == "" {
				cfg.MQTTUser = "backend"
			}
			if cfg.MQTTPass == "" {
				cfg.MQTTPass = cfg.BrokerPass
			}
			slog.Info("内置 MQTT 已启动", "tcp", cfg.BrokerTCP, "ws", cfg.BrokerWS)
		}
	}

	ing := mqtt.New(st, cfg)
	defer ing.Close()

	srv := api.New(cfg, st, ing)
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// 先起 HTTP，MQTT 在后台连；Broker 挂了也不影响看历史数据
	go func() {
		slog.Info("HTTP 服务已启动", "addr", cfg.Addr, "static", cfg.StaticDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP 服务异常退出", "err", err)
			cancel()
		}
	}()

	go func() {
		if err := ing.Start(ctx); err != nil {
			slog.Error("MQTT 启动失败，实时数据将不可用", "err", err)
		}
	}()

	<-ctx.Done()
	slog.Info("正在关闭…")
	shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	_ = httpSrv.Shutdown(shutdownCtx)
	ing.Close()
}
