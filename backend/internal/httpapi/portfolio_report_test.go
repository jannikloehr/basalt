package httpapi

import (
	"testing"
	"time"
)

func TestPortfolioDokumentAlleMandanten(t *testing.T) {
	res := PortfolioResponse{Mandanten: []PortfolioMandant{
		{ID: "acme", Name: "ACME", Aktiv: true, Lesbar: true, Rollen: []string{"isb"}, Umsetzung: CheckStatistik{Gesamt: 10, Ja: 10}},
		{ID: "globex", Name: "Globex", Lesbar: true, Rollen: []string{"berater"}, Umsetzung: CheckStatistik{Gesamt: 10}},
		{ID: "initech", Name: "Initech"},
	}}
	doc := portfolioDokument(res, "Kai", time.Now())
	kunden := doc.Abschnitte[1].Tabellen[0]
	if len(kunden.Zeilen) != 3 {
		t.Fatalf("rows: %d", len(kunden.Zeilen))
	}
	if kunden.Zeilen[0][1].Text != "ISB" && kunden.Zeilen[0][1].Text == "isb" {
		t.Errorf("role key instead of name: %q", kunden.Zeilen[0][1].Text)
	}
	if kunden.Zeilen[2][2].Text != "keine Leserechte" {
		t.Errorf("unreadable tenant: %+v", kunden.Zeilen[2])
	}
	if w := doc.Abschnitte[0].Kennzahlen[0].Wert; w != "50 %" {
		t.Errorf("average grade: %s", w)
	}
}
