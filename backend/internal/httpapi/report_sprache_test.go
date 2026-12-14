package httpapi

import (
	"testing"

	"github.com/grc-tool/grc-tool/backend/internal/report"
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
