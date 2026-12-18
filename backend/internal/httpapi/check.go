package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/modellierung"
	"github.com/jannikloehr/grisma/backend/internal/propagation"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

var umsetzungsStatus = []string{"offen", "ja", "teilweise", "nein", "entbehrlich"}

const defaultKatalog = "GSPP"

// verbundKataloge returns the catalogs a Verbund is modelled against
// (default: current Grundschutz++).
// verbundKataloge lists the catalogues of a Verbund that the caller may
// see: an access entry limited to frameworks (e.g. only TISAX) hides the
// other catalogues from the check, modelling, reports and their writes.
func verbundKataloge(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) ([]db.Katalog, error) {
	return verbundKatalogeFuer(r, q, tenant, vid, false)
}

// schreibbareKataloge lists the catalogues whose requirements the caller may
// document (frameworks with edit access).
func schreibbareKataloge(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) ([]db.Katalog, error) {
	return verbundKatalogeFuer(r, q, tenant, vid, true)
}

func verbundKatalogeFuer(r *http.Request, q db.Querier, tenant string, vid uuid.UUID, schreiben bool) ([]db.Katalog, error) {
	ks, err := alleVerbundKataloge(r, q, tenant, vid)
	if err != nil || len(ks) == 0 {
		return ks, err
	}
	v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: tenant, ID: vid})
	if err != nil {
		return nil, err
	}
	ich, err := meineRechte(r, q, v)
	if err != nil {
		return nil, err
	}
	if schreiben {
		if ich.Zugriff == "lesen" || ich.Schreiben == nil {
			return ks, nil // read-only access: the database rejects the write (403)
		}
		return slices.DeleteFunc(ks, func(k db.Katalog) bool { return !ich.ErlaubtSchreiben(regelwerkVonKatalog(k.Typ)) }), nil
	}
	if ich.Regelwerke == nil {
		return ks, nil
	}
	return slices.DeleteFunc(ks, func(k db.Katalog) bool { return !ich.Erlaubt(regelwerkVonKatalog(k.Typ)) }), nil
}

// alleVerbundKataloge lists every catalogue of a Verbund (or the default).
func alleVerbundKataloge(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) ([]db.Katalog, error) {
	ks, err := q.ListVerbundKataloge(r.Context(), db.ListVerbundKatalogeParams{TenantID: tenant, VerbundID: vid})
	if err != nil || len(ks) > 0 {
		return ks, err
	}
	k, err := q.AktuellerSystemKatalog(r.Context(), defaultKatalog)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []db.Katalog{k}, nil
}

func katalogIDs(ks []db.Katalog) []uuid.UUID {
	out := make([]uuid.UUID, len(ks))
	for i, k := range ks {
		out[i] = k.ID
	}
	return out
}

// --- Response model --------------------------------------------------------

type CheckEintrag struct {
	AnforderungID uuid.UUID  `json:"anforderungId"`
	Grund         string     `json:"grund"`
	Kategorie     string     `json:"kategorie,omitempty"`
	AusnahmeID    *uuid.UUID `json:"ausnahmeId,omitempty"` // for manually added requirements
	Status        string     `json:"status"`
}

type CheckAusnahme struct {
	AusnahmeID    uuid.UUID `json:"ausnahmeId"`
	AnforderungID uuid.UUID `json:"anforderungId"`
	Begruendung   string    `json:"begruendung"`
	// Baustein: excluded by the decision on this Baustein (taken back via
	// the Baustein, not per requirement).
	Baustein string `json:"baustein,omitempty"`
}

type CheckStatistik struct {
	Gesamt      int `json:"gesamt"`
	Offen       int `json:"offen"`
	Ja          int `json:"ja"`
	Teilweise   int `json:"teilweise"`
	Nein        int `json:"nein"`
	Entbehrlich int `json:"entbehrlich"`
}

func (s *CheckStatistik) add(status string) {
	s.Gesamt++
	switch status {
	case "ja":
		s.Ja++
	case "teilweise":
		s.Teilweise++
	case "nein":
		s.Nein++
	case "entbehrlich":
		s.Entbehrlich++
	default:
		s.Offen++
	}
}

type CheckZiel struct {
	ZielobjektID   *uuid.UUID      `json:"zielobjektId"` // null = Informationsverbund
	Kategorien     []string        `json:"kategorien"`
	Eintraege      []CheckEintrag  `json:"eintraege"`
	Ausgeschlossen []CheckAusnahme `json:"ausgeschlossen"`
	Statistik      CheckStatistik  `json:"statistik"`
	// BausteinAusschluesse: Bausteine decided as not relevant for this target.
	BausteinAusschluesse []CheckBausteinAusschluss `json:"bausteinAusschluesse"`
}

type CheckBausteinAusschluss struct {
	Baustein    string    `json:"baustein"`
	Begruendung string    `json:"begruendung"`
	Von         string    `json:"von"`
	Am          time.Time `json:"am"`
}

type CheckAnforderung struct {
	KatalogID         uuid.UUID `json:"katalogId"`
	Kennung           string    `json:"kennung"`
	Titel             string    `json:"titel"`
	Modalverb         string    `json:"modalverb"`
	Sicherheitsniveau string    `json:"sicherheitsniveau"`
	Bereich           string    `json:"bereich"`
	BereichTitel      string    `json:"bereichTitel"`
}

type UmsetzungDTO struct {
	Status         string    `json:"status"`
	Beschreibung   string    `json:"beschreibung"`
	Verantwortlich string    `json:"verantwortlich"`
	Termin         *string   `json:"termin"`
	Begruendung    string    `json:"begruendung"`
	GeprueftAm     *string   `json:"geprueftAm"`
	Version        int32     `json:"version"`
	UpdatedAt      time.Time `json:"updatedAt"`
	ZugewiesenAn   string    `json:"zugewiesenAn"`  // username of the person documenting it
	UpdateHinweis  string    `json:"updateHinweis"` // set by a catalogue update: requirement text changed
}

type ModellierungResponse struct {
	Kataloge         []Katalog                      `json:"kataloge"`
	Ziele            []CheckZiel                    `json:"ziele"`
	Anforderungen    map[uuid.UUID]CheckAnforderung `json:"anforderungen"`
	Umsetzung        map[string]UmsetzungDTO        `json:"umsetzung"` // key "<zielobjektId|verbund>:<anforderungId>"
	OhneObjekt       []string                       `json:"ohneObjekt"`
	NichtModelliert  []string                       `json:"nichtModelliert"`
	Statistik        CheckStatistik                 `json:"statistik"`
	ZusatzKategorien map[string][]string            `json:"zusatzKategorien"`
	// BausteinTitel: Kompendium Bausteine (catalog groups) by id, for the
	// modelling overview ("CON.1" → "Kryptokonzept").
	BausteinTitel     map[string]string   `json:"bausteinTitel"`
	DefaultKategorien map[string][]string `json:"defaultKategorien"`
}

func zielKey(z pgtype.UUID) string {
	if !z.Valid {
		return "verbund"
	}
	return uuid.UUID(z.Bytes).String()
}

func dateStr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format(time.DateOnly)
	return &s
}

// objektKategorien reads the user-selected extra categories from attribute.kategorien.
func objektKategorien(attr json.RawMessage) []string {
	var a struct {
		Kategorien []string `json:"kategorien"`
	}
	_ = json.Unmarshal(attr, &a)
	return a.Kategorien
}

// VerbundDaten is the complete computed state of an Informationsverbund:
// structure, protection requirements and modelling/check. The UI and all
// reports use the same computation, so their numbers always agree.
type VerbundDaten struct {
	Verbund      db.Informationsverbund
	Objekte      []db.Zielobjekt
	Beziehungen  []db.Beziehung
	Schutzbedarf []SchutzbedarfObjekt
	Modellierung ModellierungResponse
}

func (s *Server) getModellierung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	ziel, ok := zielParameter(w, r)
	if !ok {
		return
	}
	d, err := s.ladeVerbundDaten(r, vid)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	if ziel == "" {
		writeJSON(w, http.StatusOK, d.Modellierung)
		return
	}
	writeJSON(w, http.StatusOK, modellierungAuszug(d.Modellierung, ziel))
}

// zielParameter reads ?ziel= (a target object id, "verbund" or "keins").
// Empty means the whole Verbund in one response (reports, MCP, older
// clients).
func zielParameter(w http.ResponseWriter, r *http.Request) (string, bool) {
	z := r.URL.Query().Get("ziel")
	if z == "" || z == "verbund" || z == "keins" {
		return z, true
	}
	id, err := uuid.Parse(z)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "ziel: Zielobjekt-ID, „verbund“ oder „keins“ erwartet")
		return "", false
	}
	return id.String(), true
}

// modellierungAuszug trims the modelling for the UI of large Verbünde
// (10,000 objects: 54 MB as a whole): every target keeps its categories and
// statistics for the list, but only the selected one ("keins": none)
// carries its entries and implementation. Requirements are needed for
// "add requirement" and are bounded by the catalogues, not the objects.
func modellierungAuszug(m ModellierungResponse, ziel string) ModellierungResponse {
	ziele := make([]CheckZiel, len(m.Ziele))
	for i, z := range m.Ziele {
		if ziel != zielKeyPtr(z.ZielobjektID) {
			z.Eintraege = []CheckEintrag{}
			z.Ausgeschlossen = []CheckAusnahme{}
			z.BausteinAusschluesse = []CheckBausteinAusschluss{}
		}
		ziele[i] = z
	}
	m.Ziele = ziele
	ums := map[string]UmsetzungDTO{}
	if ziel != "keins" {
		praefix := ziel + ":"
		for k, v := range m.Umsetzung {
			if strings.HasPrefix(k, praefix) {
				ums[k] = v
			}
		}
	} else {
		m.Anforderungen = map[uuid.UUID]CheckAnforderung{}
	}
	m.Umsetzung = ums
	return m
}

func zielKeyPtr(id *uuid.UUID) string {
	if id == nil {
		return "verbund"
	}
	return id.String()
}

// handleLadeFehler writes the error response for ladeVerbundDaten; it
// returns true if processing can continue.
func (s *Server) handleLadeFehler(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errAusschnitt):
		writeProblem(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errRegelwerk):
		writeProblem(w, http.StatusForbidden, "Dieses Regelwerk ist für dich in diesem Informationsverbund nicht freigegeben")
	case errors.Is(err, propagation.ErrCycle):
		writeProblem(w, http.StatusConflict, "the dependencies contain a cycle; remove it in the Strukturanalyse")
	default:
		s.internalError(w, r, err)
	}
	return false
}

func (s *Server) ladeVerbundDaten(r *http.Request, vid uuid.UUID) (*VerbundDaten, error) {
	var d *VerbundDaten
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		d, err = ladeVerbundDatenIn(r, q, vid)
		return err
	})
	return d, err
}

// ladeVerbundDatenIn loads and evaluates a Verbund within an open transaction.
func ladeVerbundDatenIn(r *http.Request, q db.Querier, vid uuid.UUID) (*VerbundDaten, error) {
	sc := scope(r)
	var (
		verbund     db.Informationsverbund
		kataloge    []db.Katalog
		anf         []db.ListModellierungsAnforderungenRow
		gruppen     []db.KatalogGruppe
		objekte     []db.Zielobjekt
		edges       []db.Beziehung
		sbRows      []db.Schutzbedarf
		ausnahmen   []db.ModellierungAusnahme
		bausteinAus []db.BausteinAusschluss
		umsetzung   []db.Umsetzung
	)
	err := func() error {
		var err error
		ctx := r.Context()
		if verbund, err = q.GetVerbund(ctx, db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if kataloge, err = verbundKataloge(r, q, sc.TenantID, vid); err != nil {
			return err
		}
		ids := katalogIDs(kataloge)
		if anf, err = q.ListModellierungsAnforderungen(ctx, ids); err != nil {
			return err
		}
		if gruppen, err = q.ListGruppenFuerKataloge(ctx, ids); err != nil {
			return err
		}
		if objekte, err = q.ListZielobjekte(ctx, db.ListZielobjekteParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if edges, err = q.ListBeziehungen(ctx, db.ListBeziehungenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if sbRows, err = q.ListSchutzbedarf(ctx, db.ListSchutzbedarfParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if ausnahmen, err = q.ListAusnahmen(ctx, db.ListAusnahmenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if bausteinAus, err = q.ListBausteinAusschluesse(ctx, db.ListBausteinAusschluesseParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		umsetzung, err = q.ListUmsetzung(ctx, db.ListUmsetzungParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	}()
	if err != nil {
		return nil, err
	}

	// Effective protection requirements feed the "erhöht" rule.
	sb, err := berechneSchutzbedarf(objekte, edges, sbRows)
	if err != nil {
		return nil, err
	}
	schutz := map[uuid.UUID]map[string]int{}
	for _, o := range sb {
		m := map[string]int{}
		for gw, v := range o.Werte {
			if v.Effektiv != nil {
				m[gw] = *v.Effektiv
			}
		}
		schutz[o.ZielobjektID] = m
	}

	// Top-level area of each requirement (e.g. "ARCH Architektur").
	gByID := map[uuid.UUID]db.KatalogGruppe{}
	for _, g := range gruppen {
		gByID[g.ID] = g
	}
	top := func(id pgtype.UUID) (string, string) {
		if !id.Valid {
			return "", ""
		}
		g, ok := gByID[id.Bytes]
		for ok && g.ParentID.Valid {
			g, ok = gByID[g.ParentID.Bytes]
		}
		return g.Kennung, g.Titel
	}

	resp := ModellierungResponse{
		Kataloge: []Katalog{}, Ziele: []CheckZiel{}, Anforderungen: map[uuid.UUID]CheckAnforderung{},
		Umsetzung: map[string]UmsetzungDTO{}, OhneObjekt: []string{}, NichtModelliert: []string{},
		ZusatzKategorien: map[string][]string{}, DefaultKategorien: modellierung.DefaultKategorien,
		BausteinTitel: map[string]string{},
	}
	for _, g := range gruppen {
		if strings.Contains(g.Kennung, ".") {
			resp.BausteinTitel[g.Kennung] = g.Titel
		}
	}
	for typ, ks := range modellierung.ZusatzKategorien {
		resp.ZusatzKategorien[typ] = slices.Clone(ks)
	}
	katTyp := map[uuid.UUID]string{}
	katEigen := map[uuid.UUID]bool{}
	for _, k := range kataloge {
		katTyp[k.ID] = k.Typ
		katEigen[k.ID] = k.TenantID.Valid
	}
	for _, k := range kataloge {
		resp.Kataloge = append(resp.Kataloge, toKatalog(k))
	}
	in := make([]modellierung.Anforderung, 0, len(anf))
	for _, a := range anf {
		var rel map[string]int
		_ = json.Unmarshal(a.Relevanz, &rel)
		kompendium := katTyp[a.KatalogID] == "kompendium"
		// Tenant catalogs (own Bausteine, verinice import) and AISVS are assigned
		// deliberately via categories (like Bausteine), never by fallback.
		eigen := katEigen[a.KatalogID] || katTyp[a.KatalogID] == "aisvs"
		in = append(in, modellierung.Anforderung{
			ID: a.ID.String(), Kategorien: a.ZielobjektKategorien, Niveau: a.Sicherheitsniveau,
			Modalverb: a.Modalverb, Relevanz: rel, OhneFallback: kompendium || eigen,
		})
		if eigen {
			// Imported Bausteine may apply to any modelled object type.
			for _, k := range a.ZielobjektKategorien {
				for typ := range modellierung.DefaultKategorien {
					if !slices.Contains(resp.ZusatzKategorien[typ], k) {
						resp.ZusatzKategorien[typ] = append(resp.ZusatzKategorien[typ], k)
					}
				}
			}
		}
		if kompendium {
			// Offer the Bausteine of a layer for the matching object types.
			for _, k := range a.ZielobjektKategorien {
				for _, typ := range kompendiumTypen(k) {
					if !slices.Contains(resp.ZusatzKategorien[typ], k) {
						resp.ZusatzKategorien[typ] = append(resp.ZusatzKategorien[typ], k)
					}
				}
			}
		}
		bk, bt := top(a.GruppeID)
		resp.Anforderungen[a.ID] = CheckAnforderung{
			KatalogID: a.KatalogID, Kennung: a.Kennung, Titel: a.Titel, Modalverb: a.Modalverb,
			Sicherheitsniveau: a.Sicherheitsniveau, Bereich: bk, BereichTitel: bt,
		}
	}
	objIn := make([]modellierung.Objekt, 0, len(objekte))
	for _, o := range objekte {
		objIn = append(objIn, modellierung.Objekt{
			ID: o.ID.String(), Typ: o.Typ, Kategorien: objektKategorien(o.Attribute), Schutz: schutz[o.ID],
		})
	}
	ausIn := make([]modellierung.Ausnahme, 0, len(ausnahmen))
	ausByKey := map[string]db.ModellierungAusnahme{}
	for _, a := range ausnahmen {
		ziel := modellierung.VerbundZiel
		if a.ZielobjektID.Valid {
			ziel = uuid.UUID(a.ZielobjektID.Bytes).String()
		}
		ausIn = append(ausIn, modellierung.Ausnahme{ZielID: ziel, AnforderungID: a.AnforderungID.String(), Ausgeschlossen: a.Art == "ausgeschlossen"})
		ausByKey[ziel+":"+a.AnforderungID.String()] = a
	}
	// Baustein decisions exclude every requirement of the Baustein for the
	// target, also requirements that come into scope later. A decision per
	// requirement (exclusion or manual addition) takes precedence.
	bausteinVonAnf := map[string]db.BausteinAusschluss{} // ziel:anforderung → decision
	if len(bausteinAus) > 0 {
		jeBaustein := map[string][]uuid.UUID{}
		for _, a := range anf {
			if b := bausteinVon(a.Kennung); b != "" {
				jeBaustein[b] = append(jeBaustein[b], a.ID)
			}
		}
		for _, x := range bausteinAus {
			ziel := modellierung.VerbundZiel
			if x.ZielobjektID.Valid {
				ziel = uuid.UUID(x.ZielobjektID.Bytes).String()
			}
			for _, aid := range jeBaustein[x.Baustein] {
				key := ziel + ":" + aid.String()
				if _, eigen := ausByKey[key]; eigen {
					continue
				}
				ausIn = append(ausIn, modellierung.Ausnahme{ZielID: ziel, AnforderungID: aid.String(), Ausgeschlossen: true})
				bausteinVonAnf[key] = x
			}
		}
	}
	m := modellierung.Berechne(in, objIn, ausIn, verbund.Vorgehensweise)
	resp.OhneObjekt = append(resp.OhneObjekt, m.OhneObjekt...)
	resp.NichtModelliert = append(resp.NichtModelliert, m.NichtModelliert...)

	stat := map[string]string{}
	for _, u := range umsetzung {
		key := zielKey(u.ZielobjektID) + ":" + u.AnforderungID.String()
		stat[key] = u.Status
		resp.Umsetzung[key] = UmsetzungDTO{
			Status: u.Status, Beschreibung: u.Beschreibung, Verantwortlich: u.Verantwortlich, Termin: dateStr(u.Termin),
			Begruendung: u.Begruendung, GeprueftAm: dateStr(u.GeprueftAm), Version: u.Version, UpdatedAt: u.UpdatedAt,
			ZugewiesenAn: u.ZugewiesenAn, UpdateHinweis: u.UpdateHinweis,
		}
	}

	build := func(ziel string, zid *uuid.UUID, kats []string) {
		cz := CheckZiel{ZielobjektID: zid, Kategorien: kats, Eintraege: []CheckEintrag{}, Ausgeschlossen: []CheckAusnahme{}, BausteinAusschluesse: []CheckBausteinAusschluss{}}
		key := ziel
		if ziel == modellierung.VerbundZiel {
			key = "verbund"
		}
		for _, z := range m.Ziele[ziel] {
			aid := uuid.MustParse(z.AnforderungID)
			st := stat[key+":"+z.AnforderungID]
			if st == "" {
				st = "offen"
			}
			e := CheckEintrag{AnforderungID: aid, Grund: string(z.Grund), Kategorie: z.Kategorie, Status: st}
			if z.Grund == modellierung.GrundManuell {
				if a, ok := ausByKey[ziel+":"+z.AnforderungID]; ok {
					e.AusnahmeID = &a.ID
				}
			}
			cz.Eintraege = append(cz.Eintraege, e)
			cz.Statistik.add(st)
			resp.Statistik.add(st)
		}
		for _, aid := range m.Ausgeschlossen[ziel] {
			if x, ok := bausteinVonAnf[ziel+":"+aid]; ok {
				cz.Ausgeschlossen = append(cz.Ausgeschlossen, CheckAusnahme{AusnahmeID: x.ID, AnforderungID: uuid.MustParse(aid),
					Begruendung: "Baustein " + x.Baustein + " nicht relevant: " + x.Begruendung, Baustein: x.Baustein})
				continue
			}
			a := ausByKey[ziel+":"+aid]
			cz.Ausgeschlossen = append(cz.Ausgeschlossen, CheckAusnahme{AusnahmeID: a.ID, AnforderungID: a.AnforderungID, Begruendung: a.Begruendung})
		}
		for _, x := range bausteinAus {
			z := modellierung.VerbundZiel
			if x.ZielobjektID.Valid {
				z = uuid.UUID(x.ZielobjektID.Bytes).String()
			}
			if z == ziel {
				cz.BausteinAusschluesse = append(cz.BausteinAusschluesse, CheckBausteinAusschluss{Baustein: x.Baustein, Begruendung: x.Begruendung,
					Von: x.CreatedBy, Am: x.CreatedAt})
			}
		}
		resp.Ziele = append(resp.Ziele, cz)
	}
	build(modellierung.VerbundZiel, nil, []string{})
	for i, o := range objekte {
		id := o.ID
		build(objIn[i].ID, &id, modellierung.Kategorien(objIn[i])) // objIn follows objekte
	}
	return &VerbundDaten{Verbund: verbund, Objekte: objekte, Beziehungen: edges, Schutzbedarf: sb, Modellierung: resp}, nil
}

// kompendiumTypen maps a Kompendium Baustein (by layer) to object types.
func kompendiumTypen(baustein string) []string {
	switch {
	case strings.HasPrefix(baustein, "APP."):
		return []string{"anwendung"}
	case strings.HasPrefix(baustein, "SYS."):
		return []string{"it_system", "geraet"}
	case strings.HasPrefix(baustein, "IND."):
		return []string{"ics_system", "it_system"}
	case strings.HasPrefix(baustein, "NET."):
		return []string{"netz"}
	case strings.HasPrefix(baustein, "INF."):
		return []string{"raum", "gebaeude"}
	}
	return nil
}

// --- Umsetzung (IT-Grundschutz-Check) --------------------------------------

type umsetzungInput struct {
	ZielobjektID   *uuid.UUID `json:"zielobjektId"`
	AnforderungID  uuid.UUID  `json:"anforderungId"`
	Status         string     `json:"status"`
	Beschreibung   string     `json:"beschreibung"`
	Verantwortlich string     `json:"verantwortlich"`
	Termin         *string    `json:"termin"`
	Begruendung    string     `json:"begruendung"`
	GeprueftAm     *string    `json:"geprueftAm"`
	Version        int32      `json:"version"`
}

func parseDate(s *string) (pgtype.Date, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, *s)
	if err != nil {
		return pgtype.Date{}, errors.New("dates must be YYYY-MM-DD")
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func optUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

var errKeinAnforderungskatalog = errors.New("threat catalogs cannot be used for modelling")

var errAnforderungFremd = errors.New("the requirement does not belong to a catalog of this informationsverbund")

func (s *Server) putUmsetzung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in umsetzungInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	termin, err1 := parseDate(in.Termin)
	geprueft, err2 := parseDate(in.GeprueftAm)
	switch {
	case !slices.Contains(umsetzungsStatus, in.Status):
		writeProblem(w, http.StatusUnprocessableEntity, "status must be offen, ja, teilweise, nein or entbehrlich")
		return
	case in.Status == "entbehrlich" && in.Begruendung == "":
		writeProblem(w, http.StatusUnprocessableEntity, "entbehrlich requires a begruendung")
		return
	case err1 != nil || err2 != nil:
		writeProblem(w, http.StatusUnprocessableEntity, "dates must be YYYY-MM-DD")
		return
	case utf8.RuneCountInString(in.Beschreibung) > 10000 || utf8.RuneCountInString(in.Begruendung) > 4000 ||
		utf8.RuneCountInString(in.Verantwortlich) > 200:
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return
	}
	sc := scope(r)
	p := principal(r)
	var saved db.Umsetzung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		ks, err := schreibbareKataloge(r, q, sc.TenantID, vid)
		if err != nil {
			return err
		}
		okAnf, err := q.AnforderungInKatalogen(r.Context(), db.AnforderungInKatalogenParams{ID: in.AnforderungID, KatalogIds: katalogIDs(ks)})
		if err != nil {
			return err
		}
		if !okAnf {
			return errAnforderungFremd
		}
		if in.Version == 0 {
			saved, err = q.InsertUmsetzung(r.Context(), db.InsertUmsetzungParams{
				TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), AnforderungID: in.AnforderungID,
				Status: in.Status, Beschreibung: in.Beschreibung, Verantwortlich: in.Verantwortlich, Termin: termin,
				Begruendung: in.Begruendung, GeprueftAm: geprueft, CreatedBy: p.Username,
			})
		} else {
			saved, err = q.UpdateUmsetzung(r.Context(), db.UpdateUmsetzungParams{
				Status: in.Status, Beschreibung: in.Beschreibung, Verantwortlich: in.Verantwortlich, Termin: termin,
				Begruendung: in.Begruendung, GeprueftAm: geprueft, TenantID: sc.TenantID, VerbundID: vid,
				ZielobjektID: optUUID(in.ZielobjektID), AnforderungID: in.AnforderungID, Version: in.Version,
			})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errAnforderungFremd):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "umsetzung was modified by someone else; reload and retry")
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, UmsetzungDTO{
			Status: saved.Status, Beschreibung: saved.Beschreibung, Verantwortlich: saved.Verantwortlich,
			Termin: dateStr(saved.Termin), Begruendung: saved.Begruendung, GeprueftAm: dateStr(saved.GeprueftAm),
			Version: saved.Version, UpdatedAt: saved.UpdatedAt, ZugewiesenAn: saved.ZugewiesenAn, UpdateHinweis: saved.UpdateHinweis,
		})
	}
}

const maxBulk = 2000

func (s *Server) bulkUmsetzung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status      string `json:"status"`
		Begruendung string `json:"begruendung"`
		Eintraege   []struct {
			ZielobjektID  *uuid.UUID `json:"zielobjektId"`
			AnforderungID uuid.UUID  `json:"anforderungId"`
		} `json:"eintraege"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	switch {
	case !slices.Contains(umsetzungsStatus, in.Status):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid status")
		return
	case in.Status == "entbehrlich" && in.Begruendung == "":
		writeProblem(w, http.StatusUnprocessableEntity, "entbehrlich requires a begruendung")
		return
	case len(in.Eintraege) == 0 || len(in.Eintraege) > maxBulk:
		writeProblem(w, http.StatusUnprocessableEntity, "between 1 and 2000 entries")
		return
	case utf8.RuneCountInString(in.Begruendung) > 4000:
		writeProblem(w, http.StatusUnprocessableEntity, "begruendung too long")
		return
	}
	sc := scope(r)
	p := principal(r)
	n := 0
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		ks, err := schreibbareKataloge(r, q, sc.TenantID, vid)
		if err != nil {
			return err
		}
		ids := katalogIDs(ks)
		for _, e := range in.Eintraege {
			okAnf, err := q.AnforderungInKatalogen(r.Context(), db.AnforderungInKatalogenParams{ID: e.AnforderungID, KatalogIds: ids})
			if err != nil {
				return err
			}
			if !okAnf {
				return errAnforderungFremd
			}
			if _, err := q.BulkStatusUmsetzung(r.Context(), db.BulkStatusUmsetzungParams{
				TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(e.ZielobjektID), AnforderungID: e.AnforderungID,
				Status: in.Status, Begruendung: in.Begruendung, CreatedBy: p.Username,
			}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errAnforderungFremd):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int{"aktualisiert": n})
	}
}

// --- Ausnahmen der Modellierung -------------------------------------------

func (s *Server) createAusnahme(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		ZielobjektID  *uuid.UUID `json:"zielobjektId"`
		AnforderungID uuid.UUID  `json:"anforderungId"`
		Art           string     `json:"art"`
		Begruendung   string     `json:"begruendung"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	if in.Art != "ausgeschlossen" && in.Art != "hinzugefuegt" {
		writeProblem(w, http.StatusUnprocessableEntity, "art must be ausgeschlossen or hinzugefuegt")
		return
	}
	if in.Begruendung == "" || utf8.RuneCountInString(in.Begruendung) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "begruendung is required (max. 4000 characters)")
		return
	}
	sc := scope(r)
	p := principal(r)
	var a db.ModellierungAusnahme
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		ks, err := schreibbareKataloge(r, q, sc.TenantID, vid)
		if err != nil {
			return err
		}
		okAnf, err := q.AnforderungInKatalogen(r.Context(), db.AnforderungInKatalogenParams{ID: in.AnforderungID, KatalogIds: katalogIDs(ks)})
		if err != nil {
			return err
		}
		if !okAnf {
			return errAnforderungFremd
		}
		a, err = q.CreateAusnahme(r.Context(), db.CreateAusnahmeParams{
			TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), AnforderungID: in.AnforderungID,
			Art: in.Art, Begruendung: in.Begruendung, CreatedBy: p.Username,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errAnforderungFremd):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "an exception for this requirement already exists")
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"id": a.ID, "art": a.Art})
	}
}

func (s *Server) deleteAusnahme(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteAusnahme(r.Context(), db.DeleteAusnahmeParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "ausnahme not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Kataloge eines Verbunds -------------------------------------------------

func (s *Server) putVerbundKataloge(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		KatalogIDs []uuid.UUID `json:"katalogIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.KatalogIDs) == 0 || len(in.KatalogIDs) > 20 {
		writeProblem(w, http.StatusUnprocessableEntity, "between 1 and 20 catalogs")
		return
	}
	sc := scope(r)
	p := principal(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		for _, kid := range in.KatalogIDs {
			// GetKatalog is RLS-filtered: only system or own catalogs are visible.
			k, err := q.GetKatalog(r.Context(), kid)
			if err != nil {
				return err
			}
			if k.Typ == "gefaehrdungen" {
				return errKeinAnforderungskatalog
			}
		}
		current, err := q.ListVerbundKataloge(r.Context(), db.ListVerbundKatalogeParams{TenantID: sc.TenantID, VerbundID: vid})
		if err != nil {
			return err
		}
		for _, k := range current {
			if !slices.Contains(in.KatalogIDs, k.ID) {
				if _, err := q.RemoveVerbundKatalog(r.Context(), db.RemoveVerbundKatalogParams{TenantID: sc.TenantID, VerbundID: vid, KatalogID: k.ID}); err != nil {
					return err
				}
			}
		}
		for _, kid := range in.KatalogIDs {
			if err := q.AddVerbundKatalog(r.Context(), db.AddVerbundKatalogParams{TenantID: sc.TenantID, VerbundID: vid, KatalogID: kid, CreatedBy: p.Username}); err != nil {
				return err
			}
		}
		return vorgehensweiseAngleichen(r, q, sc.TenantID, vid)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "informationsverbund or katalog not found")
		return
	}
	if errors.Is(err, errKeinAnforderungskatalog) {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
