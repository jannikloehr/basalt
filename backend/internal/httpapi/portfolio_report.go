package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/report"
)

// getPortfolioReport renders the portfolio as a management report across
// all customers of the person (PDF, DOCX, XLSX, CSV). It contains only
// what the portfolio page shows, read with the person's rights in each
// tenant; it is classified "Vertraulich" because it names several
// customers side by side.
func (s *Server) getPortfolioReport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	ctype, ok := reportFormate[format]
	if !ok {
		writeProblem(w, http.StatusNotFound, "unknown format")
		return
	}
	res := s.portfolio(r)
	doc := portfolioDokument(res, scope(r).ActorName, time.Now())
	if reportSprache(r) == "en" {
		// Fixed texts outside the translated body; a classification the
		// person entered stays as entered.
		doc.Verbund, doc.Branding.Einstufung = "all tenants", "Confidential"
	}
	if e := strings.TrimSpace(r.URL.Query().Get("einstufung")); e != "" && len([]rune(e)) <= 60 {
		doc.Branding.Einstufung = e
	}
	s.sendeDokument(w, r, doc, format, ctype, "report", "portfolio", uuid.Nil)
}

func portfolioDokument(res PortfolioResponse, von string, jetzt time.Time) *report.Dokument {
	doc := &report.Dokument{
		Kennung: "P", Titel: "Mandanten-Portfolio", Verbund: "alle Mandanten", Erstellt: jetzt, ErstelltVon: von,
		Branding:   report.Branding{Primaerfarbe: "#3044AF", Einstufung: "Vertraulich"},
		Querformat: true,
	}
	gradSumme, mitGrad := 0, 0
	lesbar, risiken, ueberfaellig, freigaben, fehler := 0, 0, 0, 0, 0
	kunden := report.Tabelle{Titel: "Kunden", BlattName: "Kunden",
		Spalten: []string{"Mandant", "Rollen", "Verbünde", "Umsetzungsgrad", "nicht umgesetzt", "Risiken über Grenze", "überfällige Maßnahmen", "offene Freigaben", "nächstes Audit", "Access Review"},
		Breiten: []int{6, 4, 2, 3, 2, 3, 3, 2, 5, 3}}
	var balken []report.Balken
	for _, m := range res.Mandanten {
		rollen := make([]string, 0, len(m.Rollen))
		for _, rl := range m.Rollen {
			rollen = append(rollen, cmpOr(rollenName[rl], rl))
		}
		zeile := []report.Zelle{{Text: cmpOr(m.Name, m.ID), Fett: true}, {Text: strings.Join(rollen, ", ")}}
		switch {
		case !m.Lesbar:
			zeile = append(zeile, report.Zelle{Text: "keine Leserechte", Ton: report.TonGrau})
			for len(zeile) < len(kunden.Spalten) {
				zeile = append(zeile, report.Zelle{})
			}
		case m.Fehler:
			fehler++
			zeile = append(zeile, report.Zelle{Text: "Kennzahlen nicht verfügbar", Ton: report.TonGelb})
			for len(zeile) < len(kunden.Spalten) {
				zeile = append(zeile, report.Zelle{})
			}
		default:
			lesbar++
			u := m.Umsetzung
			if u.Gesamt > 0 {
				gradSumme += grad(u)
				mitGrad++
			}
			risiken += m.RisikenOffen
			ueberfaellig += m.Ueberfaellig
			freigaben += m.Freigaben
			g := grad(u)
			audit := "–"
			if t := m.NaechstesAudit; t != nil {
				audit = strings.TrimSpace(datumDE(t.Datum) + " " + t.Titel)
			}
			review := "–"
			if t := m.AccessReview; t != nil {
				review = datumDE(t.Datum)
			}
			reviewTon := report.Ton("")
			if m.AccessReview != nil && m.AccessReview.Ueberfaellig {
				reviewTon = report.TonRot
			}
			zeile = append(zeile,
				report.Zelle{Text: fmt.Sprint(m.Verbuende)},
				report.Zelle{Text: fmt.Sprintf("%d %%", g), Ton: gradTon(g)},
				report.Zelle{Text: fmt.Sprint(u.Nein), Ton: tonWenn(u.Nein > 0, report.TonRot)},
				report.Zelle{Text: fmt.Sprint(m.RisikenOffen), Ton: tonWenn(m.RisikenOffen > 0, report.TonRot)},
				report.Zelle{Text: fmt.Sprint(m.Ueberfaellig), Ton: tonWenn(m.Ueberfaellig > 0, report.TonGelb)},
				report.Zelle{Text: fmt.Sprint(m.Freigaben)},
				report.Zelle{Text: audit},
				report.Zelle{Text: review, Ton: reviewTon},
			)
			if u.Gesamt > 0 {
				balken = append(balken, statusBalken(m.Name, u))
			}
		}
		kunden.Zeilen = append(kunden.Zeilen, zeile)
	}
	termine := report.Tabelle{Titel: "Termine und Fristen", BlattName: "Termine",
		Spalten: []string{"Datum", "Mandant", "Art", "Verbund", "Titel", "Detail", "Status"},
		Breiten: []int{2, 4, 2, 4, 6, 6, 2}}
	art := map[string]string{"audit": "Audit", "massnahme": "Maßnahme", "access_review": "Access Review"}
	for _, t := range res.Termine {
		st := report.Zelle{Text: t.Status}
		if t.Ueberfaellig {
			st = report.Zelle{Text: "überfällig", Ton: report.TonRot}
		}
		termine.Zeilen = append(termine.Zeilen, []report.Zelle{{Text: datumDE(t.Datum)}, {Text: t.MandantName},
			{Text: cmpOr(art[t.Typ], t.Typ)}, {Text: t.Verbund}, {Text: t.Titel}, {Text: t.Detail}, st})
	}
	absaetze := []string{fmt.Sprintf("Übersicht über %d Mandanten mit Leserechten. Jeder Mandant wurde mit den dortigen Rechten von %s gelesen; beschränkte Verbünde zählen nur mit, wenn sie sichtbar sind.", lesbar, cmpOr(von, "der angemeldeten Person"))}
	if fehler > 0 {
		absaetze = append(absaetze, fmt.Sprintf("Bei %d Mandanten konnten die Kennzahlen nicht geladen werden.", fehler))
	}
	if res.Abgeschnitten {
		absaetze = append(absaetze, "Die Terminliste ist gekürzt; vollständig steht sie im Kalenderexport.")
	}
	gWert, gTon := "–", report.Ton("")
	if mitGrad > 0 {
		g := (gradSumme + mitGrad/2) / mitGrad
		gWert, gTon = fmt.Sprintf("%d %%", g), gradTon(g)
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Zusammenfassung", Absaetze: absaetze, Kennzahlen: []report.Kennzahl{
			{Titel: "Ø Umsetzungsgrad", Wert: gWert, Ton: gTon, Hinweis: "Durchschnitt der Kunden mit bewerteten Anforderungen"},
			{Titel: "Risiken über der Akzeptanzgrenze", Wert: fmt.Sprint(risiken), Ton: tonWenn(risiken > 0, report.TonRot)},
			{Titel: "Überfällige Maßnahmen", Wert: fmt.Sprint(ueberfaellig), Ton: tonWenn(ueberfaellig > 0, report.TonGelb)},
			{Titel: "Offene Freigaben", Wert: fmt.Sprint(freigaben)},
		}, Balken: balken},
		{Titel: "Kunden im Überblick", Tabellen: []report.Tabelle{kunden}, Seitenumbruch: true},
		{Titel: "Termine und Fristen", Tabellen: []report.Tabelle{termine}, Seitenumbruch: true},
	}
	return doc
}

// datumDE turns YYYY-MM-DD into DD.MM.YYYY ("" stays "").
func datumDE(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return t.Format("02.01.2006")
}
