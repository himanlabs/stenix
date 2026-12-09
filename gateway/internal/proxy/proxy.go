package proxy

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"stenix/internal/config"
	"stenix/internal/model"
	"stenix/internal/optimizer"
	"stenix/internal/pricing"
	"stenix/internal/stepcache"
	"stenix/internal/store"
)

type reqTraceKey struct{}

type reqTrace struct {
	reqID    string
	recorded bool
}

type providerRoute struct {
	prefix string
	name   string
	target *url.URL
	envKey string
}

// StenixProxy is the data-plane HTTP reverse proxy handling multi-provider routing,
// gateway authentication, canary assignment, fail-open optimization, and SSE usage tapping.
type StenixProxy struct {
	cfg           config.Config
	defaultTarget *url.URL
	routes        []providerRoute
	reqCounter    atomic.Uint64
	engine        *optimizer.Engine
	optimizeFn    func(context.Context, []byte) ([]byte, model.OptimizationStats, error)
	store         *store.SQLiteStore
	stepCache     *stepcache.Tracker
	reverse       *httputil.ReverseProxy
}

func NewStenixProxy(cfg config.Config, engine *optimizer.Engine, s *store.SQLiteStore, tracker *stepcache.Tracker) (*StenixProxy, error) {
	targetURL, err := url.Parse(cfg.UpstreamURL)
	if err != nil {
		return nil, err
	}

	var optFn func(context.Context, []byte) ([]byte, model.OptimizationStats, error)
	if engine != nil {
		optFn = engine.Optimize
	}

	sp := &StenixProxy{
		cfg:           cfg,
		defaultTarget: targetURL,
		engine:        engine,
		optimizeFn:    optFn,
		store:         s,
		stepCache:     tracker,
	}

	routeSpecs := []struct {
		prefix, name, envURL, defaultURL, envKey string
	}{
		{"/openai", "openai", "OPENAI_UPSTREAM_URL", "https://api.openai.com", "OPENAI_API_KEY"},
		{"/anthropic", "anthropic", "ANTHROPIC_UPSTREAM_URL", "https://api.anthropic.com", "ANTHROPIC_API_KEY"},
		{"/gemini", "gemini", "GEMINI_UPSTREAM_URL", "https://generativelanguage.googleapis.com", "GEMINI_API_KEY"},
		{"/openrouter", "openrouter", "OPENROUTER_UPSTREAM_URL", "https://openrouter.ai/api", "OPENROUTER_API_KEY"},
	}
	for _, spec := range routeSpecs {
		parsed, err := url.Parse(config.EnvStr(spec.envURL, spec.defaultURL))
		if err != nil {
			return nil, err
		}
		sp.routes = append(sp.routes, providerRoute{
			prefix: spec.prefix,
			name:   spec.name,
			target: parsed,
			envKey: spec.envKey,
		})
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          256,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	sp.reverse = &httputil.ReverseProxy{
		FlushInterval:  -1,
		Transport:      transport,
		Director:       sp.directRequest,
		ModifyResponse: sp.inspectResponse,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("[stenix-proxy] upstream error on %s: %v", r.URL.Path, err)
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error": map[string]any{
					"message": "upstream LLM provider unreachable",
					"type":    "stenix_upstream_error",
				},
			})
		},
	}
	return sp, nil
}

// SetOptimizeFunc overrides the optimization hook (used in tests for fault/panic injection).
func (sp *StenixProxy) SetOptimizeFunc(fn func(context.Context, []byte) ([]byte, model.OptimizationStats, error)) {
	sp.optimizeFn = fn
}

func (sp *StenixProxy) authorized(r *http.Request) bool {
	if sp.cfg.GatewayKey == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Stenix-Key")), []byte(sp.cfg.GatewayKey)) == 1
}

func (sp *StenixProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/healthz":
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
			return
		case "/readyz":
			sp.handleReadyz(w)
			return
		}
	}

	if !sp.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}

	seq := sp.reqCounter.Add(1)
	trace := &reqTrace{reqID: fmt.Sprintf("%d-%d", time.Now().UnixNano(), seq)}
	r = r.WithContext(context.WithValue(r.Context(), reqTraceKey{}, trace))
	sp.reverse.ServeHTTP(&sseFlusherWriter{ResponseWriter: w}, r)
}

func (sp *StenixProxy) handleReadyz(w http.ResponseWriter) {
	mode := "ACTIVE"
	if sp.cfg.ShadowMode {
		mode = "SHADOW"
	}
	cacheMode := sp.cfg.CacheMode
	foldEnabled := sp.cfg.FoldEnabled
	safety := sp.cfg.Safety
	if sp.engine != nil {
		cacheMode = sp.engine.CacheMode()
		foldEnabled = sp.engine.FolderEnabled()
		safety = sp.engine.SafetyConfig()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":             "ready",
		"mode":               mode,
		"canary_pct":         sp.cfg.CanaryPct,
		"auth_required":      sp.cfg.GatewayKey != "",
		"cache_mode":         cacheMode,
		"fold_enabled":       foldEnabled,
		"safe_mode":          safety.Mode,
		"untrusted_label":    safety.UntrustedLabel,
		"drop_aria_hidden":   safety.DropAriaHidden,
		"step_cache_enabled": sp.stepCache.Enabled(),
	})
}

func (sp *StenixProxy) resolveTarget(reqPath string) (*url.URL, string, string, string) {
	for _, rt := range sp.routes {
		if reqPath == rt.prefix || strings.HasPrefix(reqPath, rt.prefix+"/") {
			stripped := strings.TrimPrefix(reqPath, rt.prefix)
			if stripped == "" {
				stripped = "/"
			}
			return rt.target, stripped, rt.name, rt.envKey
		}
	}
	provider := detectProviderName(sp.defaultTarget, reqPath)
	return sp.defaultTarget, reqPath, provider, providerEnvKey(provider)
}

func (sp *StenixProxy) directRequest(req *http.Request) {
	origPath := req.URL.Path
	sessionKey := deriveSessionKey(req)
	taskID := strings.TrimSpace(req.Header.Get("X-Stenix-Task"))

	req.Header.Del("X-Stenix-Key")
	req.Header.Del("X-Stenix-Session")
	req.Header.Del("X-Stenix-Task")

	targetURL, forwardedPath, provider, providerKeyEnv := sp.resolveTarget(origPath)
	req.URL.Scheme = targetURL.Scheme
	req.URL.Host = targetURL.Host
	req.URL.Path = joinTargetPath(targetURL.Path, forwardedPath)
	req.URL.RawPath = ""
	if targetURL.RawQuery != "" && req.URL.RawQuery != "" {
		req.URL.RawQuery = targetURL.RawQuery + "&" + req.URL.RawQuery
	} else if targetURL.RawQuery != "" {
		req.URL.RawQuery = targetURL.RawQuery
	}

	req.Host = targetURL.Host
	req.Header.Del("Accept-Encoding")

	sp.applyAuthHeaders(req, targetURL, provider, providerKeyEnv)
	sp.interceptRequest(req, origPath, provider, sessionKey, taskID)
}

func (sp *StenixProxy) applyAuthHeaders(req *http.Request, targetURL *url.URL, provider, providerKeyEnv string) {
	masterKey := os.Getenv("UPSTREAM_API_KEY")
	providerKey := ""
	if providerKeyEnv != "" {
		providerKey = os.Getenv(providerKeyEnv)
	}
	if masterKey != "" {
		setProviderAuthHeader(req, targetURL, provider, masterKey)
		return
	}
	if providerKey == "" {
		return
	}
	hasClientAuth := req.Header.Get("Authorization") != "" ||
		req.Header.Get("x-api-key") != "" ||
		req.Header.Get("x-goog-api-key") != ""
	if !hasClientAuth || sp.cfg.ForceAuthKey {
		setProviderAuthHeader(req, targetURL, provider, providerKey)
	}
}

func setProviderAuthHeader(req *http.Request, targetURL *url.URL, provider, key string) {
	host := strings.ToLower(targetURL.Host)
	switch {
	case provider == "anthropic" || strings.Contains(host, "anthropic.com"):
		req.Header.Set("x-api-key", key)
		req.Header.Del("Authorization")
	case provider == "gemini" || strings.Contains(host, "generativelanguage.googleapis.com"):
		if strings.Contains(strings.ToLower(req.URL.Path), "/openai") {
			req.Header.Set("Authorization", "Bearer "+key)
		} else {
			req.Header.Set("x-goog-api-key", key)
			req.Header.Del("Authorization")
		}
	default:
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

func (sp *StenixProxy) assignArm(taskID string) (active bool, taskHash, mode string) {
	active = !sp.cfg.ShadowMode
	if taskID != "" {
		taskHash = store.ShortHash(taskID)
		if sp.cfg.CanaryPct > 0 {
			h := fnv.New32a()
			_, _ = h.Write([]byte(taskID))
			active = int(h.Sum32()%100) < sp.cfg.CanaryPct
		}
	}
	if active {
		return true, taskHash, "ACTIVE"
	}
	return false, taskHash, "SHADOW"
}

func (sp *StenixProxy) interceptRequest(req *http.Request, metricPath, provider, sessionKey, taskID string) {
	if req.Method != http.MethodPost || req.Body == nil {
		return
	}
	ct := strings.ToLower(req.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "application/json") {
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(req.Body, sp.cfg.MaxBodyBytes+1))
	if err != nil || len(rawBody) == 0 {
		_ = req.Body.Close()
		return
	}
	if int64(len(rawBody)) > sp.cfg.MaxBodyBytes {
		log.Printf("[stenix-proxy] fail-open body exceeds MAX_BODY_BYTES (%d) on %s", sp.cfg.MaxBodyBytes, metricPath)
		req.Body = struct {
			io.Reader
			io.Closer
		}{
			Reader: io.MultiReader(bytes.NewReader(rawBody), req.Body),
			Closer: req.Body,
		}
		return
	}
	_ = req.Body.Close()

	active, taskHash, mode := sp.assignArm(taskID)
	start := time.Now()
	finalBody, hashBody, recordedStats := sp.runOptimizeSafely(req.Context(), rawBody, metricPath, active)

	modelName := recordedStats.Model
	if modelName == "" {
		modelName = extractModelFromPath(metricPath)
	}

	repeatStep := false
	repeatSavedUSD := 0.0
	var breaks model.CacheBreakInfo
	if !recordedStats.Bypassed && len(hashBody) > 0 && sp.stepCache != nil {
		repeatStep, _, breaks = sp.stepCache.InspectRequest(sessionKey, provider, modelName, hashBody)
		if repeatStep {
			basisBytes := recordedStats.PrunedBytes
			if !active || basisBytes <= 0 {
				basisBytes = recordedStats.OriginalBytes
			}
			if estTok := basisBytes / 4; estTok > 0 {
				repeatSavedUSD = float64(estTok) / 1_000_000.0 * pricing.Lookup(modelName).InputPerMillion
			}
		}
	}

	trace, _ := req.Context().Value(reqTraceKey{}).(*reqTrace)
	reqID := ""
	if trace != nil {
		reqID = trace.reqID
	}

	if sp.store != nil && !recordedStats.Bypassed {
		if trace != nil {
			trace.recorded = true
		}
		sp.store.Record(model.MetricEvent{
			RequestID:         reqID,
			Timestamp:         time.Now(),
			Path:              metricPath,
			Provider:          provider,
			Model:             modelName,
			Mode:              mode,
			TaskHash:          taskHash,
			OrigBytes:         recordedStats.OriginalBytes,
			PrunedBytes:       recordedStats.PrunedBytes,
			TokensSaved:       recordedStats.ApproxSaved,
			OverheadMs:        time.Since(start).Milliseconds(),
			Folded:            recordedStats.Folded,
			HiddenFound:       recordedStats.Safety.HiddenFound,
			HiddenDropped:     recordedStats.Safety.HiddenDropped,
			InvisibleChars:    recordedStats.Safety.InvisibleChars,
			SuspiciousPhrases: recordedStats.Safety.SuspiciousPhrases,
			Fallbacks:         recordedStats.Safety.Fallbacks,
			RepeatStep:        repeatStep,
			RepeatSavedUSD:    repeatSavedUSD,
			CacheBreaks:       breaks.Count,
			SystemDrift:       breaks.SystemDrift,
			ToolsDrift:        breaks.ToolsDrift,
			PrefixMutation:    breaks.PrefixMutation,
		})
	}

	req.Body = io.NopCloser(bytes.NewReader(finalBody))
	req.ContentLength = int64(len(finalBody))
	req.Header.Set("Content-Length", strconv.Itoa(len(finalBody)))
}

func (sp *StenixProxy) runOptimizeSafely(reqCtx context.Context, rawBody []byte, metricPath string, active bool) (finalBody, hashBody []byte, stats model.OptimizationStats) {
	foldTimeout := 1500 * time.Millisecond
	if sp.engine != nil {
		foldTimeout = sp.engine.FoldTimeout()
	}
	ctx, cancel := context.WithTimeout(reqCtx, foldTimeout+300*time.Millisecond)
	defer cancel()

	type result struct {
		body  []byte
		stats model.OptimizationStats
		err   error
	}
	ch := make(chan result, 1)
	optFn := sp.optimizeFn
	if optFn == nil && sp.engine != nil {
		optFn = sp.engine.Optimize
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[stenix-proxy] recovered panic in Optimize: %v", r)
				ch <- result{err: fmt.Errorf("panic: %v", r)}
			}
		}()
		if optFn == nil {
			ch <- result{body: rawBody, stats: model.OptimizationStats{OriginalBytes: len(rawBody), PrunedBytes: len(rawBody), Bypassed: true}}
			return
		}
		b, st, e := optFn(ctx, rawBody)
		ch <- result{body: b, stats: st, err: e}
	}()

	select {
	case res := <-ch:
		if res.err != nil {
			log.Printf("[stenix-proxy] fail-open parse err on %s: %v", metricPath, res.err)
			return rawBody, nil, model.OptimizationStats{OriginalBytes: len(rawBody), PrunedBytes: len(rawBody)}
		}
		if !res.stats.Bypassed {
			hashBody = res.body
		}
		if !active || res.stats.Bypassed {
			return rawBody, hashBody, res.stats
		}
		return res.body, hashBody, res.stats
	case <-ctx.Done():
		log.Printf("[stenix-proxy] fail-open outer timeout on %s", metricPath)
		return rawBody, nil, model.OptimizationStats{OriginalBytes: len(rawBody), PrunedBytes: len(rawBody)}
	}
}

func (sp *StenixProxy) inspectResponse(resp *http.Response) error {
	if sp.store == nil || resp == nil || resp.Body == nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	if resp.Header.Get("Content-Encoding") != "" {
		return nil
	}
	trace, _ := resp.Request.Context().Value(reqTraceKey{}).(*reqTrace)
	if trace == nil || !trace.recorded || trace.reqID == "" {
		return nil
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isSSE := strings.Contains(ct, "text/event-stream")
	isJSON := strings.Contains(ct, "application/json")
	if !isSSE && !isJSON {
		return nil
	}

	resp.Body = &usageTapReadCloser{
		inner: resp.Body,
		reqID: trace.reqID,
		store: sp.store,
		isSSE: isSSE,
	}
	return nil
}

func deriveSessionKey(req *http.Request) string {
	if s := strings.TrimSpace(req.Header.Get("X-Stenix-Session")); s != "" {
		return "sess:" + store.ShortHash(s)
	}
	for _, hdr := range []string{"Authorization", "x-api-key", "x-goog-api-key"} {
		if v := strings.TrimSpace(req.Header.Get(hdr)); v != "" {
			return "key:" + store.ShortHash(v)
		}
	}
	return "default"
}

func extractModelFromPath(reqPath string) string {
	idx := strings.Index(reqPath, "/models/")
	if idx < 0 {
		return ""
	}
	rest := reqPath[idx+len("/models/"):]
	if colon := strings.IndexByte(rest, ':'); colon >= 0 {
		rest = rest[:colon]
	}
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	return strings.TrimSpace(rest)
}

func joinTargetPath(basePath, reqPath string) string {
	base := strings.TrimRight(basePath, "/")
	if reqPath == "" {
		if base == "" {
			return "/"
		}
		return base
	}
	if !strings.HasPrefix(reqPath, "/") {
		reqPath = "/" + reqPath
	}
	if (strings.HasSuffix(base, "/v1") || strings.HasSuffix(base, "/openai")) &&
		(reqPath == "/v1" || strings.HasPrefix(reqPath, "/v1/")) {
		reqPath = strings.TrimPrefix(reqPath, "/v1")
	}
	if base == "" {
		if reqPath == "" {
			return "/"
		}
		return reqPath
	}
	return base + reqPath
}

func detectProviderName(target *url.URL, reqPath string) string {
	host := strings.ToLower(target.Host)
	p := strings.ToLower(reqPath)
	switch {
	case strings.Contains(host, "anthropic.com") || strings.HasPrefix(p, "/v1/messages"):
		return "anthropic"
	case strings.Contains(host, "openai.com") || strings.Contains(host, "openai.azure.com"):
		return "openai"
	case strings.Contains(host, "generativelanguage.googleapis.com") || strings.Contains(host, "aiplatform.googleapis.com"):
		return "gemini"
	case strings.Contains(host, "openrouter.ai"):
		return "openrouter"
	default:
		if host != "" {
			return host
		}
		return "custom"
	}
}

func providerEnvKey(provider string) string {
	switch provider {
	case "openai":
		return "OPENAI_API_KEY"
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "gemini":
		return "GEMINI_API_KEY"
	case "openrouter":
		return "OPENROUTER_API_KEY"
	default:
		return ""
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
