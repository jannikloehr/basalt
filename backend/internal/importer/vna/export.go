package vna

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Export of an Informationsverbund as verinice archive (VNA, modernised
// IT-Grundschutz "bp_*" model). Attribute names, codes and link types follow
// verinice's type model (SNCA.xml) and the archives verinice writes; every
// value is encoded with the inverse of the import tables, so Basalt's own
// import reads the export back (round trip test).

// bpTyp: Basalt object type → verinice type. Types without an equivalent in
// the modernised model (information, building, service provider) and
// persons (other attribute layout) are not exported.
var bpTyp = func() map[string]string {
	m := map[string]string{}
	for k, v := range typMapping {
		if v != "person" {
			m[v] = k
		}
	}
	return m
}()

// mitAnzahl: types with a count attribute (SNCA).
var mitAnzahl = map[string]bool{"bp_application": true, "bp_itsystem": true, "bp_icssystem": true, "bp_device": true, "bp_room": true}

// erlaubteLinks: link types verinice defines between the exported object
// types (dependant → dependency, SNCA).
var erlaubteLinks = func() map[string]bool {
	ziele := map[string][]string{
		"bp_businessprocess": {"bp_businessprocess", "bp_application", "bp_itsystem", "bp_icssystem", "bp_device", "bp_network", "bp_room"},
		"bp_application":     {"bp_application", "bp_itsystem", "bp_icssystem", "bp_device", "bp_network", "bp_room"},
		"bp_itsystem":        {"bp_itsystem", "bp_icssystem", "bp_device", "bp_network", "bp_room"},
		"bp_icssystem":       {"bp_icssystem", "bp_device", "bp_network", "bp_room"},
		"bp_device":          {"bp_device", "bp_network", "bp_room"},
		"bp_network":         {"bp_network", "bp_room"},
		"bp_room":            {"bp_room"},
	}
	m := map[string]bool{}
	for q, zs := range ziele {
		for _, z := range zs {
			m["rel_"+q+"_"+z] = true
		}
	}
	return m
}()

// LinkFuer: verinice link type for a Basalt relation, "" if verinice has
// none (e.g. "kommuniziert mit", which belongs to the network plan).
func LinkFuer(beziehung, quelleTyp, zielTyp string) string {
	if beziehung == "kommuniziert_mit" || beziehung == "verarbeitet" || beziehung == "verantwortlich_fuer" {
		return ""
	}
	q, ok1 := bpTyp[quelleTyp]
	z, ok2 := bpTyp[zielTyp]
	if !ok1 || !ok2 {
		return ""
	}
	if id := "rel_" + q + "_" + z; erlaubteLinks[id] {
		return id
	}
	return ""
}

// EncodeProtectionLevel is the inverse of ParseProtectionLevel.
func EncodeProtectionLevel(wert *int) string {
	if wert == nil || *wert < 1 || *wert > 4 {
		return strconv.Itoa(int(ProtectionUnedited))
	}
	return strconv.Itoa(*wert)
}

// EncodeDerivation gives value_method and method for a Basalt method
// (inverse of ParseDerivation).
func EncodeDerivation(methode string) (valueMethod, method string) {
	switch methode {
	case "maximum":
		return "1", "0"
	case "verteilung":
		return "0", "1"
	case "kumulation":
		return "0", "2"
	default:
		return "0", "0"
	}
}

// EncodeImplementationStatus is the inverse of the status mapping.
func EncodeImplementationStatus(status string) string {
	for st, s := range statusMapping {
		if s == status && st != StatusNotAssessed {
			return "bp_requirement_implementation_status_" + string(st)
		}
	}
	return ""
}

// EncodeQualifier: requirement level (Basalt Sicherheitsniveau or the
// Kompendium category B/S/H) → verinice qualifier.
func EncodeQualifier(niveau string) string {
	switch strings.ToLower(strings.TrimSpace(niveau)) {
	case "basis", "b":
		return "bp_requirement_qualifier_basic"
	case "standard", "s":
		return "bp_requirement_qualifier_standard"
	case "erhöht", "erhoeht", "hoch", "h":
		return "bp_requirement_qualifier_high"
	}
	return ""
}

// EncodeVorgehensweise: basis/standard/kern → verinice qualifier of the
// Informationsverbund ("high" is labelled KERN in verinice).
func EncodeVorgehensweise(v string) string {
	switch v {
	case "basis":
		return "bp_itnetwork_qualifier_basic"
	case "kern":
		return "bp_itnetwork_qualifier_high"
	case "standard":
		return "bp_itnetwork_qualifier_standard"
	}
	return ""
}

type ExportSchutz struct {
	Methode     string // maximum | manuell | verteilung | kumulation
	Wert        *int
	Begruendung string
}

type ExportAnforderung struct {
	Kennung      string
	Titel        string
	Text         string
	Niveau       string // basis | standard | erhöht (or B/S/H)
	Status       string // ja | teilweise | nein | entbehrlich | offen
	Beschreibung string
	Termin       *string // YYYY-MM-DD
}

type ExportBaustein struct {
	Kennung       string
	Titel         string
	Anforderungen []ExportAnforderung
}

type ExportObjekt struct {
	ID           uuid.UUID
	Typ          string // Basalt type
	Kuerzel      string
	Name         string
	Beschreibung string
	Anzahl       int
	Schutz       map[string]ExportSchutz // vertraulichkeit, integritaet, verfuegbarkeit
	Bausteine    []ExportBaustein
}

type ExportBeziehung struct {
	Quelle, Ziel uuid.UUID
	Typ          string
}

type ExportVerbund struct {
	ID             uuid.UUID
	Name           string
	Beschreibung   string
	Vorgehensweise string
	Objekte        []ExportObjekt
	Bausteine      []ExportBaustein // Verbund-wide (e.g. ISMS, ORP)
	Beziehungen    []ExportBeziehung
}

// --- XML ---------------------------------------------------------------------

type xAttr struct {
	Name           string `xml:"name"`
	Value          string `xml:"value"`
	LimitedLicense bool   `xml:"limitedLicense"`
	LicenseContent string `xml:"licenseContentId"`
}

type xObj struct {
	Attrs    []xAttr `xml:"syncAttribute"`
	ExtID    string  `xml:"extId"`
	Typ      string  `xml:"extObjectType"`
	Children []xObj  `xml:"children"`
}

type xLink struct {
	Dependant  string `xml:"dependant"`
	Dependency string `xml:"dependency"`
	RelationID string `xml:"relationId"`
}

type xMapAttr struct {
	ExtID string `xml:"extId,attr"`
	IntID string `xml:"intId,attr"`
}

type xMapTyp struct {
	XMLName xml.Name   `xml:"http://www.sernet.de/sync/mapping mapObjectType"`
	ExtID   string     `xml:"extId,attr"`
	IntID   string     `xml:"intId,attr"`
	Attrs   []xMapAttr `xml:"http://www.sernet.de/sync/mapping mapAttributeType"`
}

type xRequest struct {
	XMLName  xml.Name `xml:"http://www.sernet.de/sync/sync syncRequest"`
	SourceID string   `xml:"sourceId,attr"`
	Data     struct {
		XMLName xml.Name `xml:"http://www.sernet.de/sync/data syncData"`
		Objekte []xObj   `xml:"syncObject"`
		Links   []xLink  `xml:"syncLink"`
	}
	Mapping struct {
		XMLName xml.Name  `xml:"http://www.sernet.de/sync/mapping syncMapping"`
		Typen   []xMapTyp `xml:"mapObjectType"`
	}
	Version struct {
		XMLName    xml.Name `xml:"http://www.sernet.de/sync/sync syncVnaSchemaVersion"`
		Version    string   `xml:"vnaSchemaVersion,attr"`
		Compatible []string `xml:"http://www.sernet.de/sync/sync compatibleVersions"`
	}
}

// gruppenNamen: names of the group containers below the Verbund.
var gruppenNamen = map[string]string{
	"bp_businessprocess": "Geschäftsprozesse", "bp_application": "Anwendungen", "bp_itsystem": "IT-Systeme",
	"bp_icssystem": "ICS-Systeme", "bp_device": "Sonstige Geräte", "bp_network": "Netze", "bp_room": "Räume",
}

var gruppenReihenfolge = []string{"bp_businessprocess", "bp_application", "bp_itsystem", "bp_icssystem", "bp_device", "bp_network", "bp_room"}

// WriteVNA writes the archive and returns notes on what could not be
// exported. sourceID identifies the source for verinice: a second import of
// the same Verbund updates instead of duplicating.
func WriteVNA(w io.Writer, v ExportVerbund, sourceID string) ([]string, error) {
	var req xRequest
	req.SourceID = sourceID
	req.Version.Version = "vna-1.2"
	req.Version.Compatible = []string{"vna-1.0", "vna-1.1", "vna-1.2"}
	ns := uuid.NewSHA1(uuid.NameSpaceURL, []byte("urn:basalt:vna:"+v.ID.String()))
	attrNamen := map[string]map[string]bool{}
	attr := func(o *xObj, name, value string) {
		o.Attrs = append(o.Attrs, xAttr{Name: name, Value: value})
		if attrNamen[o.Typ] == nil {
			attrNamen[o.Typ] = map[string]bool{}
		}
		attrNamen[o.Typ][name] = true
	}
	nichtExportiert := map[string]int{}
	var links []xLink

	bausteine := func(owner string, ownerTyp string, bs []ExportBaustein) []xObj {
		var out []xObj
		for _, b := range bs {
			g := xObj{ExtID: uuid.NewSHA1(ns, []byte("baustein:"+owner+":"+b.Kennung)).String(), Typ: "bp_requirement_group"}
			attr(&g, "bp_requirement_group_id", b.Kennung)
			attr(&g, "bp_requirement_group_name", b.Titel)
			for _, a := range b.Anforderungen {
				r := xObj{ExtID: uuid.NewSHA1(ns, []byte("anforderung:"+owner+":"+a.Kennung)).String(), Typ: "bp_requirement"}
				attr(&r, "bp_requirement_id", a.Kennung)
				attr(&r, "bp_requirement_name", a.Titel)
				attr(&r, "bp_requirement_objectbrowser_content", a.Text)
				attr(&r, "bp_requirement_qualifier", EncodeQualifier(a.Niveau))
				attr(&r, "bp_requirement_implementation_status", EncodeImplementationStatus(a.Status))
				attr(&r, "bp_requirement_implementation_desc", a.Beschreibung)
				termin := ""
				if a.Termin != nil {
					// Noon UTC: the date stays the same in every time zone.
					if t, err := time.Parse(time.DateOnly, *a.Termin); err == nil {
						termin = strconv.FormatInt(t.Add(12*time.Hour).UnixMilli(), 10)
					}
				}
				attr(&r, "bp_requirement_implementation_by_date", termin)
				g.Children = append(g.Children, r)
				links = append(links, xLink{Dependant: r.ExtID, Dependency: owner, RelationID: "rel_bp_requirement_" + ownerTyp})
			}
			out = append(out, g)
		}
		return out
	}

	root := xObj{ExtID: v.ID.String(), Typ: "bp_itnetwork"}
	attr(&root, "bp_itnetwork_name", v.Name)
	attr(&root, "bp_itnetwork_description", v.Beschreibung)
	attr(&root, "bp_itnetwork_qualifier", EncodeVorgehensweise(v.Vorgehensweise))

	gruppen := map[string]*xObj{}
	typVon := map[uuid.UUID]string{}
	for _, o := range v.Objekte {
		bt, ok := bpTyp[o.Typ]
		if !ok {
			nichtExportiert["typ:"+o.Typ]++
			continue
		}
		typVon[o.ID] = o.Typ
		x := xObj{ExtID: o.ID.String(), Typ: bt}
		attr(&x, bt+"_abbr", o.Kuerzel)
		attr(&x, bt+"_name", o.Name)
		attr(&x, bt+"_description", o.Beschreibung)
		if mitAnzahl[bt] {
			attr(&x, bt+"_count", strconv.Itoa(max(1, o.Anzahl)))
		}
		for _, gw := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"} {
			s, ok := o.Schutz[gw]
			if !ok {
				// Not assessed: processes are entered by hand, everything
				// else inherits (verinice's defaults).
				s = ExportSchutz{Methode: "maximum"}
				if bt == "bp_businessprocess" {
					s = ExportSchutz{Methode: "manuell"}
				}
			}
			vm, m := EncodeDerivation(s.Methode)
			suffix := grundwertSuffix[gw]
			attr(&x, bt+"_value_method_"+suffix, vm)
			attr(&x, bt+"_method_"+suffix, m)
			wert := ""
			if s.Methode != "maximum" {
				wert = EncodeProtectionLevel(s.Wert)
			}
			attr(&x, bt+"_value_"+suffix, wert)
			attr(&x, bt+"_value_comment_"+commentSuffix[gw], s.Begruendung)
		}
		x.Children = bausteine(x.ExtID, bt, o.Bausteine)
		g := gruppen[bt]
		if g == nil {
			g = &xObj{ExtID: uuid.NewSHA1(ns, []byte("gruppe:"+bt)).String(), Typ: bt + "_group"}
			attr(g, bt+"_group_name", gruppenNamen[bt])
			gruppen[bt] = g
		}
		g.Children = append(g.Children, x)
	}
	root.Children = bausteine(root.ExtID, "bp_itnetwork", v.Bausteine)
	for _, bt := range gruppenReihenfolge {
		if g := gruppen[bt]; g != nil {
			root.Children = append(root.Children, *g)
		}
	}
	req.Data.Objekte = []xObj{root}

	gesehen := map[string]bool{}
	for _, b := range v.Beziehungen {
		qt, ok1 := typVon[b.Quelle]
		zt, ok2 := typVon[b.Ziel]
		if !ok1 || !ok2 {
			continue // the object itself was not exported (already counted)
		}
		id := LinkFuer(b.Typ, qt, zt)
		if id == "" {
			nichtExportiert["beziehung:"+b.Typ]++
			continue
		}
		key := b.Quelle.String() + b.Ziel.String() + id
		if gesehen[key] {
			continue
		}
		gesehen[key] = true
		links = append(links, xLink{Dependant: b.Quelle.String(), Dependency: b.Ziel.String(), RelationID: id})
	}
	req.Data.Links = links

	// Identity mapping of the types and attributes used (as verinice writes).
	typen := make([]string, 0, len(attrNamen))
	for t := range attrNamen {
		typen = append(typen, t)
	}
	sort.Strings(typen)
	for _, t := range typen {
		mt := xMapTyp{ExtID: t, IntID: t}
		namen := make([]string, 0, len(attrNamen[t]))
		for n := range attrNamen[t] {
			namen = append(namen, n)
		}
		sort.Strings(namen)
		for _, n := range namen {
			mt.Attrs = append(mt.Attrs, xMapAttr{ExtID: n, IntID: n})
		}
		req.Mapping.Typen = append(req.Mapping.Typen, mt)
	}

	var hinweise []string
	keys := make([]string, 0, len(nichtExportiert))
	for k := range nichtExportiert {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n := nichtExportiert[k]
		switch art, was, _ := strings.Cut(k, ":"); art {
		case "typ":
			hinweise = append(hinweise, fmt.Sprintf("%d Zielobjekt(e) vom Typ %s nicht exportiert (kein Gegenstück im modernisierten IT-Grundschutz von verinice)", n, was))
		default:
			hinweise = append(hinweise, fmt.Sprintf("%d Beziehung(en) „%s“ nicht exportiert (in verinice nicht vorgesehen)", n, was))
		}
	}
	zw := zip.NewWriter(w)
	f, err := zw.Create("verinice.xml")
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(f, xml.Header); err != nil {
		return nil, err
	}
	enc := xml.NewEncoder(f)
	enc.Indent("", "  ")
	if err := enc.Encode(req); err != nil {
		return nil, fmt.Errorf("vna: write XML: %w", err)
	}
	readme := "This file belongs to a verinice archive, written by Basalt.\n\nverinice.xml  data of the information domain (modernised IT-Grundschutz)\n"
	if len(hinweise) > 0 {
		readme += "\nNicht exportiert:\n- " + strings.Join(hinweise, "\n- ") + "\n"
	}
	if f, err = zw.Create("readme.txt"); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(f, readme); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	return hinweise, nil
}
