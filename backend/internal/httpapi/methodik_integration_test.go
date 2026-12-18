package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

func TestMethodikCheck(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Methodik"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	load := func() MethodikResponse {
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/methodik", "")
		return mustJSON[MethodikResponse](t, code, 200, body)
	}
	find := func(m MethodikResponse, schritt, key string) Pruefung {
		for _, s := range m.Schritte {
			if s.Key == schritt {
				for _, p := range s.Pruefungen {
					if p.Key == key {
						return p
					}
				}
			}
		}
		t.Fatalf("%s/%s missing", schritt, key)
		return Pruefung{}
	}
	m := load()
	if m.Ampel != AmpelRot || find(m, "struktur", "zielobjekte").Ampel != AmpelRot {
		t.Errorf("empty verbund: %+v", m.Ampel)
	}
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Vertrieb")
	app := mk("anwendung", "CRM")
	m = load()
	if p := find(m, "struktur", "ohne_beziehung"); p.Anzahl != 2 || p.Ampel != AmpelGelb {
		t.Errorf("ohne_beziehung: %+v", p)
	}
	if p := find(m, "schutzbedarf", "prozesse_bewertet"); p.Anzahl != 3 || p.Ampel != AmpelRot {
		t.Errorf("prozesse_bewertet: %+v", p)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":""}`)
	m = load()
	if find(m, "struktur", "ohne_beziehung").Anzahl != 0 || find(m, "struktur", "anwendung_ohne_system").Anzahl != 1 {
		t.Errorf("struktur after relation: %+v", m.Schritte[0])
	}
	if p := find(m, "schutzbedarf", "begruendung"); p.Anzahl != 1 {
		t.Errorf("begruendung: %+v", p)
	}
	// High protection → risk analysis required but not done.
	if p := find(m, "risikoanalyse", "durchgefuehrt"); p.Anzahl < 1 || p.Ampel != AmpelRot || !strings.Contains(p.Fundstellen[0].Text, "hoch") {
		t.Errorf("risikoanalyse: %+v", p)
	}
	if p := find(m, "check", "muss_offen"); p.Anzahl == 0 {
		t.Errorf("muss_offen: %+v", p)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/methodik?format=csv", "")
	if code != 200 || !strings.Contains(string(body), "Risikoanalyse") {
		t.Errorf("report: %d %.200s", code, body)
	}
}
