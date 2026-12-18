package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// API tokens for integrations: a secret bound to one tenant and one role
// (reader or editor), created and revoked by ISB/administration. A token
// acts like a person without access to restricted Verbünde: it never gets
// the roles that see everything (ISB, administration, auditors), and no
// role that must sign in with a second factor. Only the SHA-256 is stored.

const (
	// apiTokenPraefix marks Grisma tokens, so they never reach the JWT
	// check (and JWTs never reach the token lookup).
	apiTokenPraefix = "bas_"
	apiTokenLaenge  = len(apiTokenPraefix) + 43 // 32 random bytes, base64url
	// apiTokenJeMinute limits requests per token, independent of the IP.
	apiTokenJeMinute = 300
	// apiTokenFehlversuche: failed token sign-ins per client address and
	// minute before further attempts are refused.
	apiTokenFehlversuche = 30
	apiTokenMaxTage      = 365
)

var apiTokenRollen = []string{auth.RoleReader, auth.RoleEditor}

// apiTokenGesperrt are paths a token may not use: personal settings,
// calendar subscription and test mails belong to people; setup and the
// tenant register to the operator; Verbünde from templates are created
// restricted to their creator, which a token cannot be.
var apiTokenGesperrt = []string{"/api/v1/me/", "/api/v1/einrichtung", "/api/v1/plattform", "/api/v1/api-token",
	"/api/v1/webhooks", "/api/v1/verbuende/aus-vorlage"}

// apiTokenLesend are the changing requests a reader token may make: the
// MCP endpoint reads via POST. Everything else changing needs editor.
var apiTokenLesend = []string{"/api/v1/mcp"}

type ApiToken struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Anzeige       string     `json:"anzeige"`
	Rolle         string     `json:"rolle"`
	GueltigBis    time.Time  `json:"gueltigBis"`
	CreatedBy     string     `json:"createdBy"`
	CreatedByName string     `json:"createdByName"`
	CreatedAt     time.Time  `json:"createdAt"`
	WiderrufenAm  *time.Time `json:"widerrufenAm"`
	WiderrufenVon string     `json:"widerrufenVon"`
	Zuletzt       *time.Time `json:"zuletzt"`
	// Token is returned once, right after creating; it cannot be read again.
	Token string `json:"token,omitempty"`
}

func apiTokenDTO(t db.ListApiTokenRow) ApiToken {
	return ApiToken{ID: t.ID, Name: t.Name, Anzeige: t.Anzeige, Rolle: t.Rolle, GueltigBis: t.GueltigBis,
		CreatedBy: t.CreatedBy, CreatedByName: t.CreatedByName, CreatedAt: t.CreatedAt,
		WiderrufenAm: zeitPtr(t.WiderrufenAm), WiderrufenVon: t.WiderrufenVon, Zuletzt: zeitPtr(t.Zuletzt)}
}

func (s *Server) listApiToken(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []ApiToken{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.ListApiToken(r.Context(), sc.TenantID)
		for _, t := range rows {
			out = append(out, apiTokenDTO(t))
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type ApiTokenInput struct {
	Name  string `json:"name"`
	Rolle string `json:"rolle"`
	// GueltigTage: validity in days (1–365, default 90).
	GueltigTage int `json:"gueltigTage"`
}

func (s *Server) createApiToken(w http.ResponseWriter, r *http.Request) {
	var in ApiTokenInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.GueltigTage == 0 {
		in.GueltigTage = 90
	}
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 200:
		writeProblem(w, http.StatusUnprocessableEntity, "Name fehlt oder ist zu lang")
		return
	case !slices.Contains(apiTokenRollen, in.Rolle):
		writeProblem(w, http.StatusUnprocessableEntity, "Rolle: reader oder editor")
		return
	case in.GueltigTage < 1 || in.GueltigTage > apiTokenMaxTage:
		writeProblem(w, http.StatusUnprocessableEntity, "Gültigkeit: 1 bis 365 Tage")
		return
	}
	roh := make([]byte, 32)
	if _, err := rand.Read(roh); err != nil {
		s.internalError(w, r, err)
		return
	}
	token := apiTokenPraefix + base64.RawURLEncoding.EncodeToString(roh)
	sum := sha256.Sum256([]byte(token))
	p := principal(r)
	sc := scope(r)
	sc.Reason = "API-Token angelegt"
	var out ApiToken
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		t, err := q.CreateApiToken(r.Context(), db.CreateApiTokenParams{TenantID: sc.TenantID, Name: in.Name,
			Anzeige: token[:len(apiTokenPraefix)+6], Rolle: in.Rolle,
			GueltigBis: time.Now().Add(time.Duration(in.GueltigTage) * 24 * time.Hour),
			CreatedBy:  p.Username, CreatedByName: truncateRunes(sc.ActorName, 200)})
		if err != nil {
			return err
		}
		out = apiTokenDTO(db.ListApiTokenRow(t))
		return q.CreateApiTokenPruefsumme(r.Context(), db.CreateApiTokenPruefsummeParams{TokenID: t.ID, TenantID: sc.TenantID, TokenSha256: sum[:]})
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "api_token_angelegt", "sub", sc.ActorSub, "tenant", sc.TenantID,
		"token", out.ID, "rolle", in.Rolle, "request_id", middleware.GetReqID(r.Context()))
	out.Token = token
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) deleteApiToken(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	sc := scope(r)
	sc.Reason = "API-Token widerrufen"
	var n int64
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		n, err = q.WiderrufeApiToken(r.Context(), db.WiderrufeApiTokenParams{TenantID: sc.TenantID, ID: id, WiderrufenVon: principal(r).Username})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "Token nicht gefunden oder bereits widerrufen")
		return
	}
	s.log.Info("security", "event", "api_token_widerrufen", "sub", sc.ActorSub, "tenant", sc.TenantID,
		"token", id, "request_id", middleware.GetReqID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

// mitApiToken authenticates requests carrying a Grisma API token and hands
// all others to sonst (the sign-in token check).
func (s *Server) mitApiToken(next, sonst http.Handler) http.Handler {
	begrenzt := httprate.Limit(apiTokenJeMinute, time.Minute,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) { return principal(r).Subject, nil }),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			s.log.Warn("security", "event", "rate_limited", "scope", "api_token", "sub", principal(r).Subject)
			writeProblem(w, http.StatusTooManyRequests, "too many requests")
		}))(next)
	// Failed attempts per client address: unknown tokens each cost a
	// database lookup, independent of the general limit.
	fehlversuche := httprate.NewRateLimiter(apiTokenFehlversuche, time.Minute)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "+apiTokenPraefix)
		if !ok {
			sonst.ServeHTTP(w, r)
			return
		}
		token = apiTokenPraefix + token
		client, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			client = r.RemoteAddr
		}
		// OnLimit counts up to the limit, so "reached" is the signal.
		if _, rate, _ := fehlversuche.Status(client); rate >= apiTokenFehlversuche {
			s.log.Warn("security", "event", "rate_limited", "scope", "api_token_fehlversuche", "remote", r.RemoteAddr)
			writeProblem(w, http.StatusTooManyRequests, "too many requests")
			return
		}
		abgelehnt := func(status int, grund, detail string) {
			fehlversuche.OnLimit(w, r, client)
			s.log.Warn("security", "event", "authn_failed", "reason", grund, "method", r.Method, "path", r.URL.Path,
				"remote", r.RemoteAddr, "request_id", middleware.GetReqID(r.Context()))
			writeProblem(w, status, detail)
		}
		if len(token) != apiTokenLaenge {
			abgelehnt(http.StatusUnauthorized, "api_token ungültig", "invalid or missing token")
			return
		}
		p, err := s.apiTokenPrincipal(r, token)
		if errors.Is(err, pgx.ErrNoRows) {
			abgelehnt(http.StatusUnauthorized, "api_token unbekannt, abgelaufen oder widerrufen", "invalid or missing token")
			return
		}
		if errors.Is(err, auth.ErrNoTenant) {
			abgelehnt(http.StatusForbidden, "api_token: Mandant nicht aktiv", err.Error())
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if h := r.Header.Get(auth.TenantHeader); h != "" && h != p.TenantID {
			abgelehnt(http.StatusForbidden, "api_token: anderer Mandant", auth.ErrUnknownTenant.Error())
			return
		}
		gesperrt := slices.ContainsFunc(apiTokenGesperrt, func(pfx string) bool { return strings.HasPrefix(r.URL.Path, pfx) })
		// A reader token is read-only, also where people with the reader
		// role may write (e.g. recording an incident).
		if p.Roles[0] == auth.RoleReader && r.Method != http.MethodGet && r.Method != http.MethodHead && !slices.Contains(apiTokenLesend, r.URL.Path) {
			gesperrt = true
		}
		if gesperrt {
			s.log.Warn("security", "event", "authz_denied", "sub", p.Subject, "tenant", p.TenantID,
				"method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
			writeProblem(w, http.StatusForbidden, "Mit einem API-Token nicht möglich")
			return
		}
		begrenzt.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	})
}

// apiTokenPrincipal resolves a token to the principal it acts as. The
// tenant must still be active (deployment model).
func (s *Server) apiTokenPrincipal(r *http.Request, token string) (auth.Principal, error) {
	inst := s.inst
	if inst == nil {
		var ok bool
		if inst, ok = s.tx.(InstanzRunner); !ok {
			return auth.Principal{}, pgx.ErrNoRows
		}
	}
	sum := sha256.Sum256([]byte(token))
	var t db.ApiTokenAufloesenRow
	if err := inst.Instanzweit(r.Context(), store.Scope{ActorSub: "system:api-token"}, func(q db.Querier) error {
		var err error
		t, err = q.ApiTokenAufloesen(r.Context(), sum[:])
		return err
	}); err != nil {
		return auth.Principal{}, err
	}
	if !slices.Contains(apiTokenRollen, t.Rolle) {
		return auth.Principal{}, pgx.ErrNoRows // never more than the table allows
	}
	p := auth.Principal{
		Subject: "api-token:" + t.ID.String(),
		// Keycloak forbids "#" in user names, Active Directory ":"; the random
		// id makes a collision with a person impossible in practice.
		Username:  "#api-token:" + t.ID.String(),
		Name:      "API-Token „" + t.Name + "“",
		TenantID:  t.TenantID,
		Roles:     []string{t.Rolle},
		Mandanten: []auth.Mandant{{ID: t.TenantID, Roles: []string{t.Rolle}}},
		APIToken:  true,
	}
	if s.inst != nil {
		b, err := s.betrieb(r.Context())
		if err != nil {
			return auth.Principal{}, err
		}
		p.Betrieb = b.Modus
		aktiv := (b.Modus == auth.Eigenbetrieb && b.Mandant == t.TenantID) ||
			(b.Modus == auth.Dienstleister && slices.Contains(b.Aktiv, t.TenantID))
		if !aktiv {
			return auth.Principal{}, auth.ErrNoTenant
		}
	}
	return p, nil
}
