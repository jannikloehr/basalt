package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// Metrics collects request counts and durations in the Prometheus text
// format (version 0.0.4). Hand-written on purpose: a few counters do not
// justify a new dependency tree in an audited image.
//
// Labels use the chi route pattern ("/api/v1/verbuende/{id}"), never the
// raw path: paths carry UUIDs and would make the series count unbounded.
// Requests that match no route are counted as "unmatched".
type Metrics struct {
	mu    sync.Mutex
	reihe map[metrikSchluessel]*histogramm
	// Pool reports database pool statistics (nil = not exported).
	Pool func() PoolStat
}

// PoolStat is the subset of pgxpool.Stat that is exported.
type PoolStat struct {
	Acquired, Idle, Total, Max int32
	AcquireCount, EmptyAcquire int64
	AcquireDuration            time.Duration
}

type metrikSchluessel struct {
	method, route, status string
}

// Bucket bounds in seconds: API answers are expected well below a second,
// exports and reports may take several.
var grenzen = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

type histogramm struct {
	buckets []uint64 // cumulative is computed on output
	summe   float64
	anzahl  uint64
}

func NewMetrics() *Metrics {
	return &Metrics{reihe: map[metrikSchluessel]*histogramm{}}
}

func (m *Metrics) beobachten(method, route string, status int, d time.Duration) {
	if route == "" {
		route = "unmatched"
	}
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
	default:
		method = "other" // arbitrary verbs must not create series
	}
	k := metrikSchluessel{method, route, strconv.Itoa(status)}
	s := d.Seconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.reihe[k]
	if h == nil {
		h = &histogramm{buckets: make([]uint64, len(grenzen))}
		m.reihe[k] = h
	}
	for i, g := range grenzen {
		if s <= g {
			h.buckets[i]++
			break
		}
	}
	h.summe += s
	h.anzahl++
}

// Middleware records every request after routing (the pattern is known
// only then).
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		route := ""
		if rc := chi.RouteContext(r.Context()); rc != nil {
			route = rc.RoutePattern()
		}
		m.beobachten(r.Method, route, sw.status, time.Since(start))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(b)
}

// Flush keeps streaming responses working behind the wrapper.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Handler serves the metrics. It belongs on a separate listener
// (GRC_METRICS_ADDR), never on the public API router.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		m.schreiben(w)
	})
}

func (m *Metrics) schreiben(w io.Writer) {
	m.mu.Lock()
	schluessel := make([]metrikSchluessel, 0, len(m.reihe))
	kopie := make(map[metrikSchluessel]histogramm, len(m.reihe))
	for k, h := range m.reihe {
		schluessel = append(schluessel, k)
		kopie[k] = histogramm{buckets: append([]uint64(nil), h.buckets...), summe: h.summe, anzahl: h.anzahl}
	}
	m.mu.Unlock()
	sort.Slice(schluessel, func(i, j int) bool {
		a, b := schluessel[i], schluessel[j]
		if a.route != b.route {
			return a.route < b.route
		}
		if a.method != b.method {
			return a.method < b.method
		}
		return a.status < b.status
	})

	fmt.Fprintln(w, "# HELP grc_http_requests_total HTTP requests by method, route pattern and status.")
	fmt.Fprintln(w, "# TYPE grc_http_requests_total counter")
	for _, k := range schluessel {
		fmt.Fprintf(w, "grc_http_requests_total{%s} %d\n", k.labels(), kopie[k].anzahl)
	}
	fmt.Fprintln(w, "# HELP grc_http_request_duration_seconds HTTP request duration by method, route pattern and status.")
	fmt.Fprintln(w, "# TYPE grc_http_request_duration_seconds histogram")
	for _, k := range schluessel {
		h := kopie[k]
		var kum uint64
		for i, g := range grenzen {
			kum += h.buckets[i]
			fmt.Fprintf(w, "grc_http_request_duration_seconds_bucket{%s,le=\"%s\"} %d\n", k.labels(), strconv.FormatFloat(g, 'g', -1, 64), kum)
		}
		fmt.Fprintf(w, "grc_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", k.labels(), h.anzahl)
		fmt.Fprintf(w, "grc_http_request_duration_seconds_sum{%s} %s\n", k.labels(), strconv.FormatFloat(h.summe, 'g', -1, 64))
		fmt.Fprintf(w, "grc_http_request_duration_seconds_count{%s} %d\n", k.labels(), h.anzahl)
	}

	if m.Pool != nil {
		p := m.Pool()
		gauge := func(name, help string, v int64) {
			fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", name, help, name, name, v)
		}
		counter := func(name, help string, v string) {
			fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n%s %s\n", name, help, name, name, v)
		}
		gauge("grc_db_pool_acquired_connections", "Connections currently in use.", int64(p.Acquired))
		gauge("grc_db_pool_idle_connections", "Idle connections.", int64(p.Idle))
		gauge("grc_db_pool_total_connections", "Open connections.", int64(p.Total))
		gauge("grc_db_pool_max_connections", "Configured maximum (GRC_DB_MAX_CONNS).", int64(p.Max))
		counter("grc_db_pool_acquire_total", "Successful connection acquisitions.", strconv.FormatInt(p.AcquireCount, 10))
		counter("grc_db_pool_empty_acquire_total", "Acquisitions that had to wait because the pool was empty.", strconv.FormatInt(p.EmptyAcquire, 10))
		counter("grc_db_pool_acquire_duration_seconds_total", "Total time spent waiting for connections.", strconv.FormatFloat(p.AcquireDuration.Seconds(), 'g', -1, 64))
	}
}

func (k metrikSchluessel) labels() string {
	return fmt.Sprintf(`method="%s",route="%s",status="%s"`, labelEsc(k.method), labelEsc(k.route), labelEsc(k.status))
}

// labelEsc escapes a label value (backslash, quote, newline).
func labelEsc(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}
