package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
	"github.com/jannikloehr/grisma/backend/internal/importer/drawio"
	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Structure import: target objects from a CMDB export, an inventory or a
// network scan (CSV or XLSX) into an existing Verbund. Objects are matched
// by external id (CMDB id), then Kürzel, then type and name, so a repeated
// import updates instead of duplicating. Nothing is deleted: objects of the
// source that are missing in the file are only reported. Optional columns
// create relations (network, room, runs on, depends on).

// maxStrukturZeilen keeps an import well within the request timeout (5,000
// rows with 10,000 relations: about 9 s); larger inventories go in several
// files or through the API.
const maxStrukturZeilen = 5000

// spaltenNamen maps accepted column headers (lower case) to fields.
var spaltenNamen = map[string]string{
	"cmdb-id": "extern", "externe id": "extern", "external id": "extern", "external_id": "extern",
	"kürzel": "kuerzel", "kuerzel": "kuerzel", "kurzzeichen": "kuerzel",
	"name": "name", "bezeichnung": "name", "hostname": "name",
	"typ": "typ", "type": "typ", "objekttyp": "typ",
	"beschreibung": "beschreibung", "description": "beschreibung",
	"anzahl": "anzahl", "count": "anzahl",
	"verantwortlich": "verantwortlich", "owner": "verantwortlich",
	"netz": "netz", "netze": "netz", "network": "netz",
	"raum": "raum", "room": "raum", "standort": "raum",
	"läuft auf": "laeuft_auf", "laeuft auf": "laeuft_auf", "runs on": "laeuft_auf",
	"hängt ab von": "abhaengig_von", "haengt ab von": "abhaengig_von", "depends on": "abhaengig_von",
	"kommuniziert mit": "kommuniziert_mit", "communicates with": "kommuniziert_mit",
	"grisma-id": "grismaid", "basalt-id": "grismaid", // basalt: before the rename
}

// typAliase: common names of exports for the object types.
var typAliase = map[string]string{
	"server": "it_system", "client": "it_system", "pc": "it_system", "notebook": "it_system", "laptop": "it_system", "vm": "it_system",
	"virtuelle maschine": "it_system", "host": "it_system", "application": "anwendung", "software": "anwendung", "service": "anwendung",
	"netzwerk": "netz", "network": "netz", "vlan": "netz", "subnetz": "netz", "subnet": "netz", "segment": "netz",
	"room": "raum", "building": "gebaeude", "standort": "gebaeude", "site": "gebaeude", "device": "geraet", "drucker": "geraet",
	"printer": "geraet", "switch": "geraet", "router": "geraet", "firewall": "geraet", "iot": "geraet", "ics": "ics_system",
	"supplier": "dienstleister", "provider": "dienstleister", "process": "geschaeftsprozess", "prozess": "geschaeftsprozess",
}

func strukturTyp(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, t := range registry.Objekttypen() {
		if s == t.Key || s == strings.ToLower(t.Label) || s == strings.ToLower(t.Plural) {
			return t.Key, true
		}
	}
	k, ok := typAliase[s]
	return k, ok
}

type StrukturImportErgebnis struct {
	Probelauf     bool `json:"probelauf"`
	Neu           int  `json:"neu"`
	Aktualisiert  int  `json:"aktualisiert"`
	Unveraendert  int  `json:"unveraendert"`
	Beziehungen   int  `json:"beziehungen"`
	Uebersprungen int  `json:"uebersprungen"`
	// NichtInDatei: objects with an external id that the file does not
	// contain any more (not deleted – to be checked).
	NichtInDatei []string `json:"nichtInDatei"`
	Warnungen    []string `json:"warnungen"`
}

type strukturZeile struct {
	nr                                                int
	extern, kuerzel, name, typ, beschreibung, verantw string
	grismaID                                          uuid.UUID // Grisma's own export (draw.io)
	anzahl                                            int32
	rel                                               map[string][]string // relation key → references
}

// relSpalten: reference columns that create relations.
var relSpalten = []string{"netz", "raum", "laeuft_auf", "abhaengig_von", "kommuniziert_mit"}

var reListe = regexp.MustCompile(`\s*[,;|\n]\s*`)

// importStruktur handles POST /verbuende/{id}/import/struktur?probelauf=true|false.
func (s *Server) importStruktur(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, 33<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "upload must be multipart/form-data with field 'datei' (max. 32 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing file field 'datei'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "upload unreadable")
		return
	}
	if len(data) > 32<<20 {
		writeProblem(w, http.StatusRequestEntityTooLarge, "Datei zu groß (höchstens 32 MB)")
		return
	}
	var rows [][]string
	var zeichnung []string // notes from reading a drawing
	switch {
	case strings.HasSuffix(strings.ToLower(hdr.Filename), ".vsd"):
		err = errors.New("Das ältere Visio-Format .vsd ist nicht lesbar – bitte in Visio als .vsdx speichern")
	case drawio.IstVisio(hdr.Filename, data):
		rows, zeichnung, err = drawio.ZeilenVisio(data, maxStrukturZeilen)
	case drawio.IstDrawio(hdr.Filename, data):
		rows, zeichnung, err = drawio.Zeilen(data, maxStrukturZeilen)
	default:
		rows, err = catalog.Zeilen(hdr.Filename, data, maxStrukturZeilen+1, 64)
	}
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	zeilen, warn, uebersprungen, err := strukturZeilen(rows)
	warn = append(zeichnung, warn...)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Import Strukturanalyse ("+hdr.Filename+")", maxReasonLen)
	res := StrukturImportErgebnis{Probelauf: probelauf, NichtInDatei: []string{}, Warnungen: warn, Uebersprungen: uebersprungen}
	errRollback := errors.New("dry run")
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		if ich, err := meineRechte(r, q, v); err != nil {
			return err
		} else if ich.Zugriff == "lesen" || ich.Zugriff == "" {
			return errKeinSchreibrecht
		}
		if err := strukturEinspielen(r, q, sc.TenantID, vid, zeilen, &res); err != nil {
			return err
		}
		if probelauf {
			return errRollback
		}
		return nil
	})
	switch {
	case errors.Is(err, errRollback):
	case errors.Is(err, errKeinSchreibrecht):
		writeProblem(w, http.StatusForbidden, "Keine Schreibrechte für diesen Informationsverbund")
		return
	case pgCode(err) == pgCheckViolation || pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "Die Datei enthält ungültige oder widersprüchliche Angaben (z. B. doppelte Kürzel)")
		return
	case err != nil:
		if !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	s.log.Info("security", "event", "import_struktur", "sub", sc.ActorSub, "tenant", sc.TenantID, "verbund", vid, "probelauf", probelauf,
		"datei", hdr.Filename, "zeilen", len(zeilen), "request_id", middleware.GetReqID(r.Context()))
	writeJSON(w, http.StatusOK, res)
}

var errKeinSchreibrecht = errors.New("no write access")

// strukturZeilen reads the header and the rows; rows without name or with an
// unknown type are skipped with a warning.
func strukturZeilen(rows [][]string) ([]strukturZeile, []string, int, error) {
	if len(rows) < 2 {
		return nil, nil, 0, errors.New("Die Datei braucht eine Kopfzeile und mindestens eine Zeile")
	}
	if len(rows) > maxStrukturZeilen+1 {
		return nil, nil, 0, fmt.Errorf("höchstens %d Zeilen je Import", maxStrukturZeilen)
	}
	uebersprungen := 0
	spalte := map[string]int{}
	for i, h := range rows[0] {
		if f, ok := spaltenNamen[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))]; ok {
			if _, doppelt := spalte[f]; !doppelt {
				spalte[f] = i
			}
		}
	}
	if _, ok := spalte["name"]; !ok {
		return nil, nil, 0, errors.New("Spalte „Name“ fehlt")
	}
	if _, ok := spalte["typ"]; !ok {
		return nil, nil, 0, errors.New("Spalte „Typ“ fehlt")
	}
	var warn []string
	warnen := func(f string, a ...any) {
		if len(warn) < 200 {
			warn = append(warn, fmt.Sprintf(f, a...))
		}
	}
	feld := func(row []string, f string, max int) string {
		i, ok := spalte[f]
		if !ok || i >= len(row) {
			return ""
		}
		return truncateRunes(strings.TrimSpace(row[i]), max)
	}
	var out []strukturZeile
	for n, row := range rows[1:] {
		z := strukturZeile{nr: n + 2, extern: feld(row, "extern", 200), kuerzel: feld(row, "kuerzel", 30), name: feld(row, "name", 200),
			beschreibung: feld(row, "beschreibung", 10000), verantw: feld(row, "verantwortlich", 200), rel: map[string][]string{}}
		if z.name == "" && z.extern == "" && z.kuerzel == "" {
			continue // empty row
		}
		typ, ok := strukturTyp(feld(row, "typ", 100))
		if !ok || z.name == "" {
			warnen("Zeile %d übersprungen: Name fehlt oder Typ „%s“ unbekannt", z.nr, feld(row, "typ", 60))
			uebersprungen++
			continue
		}
		z.typ = typ
		if a := feld(row, "anzahl", 20); a != "" {
			n, err := strconv.Atoi(a)
			if err != nil || n < 1 || n > 1000000 {
				warnen("Zeile %d: Anzahl „%s“ ignoriert", z.nr, a)
			} else {
				z.anzahl = int32(n)
			}
		}
		if id, err := uuid.Parse(feld(row, "grismaid", 40)); err == nil {
			z.grismaID = id
		}
		for _, f := range relSpalten {
			for _, x := range reListe.Split(feld(row, f, 50000), -1) {
				if x = strings.TrimSpace(x); x != "" && utf8.RuneCountInString(x) <= 200 {
					z.rel[f] = append(z.rel[f], x)
				}
			}
		}
		out = append(out, z)
	}
	return out, warn, uebersprungen, nil
}

// beziehungFuer: the relation a reference column creates for a source type
// (registry: processes "use" what they depend on; a system "depends on"
// the host it runs on, only applications "run on").
func beziehungFuer(spalte, quellTyp string) string {
	switch {
	case spalte == "netz":
		return "angebunden_an"
	case spalte == "kommuniziert_mit":
		return "kommuniziert_mit"
	case spalte == "raum":
		return "befindet_sich_in"
	case quellTyp == "geschaeftsprozess":
		return "nutzt"
	case spalte == "laeuft_auf" && quellTyp != "anwendung":
		return "abhaengig_von"
	default:
		return spalte // laeuft_auf, abhaengig_von
	}
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return "", false
}

func strukturEinspielen(r *http.Request, q db.Querier, tenant string, vid uuid.UUID, zeilen []strukturZeile, res *StrukturImportErgebnis) error {
	ctx := r.Context()
	user := principal(r).Username
	warnen := func(f string, a ...any) {
		if len(res.Warnungen) < 200 {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf(f, a...))
		}
	}
	objs, err := q.ListZielobjekte(ctx, db.ListZielobjekteParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return err
	}
	byExt, byKuerzel, byName := map[string]*db.Zielobjekt{}, map[string]*db.Zielobjekt{}, map[string][]*db.Zielobjekt{}
	maxNr := map[string]int{}
	index := func(o *db.Zielobjekt) {
		if o.ExternalID.Valid {
			byExt[o.ExternalID.String] = o
		}
		if o.Kuerzel != "" {
			byKuerzel[strings.ToLower(o.Kuerzel)] = o
		}
		byName[strings.ToLower(o.Name)] = append(byName[strings.ToLower(o.Name)], o)
		if t, ok := registry.ObjekttypByKey(o.Typ); ok {
			if rest, ok := cutPrefixFold(o.Kuerzel, t.Prefix+"-"); ok {
				if n, err := strconv.Atoi(rest); err == nil {
					maxNr[t.Prefix] = max(maxNr[t.Prefix], n)
				}
			}
		}
	}
	// deindex removes the keys of an object before it changes.
	deindex := func(o *db.Zielobjekt) {
		if o.ExternalID.Valid && byExt[o.ExternalID.String] == o {
			delete(byExt, o.ExternalID.String)
		}
		if k := strings.ToLower(o.Kuerzel); byKuerzel[k] == o {
			delete(byKuerzel, k)
		}
		n := strings.ToLower(o.Name)
		byName[n] = slices.DeleteFunc(byName[n], func(x *db.Zielobjekt) bool { return x == o })
	}
	byID := map[uuid.UUID]*db.Zielobjekt{}
	for i := range objs {
		index(&objs[i])
		byID[objs[i].ID] = &objs[i]
	}
	// Kürzel named in the file are reserved: generated ones never take them.
	reserviert := map[string]bool{}
	for _, z := range zeilen {
		if z.kuerzel != "" {
			reserviert[strings.ToLower(z.kuerzel)] = true
		}
	}
	naechstesKuerzel := func(typ string) string {
		t, _ := registry.ObjekttypByKey(typ)
		for {
			maxNr[t.Prefix]++
			k := fmt.Sprintf("%s-%03d", t.Prefix, maxNr[t.Prefix])
			if !reserviert[strings.ToLower(k)] && byKuerzel[strings.ToLower(k)] == nil {
				return k
			}
		}
	}
	// fremdeID: both sides carry an external id and they differ – then it
	// is not the same object, whatever Kürzel or name say.
	fremdeID := func(o *db.Zielobjekt, extern string) bool {
		return o != nil && extern != "" && o.ExternalID.Valid && o.ExternalID.String != extern
	}
	imDatei := map[uuid.UUID]bool{}
	ids := make([]uuid.UUID, len(zeilen))
	for i, z := range zeilen {
		var o *db.Zielobjekt
		switch {
		case z.grismaID != uuid.Nil && byID[z.grismaID] != nil:
			o = byID[z.grismaID]
		case z.extern != "" && byExt[z.extern] != nil:
			o = byExt[z.extern]
		case z.kuerzel != "" && byKuerzel[strings.ToLower(z.kuerzel)] != nil && !fremdeID(byKuerzel[strings.ToLower(z.kuerzel)], z.extern):
			o = byKuerzel[strings.ToLower(z.kuerzel)]
		default:
			var gleich []*db.Zielobjekt
			for _, x := range byName[strings.ToLower(z.name)] {
				if x.Typ == z.typ && !fremdeID(x, z.extern) {
					gleich = append(gleich, x)
				}
			}
			if len(gleich) == 1 {
				o = gleich[0]
			}
		}
		if o != nil && o.Typ != z.typ {
			warnen("Zeile %d übersprungen: „%s“ gibt es schon als anderen Typ", z.nr, z.name)
			res.Uebersprungen++
			continue
		}
		if o != nil && imDatei[o.ID] {
			warnen("Zeile %d übersprungen: „%s“ steht mehrfach in der Datei", z.nr, z.name)
			res.Uebersprungen++
			continue
		}
		// A Kürzel that another object carries stays where it is.
		kuerzel := z.kuerzel
		if belegt := byKuerzel[strings.ToLower(kuerzel)]; kuerzel != "" && belegt != nil && belegt != o {
			warnen("Zeile %d: Kürzel „%s“ hat schon „%s“ – Kürzel nicht übernommen", z.nr, kuerzel, belegt.Name)
			kuerzel = ""
		}
		ext := pgtype.Text{String: z.extern, Valid: z.extern != ""}
		if ext.Valid && byExt[z.extern] != nil && byExt[z.extern] != o {
			ext = pgtype.Text{} // the id belongs to another object (cannot happen by the order above; defensive)
		}
		if o == nil {
			if kuerzel == "" {
				kuerzel = naechstesKuerzel(z.typ)
			}
			neu, err := q.CreateZielobjektImport(ctx, db.CreateZielobjektImportParams{TenantID: tenant, VerbundID: vid, Typ: z.typ, Kuerzel: kuerzel,
				Name: z.name, Beschreibung: z.beschreibung, Anzahl: max(1, z.anzahl), Verantwortlich: z.verantw, Attribute: []byte("{}"),
				ExternalID: ext, CreatedBy: user})
			if err != nil {
				return err
			}
			o = &neu
			index(o)
			byID[o.ID] = o
			res.Neu++
		} else {
			// Empty cells keep the value in Grisma.
			p := db.UpdateZielobjektImportParams{TenantID: tenant, ID: o.ID, Kuerzel: cmpOr(kuerzel, o.Kuerzel), Name: z.name,
				Beschreibung: cmpOr(z.beschreibung, o.Beschreibung), Anzahl: o.Anzahl, Verantwortlich: cmpOr(z.verantw, o.Verantwortlich), ExternalID: o.ExternalID}
			if z.anzahl > 0 {
				p.Anzahl = z.anzahl
			}
			if ext.Valid {
				p.ExternalID = ext
			}
			if p.Kuerzel == o.Kuerzel && p.Name == o.Name && p.Beschreibung == o.Beschreibung && p.Anzahl == o.Anzahl &&
				p.Verantwortlich == o.Verantwortlich && p.ExternalID == o.ExternalID {
				res.Unveraendert++
			} else {
				neu, err := q.UpdateZielobjektImport(ctx, p)
				if err != nil {
					return err
				}
				deindex(o)
				*o = neu
				index(o)
				res.Aktualisiert++
			}
		}
		// Relations in the file name the Grisma id of the row: an export of
		// another Verbund (or of a deleted object) resolves to this object.
		if z.grismaID != uuid.Nil && byID[z.grismaID] == nil {
			byID[z.grismaID] = o
		}
		imDatei[o.ID] = true
		ids[i] = o.ID
	}

	// Relations after all objects exist (references may point forward).
	bz, err := q.ListBeziehungen(ctx, db.ListBeziehungenParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return err
	}
	vererbung := registry.VererbungTypen()
	vorhanden := map[string]bool{}
	nach := map[uuid.UUID][]uuid.UUID{} // inheritance graph, for the cycle check
	for _, b := range bz {
		vorhanden[b.QuelleID.String()+b.ZielID.String()+b.Typ] = true
		if slices.Contains(vererbung, b.Typ) {
			nach[b.QuelleID] = append(nach[b.QuelleID], b.ZielID)
		}
	}
	// erreicht: is ziel reachable from start along inheritance relations?
	erreicht := func(start, ziel uuid.UUID) bool {
		gesehen := map[uuid.UUID]bool{start: true}
		for offen := []uuid.UUID{start}; len(offen) > 0; {
			x := offen[len(offen)-1]
			offen = offen[:len(offen)-1]
			if x == ziel {
				return true
			}
			for _, y := range nach[x] {
				if !gesehen[y] {
					gesehen[y] = true
					offen = append(offen, y)
				}
			}
		}
		return false
	}
	// finde resolves a reference among the objects the relation may point to.
	finde := func(ref string, passt func(*db.Zielobjekt) bool) *db.Zielobjekt {
		if id, err := uuid.Parse(ref); err == nil {
			if o := byID[id]; o != nil && passt(o) {
				return o
			}
		}
		if o := byExt[ref]; o != nil && passt(o) {
			return o
		}
		if o := byKuerzel[strings.ToLower(ref)]; o != nil && passt(o) {
			return o
		}
		var treffer []*db.Zielobjekt
		for _, x := range byName[strings.ToLower(ref)] {
			if passt(x) {
				treffer = append(treffer, x)
			}
		}
		if len(treffer) == 1 {
			return treffer[0]
		}
		return nil
	}
	for i, z := range zeilen {
		if ids[i] == uuid.Nil {
			continue
		}
		for _, spalte := range relSpalten {
			typ := beziehungFuer(spalte, z.typ)
			bt, _ := registry.BeziehungstypByKey(typ)
			for _, ref := range z.rel[spalte] {
				ziel := finde(ref, func(x *db.Zielobjekt) bool { return bt.Allowed(z.typ, x.Typ) })
				if ziel == nil {
					warnen("Zeile %d: „%s“ nicht gefunden oder für „%s“ nicht passend – Beziehung nicht angelegt", z.nr, ref, bt.Label)
					continue
				}
				key := ids[i].String() + ziel.ID.String() + typ
				if vorhanden[key] || (typ == "kommuniziert_mit" && vorhanden[ziel.ID.String()+ids[i].String()+typ]) {
					continue // communication counts in both directions
				}
				if slices.Contains(vererbung, typ) {
					if ziel.ID == ids[i] || erreicht(ziel.ID, ids[i]) {
						warnen("Zeile %d: „%s %s“ würde einen Zyklus bilden – nicht angelegt", z.nr, bt.Label, ref)
						continue
					}
					nach[ids[i]] = append(nach[ids[i]], ziel.ID)
				}
				if _, err := q.CreateBeziehung(ctx, db.CreateBeziehungParams{TenantID: tenant, VerbundID: vid, QuelleID: ids[i], ZielID: ziel.ID, Typ: typ,
					Attribute: []byte("{}"), CreatedBy: user}); err != nil {
					return err
				}
				vorhanden[key] = true
				res.Beziehungen++
			}
		}
	}
	for _, o := range objs {
		if o.ExternalID.Valid && !imDatei[o.ID] {
			res.NichtInDatei = append(res.NichtInDatei, strings.TrimSpace(o.Kuerzel+" "+o.Name))
		}
	}
	slices.Sort(res.NichtInDatei)
	return nil
}
