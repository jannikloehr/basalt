package httpapi

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Berater-Bibliothek: own catalogs (with their threat lists) maintained in
// one tenant – typically the consultancy's own – can be copied into the
// other tenants of the person. The source requires ISB or administration
// there (a consultant role is not enough to take a customer's catalog
// elsewhere); the target requires the right to import catalogs. The copy is independent; nothing of the source tenant
// (name, users) is written into the target.

type BibliothekKatalog struct {
	ID            uuid.UUID `json:"id"`
	Kuerzel       string    `json:"kuerzel"`
	Titel         string    `json:"titel"`
	Version       string    `json:"version"`
	Typ           string    `json:"typ"`
	Anforderungen int32     `json:"anforderungen"`
	Gefaehrdungen int32     `json:"gefaehrdungen"` // entries of attached threat lists
	Vorhanden     bool      `json:"vorhanden"`     // same code and version in the selected tenant
	// HierVersionen: other versions of the same catalog in the selected
	// tenant; Neuer: this version is newer than all of them (an update).
	HierVersionen []string `json:"hierVersionen"`
	Neuer         bool     `json:"neuer"`
}

type BibliothekQuelle struct {
	Mandant     string               `json:"mandant"`
	MandantName string               `json:"mandantName"`
	Kataloge    []BibliothekKatalog  `json:"kataloge"`
	Brandings   []BibliothekBranding `json:"brandings"`
}

// BibliothekBranding is a report branding of another tenant that can be
// copied (e.g. the consultancy's own corporate design).
type BibliothekBranding struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Primaerfarbe string    `json:"primaerfarbe"`
	Logo         bool      `json:"logo"`
	Vorhanden    bool      `json:"vorhanden"` // same name in the selected tenant
}

// quellPrincipal returns the person's rights in another tenant when they
// are ISB or administration there.
func quellPrincipal(r *http.Request, mandant string) (*http.Request, bool) {
	p := principal(r)
	pm, err := p.Select(mandant)
	if err != nil || !pm.HasAnyRole(auth.DeleteRoles...) {
		return nil, false
	}
	return r.WithContext(auth.WithPrincipal(r.Context(), pm)), true
}

func (s *Server) getBibliothek(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	ziel := scope(r)
	hier := map[string]bool{}
	hierVersionen := map[string][]string{}
	hierBranding := map[string]bool{}
	if err := s.tx.InTenant(r.Context(), ziel, func(q db.Querier) error {
		ks, err := q.ListKataloge(r.Context())
		for _, k := range ks {
			if k.TenantID.Valid {
				hier[k.Kuerzel+"\x00"+k.Version] = true
				hierVersionen[k.Kuerzel] = append(hierVersionen[k.Kuerzel], k.Version)
			}
		}
		if err != nil {
			return err
		}
		bs, err := q.ListBrandings(r.Context(), ziel.TenantID)
		for _, b := range bs {
			hierBranding[strings.ToLower(b.Name)] = true
		}
		return err
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	namen := s.registerNamen(r.Context())
	out := []BibliothekQuelle{}
	for _, m := range p.Mandanten {
		if m.ID == p.TenantID {
			continue
		}
		rm, ok := quellPrincipal(r, m.ID)
		if !ok {
			continue
		}
		quelle := BibliothekQuelle{Mandant: m.ID, MandantName: cmpOr(namen[m.ID], m.ID), Kataloge: []BibliothekKatalog{}, Brandings: []BibliothekBranding{}}
		err := s.tx.InTenant(r.Context(), scope(rm), func(q db.Querier) error {
			ks, err := q.ListKataloge(r.Context())
			if err != nil {
				return err
			}
			for _, k := range ks {
				if !k.TenantID.Valid || k.TenantID.String != m.ID || k.ZuKatalogID.Valid {
					continue // shipped, foreign or attached threat list (copied with its catalog)
				}
				bk := BibliothekKatalog{ID: k.ID, Kuerzel: k.Kuerzel, Titel: k.Titel, Version: k.Version, Typ: k.Typ,
					Anforderungen: k.AnzahlAnforderungen, Vorhanden: hier[k.Kuerzel+"\x00"+k.Version], HierVersionen: []string{}}
				if !bk.Vorhanden {
					for _, v := range hierVersionen[k.Kuerzel] {
						bk.HierVersionen = append(bk.HierVersionen, v)
					}
					bk.Neuer = len(bk.HierVersionen) > 0 && !slices.ContainsFunc(bk.HierVersionen, func(v string) bool { return versionVergleich(v, k.Version) >= 0 })
				}
				for _, g := range ks {
					if g.ZuKatalogID.Valid && uuid.UUID(g.ZuKatalogID.Bytes) == k.ID {
						bk.Gefaehrdungen += g.AnzahlAnforderungen
					}
				}
				quelle.Kataloge = append(quelle.Kataloge, bk)
			}
			bs, err := q.ListBrandings(r.Context(), m.ID)
			if err != nil {
				return err
			}
			for _, b := range bs {
				logo, _, err := ladeLogo(rm, q, m.ID, b.ID)
				if err != nil {
					return err
				}
				quelle.Brandings = append(quelle.Brandings, BibliothekBranding{ID: b.ID, Name: b.Name, Primaerfarbe: b.Primaerfarbe,
					Logo: len(logo) > 0, Vorhanden: hierBranding[strings.ToLower(b.Name)]})
			}
			return nil
		})
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if len(quelle.Kataloge)+len(quelle.Brandings) > 0 {
			out = append(out, quelle)
		}
	}
	slices.SortFunc(out, func(a, b BibliothekQuelle) int {
		return strings.Compare(strings.ToLower(a.MandantName), strings.ToLower(b.MandantName))
	})
	writeJSON(w, http.StatusOK, out)
}

// katalogInhalt reads an own catalog completely (groups, requirements).
func katalogInhalt(ctx context.Context, q db.Querier, k db.Katalog) (ArchivKatalog, error) {
	ak := ArchivKatalog{Kuerzel: k.Kuerzel, Version: k.Version, Titel: k.Titel, Typ: k.Typ, Quelle: k.Quelle}
	gs, err := q.ListGruppenFuerKataloge(ctx, []uuid.UUID{k.ID})
	if err != nil {
		return ak, err
	}
	slices.SortStableFunc(gs, func(x, y db.KatalogGruppe) int { return int(x.Sort - y.Sort) })
	gKennung := map[uuid.UUID]string{}
	for _, g := range gs {
		gKennung[g.ID] = g.Kennung
	}
	for _, g := range gs {
		ak.Gruppen = append(ak.Gruppen, ArchivGruppe{Kennung: g.Kennung, Titel: g.Titel, Parent: gKennung[uuid.UUID(g.ParentID.Bytes)]})
	}
	anf, err := q.ListAnforderungenVoll(ctx, []uuid.UUID{k.ID})
	if err != nil {
		return ak, err
	}
	kennung := map[uuid.UUID]string{}
	for _, x := range anf {
		kennung[x.ID] = x.Kennung
	}
	for _, x := range anf {
		aa := ArchivAnforderung{Kennung: x.Kennung, Gruppe: gKennung[uuid.UUID(x.GruppeID.Bytes)], Titel: x.Titel, Text: x.Text,
			Erlaeuterung: x.Erlaeuterung, Modalverb: x.Modalverb, Sicherheitsniveau: x.Sicherheitsniveau, Aufwand: int2(x.Aufwand),
			Relevanz: x.Relevanz, Gefaehrdungen: x.Gefaehrdungen, ZielobjektKategorien: x.ZielobjektKategorien,
			Dokumentation: x.Dokumentation, Tags: x.Tags, Params: x.Params, Props: x.Props}
		if x.ParentID.Valid {
			aa.Parent = kennung[uuid.UUID(x.ParentID.Bytes)]
		}
		ak.Anforderungen = append(ak.Anforderungen, aa)
	}
	return ak, nil
}

var errBibliothekQuelle = errors.New("katalog not in source tenant")

func (s *Server) postKatalogAusMandant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		QuelleMandant string    `json:"quelleMandant"`
		KatalogID     uuid.UUID `json:"katalogId"`
	}
	if err := decodeJSON(r, &in); err != nil || in.QuelleMandant == "" || in.KatalogID == uuid.Nil {
		writeProblem(w, http.StatusBadRequest, "quelleMandant and katalogId are required")
		return
	}
	ziel := scope(r)
	if in.QuelleMandant == ziel.TenantID {
		writeProblem(w, http.StatusUnprocessableEntity, "Der Katalog ist bereits in diesem Mandanten")
		return
	}
	rq, ok := quellPrincipal(r, in.QuelleMandant)
	if !ok {
		s.log.Warn("security", "event", "bibliothek_denied", "sub", ziel.ActorSub, "tenant", ziel.TenantID, "quelle", in.QuelleMandant)
		writeProblem(w, http.StatusForbidden, "Kataloge übernimmst du nur aus Mandanten, die du verwaltest (ISB oder Administration)")
		return
	}
	var haupt ArchivKatalog
	var listen []ArchivKatalog
	var mappings []db.KatalogMapping
	err := s.tx.InTenant(r.Context(), scope(rq), func(q db.Querier) error {
		ks, err := q.ListKataloge(r.Context())
		if err != nil {
			return err
		}
		i := slices.IndexFunc(ks, func(k db.Katalog) bool { return k.ID == in.KatalogID })
		if i < 0 || !ks[i].TenantID.Valid || ks[i].TenantID.String != in.QuelleMandant || ks[i].ZuKatalogID.Valid {
			return errBibliothekQuelle
		}
		if haupt, err = katalogInhalt(r.Context(), q, ks[i]); err != nil {
			return err
		}
		if mappings, err = q.EigeneMappingsFuer(r.Context(), db.EigeneMappingsFuerParams{TenantID: in.QuelleMandant, Kuerzel: ks[i].Kuerzel}); err != nil {
			return err
		}
		for _, g := range ks {
			if g.ZuKatalogID.Valid && uuid.UUID(g.ZuKatalogID.Bytes) == in.KatalogID {
				l, err := katalogInhalt(r.Context(), q, g)
				if err != nil {
					return err
				}
				listen = append(listen, l)
				// Mappings of the attached list (e.g. threats ↔ another
				// catalog) travel as well; one between catalog and list once.
				lm, err := q.EigeneMappingsFuer(r.Context(), db.EigeneMappingsFuerParams{TenantID: in.QuelleMandant, Kuerzel: g.Kuerzel})
				if err != nil {
					return err
				}
				for _, m := range lm {
					if !slices.ContainsFunc(mappings, func(x db.KatalogMapping) bool { return x.ID == m.ID }) {
						mappings = append(mappings, m)
					}
				}
			}
		}
		return nil
	})
	if errors.Is(err, errBibliothekQuelle) || errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "eigener Katalog im Quell-Mandanten nicht gefunden")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	tenant := pgtype.Text{String: ziel.TenantID, Valid: true}
	var neu db.Katalog
	var zuordnungen, ohneZiel int
	err = s.tx.InTenant(r.Context(), ziel, func(q db.Querier) error {
		var err error
		if neu, err = katalogSchreiben(r.Context(), q, ziel.TenantID, haupt, tenant, "Berater-Bibliothek"); err != nil {
			return err
		}
		system := map[string]bool{haupt.Kuerzel: true}
		for _, l := range listen {
			gk, err := katalogSchreiben(r.Context(), q, ziel.TenantID, l, tenant, "Berater-Bibliothek")
			if err != nil {
				return err
			}
			if err := q.SetZuKatalog(r.Context(), db.SetZuKatalogParams{ZuKatalogID: pgtype.UUID{Bytes: neu.ID, Valid: true}, ID: gk.ID, TenantID: ziel.TenantID}); err != nil {
				return err
			}
			system[l.Kuerzel] = true
		}
		// Mappings travel when their other side exists here as well: the
		// catalog, its lists or a shipped catalog (e.g. ISO 27001, GS++).
		ks, err := q.ListKataloge(r.Context())
		if err != nil {
			return err
		}
		for _, k := range ks {
			if !k.TenantID.Valid {
				system[k.Kuerzel] = true
			}
		}
		for _, m := range mappings {
			if !system[m.QuelleKatalog] || !system[m.ZielKatalog] {
				ohneZiel++
				continue
			}
			if err := q.KopiereMapping(r.Context(), db.KopiereMappingParams{TenantID: ziel.TenantID, QuelleKatalog: m.QuelleKatalog,
				QuelleKennung: m.QuelleKennung, ZielKatalog: m.ZielKatalog, ZielKennung: m.ZielKennung, Beziehung: m.Beziehung,
				Herkunft: cmpOr(m.Herkunft, "Berater-Bibliothek")}); err != nil {
				return err
			}
			zuordnungen++
		}
		neu, err = q.GetKatalog(r.Context(), neu.ID) // with the requirement count
		return err
	})
	var af archivFehler
	switch {
	case pgCode(err) == "23505":
		writeProblem(w, http.StatusConflict, "Ein Katalog mit diesem Kürzel und dieser Version gibt es hier schon")
		return
	case errors.As(err, &af):
		writeProblem(w, http.StatusUnprocessableEntity, af.Error())
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "bibliothek_kopie", "sub", ziel.ActorSub, "tenant", ziel.TenantID, "quelle", in.QuelleMandant,
		"katalog", haupt.Kuerzel, "version", haupt.Version, "request_id", middleware.GetReqID(r.Context()))
	writeJSON(w, http.StatusCreated, struct {
		Katalog
		Zuordnungen         int `json:"zuordnungen"`
		ZuordnungenOhneZiel int `json:"zuordnungenOhneZiel"` // to other own catalogs of the source: not copied
	}{toKatalog(neu), zuordnungen, ohneZiel})
}

// versionVergleich compares versions in runs of digits and of letters:
// numbers numerically ("1.10" > "1.9", "v10" > "v2", "2023" > "2022"), text
// case-insensitively; trailing zeros do not count ("1.0" == "1.0.0"); a
// pre-release tag comes before the release ("2.0rc1" < "2.0").
func versionVergleich(a, b string) int {
	ta, tb := versionTeile(a), versionTeile(b)
	for i := 0; i < len(ta) || i < len(tb); i++ {
		switch {
		case i >= len(ta):
			return -versionRest(tb[i:])
		case i >= len(tb):
			return versionRest(ta[i:])
		}
		if c := versionTeilVergleich(ta[i], tb[i]); c != 0 {
			return c
		}
	}
	return 0
}

// versionRest: how a version with these further parts compares to the one
// without it – "2.0rc1" < "2.0" (pre-release), "2.0a" > "2.0" and "2.0.1" >
// "2.0" (patch).
func versionRest(teile []string) int {
	for _, teil := range teile {
		if strings.Trim(teil, "0") == "" {
			continue // "2.0-beta" against "2": the zero adds nothing
		}
		switch strings.ToLower(teil) {
		case "alpha", "beta", "rc", "pre", "preview", "dev", "entwurf":
			return -1
		}
		return 1
	}
	return 0
}

func versionTeilVergleich(x, y string) int {
	zx, zy := x[0] >= '0' && x[0] <= '9', y[0] >= '0' && y[0] <= '9'
	switch {
	case zx && zy:
		// Numerically, also beyond int range: without leading zeros the
		// longer number is the larger.
		x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
		return cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y))
	case zx != zy:
		if zx {
			return 1 // "1.1" > "1.beta"
		}
		return -1
	}
	return strings.Compare(strings.ToLower(x), strings.ToLower(y))
}

// versionTeile splits a version into runs of digits and of letters;
// separators (".", "-", " ", "_" …) only separate.
func versionTeile(v string) []string {
	var out []string
	start, art := -1, 0
	for i, r := range v + "." {
		a := 0
		switch {
		case r >= '0' && r <= '9':
			a = 1
		case unicode.IsLetter(r):
			a = 2
		}
		if a != art && start >= 0 {
			out = append(out, v[start:i])
			start = -1
		}
		if a != 0 && start < 0 {
			start = i
		}
		art = a
	}
	// Trailing zeros do not count.
	for len(out) > 0 && strings.Trim(out[len(out)-1], "0") == "" && out[len(out)-1][0] == '0' {
		out = out[:len(out)-1]
	}
	return out
}

// postBrandingAusMandant copies a branding (with logo) from another tenant
// the person manages. The copy is independent (the first branding of a
// tenant becomes its default, as when created by hand).
func (s *Server) postBrandingAusMandant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		QuelleMandant string    `json:"quelleMandant"`
		BrandingID    uuid.UUID `json:"brandingId"`
	}
	if err := decodeJSON(r, &in); err != nil || in.QuelleMandant == "" || in.BrandingID == uuid.Nil {
		writeProblem(w, http.StatusBadRequest, "quelleMandant and brandingId are required")
		return
	}
	ziel := scope(r)
	if in.QuelleMandant == ziel.TenantID {
		writeProblem(w, http.StatusUnprocessableEntity, "Das Branding ist bereits in diesem Mandanten")
		return
	}
	rq, ok := quellPrincipal(r, in.QuelleMandant)
	if !ok {
		s.log.Warn("security", "event", "bibliothek_denied", "sub", ziel.ActorSub, "tenant", ziel.TenantID, "quelle", in.QuelleMandant)
		writeProblem(w, http.StatusForbidden, "Brandings übernimmst du nur aus Mandanten, die du verwaltest (ISB oder Administration)")
		return
	}
	var dto BrandingDTO
	var logo []byte
	var mime string
	err := s.tx.InTenant(r.Context(), scope(rq), func(q db.Querier) error {
		b, err := q.GetBrandingByID(r.Context(), db.GetBrandingByIDParams{TenantID: in.QuelleMandant, ID: in.BrandingID})
		if err != nil {
			return err
		}
		dto = brandingDTO(b, nil, "")
		logo, mime, err = ladeLogo(rq, q, in.QuelleMandant, b.ID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "Branding im Quell-Mandanten nicht gefunden")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "bibliothek_kopie", "sub", ziel.ActorSub, "tenant", ziel.TenantID, "quelle", in.QuelleMandant,
		"branding", dto.Name, "request_id", middleware.GetReqID(r.Context()))
	dto.ID, dto.Standard, dto.Version = nil, false, 0
	s.speichereBranding(w, r, nil, dto, logo, mime, false)
}
