package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

type sicheresLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *sicheresLog) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *sicheresLog) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// A subscribed calendar works without a session, shows only what the
// person may see, can be revoked, and its secret never reaches the log.
func TestKalenderAbo(t *testing.T) {
	tdb := storetest.New(t)
	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	v := fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
		"eve":   {Subject: "sub-eve", Username: "eve", Name: "Eve Editor", TenantID: "acme", Roles: []string{auth.RoleEditor}},
	}
	logs := &sicheresLog{}
	srv := New(st, st, v, slog.New(slog.NewJSONHandler(logs, nil)))
	srv.Options.AppURL = "https://basalt.example"
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	for _, u := range []string{"alice", "eve"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk 1"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	beginn := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Zertifizierung 2027","art":"zertifizierung","beginn":"`+beginn+`"}`); c != 201 {
		t.Fatalf("audit: %d %s", c, b)
	}
	// Restricted Verbund of alice with an audit eve must not see.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Geheim","zugriffBeschraenkt":true}`)
	geheim := mustJSON[Verbund](t, code, 201, body).ID.String()
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+geheim+"/audit-vorhaben", `{"titel":"Geheimes Audit","art":"intern","beginn":"`+beginn+`"}`)

	abo := func(u string) string {
		code, body := do(t, ts, u, "POST", "/api/v1/me/kalender-abo", "")
		a := mustJSON[KalenderAboStatus](t, code, 201, body)
		if !strings.HasPrefix(a.URL, "https://basalt.example/api/v1/kalender/") {
			t.Fatalf("url: %q", a.URL)
		}
		return strings.TrimPrefix(a.URL, "https://basalt.example")
	}
	holen := func(pfad string) (int, string) {
		res, err := http.Get(ts.URL + pfad) // no Authorization header
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}

	alicePfad := abo("alice")
	if c, ics := holen(alicePfad); c != 200 || !strings.Contains(ics, "BEGIN:VCALENDAR") || !strings.Contains(ics, "Zertifizierung 2027") || !strings.Contains(ics, "Geheimes Audit") {
		t.Fatalf("alice feed: %d %s", c, ics)
	}
	// eve (editor, no audit role): no audits at all, certainly not the restricted one.
	if c, ics := holen(abo("eve")); c != 200 || strings.Contains(ics, "Geheimes Audit") || strings.Contains(ics, "Zertifizierung 2027") {
		t.Errorf("eve feed: %d %s", c, ics)
	}
	if c, _ := holen("/api/v1/kalender/" + strings.Repeat("A", 43) + ".ics"); c != 404 {
		t.Errorf("unknown token: %d", c)
	}
	// A new address replaces the old one; revoking ends it.
	neuPfad := abo("alice")
	if c, _ := holen(alicePfad); c != 404 {
		t.Errorf("replaced address still works: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/me/kalender-abo", ""); c != 204 {
		t.Errorf("revoke: %d", c)
	}
	if c, _ := holen(neuPfad); c != 404 {
		t.Errorf("revoked address still works: %d", c)
	}
	geheimnis := strings.TrimSuffix(strings.TrimPrefix(neuPfad, "/api/v1/kalender/"), ".ics")
	if strings.Contains(logs.String(), geheimnis) || strings.Contains(logs.String(), strings.TrimSuffix(strings.TrimPrefix(alicePfad, "/api/v1/kalender/"), ".ics")) {
		t.Error("calendar secret in the log")
	}
}
