package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// A restricted Verbund stays restricted after export and import: the copy
// is visible to the importing person only, grants are not carried.
func TestArchivEingeschraenkt(t *testing.T) {
	ts, _ := newDBServer(t)
	do(t, ts, "eve", "GET", "/api/v1/me", "") // eve known in the tenant
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertraulich"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"bearbeiten"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if !a.Verbund.ZugriffBeschraenkt || len(a.Hinweise) == 0 {
		t.Fatalf("restriction not in archive: %+v %v", a.Verbund, a.Hinweise)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.VerbundID == nil {
		t.Fatalf("import: %d %s", c, s)
	}
	neu := res.VerbundID.String()
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+neu, ""); c != 404 {
		t.Errorf("grant carried over or copy open to the tenant: eve gets %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+neu, "")
	if v := mustJSON[Verbund](t, code, 200, body); !v.ZugriffBeschraenkt {
		t.Errorf("imported copy not restricted")
	}
}

// BCM, SoA, TISAX and the network plan layout travel with the archive
// (version 2); version-1 archives stay importable; invalid content from a
// hand-made archive is refused like in the application.
func TestArchivModule(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, k, kraw := uploadKatalog(t, ts, "alice", "isa.xlsx", isaTestdatei(t), false, map[string]string{"typ": "tisax", "titel": "ISA Test"})
	if code != 200 {
		t.Fatalf("isa: %d %s", code, kraw)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Module"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var gspp string
	for _, x := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if x.Kuerzel == "GSPP" {
			gspp = x.ID.String()
		}
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+gspp+`","`+k.Katalog.ID.String()+`"]}`); c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, srv := mk("geschaeftsprozess", "Auftragsannahme"), mk("it_system", "Server")
	pruefe := func(c int, b []byte, was string) {
		t.Helper()
		if c != 200 {
			t.Fatalf("%s: %d %s", was, c, b)
		}
	}
	c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp, `{"schaden":{"finanziell":[1,4,4]},"rto":12,"rpo":4,"notbetrieb":"Telefon","version":0}`)
	pruefe(c, b, "bia")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bcm-ressourcen/"+srv, `{"waz":48,"rpoIst":24,"version":0}`)
	pruefe(c, b, "ressource")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/7.4", `{"anwendbar":false,"begruendung":"Cloud","version":0}`)
	pruefe(c, b, "soa")
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/tisax", "")
	aid := mustJSON[TisaxResponse](t, code, 200, body).Kontrollen[0].AnforderungID.String()
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/"+aid, `{"reifegrad":2,"bemerkung":"Entwurf","version":0}`)
	pruefe(c, b, "tisax")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/netzplan/layout", `{"positionen":{"`+srv+`":{"x":321,"y":45}},"version":0}`)
	pruefe(c, b, "netzplan")

	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if a.Version != 2 || len(a.Bia) != 1 || len(a.BcmRessourcen) != 1 || len(a.Soa) != 1 || len(a.Tisax) != 1 || len(a.Netzplan) != 1 {
		t.Fatalf("export: v%d bia=%d res=%d soa=%d tisax=%d netz=%d", a.Version, len(a.Bia), len(a.BcmRessourcen), len(a.Soa), len(a.Tisax), len(a.Netzplan))
	}
	c2, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c2 != 200 || res.Zaehler["bia"] != 1 || res.Zaehler["bcmRessourcen"] != 1 || res.Zaehler["soa"] != 1 || res.Zaehler["tisax"] != 1 || res.Zaehler["netzplan"] != 1 {
		t.Fatalf("import: %d %s", c2, s)
	}
	code, raw2 := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/export", "")
	a2 := mustJSON[Archiv](t, code, 200, raw2)
	name := func(a Archiv, id string) string {
		for _, o := range a.Objekte {
			if o.ID == id {
				return o.Name
			}
		}
		return "?"
	}
	if name(a2, a2.Bia[0].Zielobjekt) != "Auftragsannahme" || *a2.Bia[0].Rto != 12 || a2.Bia[0].Schaden["finanziell"][1] != 4 || a2.Bia[0].Notbetrieb != "Telefon" {
		t.Errorf("bia: %+v", a2.Bia[0])
	}
	if name(a2, a2.BcmRessourcen[0].Zielobjekt) != "Server" || *a2.BcmRessourcen[0].Waz != 48 {
		t.Errorf("ressource: %+v", a2.BcmRessourcen[0])
	}
	if a2.Soa[0].Control != "7.4" || a2.Soa[0].Anwendbar || a2.Soa[0].Begruendung != "Cloud" {
		t.Errorf("soa: %+v", a2.Soa[0])
	}
	if a2.Tisax[0].Anforderung != a.Tisax[0].Anforderung || *a2.Tisax[0].Reifegrad != 2 {
		t.Errorf("tisax: %+v", a2.Tisax[0])
	}
	for id, p := range a2.Netzplan {
		if name(a2, id) != "Server" || p.X != 321 {
			t.Errorf("netzplan: %s %+v", id, p)
		}
	}

	// Version 1 (older instance, stored Stände) is still accepted.
	v1 := bytes.Replace(raw, []byte(`"version": 2`), []byte(`"version": 1`), 1)
	if c, _, s := uploadArchiv(t, ts, "alice", v1, true); c != 200 {
		t.Errorf("version 1: %d %s", c, s)
	}
	if c, _, _ := uploadArchiv(t, ts, "alice", bytes.Replace(raw, []byte(`"version": 2`), []byte(`"version": 3`), 1), true); c != 422 {
		t.Errorf("future version accepted: %d", c)
	}
	// A hand-made BIA with RTO above the tolerable outage is refused.
	kaputt := bytes.Replace(raw, []byte(`"rto": 12`), []byte(`"rto": 9999`), 1)
	if c, _, s := uploadArchiv(t, ts, "alice", kaputt, true); c != 422 {
		t.Errorf("invalid BIA accepted: %d %s", c, s)
	}
}
