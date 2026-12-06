package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type MetricEvent struct {
	RequestID           string    `json:"request_id,omitempty"`
	Timestamp           time.Time `json:"timestamp"`
	Path                string    `json:"path"`
	Provider            string    `json:"provider"`
	Model               string    `json:"model"`
	Mode                string    `json:"mode"`
	TaskHash            string    `json:"task_hash,omitempty"`
	OrigBytes           int       `json:"orig_bytes"`
	PrunedBytes         int       `json:"pruned_bytes"`
	TokensSaved         int       `json:"tokens_saved"`
	PromptTokens        int       `json:"prompt_tokens"`
	CachedTokens        int       `json:"cached_tokens"`
	CacheCreationTokens int       `json:"cache_creation_tokens"`
	CompletionTokens    int       `json:"completion_tokens"`
	BilledUSD           float64   `json:"billed_usd"`
	PruningSavedUSD     float64   `json:"pruning_saved_usd"`
	CacheSavedUSD       float64   `json:"cache_saved_usd"`
	OverheadMs          int64     `json:"overhead_ms"`
	Folded              bool      `json:"folded"`
	HiddenFound         int       `json:"hidden_found"`
	HiddenDropped       int       `json:"hidden_dropped"`
	InvisibleChars      int       `json:"invisible_chars"`
	SuspiciousPhrases   int       `json:"suspicious_phrases"`
	Fallbacks           int       `json:"fallbacks"`
	RepeatStep          bool      `json:"repeat_step"`
	RepeatSavedUSD      float64   `json:"repeat_saved_usd"`
	CacheBreaks         int       `json:"cache_breaks"`
	SystemDrift         bool      `json:"system_drift"`
	ToolsDrift          bool      `json:"tools_drift"`
	PrefixMutation      bool      `json:"prefix_mutation"`
}

type UsageUpdate struct {
	RequestID           string
	Model               string
	PromptTokens        int
	CachedTokens        int
	CacheCreationTokens int
	CompletionTokens    int
	ReportedCostUSD     float64
}

type OutcomeEvent struct {
	Timestamp time.Time
	TaskHash  string
	Success   bool
}

type ArmSummary struct {
	Arm             string  `json:"arm"`
	Tasks           int     `json:"tasks"`
	Successes       int     `json:"successes"`
	SuccessRate     float64 `json:"success_rate"`
	WilsonLower     float64 `json:"wilson_lower"`
	WilsonUpper     float64 `json:"wilson_upper"`
	AvgBilledPerTask float64 `json:"avg_billed_usd_per_task"`
}

type CanaryReport struct {
	CanaryPct           int        `json:"canary_pct"`
	Active              ArmSummary `json:"active"`
	Shadow              ArmSummary `json:"shadow"`
	RollbackRecommended bool       `json:"rollback_recommended"`
}

type controlOp struct {
	insert  *MetricEvent
	usage   *UsageUpdate
	outcome *OutcomeEvent
	done    chan struct{}
}

type ControlPlane struct {
	db        *sql.DB
	opsMu     sync.RWMutex
	ops       chan controlOp
	closed    bool
	wg        sync.WaitGroup
	closeOnce sync.Once

	cfgMu            sync.RWMutex
	safetyCfg        SafetyConfig
	stepCacheEnabled bool
	canaryPct        int
	gatewayKey       string
	resetStepCache   func()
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
		task_hash TEXT NOT NULL DEFAULT '',
		orig_bytes INTEGER NOT NULL,
		pruned_bytes INTEGER NOT NULL,
		tokens_saved INTEGER NOT NULL,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		cached_tokens INTEGER NOT NULL DEFAULT 0,
		cache_creation_tokens INTEGER NOT NULL DEFAULT 0,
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
		repeat_saved_usd REAL NOT NULL DEFAULT 0,
		cache_breaks INTEGER NOT NULL DEFAULT 0,
		system_drift INTEGER NOT NULL DEFAULT 0,
		tools_drift INTEGER NOT NULL DEFAULT 0,
		prefix_mutation INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS outcomes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ts TEXT NOT NULL,
		task_hash TEXT NOT NULL,
		success INTEGER NOT NULL
	);`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}

	migrations := []string{
		`ALTER TABLE metrics ADD COLUMN req_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE metrics ADD COLUMN provider TEXT NOT NULL DEFAULT 'unknown'`,
		`ALTER TABLE metrics ADD COLUMN model TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE metrics ADD COLUMN task_hash TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE metrics ADD COLUMN prompt_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN cached_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN cache_creation_tokens INTEGER NOT NULL DEFAULT 0`,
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
		`ALTER TABLE metrics ADD COLUMN cache_breaks INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN system_drift INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN tools_drift INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE metrics ADD COLUMN prefix_mutation INTEGER NOT NULL DEFAULT 0`,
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
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_metrics_task_hash ON metrics(task_hash)`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_outcomes_task_hash ON outcomes(task_hash)`)

	safetyCfg := LoadSafetyConfig()
	cp := &ControlPlane{
		db:               db,
		ops:              make(chan controlOp, 4096),
		safetyCfg:        safetyCfg,
		stepCacheEnabled: !strings.EqualFold(strings.TrimSpace(getEnvAny([]string{"STENIX_STEP_CACHE", "STENO_STEP_CACHE"}, "true")), "false"),
		canaryPct:        getEnvInt("STENIX_CANARY_PCT", 0, 0),
		gatewayKey:       strings.TrimSpace(os.Getenv("STENIX_GATEWAY_KEY")),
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

func (cp *ControlPlane) SetCanaryPct(pct int) {
	cp.cfgMu.Lock()
	cp.canaryPct = pct
	cp.cfgMu.Unlock()
}

func (cp *ControlPlane) SetStepCacheReset(fn func()) {
	cp.cfgMu.Lock()
	cp.resetStepCache = fn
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
			0,
		)
		ev.PruningSavedUSD = pruningUSD
	}
	evCopy := ev
	cp.opsMu.RLock()
	if !cp.closed {
		select {
		case cp.ops <- controlOp{insert: &evCopy}:
		default:
		}
	}
	cp.opsMu.RUnlock()
}

func (cp *ControlPlane) RecordUsage(u UsageUpdate) {
	if u.RequestID == "" {
		return
	}
	uCopy := u
	cp.opsMu.RLock()
	if !cp.closed {
		select {
		case cp.ops <- controlOp{usage: &uCopy}:
		default:
		}
	}
	cp.opsMu.RUnlock()
}

func (cp *ControlPlane) RecordOutcome(taskID string, success bool) string {
	taskHash := shortSHA256(taskID)
	ev := OutcomeEvent{
		Timestamp: time.Now(),
		TaskHash:  taskHash,
		Success:   success,
	}
	done := make(chan struct{})
	cp.opsMu.RLock()
	if cp.closed {
		cp.opsMu.RUnlock()
		return taskHash
	}
	cp.ops <- controlOp{outcome: &ev, done: done}
	cp.opsMu.RUnlock()
	<-done
	return taskHash
}

func (cp *ControlPlane) ingestLoop() {
	defer cp.wg.Done()
	for op := range cp.ops {
		if op.insert != nil {
			cp.handleInsert(*op.insert)
		} else if op.usage != nil {
			cp.handleUsageUpdate(*op.usage)
		} else if op.outcome != nil {
			cp.handleOutcome(*op.outcome)
		}
		if op.done != nil {
			close(op.done)
		}
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (cp *ControlPlane) handleInsert(ev MetricEvent) {
	_, err := cp.db.Exec(
		`INSERT INTO metrics (
			req_id, ts, path, provider, model, mode, task_hash,
			orig_bytes, pruned_bytes, tokens_saved,
			prompt_tokens, cached_tokens, cache_creation_tokens, completion_tokens,
			billed_usd, pruning_saved_usd, cache_saved_usd,
			overhead_ms, folded,
			hidden_found, hidden_dropped, invisible_chars, suspicious_phrases, fallbacks,
			repeat_step, repeat_saved_usd,
			cache_breaks, system_drift, tools_drift, prefix_mutation
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.RequestID,
		ev.Timestamp.UTC().Format(time.RFC3339),
		ev.Path, ev.Provider, ev.Model, ev.Mode, ev.TaskHash,
		ev.OrigBytes, ev.PrunedBytes, ev.TokensSaved,
		ev.PromptTokens, ev.CachedTokens, ev.CacheCreationTokens, ev.CompletionTokens,
		ev.BilledUSD, ev.PruningSavedUSD, ev.CacheSavedUSD,
		ev.OverheadMs, boolToInt(ev.Folded),
		ev.HiddenFound, ev.HiddenDropped, ev.InvisibleChars, ev.SuspiciousPhrases, ev.Fallbacks,
		boolToInt(ev.RepeatStep), ev.RepeatSavedUSD,
		ev.CacheBreaks, boolToInt(ev.SystemDrift), boolToInt(ev.ToolsDrift), boolToInt(ev.PrefixMutation),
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
		u.CacheCreationTokens,
	)
	if u.ReportedCostUSD > 0 {
		billedUSD = u.ReportedCostUSD
	}
	if repeatInt == 1 && billedUSD > 0 {
		repeatSavedUSD = billedUSD
	}

	_, err = cp.db.Exec(
		`UPDATE metrics
		 SET model = ?, tokens_saved = ?, prompt_tokens = ?, cached_tokens = ?, cache_creation_tokens = ?, completion_tokens = ?,
		     billed_usd = ?, pruning_saved_usd = ?, cache_saved_usd = ?, repeat_saved_usd = ?
		 WHERE req_id = ?`,
		model, effectiveTokensSaved, u.PromptTokens, u.CachedTokens, u.CacheCreationTokens, u.CompletionTokens,
		billedUSD, pruningSavedUSD, cacheSavedUSD, repeatSavedUSD, u.RequestID,
	)
	if err != nil {
		log.Printf("[stenix-control] sqlite usage update error: %v", err)
	}
}

func (cp *ControlPlane) handleOutcome(ev OutcomeEvent) {
	_, err := cp.db.Exec(
		`INSERT INTO outcomes (ts, task_hash, success) VALUES (?, ?, ?)`,
		ev.Timestamp.UTC().Format(time.RFC3339),
		ev.TaskHash,
		boolToInt(ev.Success),
	)
	if err != nil {
		log.Printf("[stenix-control] sqlite outcome insert error: %v", err)
	}
}

func (cp *ControlPlane) Close() error {
	var err error
	cp.closeOnce.Do(func() {
		cp.opsMu.Lock()
		cp.closed = true
		close(cp.ops)
		cp.opsMu.Unlock()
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
	mux.HandleFunc("/api/outcome", cp.handleOutcomePost)
	mux.HandleFunc("/api/report", cp.handleReport)
	mux.HandleFunc("/api/stepcache/reset", cp.handleStepCacheReset)
	mux.HandleFunc("/dashboard", cp.handleDashboard)
	return mux
}

func setControlCORS(w http.ResponseWriter) {
	origin := getEnv("STENIX_UI_ORIGIN", "http://localhost:3000")
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Stenix-Key")
}

func (cp *ControlPlane) authorizedControl(r *http.Request) bool {
	if cp.gatewayKey == "" {
		return true
	}
	got := r.Header.Get("X-Stenix-Key")
	return subtle.ConstantTimeCompare([]byte(got), []byte(cp.gatewayKey)) == 1
}

func (cp *ControlPlane) handleOutcomePost(w http.ResponseWriter, r *http.Request) {
	setControlCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !cp.authorizedControl(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}

	var body struct {
		TaskID  string `json:"task_id"`
		Success bool   `json:"success"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.TaskID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "task_id and success are required"})
		return
	}

	taskHash := cp.RecordOutcome(strings.TrimSpace(body.TaskID), body.Success)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"task_hash": taskHash,
		"success":   body.Success,
	})
}

func (cp *ControlPlane) handleStepCacheReset(w http.ResponseWriter, r *http.Request) {
	setControlCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !cp.authorizedControl(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	cp.cfgMu.RLock()
	resetFn := cp.resetStepCache
	cp.cfgMu.RUnlock()
	if resetFn != nil {
		resetFn()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func wilsonCI(successes, total int) (lower, upper float64) {
	if total <= 0 {
		return 0, 0
	}
	const z = 1.96
	n := float64(total)
	p := float64(successes) / n
	z2 := z * z
	denom := 1.0 + z2/n
	center := (p + z2/(2.0*n)) / denom
	margin := (z * math.Sqrt((p*(1.0-p)+z2/(4.0*n))/n)) / denom
	lower = center - margin
	upper = center + margin
	if lower < 0 {
		lower = 0
	}
	if upper > 1 {
		upper = 1
	}
	return lower, upper
}

func (cp *ControlPlane) computeCanaryReport() CanaryReport {
	cp.cfgMu.RLock()
	pct := cp.canaryPct
	cp.cfgMu.RUnlock()

	rep := CanaryReport{
		CanaryPct: pct,
		Active:    ArmSummary{Arm: "ACTIVE"},
		Shadow:    ArmSummary{Arm: "SHADOW"},
	}

	// Aggregate outcomes per arm using the latest outcome recorded for each task_hash.
	rows, err := cp.db.Query(`
		SELECT t.mode, COUNT(*) AS tasks, COALESCE(SUM(o.success), 0) AS successes
		FROM (
			SELECT task_hash, MAX(mode) AS mode
			FROM metrics
			WHERE task_hash != ''
			GROUP BY task_hash
		) t
		JOIN (
			SELECT task_hash, success
			FROM outcomes
			WHERE id IN (SELECT MAX(id) FROM outcomes GROUP BY task_hash)
		) o ON t.task_hash = o.task_hash
		GROUP BY t.mode`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var arm string
			var tasks, successes int
			if rows.Scan(&arm, &tasks, &successes) == nil {
				lo, hi := wilsonCI(successes, tasks)
				rate := 0.0
				if tasks > 0 {
					rate = float64(successes) / float64(tasks)
				}
				summary := ArmSummary{
					Arm:         arm,
					Tasks:       tasks,
					Successes:   successes,
					SuccessRate: rate,
					WilsonLower: lo,
					WilsonUpper: hi,
				}
				if strings.EqualFold(arm, "ACTIVE") {
					rep.Active = summary
				} else if strings.EqualFold(arm, "SHADOW") {
					rep.Shadow = summary
				}
			}
		}
	}

	// Avg billed USD per distinct task per arm.
	costRows, err := cp.db.Query(`
		SELECT mode, COUNT(DISTINCT task_hash), COALESCE(SUM(billed_usd), 0)
		FROM metrics
		WHERE task_hash != ''
		GROUP BY mode`)
	if err == nil {
		defer costRows.Close()
		for costRows.Next() {
			var arm string
			var tasks int
			var sumBilled float64
			if costRows.Scan(&arm, &tasks, &sumBilled) == nil && tasks > 0 {
				avg := sumBilled / float64(tasks)
				if strings.EqualFold(arm, "ACTIVE") {
					rep.Active.AvgBilledPerTask = avg
				} else if strings.EqualFold(arm, "SHADOW") {
					rep.Shadow.AvgBilledPerTask = avg
				}
			}
		}
	}

	// Recommend rollback if active arm has >= 5 evaluated tasks and its Wilson upper bound
	// falls below the shadow arm's Wilson lower bound.
	if rep.Active.Tasks >= 5 && rep.Shadow.Tasks >= 5 && rep.Active.WilsonUpper < rep.Shadow.WilsonLower {
		rep.RollbackRecommended = true
	}
	return rep
}

func (cp *ControlPlane) queryStatsSnapshot(recentLimit int) map[string]any {
	var totalReqs, totalTokensSaved, totalPromptTokens, totalCachedTokens int
	var totalHiddenFound, totalHiddenDropped, totalInvisibleChars, totalSuspiciousPhrases, totalFallbacks, totalRepeatSteps int
	var totalCacheBreaks, totalSystemDrift, totalToolsDrift, totalPrefixMutation int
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
		       COALESCE(SUM(repeat_saved_usd),0),
		       COALESCE(SUM(cache_breaks),0),
		       COALESCE(SUM(system_drift),0),
		       COALESCE(SUM(tools_drift),0),
		       COALESCE(SUM(prefix_mutation),0)
		FROM metrics`).Scan(
		&totalReqs, &totalTokensSaved, &totalOrig, &totalPruned, &avgOverhead,
		&totalPromptTokens, &totalCachedTokens, &totalBilledUSD, &totalPruningSavedUSD, &totalCacheSavedUSD,
		&totalHiddenFound, &totalHiddenDropped, &totalInvisibleChars, &totalSuspiciousPhrases, &totalFallbacks,
		&totalRepeatSteps, &totalRepeatSavedUSD,
		&totalCacheBreaks, &totalSystemDrift, &totalToolsDrift, &totalPrefixMutation,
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
		SELECT req_id, ts, path, provider, model, mode, task_hash,
		       orig_bytes, pruned_bytes, tokens_saved,
		       prompt_tokens, cached_tokens, cache_creation_tokens, completion_tokens,
		       billed_usd, pruning_saved_usd, cache_saved_usd,
		       overhead_ms, folded,
		       hidden_found, hidden_dropped, invisible_chars, suspicious_phrases, fallbacks,
		       repeat_step, repeat_saved_usd,
		       cache_breaks, system_drift, tools_drift, prefix_mutation
		FROM metrics ORDER BY id DESC LIMIT ?`, recentLimit)
	var recent []MetricEvent
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var ev MetricEvent
			var tsStr string
			var foldedInt, repeatInt, sysDriftInt, toolsDriftInt, prefixMutInt int
			if err := rows.Scan(
				&ev.RequestID, &tsStr, &ev.Path, &ev.Provider, &ev.Model, &ev.Mode, &ev.TaskHash,
				&ev.OrigBytes, &ev.PrunedBytes, &ev.TokensSaved,
				&ev.PromptTokens, &ev.CachedTokens, &ev.CacheCreationTokens, &ev.CompletionTokens,
				&ev.BilledUSD, &ev.PruningSavedUSD, &ev.CacheSavedUSD,
				&ev.OverheadMs, &foldedInt,
				&ev.HiddenFound, &ev.HiddenDropped, &ev.InvisibleChars, &ev.SuspiciousPhrases, &ev.Fallbacks,
				&repeatInt, &ev.RepeatSavedUSD,
				&ev.CacheBreaks, &sysDriftInt, &toolsDriftInt, &prefixMutInt,
			); err == nil {
				ev.Timestamp, _ = time.Parse(time.RFC3339, tsStr)
				ev.Folded = foldedInt == 1
				ev.RepeatStep = repeatInt == 1
				ev.SystemDrift = sysDriftInt == 1
				ev.ToolsDrift = toolsDriftInt == 1
				ev.PrefixMutation = prefixMutInt == 1
				recent = append(recent, ev)
			}
		}
	}

	cp.cfgMu.RLock()
	safetyCfg := cp.safetyCfg
	stepCacheEnabled := cp.stepCacheEnabled
	cp.cfgMu.RUnlock()

	canary := cp.computeCanaryReport()

	return map[string]any{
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
		"total_cache_breaks":       totalCacheBreaks,
		"total_system_drift":       totalSystemDrift,
		"total_tools_drift":        totalToolsDrift,
		"total_prefix_mutation":    totalPrefixMutation,
		"safe_mode":                safetyCfg.Mode,
		"untrusted_label":          safetyCfg.UntrustedLabel,
		"drop_aria_hidden":         safetyCfg.DropAriaHidden,
		"step_cache_enabled":       stepCacheEnabled,
		"canary":                   canary,
		"recent":                   recent,
	}
}

func (cp *ControlPlane) handleStats(w http.ResponseWriter, r *http.Request) {
	setControlCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	snap := cp.queryStatsSnapshot(15)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snap)
}

func (cp *ControlPlane) handleReport(w http.ResponseWriter, r *http.Request) {
	setControlCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	snap := cp.queryStatsSnapshot(500)

	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="stenix-audit-report.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{
			"timestamp", "mode", "provider", "model", "path", "task_hash",
			"orig_bytes", "pruned_bytes", "tokens_saved", "prompt_tokens", "cached_tokens",
			"billed_usd", "est_pruning_saved_usd", "est_cache_saved_usd",
			"hidden_found", "hidden_dropped", "invisible_chars", "suspicious_phrases",
			"repeat_step", "potential_repeat_saved_usd", "cache_breaks", "overhead_ms",
		})
		if recent, ok := snap["recent"].([]MetricEvent); ok {
			for _, ev := range recent {
				_ = cw.Write([]string{
					ev.Timestamp.UTC().Format(time.RFC3339),
					ev.Mode, ev.Provider, ev.Model, ev.Path, ev.TaskHash,
					fmt.Sprintf("%d", ev.OrigBytes),
					fmt.Sprintf("%d", ev.PrunedBytes),
					fmt.Sprintf("%d", ev.TokensSaved),
					fmt.Sprintf("%d", ev.PromptTokens),
					fmt.Sprintf("%d", ev.CachedTokens),
					fmt.Sprintf("%.6f", ev.BilledUSD),
					fmt.Sprintf("%.6f", ev.PruningSavedUSD),
					fmt.Sprintf("%.6f", ev.CacheSavedUSD),
					fmt.Sprintf("%d", ev.HiddenFound),
					fmt.Sprintf("%d", ev.HiddenDropped),
					fmt.Sprintf("%d", ev.InvisibleChars),
					fmt.Sprintf("%d", ev.SuspiciousPhrases),
					fmt.Sprintf("%t", ev.RepeatStep),
					fmt.Sprintf("%.6f", ev.RepeatSavedUSD),
					fmt.Sprintf("%d", ev.CacheBreaks),
					fmt.Sprintf("%d", ev.OverheadMs),
				})
			}
		}
		cw.Flush()
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="stenix-audit-report.json"`)
	snap["generated_at"] = time.Now().UTC().Format(time.RFC3339)
	snap["note"] = "Counts and estimated savings only; zero prompt or completion text is stored."
	_ = json.NewEncoder(w).Encode(snap)
}

func (cp *ControlPlane) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html>
<html><head><title>Stenix Control Plane</title>
<style>
  body { font-family: system-ui, sans-serif; background: #060608; color: #f4f4f5; margin: 2rem; }
  .grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 1rem; margin-bottom: 2rem; }
  .card { background: #0c0c10; padding: 1.25rem; border-radius: 10px; border: 1px solid #27272a; }
  .val { font-size: 1.6rem; font-weight: 700; color: #34d399; margin-top: 0.4rem; }
  .sub { font-size: 0.78rem; color: #a1a1aa; margin-top: 0.3rem; }
  table { width: 100%; border-collapse: collapse; background: #0c0c10; border-radius: 10px; overflow: hidden; }
  th, td { padding: 0.75rem 1rem; text-align: left; border-bottom: 1px solid #27272a; font-size: 0.85rem; }
</style></head><body>
  <h2>Stenix — Browser-Agent Efficiency, Safety &amp; Canary Control Plane</h2>
  <div class="grid">
    <div class="card"><div>Est. Tokens Saved</div><div class="val" id="tokens">-</div><div class="sub" id="reqs">-</div></div>
    <div class="card"><div>Est. Model-Aware Saved</div><div class="val" id="dollars">-</div><div class="sub" id="billed">-</div></div>
    <div class="card"><div>Provider Cache Hit</div><div class="val" id="cache">-</div><div class="sub" id="pct">-</div></div>
    <div class="card"><div>Web Safety Scan</div><div class="val" id="safety">-</div><div class="sub" id="safety-sub">-</div></div>
    <div class="card"><div>Potential Repeat-Step</div><div class="val" id="repeat">-</div><div class="sub" id="repeat-sub">-</div></div>
    <div class="card"><div>Cache-Break Signals</div><div class="val" id="breaks">-</div><div class="sub" id="breaks-sub">-</div></div>
    <div class="card"><div>Canary Task Success</div><div class="val" id="canary">-</div><div class="sub" id="canary-sub">-</div></div>
    <div class="card"><div>Avg Proxy Overhead</div><div class="val" id="lat">-</div><div class="sub">Fail-open armed</div></div>
  </div>
  <table><thead><tr><th>Time</th><th>Mode</th><th>Provider / Model</th><th>Path</th><th>Orig → Pruned</th><th>Prompt (Cached)</th><th>Est. Saved</th><th>Safety</th><th>Repeat</th><th>Overhead</th></tr></thead>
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
      document.getElementById('dollars').textContent = '~$' + d.est_dollars_saved.toFixed(4);
      document.getElementById('billed').textContent = 'Provider billed: $' + (d.provider_billed_usd || 0).toFixed(4);
      document.getElementById('cache').textContent = (d.cache_hit_pct || 0).toFixed(1) + '%';
      document.getElementById('pct').textContent = 'Avg payload cut: ' + d.reduction_pct.toFixed(1) + '%';
      const totalFlags = (d.total_hidden_found || 0) + (d.total_invisible_chars || 0) + (d.total_suspicious_phrases || 0);
      document.getElementById('safety').textContent = totalFlags.toLocaleString() + ' findings';
      document.getElementById('safety-sub').textContent = (d.safe_mode || 'flag').toUpperCase() + ': ' + (d.total_hidden_found || 0) + ' hid (' + (d.total_hidden_dropped || 0) + ' drop), ' + (d.total_invisible_chars || 0) + ' inv, ' + (d.total_suspicious_phrases || 0) + ' susp';
      document.getElementById('repeat').textContent = (d.repeat_step_pct || 0).toFixed(1) + '%';
      document.getElementById('repeat-sub').textContent = (d.total_repeat_steps || 0) + ' repeats (~$' + (d.repeat_saved_usd || 0).toFixed(4) + ' potential)';
      document.getElementById('breaks').textContent = (d.total_cache_breaks || 0).toLocaleString();
      document.getElementById('breaks-sub').textContent = 'sys:' + (d.total_system_drift || 0) + ' tools:' + (d.total_tools_drift || 0) + ' prefix:' + (d.total_prefix_mutation || 0);
      const c = d.canary || {};
      const act = c.active || {};
      const shd = c.shadow || {};
      document.getElementById('canary').textContent = (act.tasks || shd.tasks) ? ((act.success_rate || 0)*100).toFixed(0) + '% vs ' + ((shd.success_rate || 0)*100).toFixed(0) + '%' : 'No outcomes';
      document.getElementById('canary-sub').textContent = c.rollback_recommended ? 'ROLLBACK RECOMMENDED' : ('Active n=' + (act.tasks || 0) + ' • Shadow n=' + (shd.tasks || 0));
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
          cell('+' + r.tokens_saved + ' tok (~$' + savedUsd.toFixed(4) + ')'),
          cell(safetyParts.length ? safetyParts.join(', ') : 'Clean'),
          cell(r.repeat_step ? ('Yes (~$' + (r.repeat_saved_usd || 0).toFixed(4) + ')') : 'No'),
          cell(r.overhead_ms + ' ms')
        );
        tbody.append(tr);
      }
    }
    refresh(); setInterval(refresh, 2000);
  </script>
</body></html>`))
}
