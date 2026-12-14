package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// With tracing on, every request gets a span named after its route (not
// the path with IDs) and the request log carries the trace id.
func TestTracingSpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	alt := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(alt) })

	var logs bytes.Buffer
	srv := New(nil, nil, fakeVerifier{}, slog.New(slog.NewJSONHandler(&logs, nil)))
	srv.Options.Tracing = true
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	spans := rec.Ended()
	if len(spans) != 1 || spans[0].Name() != "GET /healthz" {
		var namen []string
		for _, s := range spans {
			namen = append(namen, s.Name())
		}
		t.Fatalf("spans: %v", namen)
	}
	if id := spans[0].SpanContext().TraceID().String(); !strings.Contains(logs.String(), `"trace_id":"`+id+`"`) {
		t.Errorf("trace id %s not in log: %s", id, logs.String())
	}
}
