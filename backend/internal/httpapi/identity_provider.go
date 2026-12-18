package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/keycloak"
)

// Identity providers (Betrieb → Anmeldung): the operator connects Entra ID,
// another OpenID Connect provider or a SAML IdP to the Keycloak realm and
// maps its groups to Grisma roles. People then sign in with their company
// account; Keycloak creates their account at the first sign-in.

type IdPStatus struct {
	Verfuegbar bool           `json:"verfuegbar"`
	Hinweis    string         `json:"hinweis,omitempty"`
	Betrieb    string         `json:"betrieb"`
	Liste      []keycloak.IdP `json:"liste"`
	Prefix     string         `json:"prefix"` // tenant group prefix, e.g. /tenants/
}

func (s *Server) idpVerfuegbar(w http.ResponseWriter) bool {
	if s.Options.Keycloak == nil {
		writeProblem(w, http.StatusConflict, "Keine Verbindung zur Keycloak-Verwaltung eingerichtet (Helm: betrieb.keycloakProvisioning)")
		return false
	}
	return true
}

// idpFehler: Keycloak refuses (403: the service account lacks
// manage-identity-providers), else a gateway error.
func (s *Server) idpFehler(w http.ResponseWriter, r *http.Request, err error) {
	if strings.Contains(err.Error(), "status 403") {
		writeProblem(w, http.StatusBadGateway, "Dem Dienstkonto in Keycloak fehlt die Rolle manage-identity-providers (deploy/keycloak/provisioning-client.sh erneut ausführen)")
		return
	}
	s.keycloakFehler(w, r, err)
}

func (s *Server) getIdentityProvider(w http.ResponseWriter, r *http.Request) {
	out := IdPStatus{Betrieb: principal(r).Betrieb, Liste: []keycloak.IdP{}, Prefix: s.Options.TenantGroupPrefix}
	if s.Options.Keycloak == nil {
		out.Hinweis = "Grisma hat keinen Zugang zur Keycloak-Verwaltung (Helm: betrieb.keycloakProvisioning). Identity Provider richtet der Betrieb dann in Keycloak ein."
		writeJSON(w, http.StatusOK, out)
		return
	}
	l, err := s.Options.Keycloak.IdPs(r.Context())
	if err != nil {
		s.idpFehler(w, r, err)
		return
	}
	out.Verfuegbar, out.Liste = true, l
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) postIdentityProvider(w http.ResponseWriter, r *http.Request) {
	if !s.idpVerfuegbar(w) {
		return
	}
	var in struct {
		Typ          string `json:"typ"`
		Alias        string `json:"alias"`
		Anzeige      string `json:"anzeige"`
		EntraTenant  string `json:"entraTenant"`
		Discovery    string `json:"discovery"`
		Metadaten    string `json:"metadaten"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if utf8.RuneCountInString(in.Anzeige) > 100 || len(in.ClientID) > 300 || len(in.ClientSecret) > 500 || len(in.Discovery) > 1000 || len(in.Metadaten) > 1000 {
		writeProblem(w, http.StatusUnprocessableEntity, "Angaben zu lang")
		return
	}
	err := s.Options.Keycloak.IdPAnlegen(r.Context(), keycloak.NeuerIdP{Typ: in.Typ, Alias: strings.TrimSpace(in.Alias), Anzeige: in.Anzeige,
		EntraTenant: strings.TrimSpace(in.EntraTenant), Discovery: in.Discovery, Metadaten: in.Metadaten,
		ClientID: strings.TrimSpace(in.ClientID), Secret: strings.TrimSpace(in.ClientSecret)})
	switch {
	case errors.Is(err, keycloak.ErrVorhanden):
		writeProblem(w, http.StatusConflict, "Diesen Kurznamen gibt es schon")
		return
	case errors.Is(err, keycloak.ErrAlias):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil && !strings.Contains(err.Error(), "keycloak ") && !strings.Contains(err.Error(), "status 403"):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error()) // validation of the input
		return
	case err != nil:
		if strings.Contains(err.Error(), "import-config") || strings.Contains(err.Error(), "nicht lesbar") {
			writeProblem(w, http.StatusUnprocessableEntity, "Die Konfiguration des Identity Providers ist nicht abrufbar – Adresse bzw. Verzeichnis-ID prüfen")
			return
		}
		s.idpFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "idp_angelegt", "", "idp", in.Alias, "typ", in.Typ)
	s.getIdentityProvider(w, r)
}

func (s *Server) putIdentityProviderAktiv(w http.ResponseWriter, r *http.Request) {
	if !s.idpVerfuegbar(w) {
		return
	}
	var in struct {
		Aktiv bool `json:"aktiv"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	alias := chi.URLParam(r, "alias")
	if err := s.Options.Keycloak.IdPAktiv(r.Context(), alias, in.Aktiv); err != nil {
		if errors.Is(err, keycloak.ErrNichtGefunden) {
			writeProblem(w, http.StatusNotFound, "not found")
			return
		}
		s.idpFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "idp_aktiv", "", "idp", alias, "aktiv", in.Aktiv)
	s.getIdentityProvider(w, r)
}

func (s *Server) deleteIdentityProvider(w http.ResponseWriter, r *http.Request) {
	if !s.idpVerfuegbar(w) {
		return
	}
	alias := chi.URLParam(r, "alias")
	if err := s.Options.Keycloak.IdPEntfernen(r.Context(), alias); err != nil {
		if errors.Is(err, keycloak.ErrNichtGefunden) {
			writeProblem(w, http.StatusNotFound, "not found")
			return
		}
		s.idpFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "idp_entfernt", "", "idp", alias)
	w.WriteHeader(http.StatusNoContent)
}

// postIdPZuordnung maps people of an IdP (all, or a claim value such as an
// Entra group id) to a role: in a tenant (service provider) or realm-wide
// (single-tenant operation).
func (s *Server) postIdPZuordnung(w http.ResponseWriter, r *http.Request) {
	if !s.idpVerfuegbar(w) {
		return
	}
	var in struct {
		Merkmal string `json:"merkmal"`
		Wert    string `json:"wert"`
		Mandant string `json:"mandant"`
		Rolle   string `json:"rolle"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Merkmal, in.Wert, in.Mandant = strings.TrimSpace(in.Merkmal), strings.TrimSpace(in.Wert), strings.TrimSpace(in.Mandant)
	if !slices.Contains(mandantenRollen, in.Rolle) || len(in.Merkmal) > 200 || len(in.Wert) > 500 {
		writeProblem(w, http.StatusUnprocessableEntity, "Rolle unbekannt oder Angaben zu lang")
		return
	}
	// Roles with a second factor (Administration, ISB, consulting) only
	// through a group or claim value: "everyone at this provider" could
	// mean anyone able to sign up there.
	if in.Wert == "" && slices.Contains(auth.MFARoles, in.Rolle) {
		writeProblem(w, http.StatusUnprocessableEntity, "Administration, ISB und Beratung nur über einen Gruppen- bzw. Claim-Wert, nicht für alle Personen eines Anbieters")
		return
	}
	p := principal(r)
	z := keycloak.Zuordnung{Merkmal: in.Merkmal, Wert: in.Wert}
	if p.Betrieb == auth.Eigenbetrieb {
		z.Rolle = in.Rolle
	} else {
		if !s.mandantAktiv(r, in.Mandant) {
			writeProblem(w, http.StatusUnprocessableEntity, "Mandant nicht im Register")
			return
		}
		if _, err := s.Options.Keycloak.MandantGruppen(r.Context(), s.Options.TenantGroupPrefix, in.Mandant); err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
		z.Gruppe = s.Options.TenantGroupPrefix + in.Mandant + "/" + in.Rolle
	}
	// Mapper names are unique per IdP.
	ziel := cmpOr(z.Gruppe, z.Rolle)
	z.Name = truncateRunes("grisma "+cmpOr(in.Wert, "alle")+" → "+ziel, 200)
	alias := chi.URLParam(r, "alias")
	if err := s.Options.Keycloak.ZuordnungAnlegen(r.Context(), alias, z); err != nil {
		switch {
		case errors.Is(err, keycloak.ErrNichtGefunden):
			writeProblem(w, http.StatusNotFound, "not found")
		case strings.Contains(err.Error(), "status 409"):
			writeProblem(w, http.StatusConflict, "Diese Zuordnung gibt es schon")
		case !strings.Contains(err.Error(), "keycloak "):
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		default:
			s.idpFehler(w, r, err)
		}
		return
	}
	s.sicherheitsereignis(r, "idp_zuordnung", "", "idp", alias, "wert", in.Wert, "ziel", ziel)
	s.getIdentityProvider(w, r)
}

func (s *Server) deleteIdPZuordnung(w http.ResponseWriter, r *http.Request) {
	if !s.idpVerfuegbar(w) {
		return
	}
	alias, id := chi.URLParam(r, "alias"), chi.URLParam(r, "mid")
	if err := s.Options.Keycloak.ZuordnungEntfernen(r.Context(), alias, id); err != nil {
		if errors.Is(err, keycloak.ErrNichtGefunden) {
			writeProblem(w, http.StatusNotFound, "not found")
			return
		}
		s.idpFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "idp_zuordnung_entfernt", "", "idp", alias, "mapper", id)
	w.WriteHeader(http.StatusNoContent)
}

// mandantAktiv: the tenant is registered and active.
func (s *Server) mandantAktiv(r *http.Request, id string) bool {
	b, err := s.betrieb(r.Context())
	return err == nil && id != "" && slices.Contains(b.Aktiv, id)
}
