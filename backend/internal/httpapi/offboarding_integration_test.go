package httpapi

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jannikloehr/grisma/backend/internal/store"
)

func TestMandantenOffboarding(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	// acme: Verbund with contents, an own catalog with threats, archived audit.
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Weg"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"App"}`)
	app := mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+app+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"x"}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.1","behandlung":"offen"}`)
	if c, _, raw := uploadKatalog(t, ts, "alice", "k.csv", []byte("Kennung;Titel;Gefährdungen\nK-1;Eins;G 0.1\n"), false, map[string]string{"titel": "Eigen", "typ": "eigen"}); c != 200 {
		t.Fatalf("katalog: %s", raw)
	}
	var arch bytes.Buffer
	if _, err := store.ArchiviereAudit(ctx, tdb.OwnerURL, "acme", time.Now().Add(time.Hour), &arch, "test", true); err != nil {
		t.Fatal(err)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Nach Archiv"}`)
	// globex stays untouched.
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"Fremd"}`)

	var daten, audit bytes.Buffer
	probe, err := store.Offboarding(ctx, tdb.OwnerURL, "acme", "test", &daten, &audit, false)
	if err != nil || probe.Ausgefuehrt || !probe.KetteGeprueft || probe.AuditEreignis == 0 || !strings.Contains(daten.String(), `"tabelle": "zielobjekt"`) && !strings.Contains(daten.String(), `"tabelle" : "zielobjekt"`) {
		t.Fatalf("probelauf: %+v %v\n%.300s", probe, err, daten.String())
	}
	if c, _ := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid, ""); c != 200 {
		t.Fatalf("dry run deleted data: %d", c)
	}

	daten.Reset()
	audit.Reset()
	res, err := store.Offboarding(ctx, tdb.OwnerURL, "acme", "test", &daten, &audit, true)
	if err != nil || !res.Ausgefuehrt {
		t.Fatalf("offboarding: %+v %v", res, err)
	}
	t.Logf("zeilen: %v, audit: %d", res.Zeilen, res.AuditEreignis)
	for _, tab := range []string{"informationsverbund", "zielobjekt", "schutzbedarf", "risiko", "katalog", "anforderung", "change_event", "audit_checkpoint"} {
		if res.Zeilen[tab] == 0 {
			t.Errorf("nothing deleted in %s", tab)
		}
	}
	if len(res.DatenSHA256) != 64 || len(res.AuditSHA256) != 64 || !strings.Contains(audit.String(), "Mandanten-Offboarding") {
		t.Errorf("record: %+v", res)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende", "")
	if vs := mustJSON[[]Verbund](t, code, 200, body); len(vs) != 0 {
		t.Errorf("acme still has %d Verbünde", len(vs))
	}
	code, body = do(t, ts, "carol", "GET", "/api/v1/verbuende", "")
	if vs := mustJSON[[]Verbund](t, code, 200, body); len(vs) != 1 {
		t.Errorf("globex affected: %d Verbünde", len(vs))
	}
	if v, _ := do(t, ts, "carol", "GET", "/api/v1/audit/verify", ""); v != 200 {
		t.Errorf("globex chain: %d", v)
	}
	// The tenant can start over with a fresh chain.
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Neu"}`); c != 201 {
		t.Errorf("new start: %d", c)
	}
	if _, b := do(t, ts, "alice", "GET", "/api/v1/audit/verify", ""); !strings.Contains(string(b), `"valid":true`) {
		t.Errorf("fresh chain: %s", b)
	}
}
