package httpapi

import (
	"strings"
	"testing"
)

func ip(v int) *int { return &v }

func TestVergleicheArchive(t *testing.T) {
	alt := &Archiv{
		Objekte: []ArchivObjekt{{ID: "a", Kuerzel: "A1", Name: "ERP"}, {ID: "b", Kuerzel: "S1", Name: "Server"}},
		Schutzbedarf: []ArchivSchutzbedarf{
			{Zielobjekt: "a", Grundwert: "vertraulichkeit", Wert: ip(2)},
			{Zielobjekt: "b", Grundwert: "verfuegbarkeit", Wert: ip(3)},
		},
		Umsetzung: []ArchivUmsetzung{
			{Zielobjekt: "a", Anforderung: AnfRef{Katalog: "GSPP", Kennung: "X.1"}, Status: "nein"},
			{Zielobjekt: "a", Anforderung: AnfRef{Katalog: "GSPP", Kennung: "X.2"}, Status: "ja"},
			{Zielobjekt: "b", Anforderung: AnfRef{Katalog: "GSPP", Kennung: "X.9"}, Status: "ja"},
			{Anforderung: AnfRef{Katalog: "GSPP", Kennung: "V.1"}, Status: "teilweise"},
		},
		Risiken: []ArchivRisiko{{Zielobjekt: "a", Gefaehrdung: "G 0.14", Titel: "Ausspähen", Behandlung: "reduktion", Haeufigkeit: ip(2), Auswirkung: ip(3)}},
	}
	neu := &Archiv{
		// b removed, c added, a renamed
		Objekte: []ArchivObjekt{{ID: "a", Kuerzel: "A1", Name: "ERP-System"}, {ID: "c", Kuerzel: "N1", Name: "Netz"}},
		Schutzbedarf: []ArchivSchutzbedarf{
			{Zielobjekt: "a", Grundwert: "vertraulichkeit", Wert: ip(3)},
		},
		Umsetzung: []ArchivUmsetzung{
			{Zielobjekt: "a", Anforderung: AnfRef{Katalog: "GSPP", Kennung: "X.1"}, Status: "ja"},
			// X.2 gone: back to "offen"
			{Anforderung: AnfRef{Katalog: "GSPP", Kennung: "V.1"}, Status: "teilweise"}, // unchanged
			{Zielobjekt: "c", Anforderung: AnfRef{Katalog: "GSPP", Kennung: "N.1"}, Status: "nein"},
		},
		Risiken: []ArchivRisiko{
			{Zielobjekt: "a", Gefaehrdung: "G 0.14", Titel: "Ausspähen", Behandlung: "uebernahme", Haeufigkeit: ip(2), Auswirkung: ip(3), HaeufigkeitRest: ip(1), AuswirkungRest: ip(2)},
			{Zielobjekt: "c", Gefaehrdung: "G 0.9", Titel: "Ausfall"},
		},
	}
	v := vergleicheArchive(alt, neu)
	if strings.Join(v.ObjekteNeu, ",") != "N1 Netz" || strings.Join(v.ObjekteEntfernt, ",") != "S1 Server" {
		t.Errorf("Objekte: %+v / %+v", v.ObjekteNeu, v.ObjekteEntfernt)
	}
	if len(v.ObjekteGeaendert) != 1 || v.ObjekteGeaendert[0].Vorher != "A1 ERP" || v.ObjekteGeaendert[0].Nachher != "A1 ERP-System" {
		t.Errorf("umbenannt: %+v", v.ObjekteGeaendert)
	}
	// Only the remaining object's change; the removed server is listed above.
	if len(v.Schutzbedarf) != 1 || v.Schutzbedarf[0] != (Aenderung{"A1 ERP-System", "Vertraulichkeit", "normal", "hoch"}) {
		t.Errorf("Schutzbedarf: %+v", v.Schutzbedarf)
	}
	um := map[string]Aenderung{}
	for _, a := range v.Umsetzung {
		um[strings.TrimPrefix(a.Was, "GSPP ")] = a
	}
	if len(v.Umsetzung) != 3 || um["X.1"].Vorher != "nicht umgesetzt" || um["X.1"].Nachher != "umgesetzt" ||
		um["X.2"].Nachher != "offen" || um["N.1"].Vorher != "offen" || um["N.1"].Nachher != "nicht umgesetzt" {
		t.Errorf("Umsetzung: %+v", v.Umsetzung)
	}
	if strings.Join(v.RisikenNeu, ",") != "N1 Netz: Ausfall" || len(v.RisikenEntfernt) != 0 {
		t.Errorf("Risiken neu/entfernt: %+v %+v", v.RisikenNeu, v.RisikenEntfernt)
	}
	if len(v.RisikenGeaendert) != 2 { // treatment and residual risk
		t.Errorf("Risiken geändert: %+v", v.RisikenGeaendert)
	}
	if v.Anzahl["umsetzung"] != 3 {
		t.Errorf("Anzahl: %+v", v.Anzahl)
	}
	// Identical archives: nothing.
	if w := vergleicheArchive(neu, neu); len(w.Umsetzung)+len(w.ObjekteNeu)+len(w.RisikenGeaendert)+len(w.Schutzbedarf) != 0 {
		t.Errorf("gleich: %+v", w)
	}
}
