// Package modellierung assigns catalog requirements to target objects
// (BSI 200-2 Modellierung) by rules instead of copying them:
//
//   - Each object type has default target object categories (e.g. it_system →
//     "IT-Systeme"); objects can add more specific ones ("Webserver", …).
//   - A requirement applies to every object sharing one of its categories.
//   - Requirements without category apply to the Informationsverbund as a whole.
//   - If no object has a requirement's category, the requirement falls back to
//     the Verbund level, so nothing is silently lost.
//   - "erhöht" requirements apply only where the relevant protection
//     requirement is at least "hoch".
//   - Basis-Absicherung: only MUSS requirements.
//   - Manual exceptions add or exclude single requirements (with justification).
//
// The result is computed on every request, so catalog updates and changes in
// the structure or protection requirements are picked up automatically.
package modellierung

import (
	"slices"
)

// VerbundZiel is the pseudo target for the Informationsverbund as a whole.
const VerbundZiel = ""

// DefaultKategorien maps object types to Grundschutz++ target object categories.
var DefaultKategorien = map[string][]string{
	"geschaeftsprozess": {},
	"information":       {"Informationen", "Daten"},
	"anwendung":         {"Anwendungen"},
	"it_system":         {"IT-Systeme"},
	"ics_system":        {"IT-Systeme"},
	"geraet":            {"IT-Systeme"},
	"netz":              {"Netze"},
	"raum":              {"Räume"},
	"gebaeude":          {"Standorte", "Gebäude"},
	"person":            {"Nutzende", "Mitarbeitende"},
	"dienstleister":     {"Dienstleistungen", "Outsourcing"},
}

// Kategorien a user may add per object type (more specific categories).
var ZusatzKategorien = map[string][]string{
	"information": {"Archiv"},
	"anwendung": {"Webanwendungen", "E-Mail", "Webbrowser", "Office-Anwendungen", "TK-Anwendungen",
		"VK-Anwendungen", "Faxanwendungen", "Interpersonelle Kommunikation", "Verzeichnisdienste", "Cloud-Dienste"},
	"it_system": {"Hostsysteme", "Webserver", "DNS-Server", "Dateiserver", "Virtualisierungslösungen",
		"Mobile Endgeräte", "IT-Produkte", "Verzeichnisdienste"},
	"ics_system":    {"Hostsysteme"},
	"geraet":        {"Mobile Endgeräte", "IT-Produkte"},
	"netz":          {"Externe Netzanschlüsse", "Interne Netzsegmente", "WLANs"},
	"raum":          {"Serverräume", "Räume für technische Infrastruktur", "Archiv"},
	"gebaeude":      {"Räume"},
	"person":        {"Administrierende", "Führungskräfte", "Institutionsleitung"},
	"dienstleister": {"Cloud-Dienste", "Einkäufe", "IT-Produkte"},
}

const (
	NiveauErhoeht = "erhöht"
	stufeHoch     = 3
)

type Anforderung struct {
	ID         string
	Kategorien []string
	Niveau     string         // normal-SdT / erhöht
	Modalverb  string         // MUSS / SOLLTE / KANN
	Relevanz   map[string]int // vertraulichkeit/integritaet/verfuegbarkeit → 0..2
	// OhneFallback: if no object has the category, the requirement is not
	// assigned at all (Kompendium Bausteine are modelled explicitly per object).
	OhneFallback bool
}

type Objekt struct {
	ID         string
	Typ        string
	Kategorien []string       // additional, user-selected categories
	Schutz     map[string]int // effective protection per Grundwert (missing = not assessed)
}

type Ausnahme struct {
	ZielID         string // VerbundZiel for the Verbund as a whole
	AnforderungID  string
	Ausgeschlossen bool
}

// Grund explains why a requirement applies.
type Grund string

const (
	GrundKategorie Grund = "kategorie" // matching target object category
	GrundVerbund   Grund = "verbund"   // organisational requirement without category
	GrundFallback  Grund = "fallback"  // category without matching object → Verbund level
	GrundManuell   Grund = "manuell"   // added manually
)

type Zuordnung struct {
	AnforderungID string
	Grund         Grund
	Kategorie     string // matched category (GrundKategorie/GrundFallback)
}

type Ergebnis struct {
	// Ziele maps target id (VerbundZiel or object id) to its requirements.
	Ziele map[string][]Zuordnung
	// Ausgeschlossen lists manually excluded requirements per target.
	Ausgeschlossen map[string][]string
	// OhneObjekt lists categories that no object covers (assigned to the Verbund).
	OhneObjekt []string
	// NichtModelliert lists categories (e.g. Kompendium Bausteine) without any
	// object; their requirements are not assigned (input for A.3).
	NichtModelliert []string
}

// Kategorien returns the effective categories of an object.
func Kategorien(o Objekt) []string {
	out := slices.Clone(DefaultKategorien[o.Typ])
	for _, k := range o.Kategorien {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// Berechne computes the modelling. vorgehensweise is basis, standard or kern.
func Berechne(anf []Anforderung, objekte []Objekt, ausnahmen []Ausnahme, vorgehensweise string) Ergebnis {
	res := Ergebnis{Ziele: map[string][]Zuordnung{VerbundZiel: {}}, Ausgeschlossen: map[string][]string{}}
	byKat := map[string][]Objekt{}
	for _, o := range objekte {
		res.Ziele[o.ID] = []Zuordnung{}
		for _, k := range Kategorien(o) {
			byKat[k] = append(byKat[k], o)
		}
	}
	excluded := map[[2]string]bool{}
	for _, a := range ausnahmen {
		if a.Ausgeschlossen {
			excluded[[2]string{a.ZielID, a.AnforderungID}] = true
			res.Ausgeschlossen[a.ZielID] = append(res.Ausgeschlossen[a.ZielID], a.AnforderungID)
		}
	}
	verbundMax := map[string]int{}
	for _, o := range objekte {
		for gw, v := range o.Schutz {
			verbundMax[gw] = max(verbundMax[gw], v)
		}
	}
	fallbackKats := map[string]bool{}
	nichtModelliert := map[string]bool{}
	assigned := map[[2]string]bool{}
	add := func(ziel string, z Zuordnung) {
		key := [2]string{ziel, z.AnforderungID}
		if excluded[key] || assigned[key] {
			return
		}
		assigned[key] = true
		res.Ziele[ziel] = append(res.Ziele[ziel], z)
	}

	for _, a := range anf {
		if vorgehensweise == "basis" && a.Modalverb != "MUSS" {
			continue
		}
		erhoeht := a.Niveau == NiveauErhoeht
		if len(a.Kategorien) == 0 {
			if !erhoeht || schutzReicht(a, verbundMax) {
				add(VerbundZiel, Zuordnung{AnforderungID: a.ID, Grund: GrundVerbund})
			}
			continue
		}
		for _, k := range a.Kategorien {
			objs := byKat[k]
			if len(objs) == 0 && a.OhneFallback {
				nichtModelliert[k] = true
				continue
			}
			if len(objs) == 0 {
				fallbackKats[k] = true
				if !erhoeht || schutzReicht(a, verbundMax) {
					add(VerbundZiel, Zuordnung{AnforderungID: a.ID, Grund: GrundFallback, Kategorie: k})
				}
				continue
			}
			for _, o := range objs {
				if erhoeht && !schutzReicht(a, o.Schutz) {
					continue
				}
				add(o.ID, Zuordnung{AnforderungID: a.ID, Grund: GrundKategorie, Kategorie: k})
			}
		}
	}
	for _, a := range ausnahmen {
		if !a.Ausgeschlossen {
			add(a.ZielID, Zuordnung{AnforderungID: a.AnforderungID, Grund: GrundManuell})
		}
	}
	for k := range fallbackKats {
		res.OhneObjekt = append(res.OhneObjekt, k)
	}
	slices.Sort(res.OhneObjekt)
	for k := range nichtModelliert {
		res.NichtModelliert = append(res.NichtModelliert, k)
	}
	slices.Sort(res.NichtModelliert)
	return res
}

// schutzReicht: an "erhöht" requirement applies if, for at least one Grundwert
// the requirement is relevant for, the protection requirement is >= hoch.
// Requirements without relevance information use the maximum of all Grundwerte.
func schutzReicht(a Anforderung, schutz map[string]int) bool {
	relevant := false
	for gw, r := range a.Relevanz {
		if gw == "authentizitaet" || r == 0 {
			continue
		}
		relevant = true
		if schutz[gw] >= stufeHoch {
			return true
		}
	}
	if !relevant {
		for _, v := range schutz {
			if v >= stufeHoch {
				return true
			}
		}
	}
	return false
}
