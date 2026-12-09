package control

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"

	"stenix/internal/config"
	"stenix/internal/model"
	"stenix/internal/store"
)

//go:embed dashboard.html
var dashboardHTML []byte

// Controller exposes the Control Plane HTTP API and embedded dashboard View.
type Controller struct {
	cfg            config.Config
	store          *store.SQLiteStore
	resetStepCache func()
}

func NewController(cfg config.Config, s *store.SQLiteStore, resetStepCache func()) *Controller {
	return &Controller{
		cfg:            cfg,
		store:          s,
		resetStepCache: resetStepCache,
	}
}

func (c *Controller) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/api/stats", c.handleStats)
	mux.HandleFunc("/api/outcome", c.handleOutcome)
	mux.HandleFunc("/api/report", c.handleReport)
	mux.HandleFunc("/api/stepcache/reset", c.handleStepCacheReset)
	mux.HandleFunc("/dashboard", c.handleDashboard)
	return mux
}

func (c *Controller) setCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", c.cfg.UIOrigin)
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Stenix-Key")
}

func (c *Controller) authorized(r *http.Request) bool {
	if c.cfg.GatewayKey == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Stenix-Key")), []byte(c.cfg.GatewayKey)) == 1
}

func (c *Controller) handleStats(w http.ResponseWriter, r *http.Request) {
	c.setCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, c.buildSnapshot(15))
}

func (c *Controller) handleOutcome(w http.ResponseWriter, r *http.Request) {
	c.setCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !c.authorized(r) {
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

	taskHash := c.store.RecordOutcome(strings.TrimSpace(body.TaskID), body.Success)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"task_hash": taskHash,
		"success":   body.Success,
	})
}

func (c *Controller) handleStepCacheReset(w http.ResponseWriter, r *http.Request) {
	c.setCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !c.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	if c.resetStepCache != nil {
		c.resetStepCache()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Controller) handleReport(w http.ResponseWriter, r *http.Request) {
	c.setCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	snap := c.buildSnapshot(500)
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "csv") {
		recent, _ := snap["recent"].([]model.MetricEvent)
		writeCSVReport(w, recent)
		return
	}
	writeJSONReport(w, snap)
}

func (c *Controller) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(dashboardHTML)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
