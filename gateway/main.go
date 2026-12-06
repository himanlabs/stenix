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
	shadowMode := strings.EqualFold(getEnvAny([]string{"STENO_MODE", "SLIVER_MODE"}, "active"), "shadow")
	foldEnabled := strings.EqualFold(getEnvAny([]string{"STENO_FOLD", "SLIVER_FOLD"}, "true"), "true")
	foldEndpoint := getEnv("FOLD_ENDPOINT", "http://127.0.0.1:9931/v1/chat/completions")

	// 1. Initialize steno-control (SQLite WAL + CORS-enabled stats API + fallback dashboard)
	control, err := NewControlPlane(getEnvAny([]string{"STENO_DB", "SLIVER_DB"}, "./steno.db"))
	if err != nil {
		log.Fatalf("failed to init steno-control: %v", err)
	}
	defer control.Close()

	// 2. Initialize steno-fold (local llama-server sidecar client)
	folder := NewStateFolder(foldEndpoint, foldEnabled)

	// 3. Initialize steno-engine (cache alignment + multi-LLM pruner + folder)
	engine := NewOptimizationEngine(folder)

	// 4. Initialize steno-proxy (data plane)
	proxy, err := NewStenoProxy(upstream, shadowMode, engine, control)
	if err != nil {
		log.Fatalf("failed to init steno-proxy: %v", err)
	}
	control.SetRuntimeConfig(engine.safety.Mode, engine.safety.UntrustedLabel, proxy.stepCache.Enabled())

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
		log.Printf("[steno-control] API & dashboard live at http://localhost:%s/dashboard", controlPort)
		if err := controlSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("control server error: %v", err)
		}
	}()

	go func() {
		log.Printf("[steno-proxy] listening on :%s -> %s (shadow=%v, fold=%v, cache_mode=%s, safe=%s, step_cache=%v)", proxyPort, upstream, shadowMode, foldEnabled, engine.cacheMode, engine.safety.Mode, proxy.stepCache.Enabled())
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
	log.Println("Steno shutdown complete")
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
