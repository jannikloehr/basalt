package httpapi

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store"
)

func TestAuditArchiv(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	for _, n := range []string{"A", "B", "C"} {
		do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"`+n+`"}`)
	}
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"Fremd"}`)
	verify := func(token string) string {
		_, b := do(t, ts, token, "GET", "/api/v1/audit/verify", "")
		return string(b)
	}

	// Dry run writes the archive but deletes nothing.
	var probe bytes.Buffer
	res, err := store.ArchiviereAudit(ctx, tdb.OwnerURL, "acme", time.Now().Add(time.Hour), &probe, "test", false)
	if err != nil || res.Ausgefuehrt || res.Archiviert != 2 || strings.Count(probe.String(), "\n") != 2 {
		t.Fatalf("probelauf: %+v %v", res, err)
	}
	if !strings.Contains(verify("alice"), `"events":3`) {
		t.Fatalf("dry run deleted: %s", verify("alice"))
	}

	var archiv bytes.Buffer
	res, err = store.ArchiviereAudit(ctx, tdb.OwnerURL, "acme", time.Now().Add(time.Hour), &archiv, "test", true)
	if err != nil || !res.Ausgefuehrt || res.Archiviert != 2 || res.Verbleibend != 1 || len(res.SHA256) != 64 {
		t.Fatalf("archiv: %+v %v", res, err)
	}
	if !strings.Contains(archiv.String(), `"entity_type":"informationsverbund"`) {
		t.Errorf("archive content: %.200s", archiv.String())
	}
	// The chain stays valid from the checkpoint on, also for new events.
	if v := verify("alice"); !strings.Contains(v, `"valid":true`) || !strings.Contains(v, `"events":1`) {
		t.Errorf("after archiving: %s", v)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"D"}`)
	if v := verify("alice"); !strings.Contains(v, `"valid":true`) || !strings.Contains(v, `"events":2`) {
		t.Errorf("after new event: %s", v)
	}
	// Other tenant untouched.
	if v := verify("carol"); !strings.Contains(v, `"events":1`) || !strings.Contains(v, `"valid":true`) {
		t.Errorf("other tenant: %s", v)
	}
	// The runtime role can never delete audit events.
	conn, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `SELECT set_config('app.tenant_id','acme',false), set_config('app.audit_archiv','on',false)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `DELETE FROM change_event`); err == nil {
		t.Error("runtime role deleted audit events")
	}
}
