package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/keycloak"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// InstanzRunner runs fn in a transaction without tenant, for the
// instance-wide tables (implemented by store.Store).
type InstanzRunner interface {
	Instanzweit(ctx context.Context, sc store.Scope, fn func(q db.Querier) error) error
}

// betriebCache holds the deployment model briefly, so the authentication of
// each request does not hit the database. Changes on another replica take
// effect after betriebTTL.
type betriebCache struct {
	mu      sync.Mutex
	wert    auth.Betrieb
	geladen time.Time
}

const betriebTTL = 15 * time.Second

func (s *Server) betrieb(ctx context.Context) (auth.Betrieb, error) {
	c := &s.betriebC
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.geladen.IsZero() && time.Since(c.geladen) < betriebTTL {
		return c.wert, nil
	}
	var b auth.Betrieb
	err := s.inst.Instanzweit(ctx, store.Scope{ActorSub: "system:betrieb"}, func(q db.Querier) error {
		in, err := q.GetInstanz(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		b.Modus, b.Mandant = in.Betriebsmodus, in.MandantID.String
		b.Aktiv, err = q.AktiveMandanten(ctx)
		return err
	})
	if err != nil {
		return b, err
	}
	c.wert, c.geladen = b, time.Now()
	return b, nil
}

func (s *Server) betriebVergessen() {
	s.betriebC.mu.Lock()
	s.betriebC.geladen = time.Time{}
	s.betriebC.mu.Unlock()
}

// resolveBetrieb applies the deployment model to each authenticated request
// (nil InstanzRunner: tests without deployment model, principal unchanged).
func (s *Server) resolveBetrieb(ctx context.Context, p auth.Principal) (auth.Principal, error) {
	if s.inst == nil {
		return p, nil
	}
	b, err := s.betrieb(ctx)
	if err != nil {
		return p, fmt.Errorf("%w: %v", auth.ErrBetrieb, err)
	}
	return b.Resolve(p)
}

// Einrichtung is the result of the initial setup.
type Einrichtung struct {
	Betrieb      string `json:"betrieb"` // "" = pending
	Organisation string `json:"organisation"`
	Mandant      string `json:"mandant,omitempty"`
	Version      int32  `json:"version,omitempty"`
	// Betreiber: the caller may carry out the setup and manage tenants.
	Betreiber bool `json:"betreiber"`
	// CodeErforderlich: the setup needs the one-time setup code from the
	// server log or the deployment secret.
	CodeErforderlich bool `json:"codeErforderlich"`
	// KeycloakAutomatisch: groups of new tenants are created in Keycloak.
	KeycloakAutomatisch bool `json:"keycloakAutomatisch"`
}

func (s *Server) getEinrichtung(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	out := Einrichtung{Betreiber: p.Betreiber, CodeErforderlich: s.Options.EinrichtungsCode != "",
		KeycloakAutomatisch: s.Options.Keycloak != nil}
	err := s.inst.Instanzweit(r.Context(), scope(r), func(q db.Querier) error {
		in, err := q.GetInstanz(r.Context())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Betrieb, out.Organisation, out.Mandant, out.Version = in.Betriebsmodus, in.Organisation, in.MandantID.String, in.Version
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !p.Betreiber {
		// Others only learn whether the setup is done; organisation, tenant
		// and setup options are for the operator.
		out = Einrichtung{Betrieb: out.Betrieb}
	}
	writeJSON(w, http.StatusOK, out)
}

// EinrichtungRequest chooses the deployment model.
type EinrichtungRequest struct {
	Code         string `json:"code"`
	Betrieb      string `json:"betrieb"`
	Organisation string `json:"organisation"`
	// Mandant: Eigenbetrieb the one tenant (required), Dienstleister the
	// first client (optional).
	Mandant *MandantRequest `json:"mandant"`
}

type MandantRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var mandantIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Eingerichtet reports whether the deployment model has been chosen.
func (s *Server) Eingerichtet(ctx context.Context) (bool, error) {
	b, err := s.betrieb(ctx)
	return b.Modus != "", err
}

// ungueltig is an input error (422).
type ungueltig string

func (u ungueltig) Error() string { return string(u) }

var (
	ErrEingerichtet = errors.New("Die Ersteinrichtung ist bereits abgeschlossen")
	errMandantDa    = errors.New("Einen Mandanten mit dieser Kennung gibt es schon")
	errMandantFehlt = errors.New("tenant not found")
	errVeraltet     = errors.New("stale version")
)

func (m *MandantRequest) pruefen() error {
	m.ID, m.Name = strings.TrimSpace(m.ID), strings.TrimSpace(m.Name)
	if !mandantIDRe.MatchString(m.ID) {
		return ungueltig("Kennung: Kleinbuchstaben, Ziffern, - und _ (höchstens 63 Zeichen), z. B. musterfirma")
	}
	if m.Name == "" || len([]rune(m.Name)) > 200 {
		return ungueltig("Name des Mandanten fehlt oder ist zu lang")
	}
	return nil
}

func (e *EinrichtungRequest) pruefen() error {
	e.Organisation = strings.TrimSpace(e.Organisation)
	if e.Organisation == "" || len([]rune(e.Organisation)) > 200 {
		return ungueltig("Organisation fehlt oder ist zu lang")
	}
	switch e.Betrieb {
	case auth.Eigenbetrieb:
		if e.Mandant == nil {
			return ungueltig("Im Eigenbetrieb ist der Mandant anzugeben")
		}
	case auth.Dienstleister:
	default:
		return ungueltig("Betrieb: eigenbetrieb oder dienstleister")
	}
	if e.Mandant != nil {
		return e.Mandant.pruefen()
	}
	return nil
}

// Einrichten records the deployment model (setup dialog or GRC_BETRIEBSMODUS
// at start). ErrEingerichtet if it was already chosen.
func (s *Server) Einrichten(ctx context.Context, sc store.Scope, e EinrichtungRequest) error {
	if err := e.pruefen(); err != nil {
		return err
	}
	err := s.inst.Instanzweit(ctx, sc, func(q db.Querier) error {
		if _, err := q.GetInstanz(ctx); err == nil {
			return ErrEingerichtet
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var mid pgtype.Text
		if e.Mandant != nil {
			if _, err := q.CreateMandant(ctx, db.CreateMandantParams{ID: e.Mandant.ID, Name: e.Mandant.Name, AngelegtVon: sc.ActorSub}); err != nil {
				if pgCode(err) == "23505" {
					return errMandantDa
				}
				return err
			}
			if e.Betrieb == auth.Eigenbetrieb {
				mid = pgtype.Text{String: e.Mandant.ID, Valid: true}
			}
		}
		n, err := q.CreateInstanz(ctx, db.CreateInstanzParams{Betriebsmodus: e.Betrieb, Organisation: e.Organisation,
			MandantID: mid, EingerichtetVon: sc.ActorSub})
		if err == nil && n == 0 {
			return ErrEingerichtet // a concurrent setup won
		}
		return err
	})
	if err != nil {
		return err
	}
	s.betriebVergessen()
	if e.Mandant != nil {
		return s.standardBranding(ctx, sc, *e.Mandant)
	}
	return nil
}

// standardBranding gives a new tenant its default branding with the name of
// the organisation (reports, tenant overview), unless it has one.
func (s *Server) standardBranding(ctx context.Context, sc store.Scope, m MandantRequest) error {
	sc.TenantID = m.ID
	return s.tx.InTenant(ctx, sc, func(q db.Querier) error {
		if _, err := q.GetStandardBranding(ctx, m.ID); err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err := q.CreateBranding(ctx, db.CreateBrandingParams{TenantID: m.ID, Name: "Standard", Organisation: m.Name,
			Primaerfarbe: "#1F4E5F", Einstufung: "Intern", CreatedBy: sc.Username})
		return err
	})
}

func (s *Server) postEinrichtung(w http.ResponseWriter, r *http.Request) {
	var e EinrichtungRequest
	if err := decodeJSON(r, &e); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	p := principal(r)
	want := s.Options.EinrichtungsCode
	if want != "" && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(e.Code)), []byte(want)) != 1 {
		s.log.Warn("security", "event", "einrichtung_code_falsch", "sub", p.Subject,
			"remote", r.RemoteAddr, "request_id", middleware.GetReqID(r.Context()))
		writeProblem(w, http.StatusForbidden, "Einrichtungscode stimmt nicht")
		return
	}
	err := s.Einrichten(r.Context(), scope(r), e)
	var ug ungueltig
	switch {
	case errors.Is(err, ErrEingerichtet), errors.Is(err, errMandantDa):
		writeProblem(w, http.StatusConflict, err.Error())
		return
	case errors.As(err, &ug):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	s.log.Warn("security", "event", "einrichtung_abgeschlossen", "sub", p.Subject, "user", p.Username,
		"betrieb", e.Betrieb, "request_id", middleware.GetReqID(r.Context()))
	s.getEinrichtung(w, r)
}

// requireBetreiber guards the instance administration: realm role grc-admin,
// with a second factor when MFA is enforced.
func (s *Server) requireBetreiber(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if !p.Betreiber {
			s.log.Warn("security", "event", "authz_denied", "sub", p.Subject, "reason", "betreiber",
				"method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
			writeProblem(w, http.StatusForbidden, "Nur der Betreiber der Instanz (Realm-Rolle grc-admin)")
			return
		}
		if s.Options.MFAPflicht && r.Method != http.MethodGet && !p.HasMFA() {
			s.log.Warn("security", "event", "mfa_required", "sub", p.Subject, "path", r.URL.Path,
				"request_id", middleware.GetReqID(r.Context()))
			writeProblem(w, http.StatusForbidden, "Für Änderungen mit dieser Rolle ist eine Anmeldung mit zweitem Faktor erforderlich")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireEingerichtet: the instance administration needs a finished setup.
func (s *Server) requireEingerichtet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principal(r).Betrieb == "" {
			writeProblem(w, http.StatusConflict, "Ersteinrichtung ausstehend")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RegisterMandant is a tenant of the instance.
type RegisterMandant struct {
	db.Mandant
	// Gruppe: group of the identity provider for its members.
	Gruppe string `json:"gruppe"`
	// Keycloak: groups created automatically when the tenant was created.
	Keycloak *KeycloakErgebnis `json:"keycloak,omitempty"`
}

// KeycloakErgebnis reports the automatic creation of the tenant groups.
type KeycloakErgebnis struct {
	keycloak.Ergebnis
	Fehler string `json:"fehler,omitempty"`
}

func (s *Server) registerMandant(m db.Mandant) RegisterMandant {
	return RegisterMandant{Mandant: m, Gruppe: s.Options.TenantGroupPrefix + m.ID}
}

func (s *Server) listMandantRegister(w http.ResponseWriter, r *http.Request) {
	out := []RegisterMandant{}
	err := s.inst.Instanzweit(r.Context(), scope(r), func(q db.Querier) error {
		ms, err := q.ListMandantRegister(r.Context())
		for _, m := range ms {
			out = append(out, s.registerMandant(m))
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createMandant(w http.ResponseWriter, r *http.Request) {
	var m MandantRequest
	if err := decodeJSON(r, &m); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.pruefen(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	p, sc := principal(r), scope(r)
	if p.Betrieb != auth.Dienstleister {
		writeProblem(w, http.StatusConflict, "Im Eigenbetrieb gibt es genau einen Mandanten. Für mehrere Kunden den Betrieb auf Dienstleister umstellen.")
		return
	}
	var out db.Mandant
	err := s.inst.Instanzweit(r.Context(), sc, func(q db.Querier) error {
		var err error
		out, err = q.CreateMandant(r.Context(), db.CreateMandantParams{ID: m.ID, Name: m.Name, AngelegtVon: p.Username})
		return err
	})
	if pgCode(err) == "23505" {
		writeProblem(w, http.StatusConflict, errMandantDa.Error())
		return
	}
	if err == nil {
		err = s.standardBranding(r.Context(), sc, m)
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.betriebVergessen()
	s.log.Warn("security", "event", "mandant_angelegt", "sub", p.Subject, "user", p.Username,
		"mandant", m.ID, "request_id", middleware.GetReqID(r.Context()))
	res := s.registerMandant(out)
	if s.Options.Keycloak != nil {
		// The tenant exists either way; a Keycloak failure is reported and
		// can be repeated (POST …/keycloak) or done by script.
		res.Keycloak = s.gruppenAnlegen(r, m.ID)
	}
	writeJSON(w, http.StatusCreated, res)
}

type MandantUpdate struct {
	Name    string `json:"name"`
	Aktiv   bool   `json:"aktiv"`
	Version int32  `json:"version"`
}

func (s *Server) updateMandant(w http.ResponseWriter, r *http.Request) {
	var u MandantUpdate
	if err := decodeJSON(r, &u); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	m := MandantRequest{ID: id, Name: u.Name}
	if err := m.pruefen(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	p := principal(r)
	b, err := s.betrieb(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !u.Aktiv && b.Modus == auth.Eigenbetrieb && b.Mandant == id {
		writeProblem(w, http.StatusConflict, "Den einzigen Mandanten im Eigenbetrieb kann man nicht deaktivieren")
		return
	}
	var out db.Mandant
	err = s.inst.Instanzweit(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		out, err = q.UpdateMandant(r.Context(), db.UpdateMandantParams{ID: id, Name: m.Name, Aktiv: u.Aktiv, Version: u.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, e := q.GetMandant(r.Context(), id); errors.Is(e, pgx.ErrNoRows) {
				return errMandantFehlt
			}
			return errVeraltet
		}
		return err
	})
	switch {
	case errors.Is(err, errMandantFehlt):
		writeProblem(w, http.StatusNotFound, "Mandant nicht gefunden")
		return
	case errors.Is(err, errVeraltet):
		writeProblem(w, http.StatusConflict, "Der Mandant wurde inzwischen geändert")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	s.betriebVergessen()
	s.log.Warn("security", "event", "mandant_geaendert", "sub", p.Subject, "user", p.Username,
		"mandant", id, "aktiv", u.Aktiv, "request_id", middleware.GetReqID(r.Context()))
	writeJSON(w, http.StatusOK, s.registerMandant(out))
}

// BetriebUpdate changes the organisation name or the deployment model.
type BetriebUpdate struct {
	Betrieb      string `json:"betrieb"`
	Organisation string `json:"organisation"`
	Version      int32  `json:"version"`
}

// putBetrieb: an organisation that started on its own can let a service
// provider take over (eigenbetrieb → dienstleister; its tenant stays), and
// back when exactly one active tenant remains.
func (s *Server) putBetrieb(w http.ResponseWriter, r *http.Request) {
	var u BetriebUpdate
	if err := decodeJSON(r, &u); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	u.Organisation = strings.TrimSpace(u.Organisation)
	if u.Organisation == "" || len([]rune(u.Organisation)) > 200 {
		writeProblem(w, http.StatusUnprocessableEntity, "Organisation fehlt oder ist zu lang")
		return
	}
	if u.Betrieb != auth.Eigenbetrieb && u.Betrieb != auth.Dienstleister {
		writeProblem(w, http.StatusUnprocessableEntity, "Betrieb: eigenbetrieb oder dienstleister")
		return
	}
	p := principal(r)
	err := s.inst.Instanzweit(r.Context(), scope(r), func(q db.Querier) error {
		var mid pgtype.Text
		if u.Betrieb == auth.Eigenbetrieb {
			aktiv, err := q.AktiveMandanten(r.Context())
			if err != nil {
				return err
			}
			if len(aktiv) != 1 {
				return errBetriebWechsel
			}
			mid = pgtype.Text{String: aktiv[0], Valid: true}
		}
		_, err := q.UpdateInstanz(r.Context(), db.UpdateInstanzParams{Betriebsmodus: u.Betrieb, Organisation: u.Organisation,
			MandantID: mid, Version: u.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVeraltet
		}
		return err
	})
	switch {
	case errors.Is(err, errBetriebWechsel):
		writeProblem(w, http.StatusConflict, err.Error())
		return
	case errors.Is(err, errVeraltet):
		writeProblem(w, http.StatusConflict, "Die Einrichtung wurde inzwischen geändert")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	s.betriebVergessen()
	s.log.Warn("security", "event", "betrieb_geaendert", "sub", p.Subject, "user", p.Username,
		"betrieb", u.Betrieb, "request_id", middleware.GetReqID(r.Context()))
	s.getEinrichtung(w, r)
}

var errBetriebWechsel = errors.New("Eigenbetrieb braucht genau einen aktiven Mandanten; zuerst die übrigen deaktivieren")

// gruppenAnlegen creates the Keycloak groups of a tenant.
func (s *Server) gruppenAnlegen(r *http.Request, id string) *KeycloakErgebnis {
	p := principal(r)
	e, err := s.Options.Keycloak.MandantGruppen(r.Context(), s.Options.TenantGroupPrefix, id)
	out := &KeycloakErgebnis{Ergebnis: e}
	if err != nil {
		s.log.Error("keycloak groups", "err", err, "mandant", id, "request_id", middleware.GetReqID(r.Context()))
		out.Fehler = "Keycloak-Gruppen konnten nicht angelegt werden; bitte erneut versuchen oder das Skript nutzen"
	}
	if len(e.Angelegt) > 0 {
		s.log.Warn("security", "event", "keycloak_gruppen_angelegt", "sub", p.Subject, "user", p.Username,
			"mandant", id, "gruppen", strings.Join(e.Angelegt, ","), "request_id", middleware.GetReqID(r.Context()))
	}
	return out
}

// mandantImRegister: 404 unless the tenant is registered.
func (s *Server) mandantImRegister(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	err := s.inst.Instanzweit(r.Context(), scope(r), func(q db.Querier) error {
		_, err := q.GetMandant(r.Context(), id)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "Mandant nicht gefunden")
		return "", false
	case err != nil:
		s.internalError(w, r, err)
		return "", false
	}
	return id, true
}

// keycloakSkript returns a kcadm.sh script that creates the groups of a
// tenant. Basalt needs no Keycloak credentials for it.
func (s *Server) keycloakSkript(w http.ResponseWriter, r *http.Request) {
	id, ok := s.mandantImRegister(w, r)
	if !ok {
		return
	}
	realm := s.Options.KeycloakRealm
	if realm == "" {
		realm = "grc"
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="keycloak-`+id+`.sh"`)
	_, _ = w.Write([]byte(keycloak.Skript(realm, s.Options.TenantGroupPrefix, id)))
}

// keycloakGruppen creates (or completes) the groups of a tenant.
func (s *Server) keycloakGruppen(w http.ResponseWriter, r *http.Request) {
	if s.Options.Keycloak == nil {
		writeProblem(w, http.StatusConflict, "Keine automatische Anlage in Keycloak eingerichtet; bitte das Skript nutzen")
		return
	}
	id, ok := s.mandantImRegister(w, r)
	if !ok {
		return
	}
	e := s.gruppenAnlegen(r, id)
	if e.Fehler != "" {
		writeProblem(w, http.StatusBadGateway, e.Fehler)
		return
	}
	writeJSON(w, http.StatusOK, e)
}
