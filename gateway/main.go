package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	proxyPort := getEnv("PORT", "8080")
	controlPort := getEnv("CONTROL_PORT", "9090")
	upstream := getEnv("UPSTREAM_URL", "https://openrouter.ai/api")
	shadowMode := strings.EqualFold(getEnvAny([]string{"STENIX_MODE", "STENO_MODE"}, "shadow"), "shadow")
	foldEnabled := strings.EqualFold(getEnvAny([]string{"STENIX_FOLD", "STENO_FOLD"}, "false"), "true")
	foldEndpoint := getEnv("FOLD_ENDPOINT", "http://127.0.0.1:9931/v1/chat/completions")

	// 1. Initialize stenix-control (SQLite WAL + CORS-restricted stats API + fallback dashboard)
	control, err := NewControlPlane(getEnvAny([]string{"STENIX_DB", "STENO_DB"}, "./stenix.db"))
	if err != nil {
		log.Fatalf("failed to init stenix-control: %v", err)
	}
	defer control.Close()

	// 2. Initialize stenix-fold (local llama-server sidecar client)
	folder := NewStateFolder(foldEndpoint, foldEnabled)

	// 3. Initialize stenix-engine (cache alignment + multi-LLM pruner + safety + folder)
	engine := NewOptimizationEngine(folder)

	// 4. Initialize stenix-proxy (data plane)
	proxy, err := NewStenixProxy(upstream, shadowMode, engine, control)
	if err != nil {
		log.Fatalf("failed to init stenix-proxy: %v", err)
	}
	control.SetRuntimeConfig(engine.safety, proxy.stepCache.Enabled())
	control.SetStepCacheReset(proxy.stepCache.Reset)
	control.SetCanaryPct(proxy.canaryPct)

	warnIfOpenRelay(proxy.gatewayKey)

	controlSrv := &http.Server{
		Addr:              ":" + controlPort,
		Handler:           control.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	proxySrv := &http.Server{
		Addr:              ":" + proxyPort,
		Handler:           proxy,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("[stenix-control] API & dashboard live at http://localhost:%s/dashboard", controlPort)
		if err := controlSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("control server error: %v", err)
		}
	}()

	go func() {
		log.Printf("[stenix-proxy] listening on :%s -> %s (shadow=%v, canary=%d%%, fold=%v, cache_mode=%s, safe=%s, step_cache=%v, auth=%v)",
			proxyPort, upstream, shadowMode, proxy.canaryPct, foldEnabled, engine.cacheMode, engine.safety.Mode, proxy.stepCache.Enabled(), proxy.gatewayKey != "")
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

func warnIfOpenRelay(gatewayKey string) {
	if gatewayKey != "" {
		return
	}
	bindIP := strings.TrimSpace(getEnv("PROXY_BIND_IP", "127.0.0.1"))
	if bindIP == "127.0.0.1" || bindIP == "localhost" || bindIP == "::1" {
		return
	}
	for _, k := range []string{"UPSTREAM_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY"} {
		if os.Getenv(k) != "" {
			log.Printf("[stenix-proxy] WARNING: %s is set on non-loopback PROXY_BIND_IP=%s without STENIX_GATEWAY_KEY! Set STENIX_GATEWAY_KEY or bind PROXY_BIND_IP=127.0.0.1.", k, bindIP)
			return
		}
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvAny(keys []string, fallback string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return fallback
}
