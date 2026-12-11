package httpapi

import (
	"slices"
	"testing"
)

func TestSchutzbedarfVererbung(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"RECPLAST"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()

	mk := func(typ, name string) string {
		t.Helper()
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	rel := func(q, z, typ string) {
		t.Helper()
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`"}`)
		mustJSON[Beziehung](t, code, 201, body)
	}
	gp1, gp2 := mk("geschaeftsprozess", "Auftrag"), mk("geschaeftsprozess", "Personal")
	a1, a2 := mk("anwendung", "ERP"), mk("anwendung", "HR")
	srv, netz := mk("it_system", "Cluster"), mk("netz", "Server-LAN")
	person := mk("person", "IT-Leitung")
	rel(gp1, a1, "nutzt")
	rel(gp2, a2, "nutzt")
	rel(a1, srv, "laeuft_auf")
	rel(a2, srv, "laeuft_auf")
	rel(srv, netz, "angebunden_an")
	rel(person, srv, "verantwortlich_fuer") // must not influence inheritance

	put := func(token, id, body string) (int, []byte) {
		return do(t, ts, token, "PUT", "/api/v1/zielobjekte/"+id+"/schutzbedarf", body)
	}
	if c, b := put("alice", gp1, `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Kundendaten"}`); c != 200 {
		t.Fatalf("set gp1: %d %s", c, b)
	}
	if c, b := put("alice", gp2, `{"grundwert":"vertraulichkeit","methode":"manuell","wert":4,"begruendung":"Personaldaten"}`); c != 200 {
		t.Fatalf("set gp2: %d %s", c, b)
	}
	if c, b := put("alice", gp1, `{"grundwert":"verfuegbarkeit","methode":"manuell","wert":2}`); c != 200 {
		t.Fatalf("set gp1 A: %d %s", c, b)
	}

	load := func() map[string]SchutzbedarfObjekt {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/schutzbedarf", "")
		m := map[string]SchutzbedarfObjekt{}
		for _, o := range mustJSON[[]SchutzbedarfObjekt](t, code, 200, body) {
			m[o.ZielobjektID.String()] = o
		}
		return m
	}
	eff := func(o SchutzbedarfObjekt, gw string) int {
		if v := o.Werte[gw].Effektiv; v != nil {
			return *v
		}
		return 0
	}
	sb := load()
	if _, ok := sb[person]; ok {
		t.Error("persons must not appear in the Schutzbedarf list")
	}
	for id, want := range map[string]int{gp1: 3, gp2: 4, a1: 3, a2: 4, srv: 4, netz: 4} {
		if got := eff(sb[id], "vertraulichkeit"); got != want {
			t.Errorf("vertraulichkeit %s = %d, want %d", id[:8], got, want)
		}
	}
	if q := sb[srv].Werte["vertraulichkeit"].Quellen; len(q) != 1 || q[0].String() != a2 {
		t.Errorf("server must show HR application as source, got %v", q)
	}
	if got := eff(sb[srv], "verfuegbarkeit"); got != 2 {
		t.Errorf("verfuegbarkeit server = %d, want 2 (only gp1 assessed)", got)
	}
	if h := sb[gp2].Werte["integritaet"].Hinweise; !slices.Contains(h, "nicht_bewertet") {
		t.Errorf("unassessed integrity must be flagged: %v", h)
	}
	if sb[srv].Gesamt == nil || *sb[srv].Gesamt != 4 {
		t.Errorf("gesamt server: %v", sb[srv].Gesamt)
	}

	// Verteilungseffekt on the network (redundant): downgrade with justification.
	if c, _ := put("alice", netz, `{"grundwert":"vertraulichkeit","methode":"verteilung","wert":3}`); c != 422 {
		t.Errorf("verteilung without begruendung: %d", c)
	}
	if c, b := put("alice", netz, `{"grundwert":"vertraulichkeit","methode":"verteilung","wert":3,"begruendung":"nur verschlüsselte Übertragung"}`); c != 200 {
		t.Fatalf("verteilung: %d %s", c, b)
	}
	// Kumulationseffekt on the server for availability.
	if c, b := put("alice", srv, `{"grundwert":"verfuegbarkeit","methode":"kumulation","wert":3,"begruendung":"viele Anwendungen auf einem Cluster"}`); c != 200 {
		t.Fatalf("kumulation: %d %s", c, b)
	}
	sb = load()
	if got := eff(sb[netz], "vertraulichkeit"); got != 3 {
		t.Errorf("verteilung result = %d, want 3", got)
	}
	if got := eff(sb[netz], "verfuegbarkeit"); got != 3 {
		t.Errorf("network must inherit accumulated availability 3, got %d", got)
	}
	if v := sb[srv].Werte["verfuegbarkeit"]; v.Vererbt == nil || *v.Vererbt != 2 || len(v.Hinweise) != 0 {
		t.Errorf("kumulation details: %+v", v)
	}

	// Optimistic locking, roles, validation, tenant isolation.
	if c, _ := put("alice", srv, `{"grundwert":"verfuegbarkeit","methode":"maximum"}`); c != 409 {
		t.Errorf("version 0 on existing row: %d", c)
	}
	if c, _ := put("alice", srv, `{"grundwert":"verfuegbarkeit","methode":"maximum","version":1}`); c != 200 {
		t.Errorf("reset to maximum with version: %d", c)
	}
	if c, _ := put("bob", gp1, `{"grundwert":"integritaet","methode":"manuell","wert":2}`); c != 403 {
		t.Errorf("reader write: %d", c)
	}
	if c, _ := put("alice", person, `{"grundwert":"integritaet","methode":"manuell","wert":2}`); c != 422 {
		t.Errorf("person schutzbedarf: %d", c)
	}
	if c, _ := put("alice", gp1, `{"grundwert":"authentizitaet","methode":"manuell","wert":2}`); c != 422 {
		t.Errorf("unknown grundwert: %d", c)
	}
	if c, _ := put("alice", gp1, `{"grundwert":"integritaet","methode":"manuell","wert":7}`); c != 422 {
		t.Errorf("wert out of range: %d", c)
	}
	if c, _ := put("carol", gp1, `{"grundwert":"integritaet","methode":"manuell","wert":2}`); c != 404 {
		t.Errorf("cross-tenant write: %d", c)
	}
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/verbuende/"+vid+"/schutzbedarf", ""); c != 404 {
		t.Errorf("cross-tenant read: %d", c)
	}
	// Every decision is in the audit trail.
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=schutzbedarf", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) != 6 {
		t.Errorf("audit events for schutzbedarf: %d, want 6", len(ev))
	}
}
