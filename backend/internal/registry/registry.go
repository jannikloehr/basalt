// Package registry defines the object types (Zielobjekttypen) and relation
// types of the Strukturanalyse. Modules (ISO 27001, NIS2, BCM) extend this
// registry later; the database stores only the type keys.
package registry

import "slices"

// Kategorie groups object types in the UI and in reports (A.1).
type Kategorie string

const (
	KatProzesse      Kategorie = "prozesse"
	KatAnwendungen   Kategorie = "anwendungen"
	KatSysteme       Kategorie = "systeme"
	KatNetze         Kategorie = "netze"
	KatInfrastruktur Kategorie = "infrastruktur"
	KatOrganisation  Kategorie = "organisation"
)

type Objekttyp struct {
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	Plural    string    `json:"plural"`
	Kategorie Kategorie `json:"kategorie"`
	Prefix    string    `json:"prefix"` // default Kürzel prefix, e.g. "A" → A-001
	Icon      string    `json:"icon"`   // Tabler icon name for the UI
	// Schutzbedarf is inherited along dependencies for these types (BSI 200-2).
	Schutzbedarf bool `json:"schutzbedarf"`
	// VerinicePrefix maps verinice bp_* types onto this type (import).
	Verinice string `json:"verinice,omitempty"`
}

var objekttypen = []Objekttyp{
	{Key: "geschaeftsprozess", Label: "Geschäftsprozess", Plural: "Geschäftsprozesse", Kategorie: KatProzesse, Prefix: "GP", Icon: "route", Schutzbedarf: true, Verinice: "bp_businessprocess"},
	{Key: "information", Label: "Information", Plural: "Informationen", Kategorie: KatProzesse, Prefix: "INF", Icon: "file-description", Schutzbedarf: true},
	{Key: "anwendung", Label: "Anwendung", Plural: "Anwendungen", Kategorie: KatAnwendungen, Prefix: "A", Icon: "apps", Schutzbedarf: true, Verinice: "bp_application"},
	{Key: "it_system", Label: "IT-System", Plural: "IT-Systeme", Kategorie: KatSysteme, Prefix: "S", Icon: "server", Schutzbedarf: true, Verinice: "bp_itsystem"},
	{Key: "ics_system", Label: "ICS-System", Plural: "ICS-Systeme", Kategorie: KatSysteme, Prefix: "ICS", Icon: "building-factory", Schutzbedarf: true, Verinice: "bp_icssystem"},
	{Key: "geraet", Label: "Gerät / IoT", Plural: "Geräte / IoT", Kategorie: KatSysteme, Prefix: "D", Icon: "device-mobile", Schutzbedarf: true, Verinice: "bp_device"},
	{Key: "netz", Label: "Netz", Plural: "Netze", Kategorie: KatNetze, Prefix: "N", Icon: "network", Schutzbedarf: true, Verinice: "bp_network"},
	{Key: "raum", Label: "Raum", Plural: "Räume", Kategorie: KatInfrastruktur, Prefix: "R", Icon: "door", Schutzbedarf: true, Verinice: "bp_room"},
	{Key: "gebaeude", Label: "Gebäude / Standort", Plural: "Gebäude / Standorte", Kategorie: KatInfrastruktur, Prefix: "G", Icon: "building", Schutzbedarf: true},
	{Key: "person", Label: "Person / Rolle", Plural: "Personen / Rollen", Kategorie: KatOrganisation, Prefix: "P", Icon: "user", Verinice: "bp_person"},
	{Key: "dienstleister", Label: "Dienstleister", Plural: "Dienstleister", Kategorie: KatOrganisation, Prefix: "DL", Icon: "building-store", Schutzbedarf: true},
}

// Beziehungstyp describes a directed relation quelle → ziel.
type Beziehungstyp struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`  // "hängt ab von"
	Invers string   `json:"invers"` // "wird benötigt von"
	Quelle []string `json:"quelle"` // allowed source object types
	Ziel   []string `json:"ziel"`   // allowed target object types
	// Vererbung: Schutzbedarf flows from quelle to ziel (maximum principle).
	// Such edges must form a DAG.
	Vererbung bool `json:"vererbung"`
	// Kommunikation edges carry protocol/encryption attributes (Netzplan).
	Kommunikation bool `json:"kommunikation"`
}

var (
	systeme     = []string{"it_system", "ics_system", "geraet"}
	technik     = append(append([]string{"anwendung"}, systeme...), "netz")
	alleObjekte = keys()
)

var beziehungstypen = []Beziehungstyp{
	{Key: "nutzt", Label: "nutzt / hängt ab von", Invers: "wird genutzt von",
		Quelle: []string{"geschaeftsprozess"}, Ziel: append([]string{"geschaeftsprozess", "information", "dienstleister"}, technik...), Vererbung: true},
	{Key: "verarbeitet", Label: "verarbeitet", Invers: "wird verarbeitet von",
		Quelle: []string{"anwendung", "dienstleister"}, Ziel: []string{"information"}},
	{Key: "laeuft_auf", Label: "läuft auf", Invers: "betreibt",
		Quelle: []string{"anwendung"}, Ziel: append(slices.Clone(systeme), "dienstleister"), Vererbung: true},
	{Key: "abhaengig_von", Label: "hängt ab von", Invers: "wird benötigt von",
		Quelle: technik, Ziel: append(slices.Clone(technik), "dienstleister"), Vererbung: true},
	{Key: "angebunden_an", Label: "ist angebunden an", Invers: "verbindet",
		Quelle: systeme, Ziel: []string{"netz"}, Vererbung: true},
	{Key: "befindet_sich_in", Label: "befindet sich in", Invers: "beherbergt",
		Quelle: append(slices.Clone(systeme), "netz", "raum"), Ziel: []string{"raum", "gebaeude"}, Vererbung: true},
	{Key: "kommuniziert_mit", Label: "kommuniziert mit", Invers: "kommuniziert mit",
		Quelle: append(slices.Clone(systeme), "netz", "dienstleister"), Ziel: append(slices.Clone(systeme), "netz", "dienstleister"), Kommunikation: true},
	{Key: "verantwortlich_fuer", Label: "ist verantwortlich für", Invers: "Verantwortliche/r",
		Quelle: []string{"person"}, Ziel: alleObjekte},
}

func keys() []string {
	out := make([]string, len(objekttypen))
	for i, t := range objekttypen {
		out[i] = t.Key
	}
	return out
}

func Objekttypen() []Objekttyp         { return objekttypen }
func Beziehungstypen() []Beziehungstyp { return beziehungstypen }

func ObjekttypByKey(k string) (Objekttyp, bool) {
	i := slices.IndexFunc(objekttypen, func(t Objekttyp) bool { return t.Key == k })
	if i < 0 {
		return Objekttyp{}, false
	}
	return objekttypen[i], true
}

func BeziehungstypByKey(k string) (Beziehungstyp, bool) {
	i := slices.IndexFunc(beziehungstypen, func(t Beziehungstyp) bool { return t.Key == k })
	if i < 0 {
		return Beziehungstyp{}, false
	}
	return beziehungstypen[i], true
}

// Allowed reports whether a relation of type rel may connect quelle → ziel.
func (b Beziehungstyp) Allowed(quelleTyp, zielTyp string) bool {
	return slices.Contains(b.Quelle, quelleTyp) && slices.Contains(b.Ziel, zielTyp)
}

// VererbungTypen lists relation keys relevant for inheritance (must stay acyclic).
func VererbungTypen() []string {
	var out []string
	for _, b := range beziehungstypen {
		if b.Vererbung {
			out = append(out, b.Key)
		}
	}
	return out
}
