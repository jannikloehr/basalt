package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
	"github.com/jannikloehr/grisma/backend/internal/modellierung"
	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

const maxKatalogDatei = 32 << 20

var (
	reKatalogTyp = regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]{0,39}$`)
	reVersion    = regexp.MustCompile(`^[\p{L}\p{N} ._:+()/-]{1,60}$`)
	// Types reserved for shipped catalogs and internal use.
	reservierteTypen = []string{"grundschutz++", "kompendium", "verinice"}
	reBSIGef         = regexp.MustCompile(`^G 0\.\d+$`)
)

// KatalogImportErgebnis is returned for preview (dry run) and execution.
type KatalogImportErgebnis struct {
	Probelauf      bool     `json:"probelauf"`
	Katalog        Katalog  `json:"katalog"`
	Format         string   `json:"format"`
	Modellierung   string   `json:"modellierung"`
	Bausteine      int      `json:"bausteine"`
	Anforderungen  int      `json:"anforderungen"`
	MitGefaehrdung int      `json:"mitGefaehrdung"` // requirements that mitigate at least one threat
	Gefaehrdungen  []string `json:"gefaehrdungen"`  // distinct threats referenced
	Zuordnungen    int      `json:"zuordnungen"`    // mappings to ISO/IEC 27001 Annex A
	// EigeneGefaehrdungen: threats defined by the catalog itself, stored as a
	// threat list that belongs to the catalog.
	EigeneGefaehrdungen int      `json:"eigeneGefaehrdungen"`
	Warnungen           []string `json:"warnungen"`
}

// getKatalogVorlage handles GET /kataloge/vorlage (XLSX template).
func (s *Server) getKatalogVorlage(w http.ResponseWriter, r *http.Request) {
	var b bytes.Buffer
	if err := catalog.Vorlage(&b); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="grisma-vorlage-eigene-bausteine.xlsx"`)
	_, _ = w.Write(b.Bytes())
}

// importKatalog handles POST /kataloge/import?probelauf=true|false with the
// multipart fields datei (XLSX, CSV or OSCAL catalog JSON) and optionally
// titel, kuerzel, version, typ.
func (s *Server) importKatalog(w http.ResponseWriter, r *http.Request) {
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, maxKatalogDatei+1<<20)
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
	data, err := io.ReadAll(io.LimitReader(f, maxKatalogDatei+1))
	if err != nil || len(data) > maxKatalogDatei {
		writeProblem(w, http.StatusRequestEntityTooLarge, "file too large (max. 32 MB)")
		return
	}

	// Format by content, not by name.
	var (
		res    *catalog.TabellenErgebnis
		format string
	)
	trimmed := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), " \t\r\n")
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		format = "xlsx"
		res, err = catalog.ParseXLSX(bytes.NewReader(data))
	case bytes.HasPrefix(trimmed, []byte("{")):
		format = "oscal"
		var c *catalog.Catalog
		if c, err = catalog.ParseCatalog(bytes.NewReader(trimmed)); err == nil {
			res = &catalog.TabellenErgebnis{Catalog: c, Warnungen: []string{}}
			// A pure threat list (OSCAL class "threat") imported as type
			// gefaehrdungen: its threats are the entries of the list.
			if c.Requirements == 0 && len(c.Gefaehrdungen) > 0 && r.FormValue("typ") == "gefaehrdungen" {
				gruppe := &catalog.Group{Kennung: "gefaehrdungen", Titel: cmpOr(c.Title, "Gefährdungen")}
				for _, g := range c.Gefaehrdungen {
					gruppe.Controls = append(gruppe.Controls, &catalog.Requirement{Kennung: g.Kennung, Titel: g.Titel, Text: g.Text,
						Relevanz: map[string]int{}, Props: map[string]string{}})
				}
				c.Groups, c.Requirements, c.Gefaehrdungen = []*catalog.Group{gruppe}, len(c.Gefaehrdungen), nil
			}
			if c.Requirements == 0 {
				err = errors.New("catalog: OSCAL-Katalog enthält keine Anforderungen")
			}
		}
	default:
		format = "csv"
		res, err = catalog.ParseCSV(bytes.NewReader(data))
	}
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, strings.TrimPrefix(err.Error(), "catalog: "))
		return
	}

	base := strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename))
	titel := truncateRunes(strings.TrimSpace(firstNonEmptyStr(r.FormValue("titel"), firstNonEmptyStr(res.Catalog.Title, base))), 200)
	kuerzel := strings.TrimSpace(r.FormValue("kuerzel"))
	if kuerzel == "" {
		kuerzel = catalog.Kuerzel(titel)
	}
	version := strings.TrimSpace(firstNonEmptyStr(r.FormValue("version"), firstNonEmptyStr(res.Catalog.Version, time.Now().Format("2006-01-02"))))
	typ := strings.TrimSpace(firstNonEmptyStr(r.FormValue("typ"), "eigen"))
	// modellierung: "baustein" = every top-level group is a Baustein that is
	// assigned to target objects (like user-defined Bausteine in verinice);
	// "zielobjekte" = use the target objects stated per requirement.
	modellierung := r.FormValue("modellierung")
	switch modellierung {
	case "":
		modellierung = "baustein"
		if res.Catalog.ZielobjekteExplizit {
			modellierung = "zielobjekte"
		}
	case "baustein", "zielobjekte":
	default:
		writeProblem(w, http.StatusUnprocessableEntity, "modellierung: baustein oder zielobjekte")
		return
	}
	switch {
	case titel == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Titel fehlt")
		return
	case catalog.Kuerzel(kuerzel) != strings.ToUpper(kuerzel):
		writeProblem(w, http.StatusUnprocessableEntity, "Kürzel: nur Buchstaben, Ziffern und _+.- (max. 40 Zeichen)")
		return
	case !reVersion.MatchString(version):
		writeProblem(w, http.StatusUnprocessableEntity, "Version: max. 60 Zeichen ohne Sonderzeichen")
		return
	case !reKatalogTyp.MatchString(typ) || slices.Contains(reservierteTypen, typ):
		writeProblem(w, http.StatusUnprocessableEntity, "Typ ist ungültig oder für mitgelieferte Kataloge reserviert")
		return
	}
	kuerzel = strings.ToUpper(kuerzel)

	sc := scope(r)
	sc.Reason = truncate("Katalogimport ("+hdr.Filename+")", maxReasonLen)
	out := KatalogImportErgebnis{Probelauf: probelauf, Format: format, Modellierung: modellierung, Gefaehrdungen: []string{}, Warnungen: res.Warnungen}
	errRollback := errors.New("dry run")
	errExists := errors.New("exists")
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ctx := r.Context()
		tenant := pgtype.Text{String: sc.TenantID, Valid: true}
		exists, err := q.EigenerKatalogExistiert(ctx, db.EigenerKatalogExistiertParams{TenantID: sc.TenantID, Kuerzel: kuerzel, Version: version})
		if err != nil {
			return err
		}
		if exists {
			return errExists
		}
		if err := q.EigeneKatalogeNichtAktuell(ctx, db.EigeneKatalogeNichtAktuellParams{TenantID: sc.TenantID, Kuerzel: kuerzel}); err != nil {
			return err
		}
		meta, _ := json.Marshal(map[string]string{"datei": truncateRunes(hdr.Filename, 200), "format": format, "modellierung": modellierung})
		k, err := q.CreateEigenerKatalog(ctx, db.CreateEigenerKatalogParams{
			TenantID: tenant, Kuerzel: kuerzel, Titel: titel, Version: version, Typ: typ, Quelle: "Import (" + format + ")", Metadata: meta,
		})
		if err != nil {
			return err
		}
		bekannt, err := q.GefaehrdungsKennungen(ctx)
		if err != nil {
			return err
		}
		if len(res.Catalog.Gefaehrdungen) > 0 && typ != "gefaehrdungen" {
			kennungen, err := katalogGefaehrdungen(r.Context(), q, sc.TenantID, k, k.Kuerzel, res.Catalog.Gefaehrdungen)
			if err != nil {
				return err
			}
			bekannt = append(bekannt, kennungen...)
			out.EigeneGefaehrdungen = len(kennungen)
		}
		kw := &katalogWriter{r: r, q: q, tenant: tenant, katalog: k.ID, kuerzel: k.Kuerzel, bekannt: bekannt, out: &out, gef: map[string]bool{},
			alsBaustein: modellierung == "baustein", quelleExplizit: res.Catalog.ZielobjekteExplizit}
		for _, g := range res.Catalog.Groups {
			if err := kw.gruppe(g, nil, ""); err != nil {
				return err
			}
		}
		kw.warnungen()
		if err := q.SetKatalogAnzahl(ctx, db.SetKatalogAnzahlParams{ID: k.ID, TenantID: sc.TenantID}); err != nil {
			return err
		}
		k.AnzahlAnforderungen = int32(out.Anforderungen)
		out.Katalog = toKatalog(k)
		if probelauf {
			return errRollback
		}
		return nil
	})
	switch {
	case errors.Is(err, errExists):
		writeProblem(w, http.StatusConflict, fmt.Sprintf("Katalog %s in Version %s ist bereits importiert", kuerzel, version))
		return
	case err != nil && !errors.Is(err, errRollback):
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "import_katalog", "sub", sc.ActorSub, "tenant", sc.TenantID, "probelauf", probelauf,
		"datei", hdr.Filename, "format", format, "bytes", len(data), "request_id", middleware.GetReqID(r.Context()))
	writeJSON(w, http.StatusOK, out)
}

type katalogWriter struct {
	r              *http.Request
	q              db.Querier
	tenant         pgtype.Text
	katalog        uuid.UUID
	kuerzel        string
	bekannt        []string
	out            *KatalogImportErgebnis
	gef            map[string]bool
	sort           int
	unbekannt      []string
	ohneZiel       int
	typHinweis     map[string]bool
	alsBaustein    bool // Bausteine are assigned to target objects (Baustein category)
	quelleExplizit bool // source states target objects per requirement (OSCAL)
}

// zielKategorien maps object type names (e.g. "Anwendung", "IT-System") to
// the categories the modelling uses; other values are kept as categories.
func (kw *katalogWriter) zielKategorien(in []string) []string {
	out := []string{}
	for _, v := range in {
		mapped := v
		for _, t := range registry.Objekttypen() {
			if strings.EqualFold(v, t.Key) || strings.EqualFold(v, t.Label) || strings.EqualFold(v, t.Plural) {
				if ks := modellierung.DefaultKategorien[t.Key]; len(ks) > 0 {
					mapped = ks[0]
				} else {
					if kw.typHinweis == nil {
						kw.typHinweis = map[string]bool{}
					}
					kw.typHinweis[t.Plural] = true
				}
			}
		}
		if !slices.Contains(out, mapped) {
			out = append(out, truncateRunes(mapped, 200))
		}
	}
	return out
}

func (kw *katalogWriter) gruppe(g *catalog.Group, parent *uuid.UUID, kategorie string) error {
	kw.sort++
	gid, err := kw.q.CreateEigeneGruppe(kw.r.Context(), db.CreateEigeneGruppeParams{
		KatalogID: kw.katalog, TenantID: kw.tenant, ParentID: optUUID(parent),
		Kennung: truncateRunes(g.Kennung, 100), Titel: truncateRunes(firstNonEmptyStr(g.Titel, g.Kennung), 300), Sort: int32(kw.sort),
	})
	if err != nil {
		return fmt.Errorf("baustein %q: %w", g.Kennung, err)
	}
	// Like the Kompendium: a Baustein without explicit target objects is a
	// category of its own that is assigned to objects in the modelling.
	if parent == nil {
		kw.out.Bausteine++
		kategorie = ""
		if g.Kennung != "ALLGEMEIN" && kw.alsBaustein {
			kategorie = catalog.KompendiumKategorie(g.Kennung, firstNonEmptyStr(g.Titel, g.Kennung))
		}
	}
	for _, sg := range g.Groups {
		if err := kw.gruppe(sg, &gid, kategorie); err != nil {
			return err
		}
	}
	for _, req := range g.Controls {
		if err := kw.anforderung(req, gid, nil, kategorie); err != nil {
			return err
		}
	}
	return nil
}

func (kw *katalogWriter) anforderung(req *catalog.Requirement, gid uuid.UUID, parent *uuid.UUID, kategorie string) error {
	kw.sort++
	kats := kw.zielKategorien(req.ZielobjektKategorien)
	// Spreadsheet rows may name target objects explicitly; OSCAL sources with
	// target objects per requirement are modelled by Baustein only if chosen.
	if kw.alsBaustein && kategorie != "" && (len(kats) == 0 || kw.quelleExplizit) {
		kats = []string{kategorie}
	}
	if len(kats) == 0 {
		kw.ohneZiel++
	}
	gef := []string{}
	for _, g := range req.Gefaehrdungen {
		g = truncateRunes(strings.TrimSpace(g), 200)
		if g == "" || slices.Contains(gef, g) {
			continue
		}
		gef = append(gef, g)
		if !kw.gef[g] {
			kw.gef[g] = true
			kw.out.Gefaehrdungen = append(kw.out.Gefaehrdungen, g)
			if reBSIGef.MatchString(g) && len(kw.bekannt) > 0 && !slices.Contains(kw.bekannt, g) {
				kw.unbekannt = append(kw.unbekannt, g)
			}
		}
	}
	if len(gef) > 0 {
		kw.out.MitGefaehrdung++
	}
	rel, _ := json.Marshal(req.Relevanz)
	if string(rel) == "null" {
		rel = []byte("{}")
	}
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	aid, err := kw.q.CreateEigeneAnforderung(kw.r.Context(), db.CreateEigeneAnforderungParams{
		KatalogID: kw.katalog, TenantID: kw.tenant, GruppeID: pgtype.UUID{Bytes: gid, Valid: true}, ParentID: optUUID(parent),
		Kennung: truncateRunes(req.Kennung, 100), Titel: truncateRunes(firstNonEmptyStr(req.Titel, req.Kennung), 500),
		Text: truncateRunes(req.Text, 20000), Erlaeuterung: truncateRunes(req.Erlaeuterung, 20000),
		Modalverb: firstNonEmptyStr(req.Modalverb, "SOLLTE"), Sicherheitsniveau: firstNonEmptyStr(req.Sicherheitsniveau, "standard"),
		Relevanz: rel, Gefaehrdungen: gef, ZielobjektKategorien: kats, Tags: tags, Sort: int32(kw.sort),
		Dokumentation: truncateRunes(req.Dokumentation, 4000), Aufwand: aufwand(req.Aufwand), Params: jsonOr(req.Params, "[]"), Props: jsonOr(req.Props, "{}"),
	})
	if err != nil {
		return fmt.Errorf("anforderung %q: %w", req.Kennung, err)
	}
	kw.out.Anforderungen++
	// References to ISO/IEC 27001 Annex A (e.g. in the VDA ISA) become
	// mappings, so the status can be derived from the IT-Grundschutz-Check.
	for _, iso := range isoVerweise(req.Props["verweise"]) {
		if err := kw.q.InsertEigeneMapping(kw.r.Context(), db.InsertEigeneMappingParams{TenantID: kw.tenant.String, QuelleKatalog: kw.kuerzel,
			QuelleKennung: req.Kennung, ZielKatalog: "ISO27001", ZielKennung: iso, Herkunft: "Verweis im Katalog"}); err != nil {
			return err
		}
		kw.out.Zuordnungen++
	}
	for _, c := range req.Children {
		if err := kw.anforderung(c, gid, &aid, kategorie); err != nil {
			return err
		}
	}
	return nil
}

func (kw *katalogWriter) warnungen() {
	slices.Sort(kw.out.Gefaehrdungen)
	if len(kw.unbekannt) > 0 {
		slices.Sort(kw.unbekannt)
		kw.out.Warnungen = append(kw.out.Warnungen, "Nicht im Katalog der elementaren Gefährdungen: "+strings.Join(kw.unbekannt, ", "))
	}
	if len(kw.bekannt) == 0 && len(kw.out.Gefaehrdungen) > 0 {
		kw.out.Warnungen = append(kw.out.Warnungen, "Die elementaren Gefährdungen (G 0) sind nicht importiert; Gefährdungsangaben werden ungeprüft übernommen.")
	}
	if kw.ohneZiel > 0 {
		kw.out.Warnungen = append(kw.out.Warnungen, fmt.Sprintf("%d Anforderungen ohne Zielobjekt gelten für den Informationsverbund als Ganzes.", kw.ohneZiel))
	}
	for t := range kw.typHinweis {
		kw.out.Warnungen = append(kw.out.Warnungen, t+" haben keine Zielobjekt-Kategorie; die Anforderungen werden über die Modellierung zugeordnet.")
	}
}

func aufwand(v *int) pgtype.Int2 {
	if v == nil || *v < 0 || *v > 5 {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*v), Valid: true}
}

// jsonOr marshals v, falling back to def for nil/empty values.
func jsonOr(v any, def string) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" || string(b) == "{}" && def == "{}" {
		return json.RawMessage(def)
	}
	return b
}

var reISO = regexp.MustCompile(`A\.?\s?([5-8]\.\d{1,2})\b`)

// isoVerweise extracts ISO/IEC 27001:2022 Annex A controls from a reference
// text ("ISO 27001:2022: A.5.1, A.5.36 ------ …"); only the ISO section counts.
func isoVerweise(text string) []string {
	var out []string
	for _, teil := range strings.Split(text, "------") {
		if !strings.Contains(teil, "27001") {
			continue
		}
		for _, m := range reISO.FindAllStringSubmatch(teil, -1) {
			if !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// katalogGefaehrdungen stores the threats a catalog defines as a threat list
// bound to the catalog (deleted with it; an older list with the same
// abbreviation is no longer current). k without id: a list of its own (e.g.
// threats of a verinice import without own Bausteine). It returns the ids.
func katalogGefaehrdungen(ctx context.Context, q db.Querier, tenantID string, k db.Katalog, basis string, gs []catalog.Gefaehrdung) ([]string, error) {
	tenant := pgtype.Text{String: tenantID, Valid: true}
	kuerzel := truncateRunes(basis, 38) + "-G"
	if err := q.EigeneKatalogeNichtAktuell(ctx, db.EigeneKatalogeNichtAktuellParams{TenantID: tenantID, Kuerzel: kuerzel}); err != nil {
		return nil, err
	}
	meta := []byte("{}")
	if k.ID != uuid.Nil {
		meta, _ = json.Marshal(map[string]string{"zuKatalog": k.ID.String()})
	}
	gk, err := q.CreateEigenerKatalog(ctx, db.CreateEigenerKatalogParams{
		TenantID: tenant, Kuerzel: kuerzel, Titel: truncateRunes("Gefährdungen – "+k.Titel, 300), Version: k.Version,
		Typ: "gefaehrdungen", Quelle: cmpOr(k.Quelle, "Aus Katalog "+k.Kuerzel), Metadata: meta,
	})
	if err != nil {
		return nil, err
	}
	if k.ID != uuid.Nil {
		if err := q.SetZuKatalog(ctx, db.SetZuKatalogParams{ZuKatalogID: pgtype.UUID{Bytes: k.ID, Valid: true}, ID: gk.ID, TenantID: tenantID}); err != nil {
			return nil, err
		}
	}
	gid, err := q.CreateEigeneGruppe(ctx, db.CreateEigeneGruppeParams{KatalogID: gk.ID, TenantID: tenant, Kennung: "G", Titel: "Gefährdungen", Sort: 1})
	if err != nil {
		return nil, err
	}
	out := []string{}
	for i, g := range gs {
		kennung := truncateRunes(strings.TrimSpace(g.Kennung), 100)
		if kennung == "" || slices.Contains(out, kennung) {
			continue
		}
		if _, err := q.CreateEigeneAnforderung(ctx, db.CreateEigeneAnforderungParams{
			KatalogID: gk.ID, TenantID: tenant, GruppeID: pgtype.UUID{Bytes: gid, Valid: true},
			Kennung: kennung, Titel: truncateRunes(firstNonEmptyStr(g.Titel, kennung), 500), Text: truncateRunes(g.Text, 20000),
			Modalverb: "SOLLTE", Sicherheitsniveau: "standard", Relevanz: []byte("{}"), Gefaehrdungen: []string{}, ZielobjektKategorien: []string{},
			Tags: []string{}, Params: []byte("[]"), Props: []byte("{}"), Sort: int32(i + 1),
		}); err != nil {
			return nil, err
		}
		out = append(out, kennung)
	}
	if err := q.SetKatalogAnzahl(ctx, db.SetKatalogAnzahlParams{ID: gk.ID, TenantID: tenantID}); err != nil {
		return nil, err
	}
	return out, nil
}

// exportKatalog handles GET /kataloge/{id}/export: an own catalogue in the
// layout of the import template (XLSX). Shipped catalogues are not exported:
// their content is subject to the publisher's licence.
func (s *Server) exportKatalog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var ak ArchivKatalog
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		k, err := q.GetKatalog(r.Context(), id)
		if err != nil {
			return err
		}
		if !k.TenantID.Valid || k.TenantID.String != sc.TenantID {
			return errNurEigeneKataloge
		}
		ak, err = katalogInhalt(r.Context(), q, k)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "Katalog nicht gefunden")
		return
	case errors.Is(err, errNurEigeneKataloge):
		writeProblem(w, http.StatusUnprocessableEntity, "Exportieren lassen sich nur eigene Kataloge; mitgelieferte stehen unter der Lizenz ihres Herausgebers")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	if r.URL.Query().Get("format") == "oscal" {
		ek := catalog.ExportKatalog{Namespace: sc.TenantID + ":" + ak.Kuerzel, Titel: ak.Titel, Version: ak.Version}
		for _, g := range ak.Gruppen {
			ek.Gruppen = append(ek.Gruppen, catalog.ExportGruppe{Kennung: g.Kennung, Titel: g.Titel, Parent: g.Parent})
		}
		for _, a := range ak.Anforderungen {
			ea := catalog.ExportAnforderung{Kennung: a.Kennung, Gruppe: a.Gruppe, Parent: a.Parent, Titel: a.Titel, Text: a.Text,
				Erlaeuterung: a.Erlaeuterung, Modalverb: a.Modalverb, Sicherheitsniveau: a.Sicherheitsniveau, Aufwand: a.Aufwand,
				Gefaehrdungen: a.Gefaehrdungen, ZielobjektKategorien: a.ZielobjektKategorien, Dokumentation: a.Dokumentation, Tags: a.Tags, Params: a.Params}
			_ = json.Unmarshal(a.Relevanz, &ea.Relevanz)
			_ = json.Unmarshal(a.Props, &ea.Props)
			ek.Anforderungen = append(ek.Anforderungen, ea)
		}
		var b bytes.Buffer
		if err := catalog.WriteOSCAL(&b, ek, time.Now()); err != nil {
			s.internalError(w, r, err)
			return
		}
		name := fmt.Sprintf("%s %s.oscal.json", ak.Kuerzel, ak.Version)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
		_, _ = w.Write(b.Bytes())
		return
	}
	titel := map[string]string{}
	for _, g := range ak.Gruppen {
		titel[g.Kennung] = g.Titel
	}
	gesehen := map[string]bool{}
	var zeilen [][]string
	for _, a := range ak.Anforderungen {
		bt := ""
		if !gesehen[a.Gruppe] {
			bt, gesehen[a.Gruppe] = titel[a.Gruppe], true
		}
		zeilen = append(zeilen, []string{a.Gruppe, bt, a.Kennung, a.Titel, a.Text, a.Erlaeuterung, a.Modalverb, a.Sicherheitsniveau,
			strings.Join(a.ZielobjektKategorien, ", "), strings.Join(a.Gefaehrdungen, ", "), grundwerteText(a.Relevanz), strings.Join(a.Tags, ", ")})
	}
	var b bytes.Buffer
	if err := catalog.TabelleExport(&b, zeilen); err != nil {
		s.internalError(w, r, err)
		return
	}
	name := fmt.Sprintf("%s %s.xlsx", ak.Kuerzel, ak.Version)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
	_, _ = w.Write(b.Bytes())
}

var errNurEigeneKataloge = errors.New("only own catalogues")

// grundwerteText turns the relevance map back into "V, I, A".
func grundwerteText(raw json.RawMessage) string {
	var m map[string]int
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	var out []string
	for _, g := range []struct{ key, kurz string }{{"vertraulichkeit", "V"}, {"integritaet", "I"}, {"verfuegbarkeit", "A"}} {
		if m[g.key] > 0 {
			out = append(out, g.kurz)
		}
	}
	return strings.Join(out, ", ")
}
