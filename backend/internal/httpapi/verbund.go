package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Verbund is the API representation of an Informationsverbund.
type Verbund struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Beschreibung   string     `json:"beschreibung"`
	Vorgehensweise string     `json:"vorgehensweise"`
	Version        int32      `json:"version"`
	CreatedBy      string     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	BrandingID     *uuid.UUID `json:"brandingId"` // report branding; null = default
	// ZugriffBeschraenkt: only listed people (and ISB, administration,
	// auditors) see the Verbund. MeinZugriff (single Verbund only): alle |
	// bearbeiten | lesen | offen.
	ZugriffBeschraenkt bool   `json:"zugriffBeschraenkt"`
	MeinZugriff        string `json:"meinZugriff,omitempty"`
	// MeineRegelwerke (single Verbund only): frameworks the caller may see;
	// absent = all.
	MeineRegelwerke []string `json:"meineRegelwerke,omitempty"`
	// Vorlage (single Verbund only): marked as template.
	Vorlage *VorlageMeta `json:"vorlage,omitempty"`
	// Herkunft (single Verbund only): the template it was built from.
	Herkunft *Herkunft `json:"herkunft,omitempty"`
}

func toVerbund(v db.Informationsverbund) Verbund {
	return Verbund{
		ID: v.ID, Name: v.Name, Beschreibung: v.Beschreibung, Vorgehensweise: v.Vorgehensweise,
		Version: v.Version, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
		BrandingID: uuidPtr(v.BrandingID), ZugriffBeschraenkt: v.ZugriffBeschraenkt,
	}
}

type verbundInput struct {
	Name           string `json:"name"`
	Beschreibung   string `json:"beschreibung"`
	Vorgehensweise string `json:"vorgehensweise"`
	Version        int32  `json:"version"` // required for updates (optimistic locking)
	// KatalogIDs (create only): frameworks assigned right away. Without a
	// BSI catalog the approach defaults to "keine".
	KatalogIDs []uuid.UUID `json:"katalogIds,omitempty"`
	// ZugriffBeschraenkt (create only, default false): only the creator and
	// roles that see all Verbünde get access.
	ZugriffBeschraenkt *bool `json:"zugriffBeschraenkt,omitempty"`
}

// vorgehensweisen: IT-Grundschutz approaches (BSI 200-2) or none, for a
// Verbund that follows other frameworks only.
var vorgehensweisen = []string{"basis", "standard", "kern", "keine"}

// bsiKatalogTypen need an IT-Grundschutz approach.
var bsiKatalogTypen = []string{"grundschutz++", "kompendium", "verinice"}

// ohneGrundschutz tells whether the Verbund follows other frameworks only:
// catalogs are assigned, but none of IT-Grundschutz (Kompendium,
// Grundschutz++, Bausteine from verinice). Without any catalog nothing is
// decided yet, so the BSI approach is kept.
func ohneGrundschutz(r *http.Request, q db.Querier, tenantID string, vid uuid.UUID) (ohne, bsi bool, err error) {
	// All catalogs of the Verbund, not only those the caller may see.
	ks, err := q.ListVerbundKataloge(r.Context(), db.ListVerbundKatalogeParams{TenantID: tenantID, VerbundID: vid})
	if err != nil {
		return false, false, err
	}
	bsi = slices.ContainsFunc(ks, func(k db.Katalog) bool { return slices.Contains(bsiKatalogTypen, k.Typ) })
	return ohneGrundschutzKataloge(len(ks), bsi), bsi, nil
}

// vorgehensweiseAngleichen makes the approach follow the assigned catalogs
// (BSI 200-2 only with IT-Grundschutz): "keine" without a BSI catalog,
// "standard" when a BSI catalog comes in and none was set.
func vorgehensweiseAngleichen(r *http.Request, q db.Querier, tenantID string, vid uuid.UUID) error {
	v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: tenantID, ID: vid})
	if err != nil {
		return err
	}
	ohne, _, err := ohneGrundschutz(r, q, tenantID, vid)
	if err != nil {
		return err
	}
	ziel := v.Vorgehensweise
	switch {
	case ohne:
		ziel = "keine"
	case v.Vorgehensweise == "keine":
		ziel = "standard"
	}
	if ziel == v.Vorgehensweise {
		return nil
	}
	return q.SetVorgehensweise(r.Context(), db.SetVorgehensweiseParams{TenantID: tenantID, ID: vid, Vorgehensweise: ziel})
}

func ohneGrundschutzKataloge(anzahl int, bsi bool) bool { return anzahl > 0 && !bsi }

var errVorgehensweiseFehlt = errors.New("Für IT-Grundschutz-Kataloge ist eine Vorgehensweise (Basis, Standard oder Kern) nötig")

func (in *verbundInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Vorgehensweise == "" && len(in.KatalogIDs) == 0 {
		in.Vorgehensweise = "standard"
	}
	switch {
	case len(in.KatalogIDs) > 20:
		return errors.New("at most 20 catalogs")
	case in.Name == "":
		return errors.New("name is required")
	case utf8.RuneCountInString(in.Name) > 200:
		return errors.New("name must be at most 200 characters")
	case utf8.RuneCountInString(in.Beschreibung) > 10000:
		return errors.New("beschreibung must be at most 10000 characters")
	case in.Vorgehensweise != "" && !slices.Contains(vorgehensweisen, in.Vorgehensweise):
		return errors.New("vorgehensweise must be one of basis, standard, kern, keine")
	}
	return nil
}

func (s *Server) listVerbuende(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	var rows []db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		rows, err = q.ListVerbuende(r.Context(), p.TenantID)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]Verbund, 0, len(rows))
	for _, v := range rows {
		out = append(out, toVerbund(v))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	var in verbundInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var created db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		// Frameworks chosen at creation: visible (RLS), no threat lists.
		bsi := false
		for _, kid := range in.KatalogIDs {
			k, err := q.GetKatalog(r.Context(), kid)
			if err != nil {
				return err
			}
			if k.Typ == "gefaehrdungen" {
				return errKeinAnforderungskatalog
			}
			bsi = bsi || slices.Contains(bsiKatalogTypen, k.Typ)
		}
		switch {
		case in.Vorgehensweise == "" && bsi:
			in.Vorgehensweise = "standard"
		case in.Vorgehensweise == "":
			in.Vorgehensweise = "keine"
		case in.Vorgehensweise == "keine" && bsi:
			return errVorgehensweiseFehlt
		}
		created, err = q.CreateVerbund(r.Context(), db.CreateVerbundParams{
			TenantID: p.TenantID, Name: in.Name, Beschreibung: in.Beschreibung,
			Vorgehensweise: in.Vorgehensweise, CreatedBy: p.Username,
		})
		if err != nil {
			return err
		}
		for _, kid := range in.KatalogIDs {
			if err := q.AddVerbundKatalog(r.Context(), db.AddVerbundKatalogParams{TenantID: p.TenantID, VerbundID: created.ID, KatalogID: kid, CreatedBy: p.Username}); err != nil {
				return err
			}
		}
		// Restricted to the creator on request (the web form asks by default;
		// API clients keep the previous, open behaviour).
		if in.ZugriffBeschraenkt != nil && *in.ZugriffBeschraenkt {
			created.ZugriffBeschraenkt = true
			return beschraenkeNeuenVerbund(r, q, p.TenantID, created.ID)
		}
		return nil
	})
	switch {
	case errors.Is(err, errKeinAnforderungskatalog), errors.Is(err, errVorgehensweiseFehlt), errors.Is(err, errTokenBeschraenkt):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusUnprocessableEntity, "unknown catalog")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/verbuende/"+created.ID.String())
	writeJSON(w, http.StatusCreated, toVerbund(created))
}

func (s *Server) getVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var v db.Informationsverbund
	var ich Rechte
	var vorlage *VorlageMeta
	var herkunft *Herkunft
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if v, err = q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: id}); err != nil {
			return err
		}
		if ich, err = meineRechte(r, q, v); err != nil {
			return err
		}
		if vl, err := q.GetVerbundVorlage(r.Context(), db.GetVerbundVorlageParams{TenantID: p.TenantID, VerbundID: id}); err == nil {
			vorlage = &VorlageMeta{Titel: vl.Titel, Herausgeber: vl.Herausgeber, Version: vl.ProfilVersion, Quelle: vl.Quelle, Hinweis: vl.Hinweis, Branche: vl.Branche}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if h, err := q.GetVerbundHerkunft(r.Context(), db.GetVerbundHerkunftParams{TenantID: p.TenantID, VerbundID: id}); err == nil {
			herkunft = &Herkunft{Art: h.Art, Titel: h.Titel, Herausgeber: h.Herausgeber, Version: h.ProfilVersion, Quelle: h.Quelle}
			if h.Art == "anderer_mandant" {
				herkunft.Version = "" // free text of the other client
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := toVerbund(v)
	out.MeinZugriff, out.MeineRegelwerke = ich.Zugriff, ich.Regelwerke
	out.Vorlage, out.Herkunft = vorlage, herkunft
	writeJSON(w, http.StatusOK, out)
}

var errVersionConflict = errors.New("version conflict")

func (s *Server) updateVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in verbundInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if in.Version < 1 {
		writeProblem(w, http.StatusUnprocessableEntity, "version is required")
		return
	}
	var updated db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		// The approach follows the catalogs: without an IT-Grundschutz
		// catalog there is none; with one, "keine" is not allowed.
		ohne, bsi, err := ohneGrundschutz(r, q, sc.TenantID, id)
		if err != nil {
			return err
		}
		switch {
		case ohne:
			in.Vorgehensweise = "keine"
		case bsi && in.Vorgehensweise == "keine":
			return errVorgehensweiseFehlt
		}
		updated, err = q.UpdateVerbund(r.Context(), db.UpdateVerbundParams{
			TenantID: p.TenantID, ID: id, Version: in.Version,
			Name: in.Name, Beschreibung: in.Beschreibung, Vorgehensweise: in.Vorgehensweise,
		})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// No row updated: either it does not exist or the version is stale.
		if _, getErr := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: id}); getErr != nil {
			return getErr
		}
		return errVersionConflict
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errVorgehensweiseFehlt):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "informationsverbund was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toVerbund(updated))
	}
}

// deleteVerbund deletes a Verbund with all its contents in one transaction.
// Each deleted row is recorded in the audit trail (with the given reason).
func (s *Server) deleteVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		ctx := r.Context()
		if _, err := q.GetVerbund(ctx, db.GetVerbundParams{TenantID: p.TenantID, ID: id}); err != nil {
			return err
		}
		t, v := p.TenantID, id
		for _, del := range []func() error{
			func() error { return q.DeleteVerbundTisax(ctx, db.DeleteVerbundTisaxParams{TenantID: t, VerbundID: v}) },
			func() error {
				return q.DeleteVerbundTisaxLabel(ctx, db.DeleteVerbundTisaxLabelParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundNachweise(ctx, db.DeleteVerbundNachweiseParams{TenantID: t, VerbundID: v})
			},
			func() error { return q.DeleteVerbundSoa(ctx, db.DeleteVerbundSoaParams{TenantID: t, VerbundID: v}) },
			func() error { return q.DeleteVerbundBia(ctx, db.DeleteVerbundBiaParams{TenantID: t, VerbundID: v}) },
			func() error {
				return q.DeleteVerbundBcmRessourcen(ctx, db.DeleteVerbundBcmRessourcenParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundRisiken(ctx, db.DeleteVerbundRisikenParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundRisikoObjekte(ctx, db.DeleteVerbundRisikoObjekteParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundUmsetzung(ctx, db.DeleteVerbundUmsetzungParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundBausteinAusschluesse(ctx, db.DeleteVerbundBausteinAusschluesseParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundAusnahmen(ctx, db.DeleteVerbundAusnahmenParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundKataloge(ctx, db.DeleteVerbundKatalogeParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundNetzplan(ctx, db.DeleteVerbundNetzplanParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundBeziehungen(ctx, db.DeleteVerbundBeziehungenParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundSchutzbedarf(ctx, db.DeleteVerbundSchutzbedarfParams{TenantID: t, VerbundID: v})
			},
			func() error {
				return q.DeleteVerbundZielobjekte(ctx, db.DeleteVerbundZielobjekteParams{TenantID: t, VerbundID: v})
			},
		} {
			if err := del(); err != nil {
				return err
			}
		}
		n, err = q.DeleteVerbund(ctx, db.DeleteVerbundParams{TenantID: p.TenantID, ID: id})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	case n == 0:
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	}
	s.log.Info("security", "event", "verbund_geloescht", "sub", sc.ActorSub, "tenant", sc.TenantID, "verbund", id)
	w.WriteHeader(http.StatusNoContent)
}

// getVerbundInhalt reports what a deletion would remove (for the confirmation).
func (s *Server) getVerbundInhalt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var x db.VerbundInhaltRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		x, err = q.VerbundInhalt(r.Context(), db.VerbundInhaltParams{TenantID: sc.TenantID, VerbundID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, x)
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}
