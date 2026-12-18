package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// A Verbund exported for verinice is read back by Grisma's VNA import with
// its objects, relations and implementation status.
func TestVnaExport(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk","vorgehensweise":"kern"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, app, srv, info := mk("geschaeftsprozess", "Vertrieb"), mk("anwendung", "Shop"), mk("it_system", "Server"), mk("information", "Kundendaten")
	for _, r := range [][3]string{{gp, app, "nutzt"}, {app, srv, "laeuft_auf"}, {app, info, "verarbeitet"}} {
		if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+r[0]+`","zielId":"`+r[1]+`","typ":"`+r[2]+`"}`); c != 201 {
			t.Fatalf("beziehung: %d %s", c, b)
		}
	}
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Kundendaten"}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung?ziel="+srv, "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	var aid string
	for _, z := range m.Ziele {
		if z.ZielobjektID != nil && z.ZielobjektID.String() == srv && len(z.Eintraege) > 0 {
			aid = z.Eintraege[0].AnforderungID.String()
		}
	}
	if aid == "" {
		t.Fatal("no modelled requirement on the server")
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung",
		`{"zielobjektId":"`+srv+`","anforderungId":"`+aid+`","status":"teilweise","beschreibung":"Härtung läuft","verantwortlich":"","termin":"2027-06-30","begruendung":"","geprueftAm":null,"version":0}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}

	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export?format=vna", "")
	if code != 200 || len(raw) < 100 || string(raw[:2]) != "PK" {
		t.Fatalf("export: %d %.200s", code, raw)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/export?format=vna", ""); c != 200 {
		t.Errorf("reader export: %d", c)
	}
	c, res, s := upload(t, ts, "alice", raw, true)
	if c != 200 || len(res.Verbuende) != 1 {
		t.Fatalf("reimport: %d %s", c, s)
	}
	iv := res.Verbuende[0]
	if iv.Name != "Werk" || iv.Objekte["geschaeftsprozess"] != 1 || iv.Objekte["anwendung"] != 1 || iv.Objekte["it_system"] != 1 || iv.Beziehungen != 2 {
		t.Errorf("reimport: %s", s)
	}
	if iv.Objekte["information"] != 0 {
		t.Errorf("information exported: %s", s)
	}
	if iv.Status["teilweise"] != 1 || iv.Anforderungen == 0 || iv.Bausteine == 0 || iv.Schutzbedarfe == 0 {
		t.Errorf("modelling/implementation: %s", s)
	}
}
