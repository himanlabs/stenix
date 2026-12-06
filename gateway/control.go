package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type MetricEvent struct {
	RequestID         string    `json:"request_id,omitempty"`
	Timestamp         time.Time `json:"timestamp"`
	Path              string    `json:"path"`
	Provider          string    `json:"provider"`
	Model             string    `json:"model"`
	Mode              string    `json:"mode"`
	OrigBytes         int       `json:"orig_bytes"`
	PrunedBytes       int       `json:"pruned_bytes"`
	TokensSaved       int       `json:"tokens_saved"`
	PromptTokens      int       `json:"prompt_tokens"`
	CachedTokens      int       `json:"cached_tokens"`
	CompletionTokens  int       `json:"completion_tokens"`
	BilledUSD         float64   `json:"billed_usd"`
	PruningSavedUSD   float64   `json:"pruning_saved_usd"`
	CacheSavedUSD     float64   `json:"cache_saved_usd"`
	OverheadMs        int64     `json:"overhead_ms"`
	Folded            bool      `json:"folded"`
	HiddenFound       int       `json:"hidden_found"`
	HiddenDropped     int       `json:"hidden_dropped"`
	InvisibleChars    int       `json:"invisible_chars"`
	SuspiciousPhrases int       `json:"suspicious_phrases"`
	Fallbacks         int       `json:"fallbacks"`
	RepeatStep        bool      `json:"repeat_step"`
	RepeatSavedUSD    float64   `json:"repeat_saved_usd"`
}

type UsageUpdate struct {
	RequestID        string
	Model            string
	PromptTokens     int
	CachedTokens     int
	CompletionTokens int
	ReportedCostUSD  float64
}

type controlOp struct {
	insert *MetricEvent
	usage  *UsageUpdate
}

type ControlPlane struct {
	db        *sql.DB
	ops       chan controlOp
	wg        sync.WaitGroup
	closeOnce sync.Once

	cfgMu            sync.RWMutex
	safetyCfg        SafetyConfig
	stepCacheEnabled bool
}

func NewControlPlane(dbPath string) (*ControlPlane, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	// Enable WAL + busy timeout for concurrent reads (/api/stats) and writes (ingestLoop).
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS metrics (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		req_id TEXT NOT NULL DEFAULT '',
		ts TEXT NOT NULL,
		path TEXT NOT NULL,
		provider TEXT NOT NULL DEFAULT 'unknown',
		model TEXT NOT NULL DEFAULT '',
		mode TEXT NOT NULL,
		orig_bytes INTEGER NOT NULL,
		pruned_bytes INTEGER NOT NULL,
		tokens_saved INTEGER NOT NULL,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		cached_tokens INTEGER NOT NULL DEFAULT 0,
		completion_tokens INTEGER NOT NULL DEFAULT 0,
		billed_usd REAL NOT NULL DEFAULT 0,
		pruning_saved_usd REAL NOT NULL DEFAULT 0,
		cache_saved_usd REAL NOT NULL DEFAULT 0,
		overhead_ms INTEGER NOT NULL,
		folded INTEGER NOT NULL,
		hidden_found INTEGER NOT NULL DEFAULT 0,
		hidden_dropped INTEGER NOT NULL DEFAULT 0,
		invisible_chars INTEGER NOT NULL DEFAULT 0,
		suspicious_phrases INTEGER NOT NULL DEFAULT 0,
		fallbacks INTEGER NOT NULL DEFAULT 0,
		repeat_step INTEGER NOT NULL DEFAULT 0,
		repeat_saved_usd REAL NOT NULL DEFAULT 0
	);`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}

	migrations := []string{
		`ALTER TABLE metrics ADD COLUMN req_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE metrics ADD COLUMN provider TEXT NOT NULL DEFAULT 'unknown'`,
		`ALTER TABLE metrics ADD COLUMN model TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE metrics ADD COLUMN prompt_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN cached_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN completion_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN billed_usd REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN pruning_saved_usd REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN cache_saved_usd REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN hidden_found INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN hidden_dropped INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN invisible_chars INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN suspicious_phrases INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN fallbacks INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN repeat_step INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN repeat_saved_usd REAL NOT NULL DEFAULT 0`,
	}
	for _, stmt := range migrations {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				_ = db.Close()
				return nil, err
			}
		}
	}

	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_metrics_req_id ON metrics(req_id)`)

	safetyCfg := LoadSafetyConfig()
	cp := &ControlPlane{
		db:               db,
		ops:              make(chan controlOp, 4096),
		safetyCfg:        safetyCfg,
		stepCacheEnabled: !strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_STEP_CACHE", "STENO_STEP_CACHE"}, "true")), "false"),
	}
	cp.wg.Add(1)
	go cp.ingestLoop()
	return cp, nil
}

func (cp *ControlPlane) SetRuntimeConfig(cfg SafetyConfig, stepCacheEnabled bool) {
	cp.cfgMu.Lock()
	cp.safetyCfg = cfg
	cp.stepCacheEnabled = stepCacheEnabled
	cp.cfgMu.Unlock()
}

func (cp *ControlPlane) Record(ev MetricEvent) {
	if ev.Provider == "" {
		ev.Provider = "unknown"
	}
	if ev.PruningSavedUSD == 0 && ev.TokensSaved > 0 {
		_, pruningUSD, _, _ := ComputeCostBreakdown(
			ev.Model,
			strings.EqualFold(ev.Mode, "SHADOW"),
			ev.OrigBytes,
			ev.PrunedBytes,
			ev.TokensSaved,
			0,
			0,
		)
		ev.PruningSavedUSD = pruningUSD
	}
	evCopy := ev
	select {
	case cp.ops <- controlOp{insert: &evCopy}:
	default:
	}
}

func (cp *ControlPlane) RecordUsage(u UsageUpdate) {
	if u.RequestID == "" {
		return
	}
	uCopy := u
	select {
	case cp.ops <- controlOp{usage: &uCopy}:
	default:
	}
}

func (cp *ControlPlane) ingestLoop() {
	defer cp.wg.Done()
	for op := range cp.ops {
		if op.insert != nil {
			cp.handleInsert(*op.insert)
		} else if op.usage != nil {
			cp.handleUsageUpdate(*op.usage)
		}
	}
}

func (cp *ControlPlane) handleInsert(ev MetricEvent) {
	foldedInt := 0
	if ev.Folded {
		foldedInt = 1
	}
	repeatInt := 0
	if ev.RepeatStep {
		repeatInt = 1
	}
	_, err := cp.db.Exec(
		`INSERT INTO metrics (
			req_id, ts, path, provider, model, mode,
			orig_bytes, pruned_bytes, tokens_saved,
			prompt_tokens, cached_tokens, completion_tokens,
			billed_usd, pruning_saved_usd, cache_saved_usd,
			overhead_ms, folded,
			hidden_found, hidden_dropped, invisible_chars, suspicious_phrases, fallbacks,
			repeat_step, repeat_saved_usd
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.RequestID,
		ev.Timestamp.UTC().Format(time.RFC3339),
		ev.Path, ev.Provider, ev.Model, ev.Mode,
		ev.OrigBytes, ev.PrunedBytes, ev.TokensSaved,
		ev.PromptTokens, ev.CachedTokens, ev.CompletionTokens,
		ev.BilledUSD, ev.PruningSavedUSD, ev.CacheSavedUSD,
		ev.OverheadMs, foldedInt,
		ev.HiddenFound, ev.HiddenDropped, ev.InvisibleChars, ev.SuspiciousPhrases, ev.Fallbacks,
		repeatInt, ev.RepeatSavedUSD,
	)
	if err != nil {
		log.Printf("[stenix-control] sqlite insert error: %v", err)
	}
}

func (cp *ControlPlane) handleUsageUpdate(u UsageUpdate) {
	var model, mode string
	var origBytes, prunedBytes, heuristicSaved, repeatInt int
	var repeatSavedUSD float64
	err := cp.db.QueryRow(
		`SELECT model, mode, orig_bytes, pruned_bytes, tokens_saved, repeat_step, repeat_saved_usd FROM metrics WHERE req_id = ? ORDER BY id DESC LIMIT 1`,
		u.RequestID,
	).Scan(&model, &mode, &origBytes, &prunedBytes, &heuristicSaved, &repeatInt, &repeatSavedUSD)
	if err != nil {
		return
	}
	if u.Model != "" {
		model = u.Model
	}

	billedUSD, pruningSavedUSD, cacheSavedUSD, effectiveTokensSaved := ComputeCostBreakdown(
		model,
		strings.EqualFold(mode, "SHADOW"),
		origBytes,
		prunedBytes,
		heuristicSaved,
		u.PromptTokens,
		u.CachedTokens,
	)
	if u.ReportedCostUSD > 0 {
		billedUSD = u.ReportedCostUSD
	}
	if repeatInt == 1 && billedUSD > 0 {
		repeatSavedUSD = billedUSD
	}

	_, err = cp.db.Exec(
		`UPDATE metrics
		 SET model = ?, tokens_saved = ?, prompt_tokens = ?, cached_tokens = ?, completion_tokens = ?,
		     billed_usd = ?, pruning_saved_usd = ?, cache_saved_usd = ?, repeat_saved_usd = ?
		 WHERE req_id = ?`,
		model, effectiveTokensSaved, u.PromptTokens, u.CachedTokens, u.CompletionTokens,
		billedUSD, pruningSavedUSD, cacheSavedUSD, repeatSavedUSD, u.RequestID,
	)
	if err != nil {
		log.Printf("[stenix-control] sqlite usage update error: %v", err)
	}
}

func (cp *ControlPlane) Close() error {
	var err error
	cp.closeOnce.Do(func() {
		close(cp.ops)
		cp.wg.Wait()
		err = cp.db.Close()
	})
	return err
}

func (cp *ControlPlane) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/api/stats", cp.handleStats)
	mux.HandleFunc("/dashboard", cp.handleDashboard)
	return mux
}

func (cp *ControlPlane) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var totalReqs, totalTokensSaved, totalPromptTokens, totalCachedTokens int
	var totalHiddenFound, totalHiddenDropped, totalInvisibleChars, totalSuspiciousPhrases, totalFallbacks, totalRepeatSteps int
	var totalOrig, totalPruned int64
	var avgOverhead, totalBilledUSD, totalPruningSavedUSD, totalCacheSavedUSD, totalRepeatSavedUSD float64

	_ = cp.db.QueryRow(`
		SELECT COUNT(*),
		       COALESCE(SUM(tokens_saved),0),
		       COALESCE(SUM(orig_bytes),0),
		       COALESCE(SUM(pruned_bytes),0),
		       COALESCE(AVG(overhead_ms),0),
		       COALESCE(SUM(prompt_tokens),0),
		       COALESCE(SUM(cached_tokens),0),
		       COALESCE(SUM(billed_usd),0),
		       COALESCE(SUM(pruning_saved_usd),0),
		       COALESCE(SUM(cache_saved_usd),0),
		       COALESCE(SUM(hidden_found),0),
		       COALESCE(SUM(hidden_dropped),0),
		       COALESCE(SUM(invisible_chars),0),
		       COALESCE(SUM(suspicious_phrases),0),
		       COALESCE(SUM(fallbacks),0),
		       COALESCE(SUM(repeat_step),0),
		       COALESCE(SUM(repeat_saved_usd),0)
		FROM metrics`).Scan(
		&totalReqs, &totalTokensSaved, &totalOrig, &totalPruned, &avgOverhead,
		&totalPromptTokens, &totalCachedTokens, &totalBilledUSD, &totalPruningSavedUSD, &totalCacheSavedUSD,
		&totalHiddenFound, &totalHiddenDropped, &totalInvisibleChars, &totalSuspiciousPhrases, &totalFallbacks, &totalRepeatSteps, &totalRepeatSavedUSD,
	)

	reductionPct := 0.0
	if totalOrig > 0 {
		reductionPct = float64(totalOrig-totalPruned) / float64(totalOrig) * 100
	}
	cacheHitPct := 0.0
	if totalPromptTokens > 0 {
		cacheHitPct = float64(totalCachedTokens) / float64(totalPromptTokens) * 100
	}
	repeatStepPct := 0.0
	if totalReqs > 0 {
		repeatStepPct = float64(totalRepeatSteps) / float64(totalReqs) * 100
	}
	estDollarsSaved := totalPruningSavedUSD + totalCacheSavedUSD

	rows, _ := cp.db.Query(`
		SELECT req_id, ts, path, provider, model, mode,
		       orig_bytes, pruned_bytes, tokens_saved,
		       prompt_tokens, cached_tokens, completion_tokens,
		       billed_usd, pruning_saved_usd, cache_saved_usd,
		       overhead_ms, folded,
		       hidden_found, hidden_dropped, invisible_chars, suspicious_phrases, fallbacks,
		       repeat_step, repeat_saved_usd
		FROM metrics ORDER BY id DESC LIMIT 15`)
	var recent []MetricEvent
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var ev MetricEvent
			var tsStr string
			var foldedInt, repeatInt int
			if err := rows.Scan(
				&ev.RequestID, &tsStr, &ev.Path, &ev.Provider, &ev.Model, &ev.Mode,
				&ev.OrigBytes, &ev.PrunedBytes, &ev.TokensSaved,
				&ev.PromptTokens, &ev.CachedTokens, &ev.CompletionTokens,
				&ev.BilledUSD, &ev.PruningSavedUSD, &ev.CacheSavedUSD,
				&ev.OverheadMs, &foldedInt,
				&ev.HiddenFound, &ev.HiddenDropped, &ev.InvisibleChars, &ev.SuspiciousPhrases, &ev.Fallbacks,
				&repeatInt, &ev.RepeatSavedUSD,
			); err == nil {
				ev.Timestamp, _ = time.Parse(time.RFC3339, tsStr)
				ev.Folded = foldedInt == 1
				ev.RepeatStep = repeatInt == 1
				recent = append(recent, ev)
			}
		}
	}

	cp.cfgMu.RLock()
	safetyCfg := cp.safetyCfg
	stepCacheEnabled := cp.stepCacheEnabled
	cp.cfgMu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"total_requests":           totalReqs,
		"total_tokens_saved":       totalTokensSaved,
		"est_dollars_saved":        estDollarsSaved,
		"pruning_saved_usd":        totalPruningSavedUSD,
		"cache_saved_usd":          totalCacheSavedUSD,
		"provider_billed_usd":      totalBilledUSD,
		"total_prompt_tokens":      totalPromptTokens,
		"total_cached_tokens":      totalCachedTokens,
		"cache_hit_pct":            cacheHitPct,
		"reduction_pct":            reductionPct,
		"avg_overhead_ms":          avgOverhead,
		"total_hidden_found":       totalHiddenFound,
		"total_hidden_dropped":     totalHiddenDropped,
		"total_invisible_chars":    totalInvisibleChars,
		"total_suspicious_phrases": totalSuspiciousPhrases,
		"total_safety_fallbacks":   totalFallbacks,
		"total_repeat_steps":       totalRepeatSteps,
		"repeat_step_pct":          repeatStepPct,
		"repeat_saved_usd":         totalRepeatSavedUSD,
		"safe_mode":                safetyCfg.Mode,
		"untrusted_label":          safetyCfg.UntrustedLabel,
		"drop_aria_hidden":         safetyCfg.DropAriaHidden,
		"step_cache_enabled":       stepCacheEnabled,
		"recent":                   recent,
	})
}

func (cp *ControlPlane) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html>
<html><head><title>Stenix Control Plane</title>
<style>
  body { font-family: system-ui, sans-serif; background: #060608; color: #f4f4f5; margin: 2rem; }
  .grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 1rem; margin-bottom: 2rem; }
  .card { background: #0c0c10; padding: 1.25rem; border-radius: 10px; border: 1px solid #27272a; }
  .val { font-size: 1.8rem; font-weight: 700; color: #34d399; margin-top: 0.4rem; }
  .sub { font-size: 0.78rem; color: #a1a1aa; margin-top: 0.3rem; }
  table { width: 100%; border-collapse: collapse; background: #0c0c10; border-radius: 10px; overflow: hidden; }
  th, td { padding: 0.75rem 1rem; text-align: left; border-bottom: 1px solid #27272a; font-size: 0.85rem; }
</style></head><body>
  <h2>Stenix — Browser-Agent Efficiency, Safety &amp; Repeat-Step Control Plane</h2>
  <div class="grid">
    <div class="card"><div>Tokens Saved</div><div class="val" id="tokens">-</div><div class="sub" id="reqs">-</div></div>
    <div class="card"><div>Model-Aware Saved</div><div class="val" id="dollars">-</div><div class="sub" id="billed">-</div></div>
    <div class="card"><div>Provider Cache Hit</div><div class="val" id="cache">-</div><div class="sub" id="pct">-</div></div>
    <div class="card"><div>Web Safety Scan</div><div class="val" id="safety">-</div><div class="sub" id="safety-sub">-</div></div>
    <div class="card"><div>Repeat-Step Potential</div><div class="val" id="repeat">-</div><div class="sub" id="repeat-sub">-</div></div>
    <div class="card"><div>Avg Proxy Overhead</div><div class="val" id="lat">-</div><div class="sub">Fail-open armed</div></div>
  </div>
  <table><thead><tr><th>Time</th><th>Mode</th><th>Provider / Model</th><th>Path</th><th>Orig → Pruned</th><th>Prompt (Cached)</th><th>Saved ($)</th><th>Safety</th><th>Repeat</th><th>Overhead</th></tr></thead>
  <tbody id="rows"></tbody></table>
  <script>
    function cell(text) {
      const td = document.createElement('td');
      td.textContent = text;
      return td;
    }
    async function refresh() {
      const res = await fetch('/api/stats');
      const d = await res.json();
      document.getElementById('tokens').textContent = d.total_tokens_saved.toLocaleString();
      document.getElementById('reqs').textContent = d.total_requests + ' intercepted calls';
      document.getElementById('dollars').textContent = '$' + d.est_dollars_saved.toFixed(4);
      document.getElementById('billed').textContent = 'Provider billed: $' + (d.provider_billed_usd || 0).toFixed(4);
      document.getElementById('cache').textContent = (d.cache_hit_pct || 0).toFixed(1) + '%';
      document.getElementById('pct').textContent = 'Avg payload cut: ' + d.reduction_pct.toFixed(1) + '%';
      const totalFlags = (d.total_hidden_found || 0) + (d.total_invisible_chars || 0) + (d.total_suspicious_phrases || 0);
      document.getElementById('safety').textContent = totalFlags.toLocaleString() + ' findings';
      document.getElementById('safety-sub').textContent = (d.safe_mode || 'flag').toUpperCase() + ' (unique pages): ' + (d.total_hidden_found || 0) + ' hidden (' + (d.total_hidden_dropped || 0) + ' dropped), ' + (d.total_invisible_chars || 0) + ' inv, ' + (d.total_suspicious_phrases || 0) + ' susp';
      document.getElementById('repeat').textContent = (d.repeat_step_pct || 0).toFixed(1) + '%';
      document.getElementById('repeat-sub').textContent = (d.total_repeat_steps || 0) + ' repeats ($' + (d.repeat_saved_usd || 0).toFixed(4) + ' potential)';
      document.getElementById('lat').textContent = d.avg_overhead_ms.toFixed(1) + ' ms';
      const tbody = document.getElementById('rows');
      tbody.replaceChildren();
      for (const r of (d.recent || [])) {
        const savedUsd = (r.pruning_saved_usd || 0) + (r.cache_saved_usd || 0);
        const safetyParts = [];
        if (r.hidden_found) safetyParts.push(r.hidden_found + ' hid' + (r.hidden_dropped ? ' (' + r.hidden_dropped + ' drop)' : ''));
        if (r.invisible_chars) safetyParts.push(r.invisible_chars + ' inv');
        if (r.suspicious_phrases) safetyParts.push(r.suspicious_phrases + ' susp');
        const tr = document.createElement('tr');
        tr.append(
          cell(new Date(r.timestamp).toLocaleTimeString()),
          cell(r.mode),
          cell((r.provider || 'unknown') + (r.model ? ' / ' + r.model : '')),
          cell(r.path),
          cell(r.orig_bytes + 'B → ' + r.pruned_bytes + 'B'),
          cell(r.prompt_tokens ? (r.prompt_tokens + ' (' + r.cached_tokens + ' cached)') : '-'),
          cell('+' + r.tokens_saved + ' tok ($' + savedUsd.toFixed(4) + ')'),
          cell(safetyParts.length ? safetyParts.join(', ') : 'Clean'),
          cell(r.repeat_step ? ('Yes ($' + (r.repeat_saved_usd || 0).toFixed(4) + ')') : 'No'),
          cell(r.overhead_ms + ' ms')
        );
        tbody.append(tr);
      }
    }
    refresh(); setInterval(refresh, 2000);
  </script>
</body></html>`))
}
