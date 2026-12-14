package httpapi

import (
	"strings"
	"testing"
)

func TestBcm(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"BCM"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp1 := mk("geschaeftsprozess", "Auftragsannahme")
	gp2 := mk("geschaeftsprozess", "Lohnbuchhaltung")
	app := mk("anwendung", "ERP")
	srv := mk("it_system", "ERP-Server")
	rel := func(q, z, typ string) {
		do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`"}`)
	}
	rel(gp1, app, "nutzt")
	rel(gp2, app, "nutzt")
	rel(app, srv, "laeuft_auf")

	// GP1: damage "sehr hoch" after 1 day → MTA 24 h, zeitkritisch.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp1, `{"schaden":{"finanziell":[1,4,4,4,4,4],"reputation":[0,2,3]},"rto":12,"rpo":4,"notbetrieb":"Telefonische Annahme","version":0}`); c != 200 {
		t.Fatalf("bia: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp2, `{"schaden":{"finanziell":[0,1,2,3,4]},"rto":400,"version":0}`); c != 422 {
		t.Errorf("RTO above MTA: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp2, `{"schaden":{"finanziell":[3,1]},"version":0}`); c != 422 {
		t.Errorf("decreasing damage: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp2, `{"schaden":{},"mtaManuell":168,"rto":72,"version":0}`); c != 422 {
		t.Errorf("manual MTA without reason: %d", c)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp2, `{"schaden":{},"mtaManuell":168,"rto":72,"begruendung":"Lohnlauf monatlich","version":0}`); c != 200 {
		t.Fatalf("bia2: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+app, `{"schaden":{},"version":0}`); c != 422 {
		t.Errorf("bia on application: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bcm-ressourcen/"+srv, `{"waz":48,"rpoIst":24,"version":0}`); c != 200 {
		t.Fatalf("ressource")
	}

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/bcm", "")
	res := mustJSON[BcmResponse](t, code, 200, body)
	var p1 BiaDTO
	for _, p := range res.Prozesse {
		if p.ZielobjektID.String() == gp1 {
			p1 = p
		}
	}
	if p1.Mta == nil || *p1.Mta != 24 || !p1.Zeitkritisch {
		t.Errorf("gp1: %+v", p1)
	}
	var server, erp BcmRessource
	for _, r := range res.Ressourcen {
		switch r.ZielobjektID.String() {
		case srv:
			server = r
		case app:
			erp = r
		}
	}
	// Minimum principle: ERP and server need RTO 12 h (from GP1, stricter than GP2's 72 h).
	if erp.RtoBenoetigt == nil || *erp.RtoBenoetigt != 12 || server.RtoBenoetigt == nil || *server.RtoBenoetigt != 12 || len(erp.Quellen) != 1 {
		t.Fatalf("min propagation: erp=%+v server=%+v", erp, server)
	}
	if !server.Luecke || res.Statistik["luecken"] != 1 || res.Statistik["zeitkritisch"] != 1 {
		t.Errorf("gap: %+v %v", server, res.Statistik)
	}
	englischPruefen(t, ts, "bob", "/api/v1/verbuende/"+vid+"/reports/bia?format=docx")
	code, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/bia?format=csv", "")
	if code != 200 || !strings.Contains(string(csv), "Lücke") {
		t.Errorf("report: %d %.300s", code, csv)
	}
	if c, _ := do(t, ts, "carol", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp1, `{"schaden":{},"version":1}`); c != 422 && c != 404 {
		t.Errorf("cross-tenant: %d", c)
	}
}
