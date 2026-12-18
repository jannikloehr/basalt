package httpapi

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Comparison of two Grisma archives of the same Verbund (Stand against
// Stand, or Stand against today). Objects are matched by their ID (the
// archive keeps the real UUIDs), requirements by catalog short name and
// identifier, so the comparison also works across catalog updates.

// maxAenderungen caps every list of a comparison; Anzahl holds the totals.
const maxAenderungen = 300

// Aenderung is one difference: what changed where, before and after.
type Aenderung struct {
	Objekt  string `json:"objekt"`
	Was     string `json:"was"`
	Vorher  string `json:"vorher"`
	Nachher string `json:"nachher"`
}

type ArchivVergleich struct {
	ObjekteNeu       []string    `json:"objekteNeu"`
	ObjekteEntfernt  []string    `json:"objekteEntfernt"`
	ObjekteGeaendert []Aenderung `json:"objekteGeaendert"`
	Schutzbedarf     []Aenderung `json:"schutzbedarf"`
	Umsetzung        []Aenderung `json:"umsetzung"`
	RisikenNeu       []string    `json:"risikenNeu"`
	RisikenEntfernt  []string    `json:"risikenEntfernt"`
	RisikenGeaendert []Aenderung `json:"risikenGeaendert"`
	// Anzahl: totals per list before capping (maxAenderungen).
	Anzahl map[string]int `json:"anzahl"`
}

func objektNamen(a *Archiv) map[string]string {
	m := map[string]string{"": "Informationsverbund"}
	for _, o := range a.Objekte {
		m[o.ID] = strings.TrimSpace(o.Kuerzel + " " + o.Name)
	}
	return m
}

func stufeName(v *int) string {
	if v == nil {
		return "nicht bewertet"
	}
	if s, ok := stufen[*v]; ok {
		return s.label
	}
	return fmt.Sprint(*v)
}

func intText(v *int) string {
	if v == nil {
		return "–"
	}
	return fmt.Sprint(*v)
}

// anfText names a requirement with its catalogue (same identifiers may
// exist in several catalogues).
func anfText(a AnfRef) string { return strings.TrimSpace(a.Katalog + " " + a.Kennung) }

// vergleicheArchive lists what changed from alt to neu.
func vergleicheArchive(alt, neu *Archiv) ArchivVergleich {
	out := ArchivVergleich{ObjekteNeu: []string{}, ObjekteEntfernt: []string{}, ObjekteGeaendert: []Aenderung{},
		Schutzbedarf: []Aenderung{}, Umsetzung: []Aenderung{}, RisikenNeu: []string{}, RisikenEntfernt: []string{},
		RisikenGeaendert: []Aenderung{}, Anzahl: map[string]int{}}
	namenAlt, namenNeu := objektNamen(alt), objektNamen(neu)
	name := func(id string) string {
		if n, ok := namenNeu[id]; ok {
			return n
		}
		return namenAlt[id]
	}

	// Target objects.
	objAlt := map[string]ArchivObjekt{}
	for _, o := range alt.Objekte {
		objAlt[o.ID] = o
	}
	objNeu := map[string]bool{}
	for _, o := range neu.Objekte {
		objNeu[o.ID] = true
		vorher, ok := objAlt[o.ID]
		if !ok {
			out.ObjekteNeu = append(out.ObjekteNeu, name(o.ID))
			continue
		}
		n := name(o.ID)
		if vorher.Name != o.Name || vorher.Kuerzel != o.Kuerzel {
			out.ObjekteGeaendert = append(out.ObjekteGeaendert, Aenderung{n, "Bezeichnung", strings.TrimSpace(vorher.Kuerzel + " " + vorher.Name), n})
		}
		if vorher.Typ != o.Typ {
			out.ObjekteGeaendert = append(out.ObjekteGeaendert, Aenderung{n, "Typ", vorher.Typ, o.Typ})
		}
		if vorher.Verantwortlich != o.Verantwortlich {
			out.ObjekteGeaendert = append(out.ObjekteGeaendert, Aenderung{n, "Verantwortlich", vorher.Verantwortlich, o.Verantwortlich})
		}
	}
	for _, o := range alt.Objekte {
		if !objNeu[o.ID] {
			out.ObjekteEntfernt = append(out.ObjekteEntfernt, name(o.ID))
		}
	}

	// Protection requirements per object and basic value.
	sbKey := func(s ArchivSchutzbedarf) string { return s.Zielobjekt + "|" + s.Grundwert }
	sbAlt := map[string]ArchivSchutzbedarf{}
	for _, s := range alt.Schutzbedarf {
		sbAlt[sbKey(s)] = s
	}
	sbGesehen := map[string]bool{}
	for _, s := range neu.Schutzbedarf {
		k := sbKey(s)
		sbGesehen[k] = true
		vorher := sbAlt[k]
		if stufeName(vorher.Wert) != stufeName(s.Wert) {
			out.Schutzbedarf = append(out.Schutzbedarf, Aenderung{name(s.Zielobjekt), cmpOr(grundwertName[s.Grundwert], s.Grundwert),
				stufeName(vorher.Wert), stufeName(s.Wert)})
		}
	}
	for k, s := range sbAlt {
		if !sbGesehen[k] && s.Wert != nil && objNeu[s.Zielobjekt] {
			out.Schutzbedarf = append(out.Schutzbedarf, Aenderung{name(s.Zielobjekt), cmpOr(grundwertName[s.Grundwert], s.Grundwert),
				stufeName(s.Wert), stufeName(nil)})
		}
	}

	// Implementation per object and requirement; no row = not assessed.
	uKey := func(u ArchivUmsetzung) string {
		return u.Zielobjekt + "|" + u.Anforderung.Katalog + "|" + u.Anforderung.Kennung
	}
	uAlt := map[string]ArchivUmsetzung{}
	for _, u := range alt.Umsetzung {
		uAlt[uKey(u)] = u
	}
	uGesehen := map[string]bool{}
	for _, u := range neu.Umsetzung {
		k := uKey(u)
		uGesehen[k] = true
		vorher := cmpOr(uAlt[k].Status, "offen")
		if vorher != cmpOr(u.Status, "offen") {
			out.Umsetzung = append(out.Umsetzung, Aenderung{name(u.Zielobjekt), anfText(u.Anforderung), statusText(vorher), statusText(cmpOr(u.Status, "offen"))})
		}
	}
	for k, u := range uAlt {
		// Gone with its object: covered by the object list.
		if !uGesehen[k] && cmpOr(u.Status, "offen") != "offen" && (u.Zielobjekt == "" || objNeu[u.Zielobjekt]) {
			out.Umsetzung = append(out.Umsetzung, Aenderung{name(u.Zielobjekt), anfText(u.Anforderung), statusText(u.Status), statusText("offen")})
		}
	}

	// Risks per object and threat.
	rKey := func(r ArchivRisiko) string { return r.Zielobjekt + "|" + r.Gefaehrdung }
	rName := func(r ArchivRisiko) string {
		return strings.TrimSpace(name(r.Zielobjekt) + ": " + cmpOr(r.Titel, r.Gefaehrdung))
	}
	rAlt := map[string]ArchivRisiko{}
	for _, r := range alt.Risiken {
		rAlt[rKey(r)] = r
	}
	rGesehen := map[string]bool{}
	for _, r := range neu.Risiken {
		k := rKey(r)
		rGesehen[k] = true
		vorher, ok := rAlt[k]
		if !ok {
			out.RisikenNeu = append(out.RisikenNeu, rName(r))
			continue
		}
		obj := name(r.Zielobjekt)
		was := cmpOr(r.Titel, r.Gefaehrdung)
		if vorher.Behandlung != r.Behandlung {
			out.RisikenGeaendert = append(out.RisikenGeaendert, Aenderung{obj, was + " – Behandlung", vorher.Behandlung, r.Behandlung})
		}
		if intText(vorher.Haeufigkeit)+"/"+intText(vorher.Auswirkung) != intText(r.Haeufigkeit)+"/"+intText(r.Auswirkung) {
			out.RisikenGeaendert = append(out.RisikenGeaendert, Aenderung{obj, was + " – Häufigkeit/Auswirkung",
				intText(vorher.Haeufigkeit) + "/" + intText(vorher.Auswirkung), intText(r.Haeufigkeit) + "/" + intText(r.Auswirkung)})
		}
		if intText(vorher.HaeufigkeitRest)+"/"+intText(vorher.AuswirkungRest) != intText(r.HaeufigkeitRest)+"/"+intText(r.AuswirkungRest) {
			out.RisikenGeaendert = append(out.RisikenGeaendert, Aenderung{obj, was + " – Restrisiko",
				intText(vorher.HaeufigkeitRest) + "/" + intText(vorher.AuswirkungRest), intText(r.HaeufigkeitRest) + "/" + intText(r.AuswirkungRest)})
		}
	}
	for k, r := range rAlt {
		if !rGesehen[k] {
			out.RisikenEntfernt = append(out.RisikenEntfernt, rName(r))
		}
	}

	// Stable order, then cap.
	sortiere := func(xs []Aenderung) {
		slices.SortFunc(xs, func(a, b Aenderung) int {
			return cmp.Or(strings.Compare(a.Objekt, b.Objekt), compareKennung(a.Was, b.Was))
		})
	}
	kappe := func(key string, xs []Aenderung) []Aenderung {
		sortiere(xs)
		out.Anzahl[key] = len(xs)
		return xs[:min(len(xs), maxAenderungen)]
	}
	kappeS := func(key string, xs []string) []string {
		slices.Sort(xs)
		out.Anzahl[key] = len(xs)
		return xs[:min(len(xs), maxAenderungen)]
	}
	out.ObjekteNeu = kappeS("objekteNeu", out.ObjekteNeu)
	out.ObjekteEntfernt = kappeS("objekteEntfernt", out.ObjekteEntfernt)
	out.ObjekteGeaendert = kappe("objekteGeaendert", out.ObjekteGeaendert)
	out.Schutzbedarf = kappe("schutzbedarf", out.Schutzbedarf)
	out.Umsetzung = kappe("umsetzung", out.Umsetzung)
	out.RisikenNeu = kappeS("risikenNeu", out.RisikenNeu)
	out.RisikenEntfernt = kappeS("risikenEntfernt", out.RisikenEntfernt)
	out.RisikenGeaendert = kappe("risikenGeaendert", out.RisikenGeaendert)
	return out
}
