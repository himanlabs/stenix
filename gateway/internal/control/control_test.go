package control

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"stenix/internal/config"
	"stenix/internal/store"
)

func TestControlPlaneCORSOriginRestrictionAndReports(t *testing.T) {
	t.Setenv("STENIX_UI_ORIGIN", "https://app.stenix.example")
	cfg := config.Load()

	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "cors.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore err: %v", err)
	}
	defer st.Close()

	ctrl := NewController(cfg, st, nil)

	rec := httptest.NewRecorder()
	ctrl.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.stenix.example" {
		t.Fatalf("expected restricted CORS origin, got %q", got)
	}

	csvRec := httptest.NewRecorder()
	ctrl.Handler().ServeHTTP(csvRec, httptest.NewRequest(http.MethodGet, "/api/report?format=csv", nil))
	csvBody, _ := io.ReadAll(csvRec.Result().Body)
	if csvRec.Code != http.StatusOK || !strings.Contains(string(csvBody), "timestamp,mode,provider") {
		t.Fatalf("unexpected CSV report: code=%d body=%s", csvRec.Code, string(csvBody))
	}

	jsonRec := httptest.NewRecorder()
	ctrl.Handler().ServeHTTP(jsonRec, httptest.NewRequest(http.MethodGet, "/api/report?format=json", nil))
	if jsonRec.Code != http.StatusOK || !strings.Contains(jsonRec.Body.String(), "generated_at") {
		t.Fatalf("unexpected JSON report: code=%d body=%s", jsonRec.Code, jsonRec.Body.String())
	}
}
