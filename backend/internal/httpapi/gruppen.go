package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Groups of people in a tenant. Access to restricted Verbünde can be given to
// a group instead of each person. A group either lists its members in the
// app or follows a group of the identity provider (idp_gruppe: the full
// group path in the token, e.g. "/tenants/acme/teams/it" or an AD group
// that Keycloak synchronises); its members are then refreshed at sign-in.

type Gruppe struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Beschreibung string    `json:"beschreibung"`
	IdpGruppe    string    `json:"idpGruppe"`
	Mitglieder   int       `json:"mitglieder"`
	Version      int32     `json:"version"`
}

type GruppenMitglied struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Quelle   string `json:"quelle"` // manuell | idp
}

func (s *Server) listGruppen(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []Gruppe{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.ListGruppen(r.Context(), sc.TenantID)
		for _, g := range rows {
			out = append(out, Gruppe{ID: g.ID, Name: g.Name, Beschreibung: g.Beschreibung, IdpGruppe: g.IdpGruppe,
				Mitglieder: int(g.Mitglieder), Version: g.Version})
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type gruppeIn struct {
	Name         string `json:"name"`
	Beschreibung string `json:"beschreibung"`
	IdpGruppe    string `json:"idpGruppe"`
	Version      int32  `json:"version"`
}

// fremderMandant reports whether an IdP group path lies in another tenant's
// group tree: following it would reveal memberships in that tenant.
func (s *Server) fremderMandant(idp, tenant string) bool {
	prefix := s.Options.TenantGroupPrefix
	if prefix == "" {
		prefix = "/tenants/"
	}
	return strings.HasPrefix(idp+"/", prefix) && !strings.HasPrefix(idp+"/", prefix+tenant+"/")
}

func (g *gruppeIn) pruefen() string {
	g.Name, g.Beschreibung, g.IdpGruppe = strings.TrimSpace(g.Name), strings.TrimSpace(g.Beschreibung), strings.TrimSpace(g.IdpGruppe)
	switch {
	case g.Name == "" || len([]rune(g.Name)) > 120:
		return "Name: 1 bis 120 Zeichen"
	case len([]rune(g.Beschreibung)) > 1000:
		return "Beschreibung: höchstens 1000 Zeichen"
	case len(g.IdpGruppe) > 300 || (g.IdpGruppe != "" && !strings.HasPrefix(g.IdpGruppe, "/")):
		return "IdP-Gruppe: vollständiger Pfad, beginnend mit „/“"
	}
	return ""
}

func (s *Server) gruppeFehler(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "Gruppe nicht gefunden oder zwischenzeitlich geändert")
	case pgCode(err) == "23505":
		writeProblem(w, http.StatusConflict, "Eine Gruppe mit diesem Namen oder dieser IdP-Gruppe gibt es schon")
	default:
		s.internalError(w, r, err)
	}
}

func (s *Server) createGruppe(w http.ResponseWriter, r *http.Request) {
	var in gruppeIn
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := in.pruefen(); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if s.fremderMandant(in.IdpGruppe, scope(r).TenantID) {
		writeProblem(w, http.StatusUnprocessableEntity, "IdP-Gruppe: nur Gruppen außerhalb der Mandantengruppen oder unterhalb des eigenen Mandanten")
		return
	}
	sc := scope(r)
	var g db.Gruppe
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		g, err = q.CreateGruppe(r.Context(), db.CreateGruppeParams{TenantID: sc.TenantID, Name: in.Name,
			Beschreibung: in.Beschreibung, IdpGruppe: in.IdpGruppe, CreatedBy: principal(r).Username})
		return err
	})
	if err != nil {
		s.gruppeFehler(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, Gruppe{ID: g.ID, Name: g.Name, Beschreibung: g.Beschreibung, IdpGruppe: g.IdpGruppe, Version: g.Version})
}

func (s *Server) updateGruppe(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in gruppeIn
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := in.pruefen(); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if s.fremderMandant(in.IdpGruppe, scope(r).TenantID) {
		writeProblem(w, http.StatusUnprocessableEntity, "IdP-Gruppe: nur Gruppen außerhalb der Mandantengruppen oder unterhalb des eigenen Mandanten")
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var g db.Gruppe
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		g, err = q.UpdateGruppe(r.Context(), db.UpdateGruppeParams{TenantID: sc.TenantID, ID: id, Name: in.Name,
			Beschreibung: in.Beschreibung, IdpGruppe: in.IdpGruppe, Version: in.Version})
		return err
	})
	if err != nil {
		s.gruppeFehler(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, Gruppe{ID: g.ID, Name: g.Name, Beschreibung: g.Beschreibung, IdpGruppe: g.IdpGruppe, Version: g.Version})
}

func (s *Server) deleteGruppe(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteGruppe(r.Context(), db.DeleteGruppeParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "Gruppe nicht gefunden")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listGruppenMitglieder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	out := []GruppenMitglied{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetGruppe(r.Context(), db.GetGruppeParams{TenantID: sc.TenantID, ID: id}); err != nil {
			return err
		}
		rows, err := q.ListGruppenMitglieder(r.Context(), db.ListGruppenMitgliederParams{TenantID: sc.TenantID, GruppeID: id})
		for _, m := range rows {
			out = append(out, GruppenMitglied{Username: m.Username, Name: m.Name, Quelle: m.Quelle})
		}
		return err
	})
	if err != nil {
		s.gruppeFehler(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putGruppenMitglieder replaces the members maintained in the app. Members
// from the identity provider stay; they follow the token.
func (s *Server) putGruppenMitglieder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Usernames []string `json:"usernames"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Usernames) > 2000 {
		writeProblem(w, http.StatusUnprocessableEntity, "at most 2000 members")
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetGruppe(r.Context(), db.GetGruppeParams{TenantID: sc.TenantID, ID: id}); err != nil {
			return err
		}
		if err := q.DeleteManuelleMitglieder(r.Context(), db.DeleteManuelleMitgliederParams{TenantID: sc.TenantID, GruppeID: id}); err != nil {
			return err
		}
		for _, u := range in.Usernames {
			if _, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: u}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnbekannterBenutzer
				}
				return err
			}
			if err := q.InsertGruppenMitglied(r.Context(), db.InsertGruppenMitgliedParams{TenantID: sc.TenantID, GruppeID: id,
				Username: u, Quelle: "manuell", CreatedBy: principal(r).Username}); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errUnbekannterBenutzer) {
		writeProblem(w, http.StatusUnprocessableEntity, "Unbekannte Person: Sie muss sich mindestens einmal angemeldet haben")
		return
	}
	if err != nil {
		s.gruppeFehler(w, r, err)
		return
	}
	s.log.Info("security", "event", "gruppe_mitglieder_geaendert", "sub", principal(r).Subject, "tenant", sc.TenantID,
		"gruppe", id.String(), "mitglieder", len(in.Usernames), "request_id", sc.RequestID)
	s.listGruppenMitglieder(w, r)
}

// syncIdpGruppen refreshes the person's membership in groups that follow the
// identity provider, from the groups in the token (at sign-in, via /me).
func syncIdpGruppen(r *http.Request, q db.Querier, p auth.Principal) error {
	gs, err := q.IdpGruppen(r.Context(), db.IdpGruppenParams{TenantID: p.TenantID, Username: p.Username})
	if err != nil {
		return err
	}
	for _, g := range gs {
		soll := slices.Contains(p.Groups, g.IdpGruppe)
		switch {
		case soll && !g.Mitglied:
			err = q.InsertGruppenMitglied(r.Context(), db.InsertGruppenMitgliedParams{TenantID: p.TenantID, GruppeID: g.ID,
				Username: p.Username, Quelle: "idp", CreatedBy: "idp"})
		case !soll && g.Mitglied:
			err = q.DeleteIdpMitglied(r.Context(), db.DeleteIdpMitgliedParams{TenantID: p.TenantID, GruppeID: g.ID, Username: p.Username})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// MandantInfo is one tenant of the person, with key figures.
type MandantInfo struct {
	ID           string   `json:"id"`
	Organisation string   `json:"organisation"`
	Rollen       []string `json:"rollen"`
	Verbuende    int      `json:"verbuende"`
	Aufgaben     int      `json:"aufgaben"`
	Ueberfaellig int      `json:"ueberfaellig"`
	Aktiv        bool     `json:"aktiv"`
}

// listMandanten is the consultant's portfolio: every tenant of the person
// with what they see there. Each tenant is read in its own transaction with
// the roles granted there, so the same isolation applies as when working in it.
func (s *Server) listMandanten(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	out := []MandantInfo{}
	namen := s.registerNamen(r.Context())
	for _, m := range p.Mandanten {
		pm, err := p.Select(m.ID)
		if err != nil {
			continue
		}
		info := MandantInfo{ID: m.ID, Organisation: namen[m.ID], Rollen: nonNil(pm.Roles), Aktiv: m.ID == p.TenantID}
		if !pm.HasAnyRole(auth.ReadRoles...) {
			out = append(out, info)
			continue
		}
		sc := scope(r.WithContext(auth.WithPrincipal(r.Context(), pm)))
		err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			x, err := q.MandantUebersicht(r.Context(), db.MandantUebersichtParams{TenantID: m.ID, Username: p.Username})
			info.Verbuende, info.Aufgaben, info.Ueberfaellig = int(x.Verbuende), int(x.Aufgaben), int(x.Ueberfaellig)
			if info.Organisation == "" {
				info.Organisation = x.Organisation
			}
			return err
		})
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		out = append(out, info)
	}
	writeJSON(w, http.StatusOK, out)
}
