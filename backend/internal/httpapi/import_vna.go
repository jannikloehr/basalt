package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/grc-tool/grc-tool/backend/internal/catalog"
	"github.com/grc-tool/grc-tool/backend/internal/importer/vna"
	"github.com/grc-tool/grc-tool/backend/internal/registry"
	"github.com/grc-tool/grc-tool/backend/internal/store"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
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
	Hinzugefuegt            int            `json:"hinzugefuegt"` // verinice modelling kept as manual additions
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
	plan := vna.BuildPlan(archive)

	sc := scope(r)
	sc.Reason = truncate("Import aus verinice ("+hdr.Filename+")", maxReasonLen)
	p := principal(r)
	res := ImportErgebnis{Probelauf: probelauf, Verbuende: []ImportVerbund{}, Warnungen: plan.Warnungen}
	errRollback := errors.New("dry run")
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		imp := &vnaImporter{r: r, q: q, sc: sc, user: p.Username, res: &res}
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
	s.log.Info("security", "event", "import_vna", "sub", sc.ActorSub, "tenant", sc.TenantID, "probelauf", probelauf,
		"datei", hdr.Filename, "bytes", len(data), "request_id", middleware.GetReqID(r.Context()))
	sort.Strings(res.Warnungen)
	writeJSON(w, http.StatusOK, res)
}

type modellPaar struct {
	ziel *uuid.UUID
	anf  uuid.UUID
}

type vnaImporter struct {
	r       *http.Request
	q       db.Querier
	sc      store.Scope
	user    string
	res     *ImportErgebnis
	komp    *db.Katalog
	anf     map[string]uuid.UUID // Kennung → requirement id (Kompendium)
	gruppen map[string]string    // Baustein Kennung → Kategorie ("APP.1.1 Office-Produkte")
	paare   []modellPaar         // requirements modelled in verinice (per Verbund)
}

func (imp *vnaImporter) ladeKatalog() error {
	ctx := imp.r.Context()
	k, err := imp.q.AktuellerKatalogNachTyp(ctx, "kompendium")
	if errors.Is(err, pgx.ErrNoRows) {
		imp.res.Warnungen = append(imp.res.Warnungen,
			"Das IT-Grundschutz-Kompendium ist nicht importiert: Bausteine und Umsetzungsstand können nicht zugeordnet werden (grc import-kompendium).")
		return nil
	}
	if err != nil {
		return err
	}
	imp.komp = &k
	kat := toKatalog(k)
	imp.res.Katalog = &kat
	rows, err := imp.q.ListModellierungsAnforderungen(ctx, []uuid.UUID{k.ID})
	if err != nil {
		return err
	}
	imp.anf = make(map[string]uuid.UUID, len(rows))
	for _, a := range rows {
		imp.anf[a.Kennung] = a.ID
	}
	gs, err := imp.q.ListKatalogGruppen(ctx, k.ID)
	if err != nil {
		return err
	}
	imp.gruppen = map[string]string{}
	for _, g := range gs {
		imp.gruppen[g.Kennung] = catalog.KompendiumKategorie(g.Kennung, g.Titel)
	}
	return nil
}

func (imp *vnaImporter) verbund(pv vna.PlanVerbund, probelauf bool) error {
	ctx := imp.r.Context()
	out := ImportVerbund{Name: pv.Name, Objekte: map[string]int{}, Status: map[string]int{}}
	name := truncateRunes(strings.TrimSpace(pv.Name), 200)
	if name == "" {
		name = "Importierter Informationsverbund"
	}
	v, err := imp.q.CreateVerbund(ctx, db.CreateVerbundParams{
		TenantID: imp.sc.TenantID, Name: name, Beschreibung: truncateRunes(pv.Beschreibung, 10000),
		Vorgehensweise: "standard", CreatedBy: imp.user,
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
	// Bausteine/requirements of this Verbund that the Kompendium does not
	// know go into a tenant catalog; the lookups are extended per Verbund only.
	anf, gruppen := imp.anf, imp.gruppen
	imp.anf, imp.gruppen = maps.Clone(anf), maps.Clone(gruppen)
	if imp.anf == nil {
		imp.anf, imp.gruppen = map[string]uuid.UUID{}, map[string]string{}
	}
	imp.paare = nil
	defer func() { imp.anf, imp.gruppen = anf, gruppen }()
	if err := imp.eigenerKatalog(pv, v, &out); err != nil {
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
	titel := truncateRunes("Eigene Bausteine aus verinice – "+v.Name, 200)
	meta, _ := json.Marshal(map[string]string{"herkunft": "verinice-Import", "verbund": v.ID.String()})
	k, err := imp.q.CreateEigenerKatalog(ctx, db.CreateEigenerKatalogParams{
		TenantID: tenant, Kuerzel: "VERINICE", Titel: titel, Version: v.ID.String()[:8] + " " + time.Now().Format("2006-01-02 15:04"),
		Typ: "verinice", Quelle: "verinice-Archiv", Metadata: meta,
	})
	if err != nil {
		return err
	}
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
				KatalogID: k.ID, TenantID: tenant, GruppeID: pgtype.UUID{Bytes: gid, Valid: true},
				Kennung: truncateRunes(u.Kennung, 100), Titel: truncateRunes(firstNonEmptyStr(u.Titel, u.Kennung), 500),
				Text: truncateRunes(u.Text, 20000), Modalverb: n[0], Sicherheitsniveau: n[1], ZielobjektKategorien: kats, Sort: int32(sort),
				Relevanz: json.RawMessage("{}"), Gefaehrdungen: []string{}, Tags: []string{},
			})
			if err != nil {
				return fmt.Errorf("anforderung %q: %w", u.Kennung, err)
			}
			imp.anf[u.Kennung] = aid
			out.EigeneAnforderungen++
		}
	}
	if err := imp.q.SetKatalogAnzahl(ctx, db.SetKatalogAnzahlParams{ID: k.ID, TenantID: imp.sc.TenantID}); err != nil {
		return err
	}
	return imp.q.AddVerbundKatalog(ctx, db.AddVerbundKatalogParams{TenantID: imp.sc.TenantID, VerbundID: v.ID, KatalogID: k.ID, CreatedBy: imp.user})
}

// modellierungUebernehmen keeps the modelling decided in verinice: every
// requirement modelled there that Basalt's rules do not assign (e.g. "erhöht"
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
			Art: "hinzugefuegt", Begruendung: "In verinice modelliert (Import).", CreatedBy: imp.user,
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
			begr = firstNonEmptyStr(u.Beschreibung, "Aus verinice übernommen (dort als entbehrlich gekennzeichnet).")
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
