package report

import "time"

// Rahmen holds the fixed texts of the document frame (title block, header,
// footer, overview sheet) in the document language.
type Rahmen struct {
	HTMLLang     string // lang attribute
	WordLang     string // w:lang
	Verbund      string
	Organisation string
	Erstellt     string // XLSX overview row
	ErstelltAm   string
	Durch        string // "von" / "by"
	Einstufung   string
	Seite        string
	SeiteVon     string
	Uebersicht   string // XLSX overview sheet name
	Stand        string // title block: date and author
}

var rahmen = map[string]Rahmen{
	"de": {HTMLLang: "de-DE", WordLang: "de-DE", Verbund: "Informationsverbund", Organisation: "Organisation",
		Erstellt: "Erstellt", ErstelltAm: "Erstellt am", Durch: "von", Einstufung: "Einstufung",
		Seite: "Seite", SeiteVon: "von", Uebersicht: "Übersicht", Stand: "Stand"},
	"en": {HTMLLang: "en-GB", WordLang: "en-GB", Verbund: "Information domain", Organisation: "Organisation",
		Erstellt: "Created", ErstelltAm: "Created on", Durch: "by", Einstufung: "Classification",
		Seite: "Page", SeiteVon: "of", Uebersicht: "Overview", Stand: "As of"},
}

// EN reports whether the document is rendered in English.
func (d *Dokument) EN() bool { return d.Sprache == "en" }

// R returns the frame texts in the document language (German by default).
func (d *Dokument) R() Rahmen {
	if d.EN() {
		return rahmen["en"]
	}
	return rahmen["de"]
}

// Zeitpunkt formats a timestamp in the document language.
func (d *Dokument) Zeitpunkt(t time.Time) string {
	if d.EN() {
		return t.Format("2 Jan 2006 15:04")
	}
	return t.Format("02.01.2006 15:04")
}

// Datum formats a date in the document language.
func (d *Dokument) Datum(t time.Time) string {
	if d.EN() {
		return t.Format("2 Jan 2006")
	}
	return t.Format("02.01.2006")
}
