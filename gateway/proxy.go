package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMaxBodyBytes int64 = 32 * 1024 * 1024
	maxUsageJSONTap           = 512 * 1024
	maxUsageSSELine           = 256 * 1024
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

type StenixProxy struct {
	defaultTarget *url.URL
	routes        []providerRoute
	shadowMode    bool
	forceKey      bool
	maxBodyBytes  int64
	reqCounter    atomic.Uint64
	engine        *OptimizationEngine
	control       *ControlPlane
	stepCache     *StepCache
	reverse       *httputil.ReverseProxy
}

func NewStenixProxy(upstream string, shadowMode bool, engine *OptimizationEngine, control *ControlPlane) (*StenixProxy, error) {
	targetURL, err := url.Parse(upstream)
	if err != nil {
		return nil, err
	}

	maxBody := defaultMaxBodyBytes
	if v := os.Getenv("MAX_BODY_BYTES"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			maxBody = parsed
		}
	}

	sp := &StenixProxy{
		defaultTarget: targetURL,
		shadowMode:    shadowMode,
		forceKey:      strings.EqualFold(os.Getenv("FORCE_UPSTREAM_KEY"), "true"),
		maxBodyBytes:  maxBody,
		engine:        engine,
		control:       control,
		stepCache:     NewStepCache(),
	}

	routeSpecs := []struct {
		prefix     string
		name       string
		envURL     string
		defaultURL string
		envKey     string
	}{
		{"/openai", "openai", "OPENAI_UPSTREAM_URL", "https://api.openai.com", "OPENAI_API_KEY"},
		{"/anthropic", "anthropic", "ANTHROPIC_UPSTREAM_URL", "https://api.anthropic.com", "ANTHROPIC_API_KEY"},
		{"/gemini", "gemini", "GEMINI_UPSTREAM_URL", "https://generativelanguage.googleapis.com", "GEMINI_API_KEY"},
		{"/openrouter", "openrouter", "OPENROUTER_UPSTREAM_URL", "https://openrouter.ai/api", "OPENROUTER_API_KEY"},
	}

	for _, spec := range routeSpecs {
		rawURL := getEnv(spec.envURL, spec.defaultURL)
		parsed, err := url.Parse(rawURL)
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

	rp := &httputil.ReverseProxy{
		FlushInterval:  -1,
		Transport:      transport,
		Director:       sp.directRequest,
		ModifyResponse: sp.inspectResponse,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("[stenix-proxy] upstream error on %s: %v", r.URL.Path, err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"message": "upstream LLM provider unreachable",
					"type":    "stenix_upstream_error",
				},
			})
		},
	}
	sp.reverse = rp
	return sp, nil
}

func (sp *StenixProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/healthz":
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
			return
		case "/readyz":
			mode := "ACTIVE"
			if sp.shadowMode {
				mode = "SHADOW"
			}
			foldEnabled := sp.engine != nil && sp.engine.folder != nil && sp.engine.folder.enabled
			cacheMode := "prefix_lock"
			safeMode := SafeModeFlag
			untrustedLabel := false
			dropAriaHidden := false
			if sp.engine != nil {
				cacheMode = sp.engine.cacheMode
				safeMode = sp.engine.safety.Mode
				untrustedLabel = sp.engine.safety.UntrustedLabel
				dropAriaHidden = sp.engine.safety.DropAriaHidden
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":             "ready",
				"mode":               mode,
				"cache_mode":         cacheMode,
				"fold_enabled":       foldEnabled,
				"safe_mode":          safeMode,
				"untrusted_label":    untrustedLabel,
				"drop_aria_hidden":   dropAriaHidden,
				"step_cache_enabled": sp.stepCache.Enabled(),
			})
			return
		}
	}

	seq := sp.reqCounter.Add(1)
	trace := &reqTrace{
		reqID: fmt.Sprintf("%d-%d", time.Now().UnixNano(), seq),
	}
	r = r.WithContext(context.WithValue(r.Context(), reqTraceKey{}, trace))
	sp.reverse.ServeHTTP(&sseFlusherWriter{ResponseWriter: w}, r)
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
	targetURL, forwardedPath, provider, providerKeyEnv := sp.resolveTarget(origPath)

	joinedPath := joinTargetPath(targetURL.Path, forwardedPath)
	req.URL.Scheme = targetURL.Scheme
	req.URL.Host = targetURL.Host
	req.URL.Path = joinedPath
	req.URL.RawPath = ""
	if targetURL.RawQuery != "" && req.URL.RawQuery != "" {
		req.URL.RawQuery = targetURL.RawQuery + "&" + req.URL.RawQuery
	} else if targetURL.RawQuery != "" {
		req.URL.RawQuery = targetURL.RawQuery
	}

	req.Host = targetURL.Host
	req.Header.Del("Accept-Encoding")

	sp.applyAuthHeaders(req, targetURL, provider, providerKeyEnv)
	sp.interceptRequest(req, origPath, provider)
}

func (sp *StenixProxy) applyAuthHeaders(req *http.Request, targetURL *url.URL, provider string, providerKeyEnv string) {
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

	if !hasClientAuth || sp.forceKey {
		setProviderAuthHeader(req, targetURL, provider, providerKey)
	}
}

func setProviderAuthHeader(req *http.Request, targetURL *url.URL, provider string, key string) {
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

func (sp *StenixProxy) interceptRequest(req *http.Request, metricPath string, provider string) {
	if req.Method != http.MethodPost || req.Body == nil {
		return
	}

	ct := strings.ToLower(req.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "application/json") {
		return
	}

	limited := io.LimitReader(req.Body, sp.maxBodyBytes+1)
	rawBody, err := io.ReadAll(limited)
	if err != nil || len(rawBody) == 0 {
		_ = req.Body.Close()
		return
	}

	// Oversized request: fail-open without buffering the rest in memory.
	if int64(len(rawBody)) > sp.maxBodyBytes {
		log.Printf("[stenix-proxy] fail-open body exceeds MAX_BODY_BYTES (%d) on %s", sp.maxBodyBytes, metricPath)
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

	start := time.Now()
	outerTimeout := sp.engine.foldTimeout + 300*time.Millisecond
	ctx, cancel := context.WithTimeout(req.Context(), outerTimeout)
	defer cancel()

	type result struct {
		body  []byte
		stats OptimizationStats
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		b, st, e := sp.engine.Optimize(ctx, rawBody)
		ch <- result{body: b, stats: st, err: e}
	}()

	mode := "ACTIVE"
	if sp.shadowMode {
		mode = "SHADOW"
	}

	var finalBody []byte
	var hashBody []byte
	var recordedStats OptimizationStats

	select {
	case res := <-ch:
		if res.err != nil {
			log.Printf("[stenix-proxy] fail-open parse err on %s: %v", metricPath, res.err)
			finalBody = rawBody
			recordedStats = OptimizationStats{OriginalBytes: len(rawBody), PrunedBytes: len(rawBody)}
		} else {
			recordedStats = res.stats
			if !res.stats.Bypassed {
				hashBody = res.body
			}
			if sp.shadowMode || res.stats.Bypassed {
				finalBody = rawBody
			} else {
				finalBody = res.body
			}
		}
	case <-ctx.Done():
		log.Printf("[stenix-proxy] fail-open outer timeout on %s", metricPath)
		finalBody = rawBody
		recordedStats = OptimizationStats{OriginalBytes: len(rawBody), PrunedBytes: len(rawBody)}
	}

	modelName := recordedStats.Model
	if modelName == "" {
		modelName = extractModelFromPath(metricPath)
	}

	repeatStep := false
	repeatSavedUSD := 0.0
	if !recordedStats.Bypassed && len(hashBody) > 0 && sp.stepCache != nil {
		repeatStep, _ = sp.stepCache.CheckAndRecord(provider, modelName, hashBody)
		if repeatStep {
			basisBytes := recordedStats.PrunedBytes
			if sp.shadowMode || basisBytes <= 0 {
				basisBytes = recordedStats.OriginalBytes
			}
			estTok := basisBytes / 4
			if estTok > 0 {
				repeatSavedUSD = float64(estTok) / 1_000_000.0 * LookupModelPricing(modelName).InputPerMillion
			}
		}
	}

	trace, _ := req.Context().Value(reqTraceKey{}).(*reqTrace)
	reqID := ""
	if trace != nil {
		reqID = trace.reqID
	}

	overhead := time.Since(start).Milliseconds()
	if sp.control != nil && !recordedStats.Bypassed {
		if trace != nil {
			trace.recorded = true
		}
		sp.control.Record(MetricEvent{
			RequestID:         reqID,
			Timestamp:         time.Now(),
			Path:              metricPath,
			Provider:          provider,
			Model:             modelName,
			Mode:              mode,
			OrigBytes:         recordedStats.OriginalBytes,
			PrunedBytes:       recordedStats.PrunedBytes,
			TokensSaved:       recordedStats.ApproxSaved,
			OverheadMs:        overhead,
			Folded:            recordedStats.Folded,
			HiddenFound:       recordedStats.Safety.HiddenFound,
			HiddenDropped:     recordedStats.Safety.HiddenDropped,
			InvisibleChars:    recordedStats.Safety.InvisibleChars,
			SuspiciousPhrases: recordedStats.Safety.SuspiciousPhrases,
			Fallbacks:         recordedStats.Safety.Fallbacks,
			RepeatStep:        repeatStep,
			RepeatSavedUSD:    repeatSavedUSD,
		})
	}

	req.Body = io.NopCloser(bytes.NewReader(finalBody))
	req.ContentLength = int64(len(finalBody))
	req.Header.Set("Content-Length", strconv.Itoa(len(finalBody)))
}

func (sp *StenixProxy) inspectResponse(resp *http.Response) error {
	if sp.control == nil || resp == nil || resp.Body == nil || resp.StatusCode != http.StatusOK {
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
		inner:   resp.Body,
		reqID:   trace.reqID,
		control: sp.control,
		isSSE:   isSSE,
	}
	return nil
}

type usageTapReadCloser struct {
	inner     io.ReadCloser
	reqID     string
	control   *ControlPlane
	isSSE     bool
	jsonBuf   bytes.Buffer
	lineBuf   []byte
	usage     ProviderUsage
	closeOnce sync.Once
}

func (u *usageTapReadCloser) Read(p []byte) (int, error) {
	n, err := u.inner.Read(p)
	if n > 0 {
		chunk := p[:n]
		if u.isSSE {
			u.consumeSSEChunk(chunk)
		} else if u.jsonBuf.Len() < maxUsageJSONTap {
			remain := maxUsageJSONTap - u.jsonBuf.Len()
			if len(chunk) > remain {
				u.jsonBuf.Write(chunk[:remain])
			} else {
				u.jsonBuf.Write(chunk)
			}
		}
	}
	return n, err
}

func (u *usageTapReadCloser) consumeSSEChunk(chunk []byte) {
	if len(u.lineBuf)+len(chunk) > maxUsageSSELine {
		u.lineBuf = u.lineBuf[:0]
		return
	}
	u.lineBuf = append(u.lineBuf, chunk...)
	for {
		idx := bytes.IndexByte(u.lineBuf, '\n')
		if idx < 0 {
			break
		}
		line := bytes.TrimSpace(u.lineBuf[:idx])
		u.lineBuf = u.lineBuf[idx+1:]
		u.processSSELine(line)
	}
}

func (u *usageTapReadCloser) processSSELine(line []byte) {
	if !bytes.HasPrefix(line, []byte("data:")) {
		return
	}
	payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
	if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
		return
	}
	if !bytes.Contains(payload, []byte("usage")) {
		return
	}
	if parsed, ok := ParseProviderUsageJSON(payload); ok || parsed.Model != "" {
		u.usage.Merge(parsed)
	}
}

func (u *usageTapReadCloser) Close() error {
	err := u.inner.Close()
	u.closeOnce.Do(func() {
		if u.isSSE {
			if len(u.lineBuf) > 0 {
				u.processSSELine(bytes.TrimSpace(u.lineBuf))
				u.lineBuf = nil
			}
		} else if u.jsonBuf.Len() > 0 {
			if parsed, ok := ParseProviderUsageJSON(u.jsonBuf.Bytes()); ok || parsed.Model != "" {
				u.usage.Merge(parsed)
			}
		}

		if u.usage.PromptTokens > 0 || u.usage.CachedTokens > 0 || u.usage.CompletionTokens > 0 || u.usage.Model != "" {
			u.control.RecordUsage(UsageUpdate{
				RequestID:        u.reqID,
				Model:            u.usage.Model,
				PromptTokens:     u.usage.PromptTokens,
				CachedTokens:     u.usage.CachedTokens,
				CompletionTokens: u.usage.CompletionTokens,
				ReportedCostUSD:  u.usage.ReportedCostUSD,
			})
		}
	})
	return err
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

func joinTargetPath(basePath string, reqPath string) string {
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

	// Avoid duplicating /v1 when UPSTREAM_URL ends in /v1 or /openai (e.g. Gemini OpenAI compat)
	// and client SDK sends /v1/chat/completions.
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

type sseFlusherWriter struct {
	http.ResponseWriter
}

func (w *sseFlusherWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
