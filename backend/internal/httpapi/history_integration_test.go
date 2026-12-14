package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

// newDBServer runs the API against a real, migrated PostgreSQL database.
func newDBServer(t *testing.T) (*httptest.Server, storetest.DB) {
	t.Helper()
	tdb := storetest.New(t)
	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	v := fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
		"eve":   {Subject: "sub-eve", Username: "eve", Name: "Eve Editor", TenantID: "acme", Roles: []string{auth.RoleEditor}},
		"frank": {Subject: "sub-frank", Username: "frank", Name: "Frank Leitung", TenantID: "acme", Roles: []string{auth.RoleAdmin}},
		"bob":   {Subject: "sub-bob", Username: "bob", Name: "Bob Leser", TenantID: "acme", Roles: []string{auth.RoleReader}},
		"carol": {Subject: "sub-carol", Username: "carol", Name: "Carol", TenantID: "globex", Roles: []string{auth.RoleISB}},
		"ben":   {Subject: "sub-ben", Username: "ben", Name: "Ben Berater", TenantID: "acme", Roles: []string{auth.RoleBerater}},
		"uta":   {Subject: "sub-uta", Username: "uta", Name: "Uta Auditorin", TenantID: "acme", Roles: []string{auth.RoleAuditor}},
		// Consultant in two tenants: consultant at acme, ISB at globex.
		"kai": {Subject: "sub-kai", Username: "kai", Name: "Kai Berater", Groups: []string{"/tenants/acme/berater", "/tenants/globex/isb", "/teams/nis2"},
			Mandanten: []auth.Mandant{{ID: "acme", Roles: []string{auth.RoleBerater}}, {ID: "globex", Roles: []string{auth.RoleISB}}}},
		// ISB in both tenants (consultancy library).
		"isa": {Subject: "sub-isa", Username: "isa", Name: "Isa ISB", TenantID: "acme", Roles: []string{auth.RoleISB}, Groups: []string{"/tenants/acme/isb", "/tenants/globex/isb"},
			Mandanten: []auth.Mandant{{ID: "acme", Roles: []string{auth.RoleISB}}, {ID: "globex", Roles: []string{auth.RoleISB}}}},
		// Reader at acme, editor at globex (no managing role anywhere).
		"ed": {Subject: "sub-ed", Username: "ed", Name: "Ed Editor", Groups: []string{"/tenants/acme/reader", "/tenants/globex/editor"},
			Mandanten: []auth.Mandant{{ID: "acme", Roles: []string{auth.RoleReader}}, {ID: "globex", Roles: []string{auth.RoleEditor}}}},
	}
	ts := httptest.NewServer(New(st, st, v, testLogger()).Routes())
	t.Cleanup(ts.Close)
	return ts, tdb
}

// newDBServerWithPDF starts a second server on the same database with PDF rendering.
func newDBServerWithPDF(t *testing.T, tdb storetest.DB, gotenberg string) *httptest.Server {
	t.Helper()
	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	v := fakeVerifier{"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}}}
	srv := New(st, st, v, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.PDF = &report.Gotenberg{URL: gotenberg}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func mustJSON[T any](t *testing.T, code, want int, body []byte) T {
	t.Helper()
	if code != want {
		t.Fatalf("status %d, want %d: %s", code, want, body)
	}
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	return v
}

func TestHistoryAndRestore(t *testing.T) {
	ts, _ := newDBServer(t)

	// alice creates, eve edits twice.
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Zentrale","beschreibung":"v1"}`)
	v := mustJSON[Verbund](t, code, 201, body)
	id := v.ID.String()
	code, body = do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+id, `{"name":"Zentrale","beschreibung":"v2","version":1}`)
	mustJSON[Verbund](t, code, 200, body)
	code, body = do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+id, `{"name":"Zentrale Köln","beschreibung":"v3","vorgehensweise":"kern","version":2}`)
	mustJSON[Verbund](t, code, 200, body)

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+id+"/history", "")
	hist := mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(hist) != 3 {
		t.Fatalf("want 3 events, got %d", len(hist))
	}
	newest, first := hist[0], hist[2]
	if first.Action != "create" || first.Actor.Name != "Alice ISB" || first.Actor.Sub != "sub-alice" {
		t.Errorf("create event: %+v", first)
	}
	if newest.Action != "update" || newest.Actor.Name != "Eve Editor" || *newest.EntityVersion != 3 {
		t.Errorf("latest event: %+v", newest)
	}
	var fields []string
	for _, c := range newest.Changes {
		fields = append(fields, c.Field)
	}
	if strings.Join(fields, ",") != "beschreibung,name,vorgehensweise" {
		t.Errorf("changed fields: %v", fields)
	}

	// Roll back to the state after creation (v1).
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+id+"/restore",
		`{"eventId":`+strconv.FormatInt(first.ID, 10)+`,"reason":"Fehlerhafte Änderung"}`)
	r := mustJSON[Verbund](t, code, 200, body)
	if r.Name != "Zentrale" || r.Beschreibung != "v1" || r.Vorgehensweise != "standard" || r.Version != 4 {
		t.Errorf("restored: %+v", r)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+id+"/history", "")
	hist = mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(hist) != 4 || hist[0].Action != "restore" || hist[0].Reason != "Fehlerhafte Änderung" {
		t.Errorf("restore not recorded: %+v", hist[0])
	}

	// Restoring the same state again is a no-op conflict.
	code, _ = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+id+"/restore", `{"eventId":`+strconv.FormatInt(first.ID, 10)+`}`)
	if code != 409 {
		t.Errorf("restore current state: got %d, want 409", code)
	}
	// Readers cannot restore.
	code, _ = do(t, ts, "bob", "POST", "/api/v1/verbuende/"+id+"/restore", `{"eventId":1}`)
	if code != 403 {
		t.Errorf("reader restore: got %d, want 403", code)
	}

	// Delete, then undelete via the last state before deletion.
	delReq, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/verbuende/"+id, nil)
	delReq.Header.Set("Authorization", "Bearer alice")
	delReq.Header.Set("X-Change-Reason", url.QueryEscape("Test"))
	if res, err := http.DefaultClient.Do(delReq); err != nil || res.StatusCode != 204 {
		t.Fatalf("delete: %v %v", err, res)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+id+"/history", "")
	hist = mustJSON[[]ChangeEvent](t, code, 200, body)
	if hist[0].Action != "delete" || hist[0].Restorable || hist[0].Reason != "Test" {
		t.Errorf("delete event: %+v", hist[0])
	}
	code, _ = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+id+"/restore", `{"eventId":`+strconv.FormatInt(hist[0].ID, 10)+`}`)
	if code != 422 {
		t.Errorf("restore delete event: got %d, want 422", code)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+id+"/restore", `{"eventId":`+strconv.FormatInt(hist[1].ID, 10)+`}`)
	r = mustJSON[Verbund](t, code, 200, body)
	if r.ID.String() != id || r.Version != 5 || r.CreatedBy != "alice" {
		t.Errorf("undelete: %+v", r)
	}
}

func TestAuditLogAccessAndIsolation(t *testing.T) {
	ts, _ := newDBServer(t)
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"A"}`)
	do(t, ts, "eve", "POST", "/api/v1/verbuende", `{"name":"B"}`)
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"Globex"}`)

	code, body := do(t, ts, "alice", "GET", "/api/v1/audit", "")
	all := mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(all) != 2 {
		t.Errorf("acme audit log: want 2 events, got %d", len(all))
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?actor=sub-eve", "")
	byEve := mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(byEve) != 1 || byEve[0].Actor.Name != "Eve Editor" {
		t.Errorf("actor filter: %+v", byEve)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?limit=1&beforeId="+strconv.FormatInt(all[0].ID, 10), "")
	if page := mustJSON[[]ChangeEvent](t, code, 200, body); len(page) != 1 || page[0].ID != all[1].ID {
		t.Errorf("pagination: %+v", page)
	}
	if code, _ := do(t, ts, "bob", "GET", "/api/v1/audit", ""); code != 403 {
		t.Errorf("reader audit log: got %d, want 403", code)
	}
	code, body = do(t, ts, "carol", "GET", "/api/v1/audit", "")
	if g := mustJSON[[]ChangeEvent](t, code, 200, body); len(g) != 1 || g[0].Actor.Sub != "sub-carol" {
		t.Errorf("globex sees foreign events: %+v", g)
	}
	// carol cannot read history of an acme object.
	if code, _ := do(t, ts, "carol", "GET", "/api/v1/verbuende/"+all[0].EntityID.String()+"/history", ""); code != 404 {
		t.Errorf("cross-tenant history: got %d, want 404", code)
	}
}

func TestAuditChainTamperDetection(t *testing.T) {
	ts, tdb := newDBServer(t)
	_, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"A"}`)
	var v Verbund
	_ = json.Unmarshal(body, &v)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+v.ID.String(), `{"name":"B","version":1}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+v.ID.String(), `{"name":"C","version":2}`)

	type verify struct {
		Events        int64 `json:"events"`
		Valid         bool  `json:"valid"`
		FirstBrokenID int64 `json:"firstBrokenId"`
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/audit/verify", "")
	if res := mustJSON[verify](t, code, 200, body); !res.Valid || res.Events != 3 {
		t.Fatalf("fresh chain: %+v", res)
	}

	ctx := context.Background()
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	// The app role can neither rewrite the log nor change data anonymously.
	// (The tenant must be set, otherwise RLS hides all rows and nothing is touched.)
	for _, stmt := range []string{
		"UPDATE change_event SET actor_name = 'x'",
		"DELETE FROM change_event",
	} {
		_, err := app.Exec(ctx, "BEGIN; SELECT set_config('app.tenant_id','acme',true); "+stmt+"; COMMIT;")
		if err == nil || !(strings.Contains(err.Error(), "append-only") || strings.Contains(err.Error(), "permission denied")) {
			t.Errorf("%s: not rejected: %v", stmt, err)
		}
		_, _ = app.Exec(ctx, "ROLLBACK")
	}
	if _, err := app.Exec(ctx, "TRUNCATE change_event"); err == nil {
		t.Error("app role could truncate change_event")
	}
	if _, err := app.Exec(ctx, `BEGIN; SELECT set_config('app.tenant_id','acme',true);
		UPDATE informationsverbund SET name = 'anonym'; COMMIT;`); err == nil || !strings.Contains(err.Error(), "unattributed") {
		t.Errorf("unattributed change not rejected: %v", err)
	}
	_, _ = app.Exec(ctx, "ROLLBACK")

	// A superuser bypassing the trigger is still detected by the hash chain.
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `ALTER TABLE change_event DISABLE TRIGGER change_event_no_update;
		UPDATE change_event SET reason = 'nachträglich eingefügt' WHERE id = (SELECT min(id) + 1 FROM change_event);
		ALTER TABLE change_event ENABLE TRIGGER change_event_no_update;`); err != nil {
		t.Fatal(err)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit/verify", "")
	if res := mustJSON[verify](t, code, 200, body); res.Valid || res.FirstBrokenID == 0 {
		t.Errorf("tampering not detected: %+v", res)
	}
}

func TestAuditAnker(t *testing.T) {
	ts, tdb := newDBServer(t)
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"A"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"B"}`)
	code, body := do(t, ts, "alice", "GET", "/api/v1/audit/anker", "")
	a := mustJSON[AuditAnker](t, code, 200, body)
	if a.Anzahl != 2 || len(a.Hash) != 64 {
		t.Fatalf("anker: %+v", a)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit/verify", "")
	if code != 200 || !strings.Contains(string(body), `"events":2`) {
		t.Errorf("verify: %s", body)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/audit/anker", ""); c != 403 && c != 200 {
		t.Errorf("reader: %d", c)
	}
	_ = tdb
}

// testLogger discards server logs; GRC_TEST_LOG=1 shows them (debugging
// internal errors in integration tests).
func testLogger() *slog.Logger {
	if os.Getenv("GRC_TEST_LOG") != "" {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
