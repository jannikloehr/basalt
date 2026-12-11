package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestStrukturanalyse(t *testing.T) {
	ts, tdb := newDBServer(t)

	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"RECPLAST"}`)
	v := mustJSON[Verbund](t, code, 201, body)
	vid := v.ID.String()
	mk := func(typ, name string) Zielobjekt {
		t.Helper()
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte",
			`{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body)
	}
	gp := mk("geschaeftsprozess", "Auftragsabwicklung")
	a1 := mk("anwendung", "ERP")
	a2 := mk("anwendung", "Webshop")
	srv := mk("it_system", "ERP-Server")
	netz := mk("netz", "Server-LAN")
	if a1.Kuerzel != "A-001" || a2.Kuerzel != "A-002" || srv.Kuerzel != "S-001" || gp.Kuerzel != "GP-001" {
		t.Errorf("auto kuerzel: %s %s %s %s", a1.Kuerzel, a2.Kuerzel, srv.Kuerzel, gp.Kuerzel)
	}

	rel := func(token, q, z, typ string) (int, []byte) {
		return do(t, ts, token, "POST", "/api/v1/verbuende/"+vid+"/beziehungen",
			`{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`"}`)
	}
	for _, c := range []struct {
		q, z, typ string
		want      int
	}{
		{gp.ID.String(), a1.ID.String(), "nutzt", 201},
		{a1.ID.String(), srv.ID.String(), "laeuft_auf", 201},
		{srv.ID.String(), netz.ID.String(), "angebunden_an", 201},
		{a1.ID.String(), a2.ID.String(), "abhaengig_von", 201},
		{a2.ID.String(), a1.ID.String(), "abhaengig_von", 422}, // cycle
		{srv.ID.String(), a1.ID.String(), "laeuft_auf", 422},   // wrong direction for type
		{a1.ID.String(), srv.ID.String(), "laeuft_auf", 409},   // duplicate
		{a1.ID.String(), a1.ID.String(), "abhaengig_von", 422}, // self
		{a1.ID.String(), srv.ID.String(), "gibtsnicht", 422},
	} {
		if code, body := rel("alice", c.q, c.z, c.typ); code != c.want {
			t.Errorf("%s %s→%s: got %d want %d (%s)", c.typ, c.q[:8], c.z[:8], code, c.want, body)
		}
	}
	// Readers cannot create relations.
	if code, _ := rel("bob", gp.ID.String(), a2.ID.String(), "nutzt"); code != 403 {
		t.Errorf("reader relation: %d", code)
	}
	// Other tenant cannot touch acme objects or the acme Verbund.
	if code, _ := rel("carol", gp.ID.String(), a2.ID.String(), "nutzt"); code != 404 {
		t.Errorf("cross-tenant relation: %d", code)
	}
	if code, _ := do(t, ts, "carol", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"x"}`); code != 404 {
		t.Errorf("cross-tenant create: %d", code)
	}

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/beziehungen", "")
	if edges := mustJSON[[]Beziehung](t, code, 200, body); len(edges) != 4 {
		t.Fatalf("want 4 relations, got %d", len(edges))
	}

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/inhalt", "")
	if code != 200 || !strings.Contains(string(body), `"zielobjekte":`) {
		t.Errorf("inhalt: %d %s", code, body)
	}

	// Delete the server: its two relations cascade. Undo restores all three rows.
	if code, _ := do(t, ts, "alice", "DELETE", "/api/v1/zielobjekte/"+srv.ID.String(), ""); code != 204 {
		t.Fatalf("delete server: %d", code)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/beziehungen", "")
	if edges := mustJSON[[]Beziehung](t, code, 200, body); len(edges) != 2 {
		t.Fatalf("after delete: want 2 relations, got %d", len(edges))
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/zielobjekte/"+srv.ID.String()+"/history", "")
	hist := mustJSON[[]ChangeEvent](t, code, 200, body)
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/zielobjekte/"+srv.ID.String()+"/restore",
		strings.NewReader(`{"eventId":`+strconv.FormatInt(hist[1].ID, 10)+`,"reason":"versehentlich gelöscht"}`))
	req.Header.Set("Authorization", "Bearer alice")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("X-Restored-Relations") != "2" {
		t.Errorf("undelete: status %d, restored relations %q", res.StatusCode, res.Header.Get("X-Restored-Relations"))
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/beziehungen", "")
	if edges := mustJSON[[]Beziehung](t, code, 200, body); len(edges) != 4 {
		t.Errorf("after undelete: want 4 relations, got %d", len(edges))
	}

	// Delete and restore a single relation.
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/beziehungen", "")
	edge := mustJSON[[]Beziehung](t, code, 200, body)[0]
	if code, _ := do(t, ts, "alice", "DELETE", "/api/v1/beziehungen/"+edge.ID.String(), ""); code != 204 {
		t.Fatalf("delete relation: %d", code)
	}
	if code, body := do(t, ts, "alice", "POST", "/api/v1/beziehungen/"+edge.ID.String()+"/restore", `{}`); code != 200 {
		t.Errorf("restore relation: %d %s", code, body)
	}

	// Overview counts.
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/uebersicht", "")
	var ov struct {
		Typen []struct {
			Typ     string `json:"typ"`
			Objekte int    `json:"objekte"`
		} `json:"typen"`
		Beziehungen int `json:"beziehungen"`
	}
	if code != 200 || json.Unmarshal(body, &ov) != nil || ov.Beziehungen != 4 || len(ov.Typen) != 4 {
		t.Errorf("uebersicht: %d %s", code, body)
	}

	// Database level: even with a forged tenant context, a relation from
	// another tenant cannot reference acme objects (composite foreign keys).
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `BEGIN;
		SELECT set_config('app.tenant_id','globex',true), set_config('app.actor_sub','x',true);
		INSERT INTO informationsverbund (tenant_id, name, created_by) VALUES ('globex','G','x');
		INSERT INTO beziehung (tenant_id, verbund_id, quelle_id, ziel_id, typ, created_by)
		SELECT 'globex', (SELECT id FROM informationsverbund LIMIT 1), '`+a1.ID.String()+`', '`+a2.ID.String()+`', 'abhaengig_von', 'x';
		COMMIT;`)
	if err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Errorf("cross-tenant reference not blocked by DB: %v", err)
	}
	_, _ = conn.Exec(ctx, "ROLLBACK")
}

func TestVerbundMitInhaltLoeschen(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Weg"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"x"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, app := mk("geschaeftsprozess"), mk("anwendung")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"x"}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.1","behandlung":"offen"}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp, `{"schaden":{},"rto":4,"version":0}`)
	if c, _ := do(t, ts, "carol", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("cross-tenant delete: %d", c)
	}
	if c, _ := do(t, ts, "bob", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 403 {
		t.Errorf("reader delete: %d", c)
	}
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 204 {
		t.Fatalf("delete with contents: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("still there: %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=zielobjekt", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) < 4 {
		t.Errorf("deletions not audited: %d events", len(ev))
	}
	if v := func() string { _, b := do(t, ts, "alice", "GET", "/api/v1/audit/verify", ""); return string(b) }(); !strings.Contains(v, `"valid":true`) {
		t.Errorf("chain: %s", v)
	}
}
