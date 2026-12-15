package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/report"
)

func TestReportUebersetzung(t *testing.T) {
	w := neuesWoerterbuch(map[string]string{
		"hoch":                           "high",
		"Schutzbedarf {}":                "Protection requirements {}",
		"V: {}":                          "C: {}",
		"vererbt von {}":                 "inherited from {}",
		"{} von {}":                      "{} of {}",
		"1 Maßnahme ist überfällig.":     "1 measure is overdue.",
		"Der Verbund „{}“ hat {} Ziele.": "The domain “{}” has {} targets.",
	})
	for in, want := range map[string]string{
		"hoch":                 "high",
		"Schutzbedarf hoch":    "Protection requirements high", // variable part translated too
		"V: vererbt von S-001": "C: inherited from S-001",      // nested pattern
		"3 von 7":              "3 of 7",
		"Der Verbund „Werk“ hat 4 Ziele. 1 Maßnahme ist überfällig.": "The domain “Werk” has 4 targets. 1 measure is overdue.",
		"Kundendaten":                "Kundendaten", // data stays
		"SYS.1.1 Allgemeiner Server": "SYS.1.1 Allgemeiner Server",
	} {
		if got, _ := w.text(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	if _, ok := w.text("Kundendaten"); ok {
		t.Error("data reported as translated")
	}

	doc := &report.Dokument{Titel: "Check", Abschnitte: []report.Abschnitt{{Titel: "Unbekannt",
		Tabellen: []report.Tabelle{{Spalten: []string{"hoch"}, Zeilen: [][]report.Zelle{{{Text: "hoch\nKundendaten"}}}}}}}}
	var struktur, daten []string
	uebersetzeDokument(doc, "en", func(s string, st bool) {
		if st {
			struktur = append(struktur, s)
		} else {
			daten = append(daten, s)
		}
	})
	if doc.Sprache != "en" || doc.Abschnitte[0].Tabellen[0].Spalten[0] != "high" ||
		doc.Abschnitte[0].Tabellen[0].Zeilen[0][0].Text != "high\nKundendaten" {
		t.Errorf("doc: %+v", doc)
	}
	if len(struktur) != 1 || len(daten) != 1 { // the real dictionary: only "Unbekannt" and "Kundendaten" are missing
		t.Errorf("fehlt: struktur %v daten %v", struktur, daten)
	}
	de := &report.Dokument{Titel: "Check"}
	uebersetzeDokument(de, "de", nil)
	if de.Sprache != "de" || de.Titel != "Check" {
		t.Errorf("de changed: %+v", de)
	}
}

func TestReportENVollstaendig(t *testing.T) {
	// Every pattern in the dictionary has as many placeholders in English.
	w := reportEN()
	for _, ms := range w.muster {
		for _, m := range ms {
			if m.re.NumSubexp() != len(m.ziel)-1 {
				t.Errorf("placeholders differ: %s", m.re)
			}
		}
	}
}

// Catalog content stays as it is: no pattern may rewrite a text of the
// bundled catalogs (e.g. "{n} von {n}" must not hit "Einsatz von Druckern").
func TestReportENLaesstKatalogtexte(t *testing.T) {
	w := reportEN()
	var texte []string
	var sammeln func(any)
	sammeln = func(v any) {
		switch x := v.(type) {
		case string:
			texte = append(texte, strings.Split(x, "\n")...)
		case []any:
			for _, e := range x {
				sammeln(e)
			}
		case map[string]any:
			for _, e := range x {
				sammeln(e)
			}
		}
	}
	dateien, _ := filepath.Glob("../../catalogs/*/*.json")
	if len(dateien) == 0 {
		t.Fatal("no catalogs found")
	}
	for _, f := range dateien {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if json.Unmarshal(raw, &v) == nil {
			sammeln(v)
		}
	}
	geaendert := 0
	for _, s := range texte {
		if _, fest := w.fest[s]; fest {
			continue // a whole label like "Integrität" may be translated
		}
		if out, _ := w.text(s); out != s {
			if geaendert++; geaendert <= 20 {
				t.Errorf("catalog text changed: %q → %q", s, out)
			}
		}
	}
	if geaendert > 20 {
		t.Errorf("… %d catalog texts changed in total", geaendert)
	}
	if out, _ := w.text("Regelung des Einsatzes von Druckern"); out != "Regelung des Einsatzes von Druckern" {
		t.Errorf("von: %q", out)
	}
	// The management summary joins several sentences into one paragraph.
	fazit := "Der Informationsverbund „Werk“ umfasst 1 Zielobjekte mit 774 zugeordneten Anforderungen. Der Umsetzungsgrad liegt bei 0 %. 774 Anforderungen sind noch nicht bewertet."
	if out, ok := w.text(fazit); !ok || strings.Contains(out, "Anforderungen") {
		t.Errorf("fazit: %q", out)
	}
	if out, _ := w.text("3 von 7"); out != "3 of 7" {
		t.Errorf("count: %q", out)
	}
}

// Elementary threats appear in English reports with the BSI's English titles.
func TestReportENGefaehrdungen(t *testing.T) {
	for in, want := range map[string]string{
		"G 0.1 Feuer":                       "G 0.1 Fire",
		"G 0.43 Einspielen von Nachrichten": "G 0.43 Replaying Messages",
		"Wasser":                            "Wasser", // a name stays
	} {
		if got, _ := reportEN().text(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
