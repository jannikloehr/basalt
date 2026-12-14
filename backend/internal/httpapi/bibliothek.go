package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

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
	hierBranding := map[string]bool{}
	if err := s.tx.InTenant(r.Context(), ziel, func(q db.Querier) error {
		ks, err := q.ListKataloge(r.Context())
		for _, k := range ks {
			if k.TenantID.Valid {
				hier[k.Kuerzel+"\x00"+k.Version] = true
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
					Anforderungen: k.AnzahlAnforderungen, Vorhanden: hier[k.Kuerzel+"\x00"+k.Version]}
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
		for _, g := range ks {
			if g.ZuKatalogID.Valid && uuid.UUID(g.ZuKatalogID.Bytes) == in.KatalogID {
				l, err := katalogInhalt(r.Context(), q, g)
				if err != nil {
					return err
				}
				listen = append(listen, l)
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
	err = s.tx.InTenant(r.Context(), ziel, func(q db.Querier) error {
		var err error
		if neu, err = katalogSchreiben(r.Context(), q, ziel.TenantID, haupt, tenant, "Berater-Bibliothek"); err != nil {
			return err
		}
		for _, l := range listen {
			gk, err := katalogSchreiben(r.Context(), q, ziel.TenantID, l, tenant, "Berater-Bibliothek")
			if err != nil {
				return err
			}
			if err := q.SetZuKatalog(r.Context(), db.SetZuKatalogParams{ZuKatalogID: pgtype.UUID{Bytes: neu.ID, Valid: true}, ID: gk.ID, TenantID: ziel.TenantID}); err != nil {
				return err
			}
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
	writeJSON(w, http.StatusCreated, toKatalog(neu))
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
