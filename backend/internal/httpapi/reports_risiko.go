package httpapi

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/grc-tool/grc-tool/backend/internal/report"
	"github.com/grc-tool/grc-tool/backend/internal/risiko"
)

var kategorieTon = []report.Ton{report.TonGrau, report.TonGruen, report.TonGelb, report.TonOrange, report.TonRot}

var behandlungLabel = map[string]string{"offen": "offen", "reduktion": "Reduktion", "vermeidung": "Vermeidung", "transfer": "Transfer", "akzeptanz": "Übernahme"}

func (b *reportBuilder) kategorieZelle(k int) report.Zelle {
	if k <= 0 {
		return report.Zelle{Text: "–", Ton: report.TonGrau}
	}
	m := b.ra.Matrix
	return report.Zelle{Text: m.Kategorien[k-1], Ton: kategorieTon[k], Fett: k > m.AkzeptanzBis}
}

func stufeText(labels []string, v *int) string {
	if v == nil || *v < 1 || *v > len(labels) {
		return "–"
	}
	return labels[*v-1]
}

func (b *reportBuilder) matrixTabelle() report.Tabelle {
	m := b.ra.Matrix
	t := report.Tabelle{Titel: "Risikomatrix", Spalten: append([]string{"Häufigkeit \\ Auswirkung"}, m.Auswirkungen...),
		Breiten: []int{4, 3, 3, 3, 3}, BlattName: "Risikomatrix"}
	for h := 3; h >= 0; h-- {
		row := []report.Zelle{{Text: m.Haeufigkeiten[h], Fett: true}}
		for a := range 4 {
			row = append(row, b.kategorieZelle(m.Zellen[h][a]))
		}
		t.Zeilen = append(t.Zeilen, row)
	}
	return t
}

// risikoanalyse builds reference document A.5 (BSI 200-3).
func (b *reportBuilder) risikoanalyse(doc *report.Dokument) {
	ra := b.ra
	m := ra.Matrix
	ziele := slices.Clone(ra.Objekte)
	slices.SortStableFunc(ziele, func(x, y RisikoObjekt) int {
		return cmp.Compare(b.zielSort(x.ZielobjektID), b.zielSort(y.ZielobjektID))
	})

	bedarf := report.Tabelle{Titel: "Zielobjekte mit Bedarf an Risikoanalyse", Spalten: []string{"Zielobjekt", "Gründe (200-3, Kap. 3)", "Gefährdungen", "bewertet", "offen über Akzeptanz", "höchstes Risiko"},
		Breiten: []int{5, 8, 2, 2, 2, 3}, BlattName: "Bedarf"}
	risiken := report.Tabelle{Titel: "Bewertete Risiken", Spalten: []string{"Zielobjekt", "Gefährdung", "Szenario", "Grundwerte", "Häufigkeit", "Auswirkung", "Risiko", "Behandlung", "Maßnahmen / Begründung", "Restrisiko", "Verantwortlich", "Termin"},
		Breiten: []int{4, 5, 6, 2, 2, 3, 2, 2, 7, 2, 3, 2}, BlattName: "Risiken"}
	akzeptiert := report.Tabelle{Titel: "Übernommene Risiken (Risikoakzeptanz)", Spalten: []string{"Zielobjekt", "Gefährdung", "Risiko", "Begründung", "Verantwortlich"},
		Breiten: []int{4, 5, 2, 9, 3}, BlattName: "Risikoakzeptanz"}
	nErf, nBewertet, nOffen, nAkz := 0, 0, 0, 0
	for _, o := range ziele {
		if o.Erforderlich {
			nErf++
			bedarf.Zeilen = append(bedarf.Zeilen, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: strings.Join(o.Gruende, "; ")},
				{Text: fmt.Sprint(len(o.Gefaehrdungen))}, {Text: fmt.Sprint(o.Bewertet), Ton: tonWenn(o.Bewertet > 0, report.TonRot)},
				{Text: fmt.Sprint(o.OffeneRisiken), Ton: tonWenn(o.OffeneRisiken == 0, report.TonGruen)}, b.kategorieZelle(o.HoechsteKlasse)})
		}
		for _, g := range o.Gefaehrdungen {
			x := g.Risiko
			if x == nil {
				continue
			}
			nBewertet++
			if x.Kategorie > m.AkzeptanzBis && x.Behandlung == "offen" {
				nOffen++
			}
			titel := strings.TrimSpace(g.Kennung + " " + cmp.Or(g.Titel, x.Titel))
			gw := make([]string, 0, len(x.Grundwerte))
			for _, v := range x.Grundwerte {
				gw = append(gw, grundwertName[v])
			}
			mb := strings.TrimSpace(strings.Join(nichtLeer(x.Massnahmen, x.Begruendung), "\n"))
			rest := report.Zelle{Text: "–", Ton: report.TonGrau}
			if x.Behandlung != "offen" {
				rest = b.kategorieZelle(x.KategorieRest)
			}
			termin := ""
			if x.Termin != nil {
				termin = *x.Termin
			}
			bh := report.Zelle{Text: behandlungLabel[x.Behandlung]}
			if x.Behandlung == "offen" && x.Kategorie > m.AkzeptanzBis {
				bh.Ton = report.TonRot
			}
			risiken.Zeilen = append(risiken.Zeilen, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: titel}, {Text: x.Beschreibung},
				{Text: strings.Join(gw, ", ")}, {Text: stufeText(m.Haeufigkeiten, x.Haeufigkeit)}, {Text: stufeText(m.Auswirkungen, x.Auswirkung)},
				b.kategorieZelle(x.Kategorie), bh, {Text: mb}, rest, {Text: x.Verantwortlich}, {Text: termin}})
			if x.Behandlung == "akzeptanz" {
				nAkz++
				akzeptiert.Zeilen = append(akzeptiert.Zeilen, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: titel},
					b.kategorieZelle(x.Kategorie), {Text: x.Begruendung}, {Text: x.Verantwortlich}})
			}
		}
	}
	absatz := []string{
		"Die Risikoanalyse folgt BSI-Standard 200-3. Betrachtet werden Zielobjekte mit hohem oder sehr hohem Schutzbedarf, Zielobjekte ohne passenden Baustein sowie solche mit besonderen Einsatzbedingungen.",
		"Die Gefährdungsübersicht ergibt sich aus den elementaren Gefährdungen der modellierten Anforderungen (Kreuzreferenzen), ergänzt um zusätzliche Gefährdungen. Jede Gefährdung wird nach Eintrittshäufigkeit und Auswirkung eingestuft; Risiken oberhalb der Akzeptanzgrenze werden behandelt.",
		fmt.Sprintf("Akzeptanzgrenze: Risiken bis zur Kategorie „%s“ gelten ohne weitere Behandlung als tragbar.%s", m.Kategorien[m.AkzeptanzBis-1],
			map[bool]string{true: " Es gilt die Standardmatrix aus BSI-Standard 200-3.", false: " Die Risikomatrix wurde an die Institution angepasst."}[m.Standard]),
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Übersicht", Absaetze: absatz, Kennzahlen: []report.Kennzahl{
			{Titel: "Zielobjekte mit Bedarf", Wert: fmt.Sprint(nErf)},
			{Titel: "Bewertete Risiken", Wert: fmt.Sprint(nBewertet)},
			{Titel: "Offen über Akzeptanz", Wert: fmt.Sprint(nOffen), Ton: tonWenn(nOffen > 0, report.TonRot)},
			{Titel: "Übernommene Risiken", Wert: fmt.Sprint(nAkz), Ton: tonWenn(nAkz > 0, report.TonGelb)},
		}, Tabellen: []report.Tabelle{b.matrixTabelle()}},
		{Titel: "Ermittlung der Zielobjekte", Tabellen: []report.Tabelle{bedarf}},
		{Titel: "Risikobewertung und -behandlung", Tabellen: []report.Tabelle{risiken}, Seitenumbruch: true},
	}
	if len(akzeptiert.Zeilen) > 0 {
		doc.Abschnitte = append(doc.Abschnitte, report.Abschnitt{Titel: "Risikoakzeptanz",
			Absaetze: []string{"Die folgenden Risiken werden bewusst getragen. Die Übernahme ist durch die Institutionsleitung freizugeben."},
			Tabellen: []report.Tabelle{akzeptiert}})
	}
	doc.CSVTabelle = 2 // Risiken (after Risikomatrix and Bedarf)
}

// kreuzreferenz builds the cross reference tables (requirements × threats)
// per target object.
func (b *reportBuilder) kreuzreferenz(doc *report.Dokument, nurErforderlich bool) {
	ra := b.ra
	ziele := slices.Clone(ra.Objekte)
	slices.SortStableFunc(ziele, func(x, y RisikoObjekt) int {
		return cmp.Compare(b.zielSort(x.ZielobjektID), b.zielSort(y.ZielobjektID))
	})
	uebersicht := report.Tabelle{Titel: "Abdeckung je Zielobjekt", Spalten: []string{"Zielobjekt", "Anforderungen", "Gefährdungen", "ohne umgesetzte Anforderung"},
		Breiten: []int{6, 2, 2, 6}, BlattName: "Übersicht"}
	var abschnitte []report.Abschnitt
	gesamt := report.Tabelle{Titel: "Kreuzreferenz (alle Zielobjekte)", Spalten: []string{"Zielobjekt", "Anforderung", "Titel", "Status", "Gefährdung"},
		Breiten: []int{4, 3, 7, 2, 4}, BlattName: "Alle"}
	for _, o := range ziele {
		if nurErforderlich && !o.Erforderlich {
			continue
		}
		var spalten []string
		status := map[string]string{}
		x := map[string]bool{}
		abgedeckt := map[string]bool{}
		for _, g := range o.Gefaehrdungen {
			if len(g.Massnahmen) == 0 {
				continue
			}
			spalten = append(spalten, g.Kennung)
			for _, mm := range g.Massnahmen {
				key := mm.AnforderungID.String()
				status[key] = mm.Status
				x[key+"|"+g.Kennung] = true
				if mm.Status == "ja" || mm.Status == "entbehrlich" {
					abgedeckt[g.Kennung] = true
				}
				a := ra.Anforderungen[mm.AnforderungID]
				gesamt.Zeilen = append(gesamt.Zeilen, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: a.Kennung}, {Text: a.Titel},
					{Text: statusLabel[mm.Status].label, Ton: statusLabel[mm.Status].ton}, {Text: strings.TrimSpace(g.Kennung + " " + g.Titel)}})
			}
		}
		if len(spalten) == 0 {
			continue
		}
		risiko.SortKennungen(spalten)
		ids := make([]string, 0, len(status))
		for id := range status {
			ids = append(ids, id)
		}
		byID := map[string]CheckAnforderung{}
		for id, a := range ra.Anforderungen {
			byID[id.String()] = a
		}
		slices.SortFunc(ids, func(p, q string) int { return compareKennung(byID[p].Kennung, byID[q].Kennung) })
		var offen []string
		for _, g := range spalten {
			if !abgedeckt[g] {
				offen = append(offen, g)
			}
		}
		uebersicht.Zeilen = append(uebersicht.Zeilen, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: fmt.Sprint(len(ids))}, {Text: fmt.Sprint(len(spalten))},
			{Text: cmp.Or(strings.Join(offen, ", "), "–"), Ton: tonWenn(len(offen) == 0, report.TonRot)}})

		t := report.Tabelle{Titel: b.zielName(o.ZielobjektID), Spalten: append([]string{"Anforderung", "Titel", "Status"}, spalten...),
			BlattName: blattName(b.zielName(o.ZielobjektID))}
		t.Breiten = append([]int{4, 9, 3}, slices.Repeat([]int{1}, len(spalten))...)
		for _, id := range ids {
			a := byID[id]
			st := statusLabel[status[id]]
			row := []report.Zelle{{Text: a.Kennung}, {Text: a.Titel}, {Text: st.label, Ton: st.ton}}
			for _, g := range spalten {
				if x[id+"|"+g] {
					row = append(row, report.Zelle{Text: "X", Ton: st.ton, Fett: true})
				} else {
					row = append(row, report.Zelle{})
				}
			}
			t.Zeilen = append(t.Zeilen, row)
		}
		abschnitte = append(abschnitte, report.Abschnitt{Titel: b.zielName(o.ZielobjektID), Tabellen: []report.Tabelle{t}, Seitenumbruch: true,
			Absaetze: []string{"Gefährdungen ohne umgesetzte Anforderung: " + cmp.Or(strings.Join(offen, ", "), "keine")}})
	}
	legende := []string{
		"Die Kreuzreferenztabellen ordnen die modellierten Anforderungen eines Zielobjekts den elementaren Gefährdungen (G 0.x) und weiteren Gefährdungen zu, gegen die sie wirken. Ein „X“ ist nach dem Umsetzungsstand der Anforderung eingefärbt.",
		"Gefährdungen, gegen die keine Anforderung umgesetzt ist, sind in der Übersicht hervorgehoben und Ausgangspunkt der Risikoanalyse nach BSI-Standard 200-3.",
	}
	doc.Abschnitte = append([]report.Abschnitt{{Titel: "Übersicht", Absaetze: legende, Tabellen: []report.Tabelle{uebersicht}}}, abschnitte...)
	doc.Abschnitte = append(doc.Abschnitte, report.Abschnitt{Titel: "Gesamtliste", Tabellen: []report.Tabelle{gesamt}, Seitenumbruch: true})
	n := 0
	for _, a := range doc.Abschnitte {
		n += len(a.Tabellen)
	}
	doc.CSVTabelle = n - 1 // Gesamtliste
}

// risikoMassnahmen adds the measures of the risk treatment to the Realisierungsplan.
func (b *reportBuilder) risikoMassnahmen(doc *report.Dokument) {
	if b.ra == nil {
		return
	}
	heute := time.Now().Format(time.DateOnly)
	t := report.Tabelle{Titel: "Maßnahmen aus der Risikoanalyse", Spalten: []string{"Termin", "Zielobjekt", "Gefährdung", "Risiko", "Behandlung", "Maßnahmen", "Restrisiko", "Verantwortlich"},
		Breiten: []int{3, 5, 5, 2, 2, 9, 2, 4}, BlattName: "Risikomaßnahmen"}
	for _, o := range b.ra.Objekte {
		for _, g := range o.Gefaehrdungen {
			x := g.Risiko
			if x == nil || (x.Behandlung != "reduktion" && x.Behandlung != "vermeidung" && x.Behandlung != "transfer") {
				continue
			}
			termin := report.Zelle{Text: "ohne Termin", Ton: report.TonGrau}
			if x.Termin != nil {
				termin = report.Zelle{Text: *x.Termin}
				if *x.Termin < heute {
					termin.Ton = report.TonRot
				}
			}
			t.Zeilen = append(t.Zeilen, []report.Zelle{termin, {Text: b.zielName(o.ZielobjektID)}, {Text: strings.TrimSpace(g.Kennung + " " + cmp.Or(g.Titel, x.Titel))},
				b.kategorieZelle(x.Kategorie), {Text: behandlungLabel[x.Behandlung]}, {Text: x.Massnahmen}, b.kategorieZelle(x.KategorieRest), {Text: x.Verantwortlich}})
		}
	}
	if len(t.Zeilen) == 0 {
		return
	}
	slices.SortStableFunc(t.Zeilen, func(p, q []report.Zelle) int { return cmp.Compare(p[0].Text, q[0].Text) })
	doc.Abschnitte = append(doc.Abschnitte, report.Abschnitt{Titel: "Maßnahmen aus der Risikoanalyse", Tabellen: []report.Tabelle{t}, Seitenumbruch: true,
		Absaetze: []string{"Zusätzliche Sicherheitsmaßnahmen aus der Risikobehandlung nach BSI-Standard 200-3 (Reduktion, Vermeidung, Transfer)."}})
}

func nichtLeer(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			out = append(out, strings.TrimSpace(x))
		}
	}
	return out
}

func blattName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	return s
}

// risikoManagement adds the risk situation to the Management Summary.
func (b *reportBuilder) risikoManagement(doc *report.Dokument) {
	if b.ra == nil {
		return
	}
	m := b.ra.Matrix
	erf, bewertet, offen, akz := 0, 0, 0, 0
	t := report.Tabelle{Titel: "Wesentliche Risiken", Spalten: []string{"Zielobjekt", "Gefährdung", "Risiko", "Behandlung", "Restrisiko", "Verantwortlich"},
		Breiten: []int{5, 6, 2, 2, 2, 3}, BlattName: "Risiken"}
	type zeile struct {
		k   int
		row []report.Zelle
	}
	var rows []zeile
	for _, o := range b.ra.Objekte {
		if o.Erforderlich {
			erf++
		}
		for _, g := range o.Gefaehrdungen {
			x := g.Risiko
			if x == nil {
				continue
			}
			bewertet++
			if x.Kategorie > m.AkzeptanzBis && x.Behandlung == "offen" {
				offen++
			}
			if x.Behandlung == "akzeptanz" {
				akz++
			}
			if x.Kategorie > m.AkzeptanzBis {
				rest := report.Zelle{Text: "–", Ton: report.TonGrau}
				if x.Behandlung != "offen" {
					rest = b.kategorieZelle(x.KategorieRest)
				}
				bh := report.Zelle{Text: behandlungLabel[x.Behandlung]}
				if x.Behandlung == "offen" {
					bh.Ton = report.TonRot
				}
				rows = append(rows, zeile{x.Kategorie, []report.Zelle{{Text: b.zielName(o.ZielobjektID)}, {Text: strings.TrimSpace(g.Kennung + " " + cmp.Or(g.Titel, x.Titel))},
					b.kategorieZelle(x.Kategorie), bh, rest, {Text: x.Verantwortlich}}})
			}
		}
	}
	slices.SortStableFunc(rows, func(p, q zeile) int { return q.k - p.k })
	for i, r := range rows {
		if i == 15 {
			break
		}
		t.Zeilen = append(t.Zeilen, r.row)
	}
	a := report.Abschnitt{Titel: "Risikolage (BSI-Standard 200-3)", Kennzahlen: []report.Kennzahl{
		{Titel: "Zielobjekte mit Bedarf an Risikoanalyse", Wert: fmt.Sprint(erf)},
		{Titel: "Bewertete Risiken", Wert: fmt.Sprint(bewertet)},
		{Titel: "Nicht tragbar und unbehandelt", Wert: fmt.Sprint(offen), Ton: tonWenn(offen > 0, report.TonRot)},
		{Titel: "Bewusst übernommen", Wert: fmt.Sprint(akz), Ton: tonWenn(akz > 0, report.TonGelb)},
	}}
	switch {
	case bewertet == 0 && erf > 0:
		a.Absaetze = []string{plural(erf, "Für ein Zielobjekt ist eine Risikoanalyse erforderlich, aber noch nicht durchgeführt.", "Für %d Zielobjekte ist eine Risikoanalyse erforderlich, aber noch nicht durchgeführt.")}
	case offen > 0:
		a.Absaetze = []string{plural(offen, "Ein nicht tragbares Risiko ist noch nicht behandelt – Entscheidung der Leitung erforderlich.", "%d nicht tragbare Risiken sind noch nicht behandelt – Entscheidung der Leitung erforderlich.")}
	}
	if akz > 0 {
		a.Absaetze = append(a.Absaetze, plural(akz, "Ein Risiko wird bewusst getragen; die Übernahme ist durch die Leitung freizugeben.", "%d Risiken werden bewusst getragen; die Übernahme ist durch die Leitung freizugeben."))
	}
	if len(t.Zeilen) > 0 {
		a.Tabellen = []report.Tabelle{t}
	}
	doc.Abschnitte = append(doc.Abschnitte, a)
}
