package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
	"github.com/jannikloehr/grisma/backend/internal/importer/oscalssp"
	"github.com/jannikloehr/grisma/backend/internal/importer/veo"
	"github.com/jannikloehr/grisma/backend/internal/importer/vna"
	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

const maxVNA = 64 << 20

// ImportErgebnis is returned for preview (dry run) and execution.
type ImportErgebnis struct {
	Probelauf bool            `json:"probelauf"`
	Katalog   *Katalog        `json:"katalog"` // Kompendium used to match requirements
	Verbuende []ImportVerbund `json:"verbuende"`
	Warnungen []string        `json:"warnungen"`
}

type ImportVerbund struct {
	ID                      *uuid.UUID     `json:"id,omitempty"` // set after execution
	Name                    string         `json:"name"`
	Objekte                 map[string]int `json:"objekte"` // by type
	Beziehungen             int            `json:"beziehungen"`
	BeziehungenVerworfen    int            `json:"beziehungenVerworfen"`
	Schutzbedarfe           int            `json:"schutzbedarfe"`
	Bausteine               int            `json:"bausteine"`
	Anforderungen           int            `json:"anforderungen"`
	AnforderungenZugeordnet int            `json:"anforderungenZugeordnet"`
	EigenerKatalog          string         `json:"eigenerKatalog,omitempty"` // tenant catalog for Bausteine unknown to the Kompendium
	EigeneBausteine         int            `json:"eigeneBausteine"`
	EigeneAnforderungen     int            `json:"eigeneAnforderungen"`
	GenutzteKataloge        []string       `json:"genutzteKataloge"` // existing own catalogs reused
	Hinzugefuegt            int            `json:"hinzugefuegt"`     // verinice modelling kept as manual additions
	Risiken                 int            `json:"risiken"`
	Gefaehrdungen           int            `json:"gefaehrdungen"` // own threats (e.g. KI) as a threat list
	Status                  map[string]int `json:"status"`
}

// importVNA handles POST /import/vna?probelauf=true|false (multipart field "datei").
func (s *Server) importVNA(w http.ResponseWriter, r *http.Request) {
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, maxVNA+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "upload must be multipart/form-data with field 'datei' (max. 64 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing file field 'datei'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxVNA+1))
	if err != nil || len(data) > maxVNA {
		writeProblem(w, http.StatusRequestEntityTooLarge, "file too large (max. 64 MB)")
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "not a verinice archive (ZIP expected)")
		return
	}
	archive, err := vna.Read(zr, vna.DefaultLimits)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.importPlan(w, r, vna.BuildPlan(archive), probelauf, "verinice", hdr.Filename, len(data))
}

// importPlan writes an import plan (VNA, veo) in one transaction; in a dry
// run the transaction is rolled back.
func (s *Server) importPlan(w http.ResponseWriter, r *http.Request, plan *vna.Plan, probelauf bool, quelle, datei string, groesse int) {
	s.importPlanMit(w, r, plan, probelauf, quelle, datei, groesse, false)
}

func (s *Server) importPlanMit(w http.ResponseWriter, r *http.Request, plan *vna.Plan, probelauf bool, quelle, datei string, groesse int, alleKataloge bool) {
	sc := scope(r)
	sc.Reason = truncate("Import aus "+quelle+" ("+datei+")", maxReasonLen)
	p := principal(r)
	res := ImportErgebnis{Probelauf: probelauf, Verbuende: []ImportVerbund{}, Warnungen: plan.Warnungen}
	errRollback := errors.New("dry run")
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		imp := &vnaImporter{r: r, q: q, sc: sc, user: p.Username, res: &res, quelle: quelle, alleKataloge: alleKataloge}
		if err := imp.ladeKatalog(); err != nil {
			return err
		}
		for _, v := range plan.Verbuende {
			if err := imp.verbund(v, probelauf); err != nil {
				return err
			}
		}
		if probelauf {
			return errRollback // nothing is written
		}
		return nil
	})
	if err != nil && !errors.Is(err, errRollback) {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "import_"+strings.ReplaceAll(quelle, ".", "_"), "sub", sc.ActorSub, "tenant", sc.TenantID, "probelauf", probelauf,
		"datei", datei, "bytes", groesse, "request_id", middleware.GetReqID(r.Context()))
	sort.Strings(res.Warnungen)
	writeJSON(w, http.StatusOK, res)
}

// importVeo handles POST /import/veo?probelauf=true|false (multipart "datei":
// unit export of verinice.veo as JSON or ZIP).
func (s *Server) importVeo(w http.ResponseWriter, r *http.Request) {
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, maxVNA+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "upload must be multipart/form-data with field 'datei' (max. 64 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing file field 'datei'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxVNA+1))
	if err != nil || len(data) > maxVNA {
		writeProblem(w, http.StatusRequestEntityTooLarge, "file too large (max. 64 MB)")
		return
	}
	d, err := veo.Read(data)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, strings.TrimPrefix(err.Error(), "veo: "))
		return
	}
	s.importPlan(w, r, veo.BuildPlan(d), probelauf, "verinice.veo", hdr.Filename, len(data))
}

type modellPaar struct {
	ziel *uuid.UUID
	anf  uuid.UUID
}

type vnaImporter struct {
	r             *http.Request
	q             db.Querier
	sc            store.Scope
	user          string
	res           *ImportErgebnis
	quelle        string
	alleKataloge  bool // also match system catalogs (Grundschutz++, NIS2, DORA), e.g. for OSCAL
	komp          *db.Katalog
	anf           map[string]uuid.UUID    // Kennung → requirement id (Kompendium)
	gruppen       map[string]string       // Baustein Kennung → Kategorie ("APP.1.1 Office-Produkte")
	anfKatalog    map[uuid.UUID]uuid.UUID // requirement → catalog
	gruppeKatalog map[string]uuid.UUID    // Baustein Kennung → catalog
	eigene        map[uuid.UUID]db.Katalog
	genutzt       map[uuid.UUID]bool // catalogs used by the current Verbund
	neuerKatalog  *db.Katalog        // own catalog created for the current Verbund
	paare         []modellPaar       // requirements modelled in verinice (per Verbund)
}

// ladeKatalog builds the lookup of known Bausteine and requirements: the
// Kompendium first, then the tenant's current own catalogs (e.g. A5, AIC4 or
// Bausteine from an earlier verinice import), so that they are reused and
// not created again.
func (imp *vnaImporter) ladeKatalog() error {
	ctx := imp.r.Context()
	imp.anf, imp.gruppen = map[string]uuid.UUID{}, map[string]string{}
	imp.anfKatalog, imp.gruppeKatalog = map[uuid.UUID]uuid.UUID{}, map[string]uuid.UUID{}
	var ids []uuid.UUID
	k, err := imp.q.AktuellerKatalogNachTyp(ctx, "kompendium")
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		imp.res.Warnungen = append(imp.res.Warnungen,
			"Das IT-Grundschutz-Kompendium ist nicht importiert: Kompendium-Bausteine werden als eigene Bausteine angelegt (grc import-kompendium).")
	case err != nil:
		return err
	default:
		imp.komp = &k
		kat := toKatalog(k)
		imp.res.Katalog = &kat
		ids = append(ids, k.ID)
	}
	alle, err := imp.q.ListKataloge(ctx)
	if err != nil {
		return err
	}
	imp.eigene = map[uuid.UUID]db.Katalog{}
	for _, c := range alle {
		if c.Aktuell && c.Typ != "gefaehrdungen" && c.Typ != "kompendium" && (c.TenantID.Valid || imp.alleKataloge) {
			ids = append(ids, c.ID)
			imp.eigene[c.ID] = c
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := imp.q.ListModellierungsAnforderungen(ctx, ids)
	if err != nil {
		return err
	}
	gs, err := imp.q.ListGruppenFuerKataloge(ctx, ids)
	if err != nil {
		return err
	}
	gruppe := map[uuid.UUID]db.KatalogGruppe{}
	for _, g := range gs {
		gruppe[g.ID] = g
	}
	top := func(id uuid.UUID) db.KatalogGruppe {
		g := gruppe[id]
		for i := 0; g.ParentID.Valid && i < 20; i++ {
			g = gruppe[uuid.UUID(g.ParentID.Bytes)]
		}
		return g
	}
	// Category of a Baustein in an own catalog: only if its requirements are
	// modelled by Baustein (catalog imported "als Bausteine").
	kategorieGenutzt := map[string]bool{}
	// Order: Kompendium, then own catalogs (most recent first, as listed).
	rang := map[uuid.UUID]int{}
	for i, id := range ids {
		rang[id] = i
	}
	slices.SortStableFunc(rows, func(a, b db.ListModellierungsAnforderungenRow) int { return rang[a.KatalogID] - rang[b.KatalogID] })
	for _, a := range rows {
		if _, dup := imp.anf[a.Kennung]; !dup {
			imp.anf[a.Kennung] = a.ID
			imp.anfKatalog[a.ID] = a.KatalogID
		}
		for _, kat := range a.ZielobjektKategorien {
			kategorieGenutzt[a.KatalogID.String()+"|"+kat] = true
		}
	}
	slices.SortStableFunc(gs, func(a, b db.KatalogGruppe) int { return rang[a.KatalogID] - rang[b.KatalogID] })
	for _, g := range gs {
		if _, dup := imp.gruppen[g.Kennung]; dup {
			continue
		}
		kat := catalog.KompendiumKategorie(g.Kennung, g.Titel)
		if _, eigen := imp.eigene[g.KatalogID]; eigen {
			t := top(g.ID)
			kat = catalog.KompendiumKategorie(t.Kennung, t.Titel)
			if !kategorieGenutzt[g.KatalogID.String()+"|"+kat] {
				kat = "" // modelled via target objects of the requirements
			}
		}
		imp.gruppen[g.Kennung] = kat
		imp.gruppeKatalog[g.Kennung] = g.KatalogID
	}
	return nil
}

// eigeneKatalogeAnhaengen assigns the reused own catalogs to the Verbund.
func (imp *vnaImporter) eigeneKatalogeAnhaengen(vid uuid.UUID, out *ImportVerbund) error {
	ids := make([]uuid.UUID, 0, len(imp.genutzt))
	for id := range imp.genutzt {
		if _, eigen := imp.eigene[id]; eigen {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(imp.eigene[a].Titel, imp.eigene[b].Titel) })
	for _, id := range ids {
		if imp.eigene[id].Titel == out.EigenerKatalog { // created for this Verbund, not reused
			continue
		}
		if err := imp.q.AddVerbundKatalog(imp.r.Context(), db.AddVerbundKatalogParams{TenantID: imp.sc.TenantID, VerbundID: vid, KatalogID: id, CreatedBy: imp.user}); err != nil {
			return err
		}
		out.GenutzteKataloge = append(out.GenutzteKataloge, imp.eigene[id].Titel)
	}
	return nil
}

func (imp *vnaImporter) verbund(pv vna.PlanVerbund, probelauf bool) error {
	ctx := imp.r.Context()
	out := ImportVerbund{Name: pv.Name, Objekte: map[string]int{}, Status: map[string]int{}, GenutzteKataloge: []string{}}
	name := truncateRunes(strings.TrimSpace(pv.Name), 200)
	if name == "" {
		name = "Importierter Informationsverbund"
	}
	v, err := imp.q.CreateVerbund(ctx, db.CreateVerbundParams{
		TenantID: imp.sc.TenantID, Name: name, Beschreibung: truncateRunes(pv.Beschreibung, 10000),
		Vorgehensweise: cmpOr(pv.Vorgehensweise, "standard"), CreatedBy: imp.user,
	})
	if err != nil {
		return err
	}
	if !probelauf {
		out.ID = &v.ID
	}
	if imp.komp != nil {
		if err := imp.q.AddVerbundKatalog(ctx, db.AddVerbundKatalogParams{TenantID: imp.sc.TenantID, VerbundID: v.ID, KatalogID: imp.komp.ID, CreatedBy: imp.user}); err != nil {
			return err
		}
	}
	// Bausteine/requirements that neither the Kompendium nor an existing own
	// catalog know go into a new tenant catalog; later Verbünde of the same
	// import reuse it.
	imp.paare = nil
	imp.genutzt = map[uuid.UUID]bool{}
	imp.neuerKatalog = nil
	if err := imp.eigenerKatalog(pv, v, &out); err != nil {
		return err
	}
	if err := imp.eigeneGefaehrdungen(pv, v, &out); err != nil {
		return err
	}

	ids := map[string]uuid.UUID{}
	typen := map[string]string{}
	kuerzel := map[string]bool{}
	for _, o := range pv.Objekte {
		t, _ := registry.ObjekttypByKey(o.Typ)
		k := truncateRunes(o.Kuerzel, 30)
		if k == "" || kuerzel[k] {
			n, err := imp.q.NextKuerzelNumber(ctx, db.NextKuerzelNumberParams{Prefix: t.Prefix, TenantID: imp.sc.TenantID, VerbundID: v.ID})
			if err != nil {
				return err
			}
			k = fmt.Sprintf("%s-%03d", t.Prefix, n+1)
		}
		kuerzel[k] = true
		var kats []string
		for _, b := range o.Bausteine {
			out.Bausteine++
			if kid, ok := imp.gruppeKatalog[b.Kennung]; ok {
				imp.genutzt[kid] = true
			}
			if kat, ok := imp.gruppen[b.Kennung]; ok && kat != "" {
				kats = append(kats, kat)
			}
		}
		attr, _ := json.Marshal(map[string]any{"kategorien": nonNilStr(kats), "verinice": map[string]string{"extId": o.ExtID}})
		z, err := imp.q.CreateZielobjektImport(ctx, db.CreateZielobjektImportParams{
			TenantID: imp.sc.TenantID, VerbundID: v.ID, Typ: o.Typ, Kuerzel: k, Name: truncateRunes(o.Name, 200),
			Beschreibung: truncateRunes(o.Beschreibung, 10000), Anzahl: int32(max(1, o.Anzahl)), Attribute: attr,
			ExternalID: pgtype.Text{String: o.ExtID, Valid: o.ExtID != ""}, CreatedBy: imp.user,
		})
		if err != nil {
			return fmt.Errorf("zielobjekt %q: %w", o.Name, err)
		}
		ids[o.ExtID] = z.ID
		typen[o.ExtID] = o.Typ
		out.Objekte[o.Typ]++

		// Schutzbedarf: only store decisions that differ from the default.
		for gw, ps := range o.Schutzbedarf {
			if ps.Methode == string(defaultMethode(o.Typ)) && ps.Wert == nil && ps.Begruendung == "" {
				continue
			}
			wert := pgtype.Int2{}
			if ps.Wert != nil {
				wert = pgtype.Int2{Int16: int16(*ps.Wert), Valid: true}
			}
			if _, err := imp.q.UpsertSchutzbedarf(ctx, db.UpsertSchutzbedarfParams{
				TenantID: imp.sc.TenantID, Grundwert: gw, Methode: ps.Methode, Wert: wert,
				Begruendung: truncateRunes(ps.Begruendung, 4000), CreatedBy: imp.user, ZielobjektID: z.ID,
			}); err != nil {
				return err
			}
			out.Schutzbedarfe++
		}
		if err := imp.umsetzung(v.ID, &z.ID, o.Umsetzung, &out); err != nil {
			return err
		}
	}
	out.Bausteine += len(pv.Bausteine)
	if err := imp.umsetzung(v.ID, nil, pv.Umsetzung, &out); err != nil {
		return err
	}

	// Relations: validated against the registry; inheritance cycles are skipped.
	vererbung := registry.VererbungTypen()
	for _, b := range pv.Beziehungen {
		qid, ok1 := ids[b.QuelleExtID]
		zid, ok2 := ids[b.ZielExtID]
		bt, ok3 := registry.BeziehungstypByKey(b.Typ)
		if !ok1 || !ok2 || !ok3 || !bt.Allowed(typen[b.QuelleExtID], typen[b.ZielExtID]) {
			out.BeziehungenVerworfen++
			continue
		}
		if bt.Vererbung {
			cyc, err := imp.q.WouldCreateCycle(ctx, db.WouldCreateCycleParams{QuelleID: qid, ZielID: zid, TenantID: imp.sc.TenantID, Typen: vererbung})
			if err != nil {
				return err
			}
			if cyc {
				out.BeziehungenVerworfen++
				continue
			}
		}
		if _, err := imp.q.CreateBeziehung(ctx, db.CreateBeziehungParams{
			TenantID: imp.sc.TenantID, VerbundID: v.ID, QuelleID: qid, ZielID: zid, Typ: bt.Key,
			Beschreibung: "", Attribute: json.RawMessage("{}"), CreatedBy: imp.user,
		}); err != nil {
			return err
		}
		out.Beziehungen++
	}
	for _, b := range pv.Bausteine {
		if kid, ok := imp.gruppeKatalog[b.Kennung]; ok {
			imp.genutzt[kid] = true
		}
	}
	if err := imp.risiken(v.ID, pv.Risiken, ids, &out); err != nil {
		return err
	}
	if err := imp.eigeneKatalogeAnhaengen(v.ID, &out); err != nil {
		return err
	}
	if err := imp.modellierungUebernehmen(v.ID, &out); err != nil {
		return err
	}
	if out.BeziehungenVerworfen > 0 {
		imp.res.Warnungen = append(imp.res.Warnungen, fmt.Sprintf("%s: %d Beziehungen passen nicht zum Beziehungsmodell bzw. würden einen Zyklus bilden und wurden nicht übernommen", pv.Name, out.BeziehungenVerworfen))
	}
	if n := out.Anforderungen - out.AnforderungenZugeordnet; n > 0 {
		imp.res.Warnungen = append(imp.res.Warnungen, fmt.Sprintf("%s: %d Anforderungen ohne Kennung bzw. ohne Zuordnung wurden nicht übernommen", pv.Name, n))
	}
	if out.EigeneAnforderungen > 0 {
		imp.res.Warnungen = append(imp.res.Warnungen, fmt.Sprintf("%s: %d Anforderungen (davon %d eigene Bausteine) sind nicht im Kompendium enthalten und werden im Katalog „%s“ angelegt", pv.Name, out.EigeneAnforderungen, out.EigeneBausteine, out.EigenerKatalog))
	}
	imp.res.Verbuende = append(imp.res.Verbuende, out)
	return nil
}

// eigenerKatalog creates a tenant catalog (typ "verinice") with the Bausteine
// and requirements of the archive that the Kompendium does not contain, e.g.
// user-defined Bausteine. Their texts come from the archive.
func (imp *vnaImporter) eigenerKatalog(pv vna.PlanVerbund, v db.Informationsverbund, out *ImportVerbund) error {
	ctx := imp.r.Context()
	type baustein struct {
		kennung, titel, kategorie string
		known                     bool
		anf                       []vna.PlanUmsetzung
	}
	var reihenfolge []string
	bausteine := map[string]*baustein{}
	// Known Bausteine are kept as well: requirements missing in the
	// Kompendium edition (e.g. newer ones) are added under the same category.
	add := func(b vna.PlanBaustein, aufObjekt bool) {
		kat, known := imp.gruppen[b.Kennung]
		x, ok := bausteine[b.Kennung]
		if !ok {
			x = &baustein{kennung: b.Kennung, titel: firstNonEmptyStr(b.Titel, b.Kennung), known: known, kategorie: kat}
			bausteine[b.Kennung] = x
			reihenfolge = append(reihenfolge, b.Kennung)
		}
		if aufObjekt && !known {
			x.kategorie = catalog.KompendiumKategorie(x.kennung, x.titel)
		}
	}
	sonstige := vna.PlanBaustein{Kennung: "SONSTIGE", Titel: "Anforderungen ohne Baustein"}
	collect := func(us []vna.PlanUmsetzung, aufObjekt bool) {
		for _, u := range us {
			if _, known := imp.anf[u.Kennung]; known {
				continue
			}
			key := u.Baustein
			if key == "" {
				key = sonstige.Kennung
				add(sonstige, false)
			}
			if b, ok := bausteine[key]; ok {
				b.anf = append(b.anf, u)
			}
		}
	}
	for _, b := range pv.Bausteine {
		add(b, false)
	}
	collect(pv.Umsetzung, false)
	for _, o := range pv.Objekte {
		for _, b := range o.Bausteine {
			add(b, true)
		}
	}
	for _, o := range pv.Objekte {
		collect(o.Umsetzung, true)
	}
	needed := false
	for _, b := range bausteine {
		needed = needed || !b.known || len(b.anf) > 0
	}
	if !needed {
		return nil
	}
	tenant := pgtype.Text{String: imp.sc.TenantID, Valid: true}
	titel := truncateRunes("Eigene Bausteine aus "+imp.quelleName()+" – "+v.Name, 200)
	meta, _ := json.Marshal(map[string]string{"herkunft": imp.quelleName() + "-Import", "verbund": v.ID.String()})
	k, err := imp.q.CreateEigenerKatalog(ctx, db.CreateEigenerKatalogParams{
		TenantID: tenant, Kuerzel: "VERINICE", Titel: titel, Version: v.ID.String()[:8] + " " + time.Now().Format("2006-01-02 15:04"),
		Typ: "verinice", Quelle: "Import aus " + imp.quelleName(), Metadata: meta,
	})
	if err != nil {
		return err
	}
	imp.eigene[k.ID] = k
	imp.neuerKatalog = &k
	out.EigenerKatalog = titel
	niveau := map[string][2]string{"B": {"MUSS", "basis"}, "S": {"SOLLTE", "standard"}, "H": {"SOLLTE", "erhöht"}, "": {"SOLLTE", "standard"}}
	sort := 0
	for _, key := range reihenfolge {
		b := bausteine[key]
		if len(b.anf) == 0 && (b.known || b.kennung == sonstige.Kennung) {
			continue
		}
		sort++
		gid, err := imp.q.CreateEigeneGruppe(ctx, db.CreateEigeneGruppeParams{
			KatalogID: k.ID, TenantID: tenant, Kennung: truncateRunes(b.kennung, 100), Titel: truncateRunes(b.titel, 300), Sort: int32(sort),
		})
		if err != nil {
			return err
		}
		if !b.known {
			out.EigeneBausteine++
			imp.gruppen[b.kennung] = b.kategorie
			imp.gruppeKatalog[b.kennung] = k.ID
		}
		kats := []string{}
		if b.kategorie != "" {
			kats = []string{b.kategorie}
		}
		for _, u := range b.anf {
			if _, dup := imp.anf[u.Kennung]; dup {
				continue
			}
			sort++
			n := niveau[u.Kategorie]
			aid, err := imp.q.CreateEigeneAnforderung(ctx, db.CreateEigeneAnforderungParams{
				Params: json.RawMessage("[]"), Props: json.RawMessage("{}"),
				KatalogID: k.ID, TenantID: tenant, GruppeID: pgtype.UUID{Bytes: gid, Valid: true},
				Kennung: truncateRunes(u.Kennung, 100), Titel: truncateRunes(firstNonEmptyStr(u.Titel, u.Kennung), 500),
				Text: truncateRunes(u.Text, 20000), Modalverb: n[0], Sicherheitsniveau: n[1], ZielobjektKategorien: kats, Sort: int32(sort),
				Relevanz: json.RawMessage("{}"), Gefaehrdungen: []string{}, Tags: []string{},
			})
			if err != nil {
				return fmt.Errorf("anforderung %q: %w", u.Kennung, err)
			}
			imp.anf[u.Kennung] = aid
			imp.anfKatalog[aid] = k.ID
			out.EigeneAnforderungen++
		}
	}
	if err := imp.q.SetKatalogAnzahl(ctx, db.SetKatalogAnzahlParams{ID: k.ID, TenantID: imp.sc.TenantID}); err != nil {
		return err
	}
	return imp.q.AddVerbundKatalog(ctx, db.AddVerbundKatalogParams{TenantID: imp.sc.TenantID, VerbundID: v.ID, KatalogID: k.ID, CreatedBy: imp.user})
}

// modellierungUebernehmen keeps the modelling decided in verinice: every
// requirement modelled there that Grisma's rules do not assign (e.g. "erhöht"
// requirements without a recorded protection requirement) is added as a
// justified manual addition, so no imported implementation status is hidden.
func (imp *vnaImporter) modellierungUebernehmen(vid uuid.UUID, out *ImportVerbund) error {
	d, err := ladeVerbundDatenIn(imp.r, imp.q, vid)
	if err != nil {
		return err
	}
	modelliert := map[string]bool{}
	for _, z := range d.Modellierung.Ziele {
		key := "verbund"
		if z.ZielobjektID != nil {
			key = z.ZielobjektID.String()
		}
		for _, e := range z.Eintraege {
			modelliert[key+":"+e.AnforderungID.String()] = true
		}
	}
	for _, p := range imp.paare {
		key := "verbund"
		if p.ziel != nil {
			key = p.ziel.String()
		}
		if modelliert[key+":"+p.anf.String()] {
			continue
		}
		modelliert[key+":"+p.anf.String()] = true
		if _, err := imp.q.CreateAusnahme(imp.r.Context(), db.CreateAusnahmeParams{
			TenantID: imp.sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(p.ziel), AnforderungID: p.anf,
			Art: "hinzugefuegt", Begruendung: "In " + imp.quelleName() + " modelliert (Import).", CreatedBy: imp.user,
		}); err != nil {
			return err
		}
		out.Hinzugefuegt++
	}
	return nil
}

func (imp *vnaImporter) umsetzung(vid uuid.UUID, zid *uuid.UUID, us []vna.PlanUmsetzung, out *ImportVerbund) error {
	ctx := imp.r.Context()
	seen := map[uuid.UUID]bool{}
	for _, u := range us {
		out.Anforderungen++
		aid, ok := imp.anf[u.Kennung]
		if !ok {
			continue
		}
		if kid, ok := imp.anfKatalog[aid]; ok {
			imp.genutzt[kid] = true
		}
		out.AnforderungenZugeordnet++
		if seen[aid] {
			continue
		}
		seen[aid] = true
		imp.paare = append(imp.paare, modellPaar{ziel: zid, anf: aid})
		out.Status[u.Status]++
		if u.Status == "offen" && u.Beschreibung == "" {
			continue // nothing to store
		}
		begr := ""
		if u.Status == "entbehrlich" {
			begr = firstNonEmptyStr(u.Beschreibung, "Aus "+imp.quelleName()+" übernommen (dort als entbehrlich gekennzeichnet).")
		}
		termin := pgtype.Date{}
		if u.Termin != nil {
			termin, _ = parseDate(u.Termin)
		}
		if _, err := imp.q.InsertUmsetzung(ctx, db.InsertUmsetzungParams{
			TenantID: imp.sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(zid), AnforderungID: aid, Status: u.Status,
			Beschreibung: truncateRunes(u.Beschreibung, 10000), Verantwortlich: "", Termin: termin,
			Begruendung: truncateRunes(begr, 4000), CreatedBy: imp.user,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func nonNilStr(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// risiken stores the assessed threats of the source (validated like input
// in the risk analysis).
func (imp *vnaImporter) risiken(vid uuid.UUID, rs []vna.PlanRisiko, ids map[string]uuid.UUID, out *ImportVerbund) error {
	seen := map[string]bool{}
	markiert := map[uuid.UUID]bool{}
	for _, x := range rs {
		var zid *uuid.UUID
		if x.ObjektExtID != "" {
			id, ok := ids[x.ObjektExtID]
			if !ok {
				continue
			}
			zid = &id
		}
		in := risikoInput{ZielobjektID: zid, Gefaehrdung: x.Gefaehrdung, Titel: x.Titel, Haeufigkeit: x.Haeufigkeit, Auswirkung: x.Auswirkung,
			Behandlung: x.Behandlung, Begruendung: x.Begruendung, HaeufigkeitRest: x.HaeufigkeitRest, AuswirkungRest: x.AuswirkungRest}
		key := fmt.Sprint(zid, "|", x.Gefaehrdung)
		if seen[key] || in.validate() != "" {
			continue
		}
		seen[key] = true
		// verinice repeats a threat under several Bausteine of an object:
		// take the assessed occurrence, not the first one.
		if !bewertetRisiko(x) {
			for _, y := range rs {
				if y.ObjektExtID == x.ObjektExtID && y.Gefaehrdung == x.Gefaehrdung && bewertetRisiko(y) {
					in = risikoInput{ZielobjektID: zid, Gefaehrdung: y.Gefaehrdung, Titel: y.Titel, Haeufigkeit: y.Haeufigkeit, Auswirkung: y.Auswirkung,
						Behandlung: y.Behandlung, Begruendung: y.Begruendung, HaeufigkeitRest: y.HaeufigkeitRest, AuswirkungRest: y.AuswirkungRest}
					if in.validate() != "" {
						continue
					}
					break
				}
			}
		}
		h, _ := stufe(in.Haeufigkeit)
		a, _ := stufe(in.Auswirkung)
		hr, _ := stufe(in.HaeufigkeitRest)
		ar, _ := stufe(in.AuswirkungRest)
		if _, err := imp.q.InsertRisiko(imp.r.Context(), db.InsertRisikoParams{TenantID: imp.sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(zid),
			Gefaehrdung: in.Gefaehrdung, Titel: truncateRunes(in.Titel, 300), Grundwerte: []string{}, Haeufigkeit: h, Auswirkung: a,
			Behandlung: in.Behandlung, AnforderungIds: []uuid.UUID{}, HaeufigkeitRest: hr, AuswirkungRest: ar,
			Begruendung: truncateRunes(in.Begruendung, 4000), CreatedBy: imp.user}); err != nil {
			return err
		}
		out.Risiken++
		// Objects with own threats need a risk analysis even at normal
		// protection needs (BSI 200-3: threats beyond the Kompendium).
		if zid != nil && !reElementarGef.MatchString(x.Gefaehrdung) && !markiert[*zid] {
			markiert[*zid] = true
			if _, err := imp.q.UpsertRisikoObjekt(imp.r.Context(), db.UpsertRisikoObjektParams{TenantID: imp.sc.TenantID, VerbundID: vid,
				ZielobjektID: *zid, Erforderlich: true, Begruendung: "Zusätzliche Gefährdungen über die elementaren hinaus aus " + imp.quelleName(),
				CreatedBy: imp.user}); err != nil {
				return err
			}
		}
	}
	return nil
}

var reElementarGef = regexp.MustCompile(`^G 0\.\d+$`)

func bewertetRisiko(x vna.PlanRisiko) bool {
	return x.Haeufigkeit != nil || x.Auswirkung != nil || (x.Behandlung != "" && x.Behandlung != "offen")
}

// eigeneGefaehrdungen stores the threats of the Verbund that the elementary
// threats do not cover (e.g. KI-G 0.1 from the A5 catalog) as a threat list,
// bound to the own catalog of this import if there is one.
func (imp *vnaImporter) eigeneGefaehrdungen(pv vna.PlanVerbund, v db.Informationsverbund, out *ImportVerbund) error {
	if len(pv.Gefaehrdungen) == 0 {
		return nil
	}
	gs := make([]catalog.Gefaehrdung, 0, len(pv.Gefaehrdungen))
	for _, g := range pv.Gefaehrdungen {
		gs = append(gs, catalog.Gefaehrdung{Kennung: g.Kennung, Titel: g.Titel, Text: g.Text})
	}
	k := db.Katalog{Kuerzel: "VERINICE", Titel: imp.quelleName() + " – " + v.Name, Version: v.ID.String()[:8] + " " + time.Now().Format("2006-01-02 15:04"),
		Quelle: "Import aus " + imp.quelleName()}
	if imp.neuerKatalog != nil {
		k = *imp.neuerKatalog
	}
	kennungen, err := katalogGefaehrdungen(imp.r.Context(), imp.q, imp.sc.TenantID, k, "VERINICE-"+v.ID.String()[:8], gs)
	if err != nil {
		return err
	}
	out.Gefaehrdungen = len(kennungen)
	return nil
}

func (imp *vnaImporter) quelleName() string { return cmpOr(imp.quelle, "verinice") }

// importOscalSSP handles POST /import/oscal-ssp?probelauf=true|false
// (multipart "datei": OSCAL System Security Plan as JSON). Control ids are
// matched against all current catalogs, including Grundschutz++, NIS2, DORA.
func (s *Server) importOscalSSP(w http.ResponseWriter, r *http.Request) {
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, maxVNA+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "upload must be multipart/form-data with field 'datei' (max. 64 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing file field 'datei'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxVNA+1))
	if err != nil || len(data) > maxVNA {
		writeProblem(w, http.StatusRequestEntityTooLarge, "file too large (max. 64 MB)")
		return
	}
	plan, err := oscalssp.Parse(data)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.importPlanMit(w, r, plan, probelauf, "OSCAL SSP", hdr.Filename, len(data), true)
}
