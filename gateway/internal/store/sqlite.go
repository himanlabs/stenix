package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"stenix/internal/model"
	"stenix/internal/pricing"
)

type op struct {
	insert  *model.MetricEvent
	usage   *model.UsageUpdate
	outcome *model.OutcomeEvent
	done    chan struct{}
}

// SQLiteStore persists zero-prompt-retention metrics and task outcomes in SQLite WAL mode.
type SQLiteStore struct {
	db        *sql.DB
	opsMu     sync.RWMutex
	ops       chan op
	closed    bool
	wg        sync.WaitGroup
	closeOnce sync.Once
}

func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &SQLiteStore{
		db:  db,
		ops: make(chan op, 4096),
	}
	s.wg.Add(1)
	go s.ingestLoop()
	return s, nil
}

func migrateSchema(db *sql.DB) error {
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
		return err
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
				return err
			}
		}
	}

	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_metrics_req_id ON metrics(req_id)`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_metrics_task_hash ON metrics(task_hash)`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_outcomes_task_hash ON outcomes(task_hash)`)
	return nil
}

func ShortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func (s *SQLiteStore) Record(ev model.MetricEvent) {
	if ev.Provider == "" {
		ev.Provider = "unknown"
	}
	if ev.PruningSavedUSD == 0 && ev.TokensSaved > 0 {
		_, pruningUSD, _, _ := pricing.ComputeCostBreakdown(
			ev.Model,
			strings.EqualFold(ev.Mode, "SHADOW"),
			ev.OrigBytes,
			ev.PrunedBytes,
			ev.TokensSaved,
			0, 0, 0,
		)
		ev.PruningSavedUSD = pruningUSD
	}
	evCopy := ev
	s.opsMu.RLock()
	if !s.closed {
		select {
		case s.ops <- op{insert: &evCopy}:
		default:
		}
	}
	s.opsMu.RUnlock()
}

func (s *SQLiteStore) RecordUsage(u model.UsageUpdate) {
	if u.RequestID == "" {
		return
	}
	uCopy := u
	s.opsMu.RLock()
	if !s.closed {
		select {
		case s.ops <- op{usage: &uCopy}:
		default:
		}
	}
	s.opsMu.RUnlock()
}

func (s *SQLiteStore) RecordOutcome(taskID string, success bool) string {
	taskHash := ShortHash(taskID)
	ev := model.OutcomeEvent{
		Timestamp: time.Now(),
		TaskHash:  taskHash,
		Success:   success,
	}
	done := make(chan struct{})
	s.opsMu.RLock()
	if s.closed {
		s.opsMu.RUnlock()
		return taskHash
	}
	s.ops <- op{outcome: &ev, done: done}
	s.opsMu.RUnlock()
	<-done
	return taskHash
}

func (s *SQLiteStore) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.opsMu.Lock()
		s.closed = true
		close(s.ops)
		s.opsMu.Unlock()
		s.wg.Wait()
		err = s.db.Close()
	})
	return err
}

func (s *SQLiteStore) ingestLoop() {
	defer s.wg.Done()
	for item := range s.ops {
		if item.insert != nil {
			s.handleInsert(*item.insert)
		} else if item.usage != nil {
			s.handleUsageUpdate(*item.usage)
		} else if item.outcome != nil {
			s.handleOutcome(*item.outcome)
		}
		if item.done != nil {
			close(item.done)
		}
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *SQLiteStore) handleInsert(ev model.MetricEvent) {
	_, err := s.db.Exec(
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
		log.Printf("[stenix-store] sqlite insert error: %v", err)
	}
}

func (s *SQLiteStore) handleUsageUpdate(u model.UsageUpdate) {
	var modelName, mode string
	var origBytes, prunedBytes, heuristicSaved, repeatInt int
	var repeatSavedUSD float64
	err := s.db.QueryRow(
		`SELECT model, mode, orig_bytes, pruned_bytes, tokens_saved, repeat_step, repeat_saved_usd FROM metrics WHERE req_id = ? ORDER BY id DESC LIMIT 1`,
		u.RequestID,
	).Scan(&modelName, &mode, &origBytes, &prunedBytes, &heuristicSaved, &repeatInt, &repeatSavedUSD)
	if err != nil {
		return
	}
	if u.Model != "" {
		modelName = u.Model
	}

	billedUSD, pruningSavedUSD, cacheSavedUSD, effectiveTokensSaved := pricing.ComputeCostBreakdown(
		modelName,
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

	_, err = s.db.Exec(
		`UPDATE metrics
		 SET model = ?, tokens_saved = ?, prompt_tokens = ?, cached_tokens = ?, cache_creation_tokens = ?, completion_tokens = ?,
		     billed_usd = ?, pruning_saved_usd = ?, cache_saved_usd = ?, repeat_saved_usd = ?
		 WHERE req_id = ?`,
		modelName, effectiveTokensSaved, u.PromptTokens, u.CachedTokens, u.CacheCreationTokens, u.CompletionTokens,
		billedUSD, pruningSavedUSD, cacheSavedUSD, repeatSavedUSD, u.RequestID,
	)
	if err != nil {
		log.Printf("[stenix-store] sqlite usage update error: %v", err)
	}
}

func (s *SQLiteStore) handleOutcome(ev model.OutcomeEvent) {
	_, err := s.db.Exec(
		`INSERT INTO outcomes (ts, task_hash, success) VALUES (?, ?, ?)`,
		ev.Timestamp.UTC().Format(time.RFC3339),
		ev.TaskHash,
		boolToInt(ev.Success),
	)
	if err != nil {
		log.Printf("[stenix-store] sqlite outcome insert error: %v", err)
	}
}

// TaskModes returns the latest observed mode for each hashed task ID (used by canary tests and reports).
func (s *SQLiteStore) TaskModes() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT task_hash, mode FROM metrics WHERE task_hash != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var h, m string
		if rows.Scan(&h, &m) == nil {
			out[h] = m
		}
	}
	return out, nil
}

// AggregateSummary holds rolled-up metrics queried from SQLite.
type AggregateSummary struct {
	TotalRequests          int
	TotalTokensSaved       int
	TotalPromptTokens      int
	TotalCachedTokens      int
	TotalOrigBytes         int64
	TotalPrunedBytes       int64
	AvgOverheadMs          float64
	TotalBilledUSD         float64
	TotalPruningSavedUSD   float64
	TotalCacheSavedUSD     float64
	TotalHiddenFound       int
	TotalHiddenDropped     int
	TotalInvisibleChars    int
	TotalSuspiciousPhrases int
	TotalFallbacks         int
	TotalRepeatSteps       int
	TotalRepeatSavedUSD    float64
	TotalCacheBreaks       int
	TotalSystemDrift       int
	TotalToolsDrift        int
	TotalPrefixMutation    int
}

func (s *SQLiteStore) QueryAggregates() AggregateSummary {
	var agg AggregateSummary
	_ = s.db.QueryRow(`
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
		&agg.TotalRequests, &agg.TotalTokensSaved, &agg.TotalOrigBytes, &agg.TotalPrunedBytes, &agg.AvgOverheadMs,
		&agg.TotalPromptTokens, &agg.TotalCachedTokens, &agg.TotalBilledUSD, &agg.TotalPruningSavedUSD, &agg.TotalCacheSavedUSD,
		&agg.TotalHiddenFound, &agg.TotalHiddenDropped, &agg.TotalInvisibleChars, &agg.TotalSuspiciousPhrases, &agg.TotalFallbacks,
		&agg.TotalRepeatSteps, &agg.TotalRepeatSavedUSD,
		&agg.TotalCacheBreaks, &agg.TotalSystemDrift, &agg.TotalToolsDrift, &agg.TotalPrefixMutation,
	)
	return agg
}

func (s *SQLiteStore) QueryRecent(limit int) []model.MetricEvent {
	rows, err := s.db.Query(`
		SELECT req_id, ts, path, provider, model, mode, task_hash,
		       orig_bytes, pruned_bytes, tokens_saved,
		       prompt_tokens, cached_tokens, cache_creation_tokens, completion_tokens,
		       billed_usd, pruning_saved_usd, cache_saved_usd,
		       overhead_ms, folded,
		       hidden_found, hidden_dropped, invisible_chars, suspicious_phrases, fallbacks,
		       repeat_step, repeat_saved_usd,
		       cache_breaks, system_drift, tools_drift, prefix_mutation
		FROM metrics ORDER BY id DESC LIMIT ?`, limit)
	if err != nil || rows == nil {
		return nil
	}
	defer rows.Close()

	var recent []model.MetricEvent
	for rows.Next() {
		var ev model.MetricEvent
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
	return recent
}

// ComputeCanaryReport computes per-arm task success rates, Wilson 95% CIs, and rollback recommendation.
func (s *SQLiteStore) ComputeCanaryReport(canaryPct int) model.CanaryReport {
	rep := model.CanaryReport{
		CanaryPct: canaryPct,
		Active:    model.ArmSummary{Arm: "ACTIVE"},
		Shadow:    model.ArmSummary{Arm: "SHADOW"},
	}

	rows, err := s.db.Query(`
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
				summary := model.ArmSummary{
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

	costRows, err := s.db.Query(`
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

	if rep.Active.Tasks >= 5 && rep.Shadow.Tasks >= 5 && rep.Active.WilsonUpper < rep.Shadow.WilsonLower {
		rep.RollbackRecommended = true
	}
	return rep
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
	lower = max(0.0, center-margin)
	upper = min(1.0, center+margin)
	return lower, upper
}
