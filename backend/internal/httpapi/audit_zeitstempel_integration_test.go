package httpapi

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
	"github.com/jannikloehr/basalt/backend/internal/zeitstempel"
	"github.com/jannikloehr/basalt/backend/internal/zeitstempel/zeitstempeltest"
)

func TestAuditZeitstempel(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	tsa := zeitstempeltest.NeueTSA(t)
	client := &zeitstempel.Client{URL: tsa.Server.URL, Roots: tsa.Roots}
	srv := New(st, st, fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
		"bob":   {Subject: "sub-bob", Username: "bob", Name: "Bob Leser", TenantID: "acme", Roles: []string{auth.RoleReader}},
		"carol": {Subject: "sub-carol", Username: "carol", Name: "Carol", TenantID: "globex", Roles: []string{auth.RoleISB}},
	}, testLogger())
	srv.Options.Zeitstempel = client
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	runde := func(want int) {
		t.Helper()
		n, err := ZeitstempelRunde(ctx, st, client, testLogger())
		if err != nil || n != want {
			t.Fatalf("Runde: %d %v, erwartet %d", n, err, want)
		}
	}
	liste := func(user string) AuditZeitstempelListe {
		t.Helper()
		return mustJSON[AuditZeitstempelListe](t, 200, 200, mustDo(t, ts, user, "/api/v1/audit/zeitstempel"))
	}

	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"A"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"B"}`)
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"G"}`)
	runde(2) // one head per tenant
	runde(0) // nothing moved: no new request to the TSA
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"C"}`)
	runde(1)

	l := liste("alice")
	if !l.Aktiv || l.TSA != tsa.Server.URL || len(l.Eintraege) != 2 {
		t.Fatalf("Liste: %+v", l)
	}
	for _, e := range l.Eintraege {
		if e.Status != zsBestaetigt || e.Kette != string(zeitstempel.KetteGeprueft) {
			t.Errorf("Eintrag: %+v", e)
		}
	}
	if n := len(liste("carol").Eintraege); n != 1 {
		t.Errorf("globex sieht %d Zeitstempel", n)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/audit/zeitstempel", ""); c != http.StatusForbidden {
		t.Errorf("Leser: %d", c)
	}

	// The downloads are an independent proof (openssl ts -verify).
	neu, alt := l.Eintraege[0], l.Eintraege[1]
	pfad := "/api/v1/audit/zeitstempel/" + strconv.FormatInt(alt.ID, 10)
	antwort := mustDo(t, ts, "alice", pfad+"/stempel.tsr")
	daten := mustDo(t, ts, "alice", pfad+"/daten.txt")
	if _, _, err := zeitstempel.Pruefen(antwort, daten, tsa.Roots); err != nil {
		t.Errorf("Download prüfen: %v", err)
	}
	if string(daten) != string(zeitstempel.Daten("acme", alt.LetzteID, mustDecodeHex(t, alt.Hash))) {
		t.Errorf("Daten: %s", daten)
	}
	if c, _ := do(t, ts, "carol", "GET", pfad+"/stempel.tsr", ""); c != http.StatusNotFound {
		t.Errorf("fremder Mandant: %d", c)
	}

	// A superuser recomputes the stamped event: the chain check alone would
	// not notice a consistently recomputed chain, the time stamp does.
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `UPDATE change_event SET hash = sha256(hash) WHERE tenant_id = 'acme' AND id = $1`, alt.LetzteID); err != nil {
		t.Fatal(err)
	}
	for _, e := range liste("alice").Eintraege {
		want := zsBestaetigt
		if e.ID == alt.ID {
			want = zsAbweichung
		}
		if e.Status != want {
			t.Errorf("nach Manipulation: %+v, erwartet %s", e, want)
		}
	}
	// Deleted without archiving checkpoint.
	if _, err := admin.Exec(ctx, `DELETE FROM change_event WHERE tenant_id = 'acme' AND id = $1`, neu.LetzteID); err != nil {
		t.Fatal(err)
	}
	if e := liste("alice").Eintraege[0]; e.ID != neu.ID || e.Status != zsFehlt {
		t.Errorf("gelöschtes Ereignis: %+v", e)
	}
}

func mustDo(t *testing.T, ts *httptest.Server, user, pfad string) []byte {
	t.Helper()
	c, b := do(t, ts, user, "GET", pfad, "")
	if c != http.StatusOK {
		t.Fatalf("GET %s: %d %s", pfad, c, b)
	}
	return b
}

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Archived events (grc audit-archiv) are no tampering: the newest archived
// position is confirmed by the checkpoint, older ones are "archiviert".
func TestAuditZeitstempelArchiv(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	tsa := zeitstempeltest.NeueTSA(t)
	client := &zeitstempel.Client{URL: tsa.Server.URL}
	srv := New(st, st, fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
	}, testLogger())
	ts := httptest.NewServer(srv.Routes()) // no TSA configured here: old stamps stay readable
	t.Cleanup(ts.Close)
	for _, n := range []string{"A", "B", "C"} {
		do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"`+n+`"}`)
		if _, err := ZeitstempelRunde(ctx, st, client, testLogger()); err != nil {
			t.Fatal(err)
		}
	}
	var archiv bytes.Buffer
	if res, err := store.ArchiviereAudit(ctx, tdb.OwnerURL, "acme", time.Now().Add(time.Hour), &archiv, "test", true); err != nil || res.Archiviert != 2 {
		t.Fatalf("archiv: %+v %v", res, err)
	}
	l := mustJSON[AuditZeitstempelListe](t, 200, 200, mustDo(t, ts, "alice", "/api/v1/audit/zeitstempel"))
	var status []string
	for _, e := range l.Eintraege {
		status = append(status, e.Status+"/"+e.Kette)
	}
	if l.Aktiv || strings.Join(status, " ") != "bestaetigt/ungeprueft bestaetigt/ungeprueft archiviert/ungeprueft" {
		t.Errorf("nach Archivierung: aktiv=%v %v", l.Aktiv, status)
	}
}
