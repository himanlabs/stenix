package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stenix/internal/config"
	"stenix/internal/control"
	"stenix/internal/optimizer"
	"stenix/internal/proxy"
	"stenix/internal/stepcache"
	"stenix/internal/store"
)

func main() {
	cfg := config.Load()

	// 1. Repository / Store layer (SQLite WAL)
	dbStore, err := store.NewSQLiteStore(cfg.DBPath)
	if err != nil {
		log.Fatalf("failed to init stenix-store: %v", err)
	}
	defer dbStore.Close()

	// 2. Domain services (optimizer, semantic folder, session stepcache)
	folder := optimizer.NewStateFolder(
		cfg.FoldEndpoint,
		cfg.FoldModel,
		cfg.FoldEnabled,
		cfg.FoldMinBytes,
		cfg.FoldChunkSize,
		cfg.KeepRecent,
	)
	engine := optimizer.NewEngine(cfg, folder)
	tracker := stepcache.NewTracker(cfg.StepCacheEnabled, cfg.StepCacheSize)

	// 3. Controllers (control plane & data-plane proxy)
	ctrl := control.NewController(cfg, dbStore, tracker.Reset)
	dataProxy, err := proxy.NewStenixProxy(cfg, engine, dbStore, tracker)
	if err != nil {
		log.Fatalf("failed to init stenix-proxy: %v", err)
	}

	warnIfOpenRelay(cfg)

	controlSrv := &http.Server{
		Addr:              ":" + cfg.ControlPort,
		Handler:           ctrl.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	proxySrv := &http.Server{
		Addr:              ":" + cfg.ProxyPort,
		Handler:           dataProxy,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("[stenix-control] API & dashboard live at http://localhost:%s/dashboard", cfg.ControlPort)
		if err := controlSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("control server error: %v", err)
		}
	}()

	go func() {
		log.Printf("[stenix-proxy] listening on :%s -> %s (shadow=%v, canary=%d%%, fold=%v, cache_mode=%s, safe=%s, step_cache=%v, auth=%v)",
			cfg.ProxyPort, cfg.UpstreamURL, cfg.ShadowMode, cfg.CanaryPct, cfg.FoldEnabled, cfg.CacheMode, cfg.Safety.Mode, tracker.Enabled(), cfg.GatewayKey != "")
		if err := proxySrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("proxy server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = proxySrv.Shutdown(ctx)
	_ = controlSrv.Shutdown(ctx)
	log.Println("Stenix shutdown complete")
}

func warnIfOpenRelay(cfg config.Config) {
	if cfg.GatewayKey != "" {
		return
	}
	if cfg.ProxyBindIP == "127.0.0.1" || cfg.ProxyBindIP == "localhost" || cfg.ProxyBindIP == "::1" {
		return
	}
	for _, k := range []string{"UPSTREAM_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY"} {
		if os.Getenv(k) != "" {
			log.Printf("[stenix-proxy] WARNING: %s is set on non-loopback PROXY_BIND_IP=%s without STENIX_GATEWAY_KEY! Set STENIX_GATEWAY_KEY or bind PROXY_BIND_IP=127.0.0.1.", k, cfg.ProxyBindIP)
			return
		}
	}
}
