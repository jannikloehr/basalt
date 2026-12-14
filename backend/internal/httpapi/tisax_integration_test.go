package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// Synthetic ISA-like questionnaire (structure only, no licensed content).
func isaTestdatei(t *testing.T) []byte {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Informationssicherheit")
	rows := [][]any{
		{"", "", "Titel"},
		{"Row_Format", "Is_Title?", "Kontrollnummer", "Reifegrad", "Beschreibung", "Referenz", "Feststellungen", "Kontrollfrage", "Ziel", "Anforderungen \n(muss)", "Anforderungen \n(sollte)", "Zusatzanforderungen\nbei hohem Schutzbedarf", "Zusatzanforderungen\nbei sehr hohem Schutzbedarf", "Zusätzlich", "Verweisung auf andere Normen"},
		{"header", "1", "1", "", "", "", "", "Kapitel Eins"},
		{"header", "2", "1.1", "", "", "", "", "Unterkapitel"},
		{"x", "", "1.1.1", "", "", "", "", "Testfrage eins?", "Ziel", "+ Muss-Text", "+ Sollte-Text", "Keine", "+ Sehr hoch", "", "ISO 27001:2022: A.5.1\n------\nAnderes: X"},
		{"x", "", "1.1.2", "", "", "", "", "Testfrage zwei?", "Ziel", "+ Muss", "", "", "", "", ""},
	}
	for i, r := range rows {
		c, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow("Informationssicherheit", c, &r)
	}
	var b bytes.Buffer
	_ = f.Write(&b)
	return b.Bytes()
}

func TestTisax(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, k, raw := uploadKatalog(t, ts, "alice", "isa.xlsx", isaTestdatei(t), false, map[string]string{"typ": "tisax", "titel": "ISA Test"})
	if code != 200 || k.Anforderungen != 4 || k.Zuordnungen != 1 || k.Modellierung != "zielobjekte" {
		t.Fatalf("import: %d %s", code, raw)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"TISAX"}`)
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
	load := func() TisaxResponse {
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/tisax", "")
		return mustJSON[TisaxResponse](t, code, 200, body)
	}
	res := load()
	if len(res.Kontrollen) != 2 || res.Kontrollen[0].Kennung != "1.1.1" || len(res.Kontrollen[0].ISO) != 1 || res.Kontrollen[0].ISO[0] != "5.1" {
		t.Fatalf("kontrollen: %+v", res.Kontrollen)
	}
	if res.Kontrollen[0].Grundlage == 0 {
		t.Errorf("no Grundschutz basis for A.5.1: %+v", res.Kontrollen[0])
	}
	aid := res.Kontrollen[0].AnforderungID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/"+aid, `{"reifegrad":2,"bemerkung":"Richtlinie im Entwurf","version":0}`); c != 200 {
		t.Fatalf("put: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/"+aid, `{"reifegrad":7,"version":1}`); c != 422 {
		t.Errorf("invalid maturity: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/"+aid, `{"reifegrad":3,"version":0}`); c != 409 {
		t.Errorf("version conflict: %d", c)
	}
	if res = load(); res.Statistik["abweichung"] != 1 || res.Statistik["offen"] != 1 {
		t.Errorf("statistik: %v", res.Statistik)
	}
	englischPruefen(t, ts, "bob", "/api/v1/verbuende/"+vid+"/reports/tisax?format=docx")
	code, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/tisax?format=csv", "")
	if code != 200 || !strings.Contains(string(csv), "Richtlinie im Entwurf") {
		t.Errorf("report: %d %.300s", code, csv)
	}
}
