package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

func TestMetrics(t *testing.T) {
	f := &fakeDB{rows: map[uuid.UUID]db.Informationsverbund{}}
	v := fakeVerifier{"alice": {Username: "alice", TenantID: "acme", Roles: []string{auth.RoleISB}}}
	s := New(f, f, v, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.Metrics = NewMetrics()
	s.Metrics.Pool = func() PoolStat { return PoolStat{Acquired: 1, Idle: 3, Total: 4, Max: 20, AcquireCount: 7} }
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)

	id := uuid.New().String()
	do(t, ts, "alice", "GET", "/api/v1/verbuende/"+id, "")
	do(t, ts, "alice", "GET", "/api/v1/verbuende", "")
	do(t, ts, "", "GET", "/gibt-es-nicht/"+id, "")

	// The public router must not serve the metrics.
	if code, _ := do(t, ts, "", "GET", "/metrics", ""); code == http.StatusOK {
		t.Fatal("/metrics is served on the public API router")
	}

	rec := httptest.NewRecorder()
	s.Metrics.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	out := rec.Body.String()
	if strings.Contains(out, id) {
		t.Fatalf("raw path with UUID leaked into labels:\n%s", out)
	}
	for _, want := range []string{
		`grc_http_requests_total{method="GET",route="/api/v1/verbuende/{id}",status="404"} 1`,
		`grc_http_requests_total{method="GET",route="/api/v1/verbuende",status="200"} 1`,
		`route="unmatched",status="404"`,
		`grc_http_request_duration_seconds_bucket{method="GET",route="/api/v1/verbuende/{id}",status="404",le="+Inf"} 1`,
		"grc_db_pool_acquired_connections 1",
		"grc_db_pool_max_connections 20",
		"grc_db_pool_acquire_total 7",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Errorf("content type %q", ct)
	}
}

func TestMetricsUnknownMethod(t *testing.T) {
	m := NewMetrics()
	m.beobachten("BREW", "", 405, 0)
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(rec.Body.String(), `method="other",route="unmatched",status="405"`) {
		t.Fatal(rec.Body.String())
	}
}
