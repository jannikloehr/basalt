// Package report renders format-neutral report documents as PDF (via
// Gotenberg/Chromium), DOCX (own minimal OOXML writer), XLSX (excelize) and
// CSV. Builders in the HTTP layer turn computed Verbund data into a Dokument.
package report

import (
	"fmt"
	"strings"
	"time"
)

// Ton is a semantic cell/bar color.
type Ton string

const (
	TonKein   Ton = ""
	TonGruen  Ton = "gruen"
	TonGelb   Ton = "gelb"
	TonOrange Ton = "orange"
	TonRot    Ton = "rot"
	TonBlau   Ton = "blau"
	TonGrau   Ton = "grau"
)

// Hex returns light (background) and strong (text/bar) colors; the strong
// colour reaches at least 4.5:1 on the light one and on white (WCAG AA).
func (t Ton) Hex() (hell, kraeftig string) {
	switch t {
	case TonGruen:
		return "EEF7F0", "1E7B34"
	case TonGelb:
		return "FFF9E8", "7A5C00"
	case TonOrange:
		return "FFF4EA", "B03F00"
	case TonRot:
		return "FDF0F0", "B42525"
	case TonBlau:
		return "EEF3FA", "1864AB"
	case TonGrau:
		return "F3F4F5", "55616C"
	}
	return "", ""
}

type Zelle struct {
	Text string
	Ton  Ton
	Fett bool
}

type Tabelle struct {
	Titel   string
	Spalten []string
	// Breiten in relative units (sum is normalized); empty = equal widths.
	Breiten []int
	Zeilen  [][]Zelle
	// BlattName for XLSX (max. 31 characters); defaults to Titel.
	BlattName string
	// NurDaten: only in data exports (XLSX, CSV), not in PDF/Word, e.g.
	// the figures behind a chart that the document already shows.
	NurDaten bool
}

type Kennzahl struct {
	Titel   string
	Wert    string
	Hinweis string
	Ton     Ton
}

type Balken struct {
	Titel   string
	Anteile []Anteil // stacked
	Text    string   // e.g. "58 %"
}

type Anteil struct {
	Wert float64 // 0..100
	Ton  Ton
}

type Abschnitt struct {
	Titel         string
	Absaetze      []string
	Kennzahlen    []Kennzahl
	Balken        []Balken
	Tabellen      []Tabelle
	Grafiken      []Grafik
	Seitenumbruch bool // start on a new page
}

// Branding is the tenant's corporate design.
type Branding struct {
	Organisation string
	Primaerfarbe string // #RRGGBB
	Fusszeile    string
	Einstufung   string // e.g. "Intern", "VS-NfD"
	Logo         []byte
	LogoMime     string // image/png or image/jpeg
}

type Dokument struct {
	Kennung     string // e.g. "A.1"
	Titel       string
	Verbund     string
	Erstellt    time.Time
	ErstelltVon string
	Branding    Branding
	Abschnitte  []Abschnitt
	// CSVTabelle selects the table exported as CSV (index into all tables).
	CSVTabelle int
	// Querformat renders PDF/DOCX in landscape (wide tables).
	Querformat bool
	// Sprache is "de" (default) or "en": frame texts, dates, document
	// language. Builders translate their own texts.
	Sprache string
}

// Tabellen returns all tables in document order.
func (d *Dokument) Tabellen() []Tabelle {
	var out []Tabelle
	for _, a := range d.Abschnitte {
		out = append(out, a.Tabellen...)
	}
	return out
}

// Dateiname suggests a download file name.
func (d *Dokument) Dateiname(ext string) string {
	name := d.Titel
	if d.Kennung != "" {
		name = d.Kennung + " " + name
	}
	return sanitize(fmt.Sprintf("%s - %s - %s.%s", name, d.Verbund, d.Erstellt.Format("2006-01-02"), ext))
}

func sanitize(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			out = append(out, '_')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

// farbe returns the primary colour as six hex digits. It is validated again
// here because it is written into CSS of the PDF renderer.
func (b Branding) farbe() string {
	if len(b.Primaerfarbe) == 7 && b.Primaerfarbe[0] == '#' {
		ok := true
		for _, c := range b.Primaerfarbe[1:] {
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				ok = false
			}
		}
		if ok {
			return b.Primaerfarbe[1:]
		}
	}
	return "1F4E5F"
}
