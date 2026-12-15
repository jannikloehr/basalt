package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Identity providers: Keycloak brokers the sign-in to Entra ID, another
// OpenID Connect provider or a SAML IdP. Basalt sets them up and maps
// their groups to Basalt roles (tenant role groups or realm roles).

// PostBrokerFlow is the flow run after every brokered sign-in: a second
// factor for roles with mfa-pflicht (deploy/keycloak/grc-realm.json).
const PostBrokerFlow = "post-broker-mfa"

// IdP is an identity provider as person management shows it.
type IdP struct {
	Alias       string      `json:"alias"`
	Anzeige     string      `json:"anzeige"`
	Typ         string      `json:"typ"` // oidc | saml (entra is oidc)
	Aktiv       bool        `json:"aktiv"`
	Aussteller  string      `json:"aussteller,omitempty"` // issuer / entity id of the IdP
	MFAFlow     bool        `json:"mfaFlow"`              // post-broker flow with second factor set
	Zuordnungen []Zuordnung `json:"zuordnungen"`
}

// Zuordnung maps people of an IdP to a Basalt role: all of them (Wert
// empty) or those whose claim (OIDC) / attribute (SAML) has this value.
type Zuordnung struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Merkmal string `json:"merkmal,omitempty"` // claim / attribute name
	Wert    string `json:"wert,omitempty"`
	Gruppe  string `json:"gruppe,omitempty"` // group path, e.g. /tenants/acme/isb
	Rolle   string `json:"rolle,omitempty"`  // realm role
}

var reAlias = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)

// ErrAlias: alias not usable (lower-case letters, digits, dashes).
var ErrAlias = errors.New("Kurzname: 2–40 Zeichen, Kleinbuchstaben, Ziffern und Bindestriche, beginnend mit einem Buchstaben")

type idpJSON struct {
	Alias                     string            `json:"alias"`
	DisplayName               string            `json:"displayName"`
	ProviderID                string            `json:"providerId"`
	Enabled                   bool              `json:"enabled"`
	TrustEmail                bool              `json:"trustEmail"`
	FirstBrokerLoginFlowAlias string            `json:"firstBrokerLoginFlowAlias,omitempty"`
	PostBrokerLoginFlowAlias  string            `json:"postBrokerLoginFlowAlias,omitempty"`
	Config                    map[string]string `json:"config"`
}

type mapperJSON struct {
	ID                     string            `json:"id,omitempty"`
	Name                   string            `json:"name"`
	IdentityProviderAlias  string            `json:"identityProviderAlias"`
	IdentityProviderMapper string            `json:"identityProviderMapper"`
	Config                 map[string]string `json:"config"`
}

// IdPs lists the identity providers with their role assignments.
func (p *Provisioner) IdPs(ctx context.Context) ([]IdP, error) {
	var xs []idpJSON
	if _, err := p.aufruf(ctx, http.MethodGet, "/identity-provider/instances", nil, &xs); err != nil {
		return nil, err
	}
	out := []IdP{}
	for _, x := range xs {
		i := IdP{Alias: x.Alias, Anzeige: x.DisplayName, Typ: x.ProviderID, Aktiv: x.Enabled,
			Aussteller: x.Config["issuer"], MFAFlow: x.PostBrokerLoginFlowAlias == PostBrokerFlow, Zuordnungen: []Zuordnung{}}
		if i.Aussteller == "" {
			i.Aussteller = x.Config["idpEntityId"]
		}
		var ms []mapperJSON
		if _, err := p.aufruf(ctx, http.MethodGet, "/identity-provider/instances/"+url.PathEscape(x.Alias)+"/mappers", nil, &ms); err != nil {
			return nil, err
		}
		for _, m := range ms {
			if z, ok := zuordnungAus(m); ok {
				i.Zuordnungen = append(i.Zuordnungen, z)
			}
		}
		out = append(out, i)
	}
	return out, nil
}

// zuordnungAus reads the mappers Basalt writes; others are not shown.
func zuordnungAus(m mapperJSON) (Zuordnung, bool) {
	z := Zuordnung{ID: m.ID, Name: m.Name, Gruppe: m.Config["group"], Rolle: m.Config["role"]}
	switch m.IdentityProviderMapper {
	case "hardcoded-group-idp-mapper", "oidc-hardcoded-role-idp-mapper", "hardcoded-role-idp-mapper":
	case "oidc-advanced-group-idp-mapper", "oidc-advanced-role-idp-mapper":
		z.Merkmal, z.Wert = ersteBedingung(m.Config["claims"])
	case "saml-advanced-group-idp-mapper", "saml-advanced-role-idp-mapper":
		z.Merkmal, z.Wert = ersteBedingung(m.Config["attributes"])
	default:
		return z, false
	}
	return z, true
}

func ersteBedingung(raw string) (string, string) {
	var xs []struct{ Key, Value string }
	if json.Unmarshal([]byte(raw), &xs) != nil || len(xs) == 0 {
		return "", ""
	}
	return xs[0].Key, xs[0].Value
}

// NeuerIdP describes an identity provider to connect.
type NeuerIdP struct {
	Typ     string // entra | oidc | saml
	Alias   string
	Anzeige string
	// Entra ID: directory (tenant) id. OIDC: discovery URL or issuer.
	// SAML: metadata URL.
	EntraTenant string
	Discovery   string
	Metadaten   string
	ClientID    string
	Secret      string
}

var reEntraTenant = regexp.MustCompile(`^[0-9a-fA-F-]{36}$|^[a-z0-9.-]+\.onmicrosoft\.com$`)

// IdPAnlegen connects an identity provider. Endpoints come from the
// provider's discovery document or SAML metadata (Keycloak reads them).
// Every brokered sign-in runs PostBrokerFlow if it exists (second factor
// for roles with mfa-pflicht), e-mails are not trusted blindly.
func (p *Provisioner) IdPAnlegen(ctx context.Context, n NeuerIdP) error {
	if !reAlias.MatchString(n.Alias) {
		return ErrAlias
	}
	providerID, quelle := "oidc", ""
	switch n.Typ {
	case "entra":
		if !reEntraTenant.MatchString(n.EntraTenant) {
			return errors.New("Entra ID: Verzeichnis-ID (GUID) oder <name>.onmicrosoft.com angeben")
		}
		quelle = "https://login.microsoftonline.com/" + n.EntraTenant + "/v2.0/.well-known/openid-configuration"
	case "oidc":
		quelle = strings.TrimSpace(n.Discovery)
		if !strings.Contains(quelle, "/.well-known/") {
			quelle = strings.TrimRight(quelle, "/") + "/.well-known/openid-configuration"
		}
	case "saml":
		providerID, quelle = "saml", strings.TrimSpace(n.Metadaten)
	default:
		return fmt.Errorf("unbekannter Typ %q", n.Typ)
	}
	if u, err := url.Parse(quelle); err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("Adresse der Konfiguration: nur https")
	}
	if providerID == "oidc" && (n.ClientID == "" || n.Secret == "") {
		return errors.New("Client-ID und Client-Secret der Anwendung beim Identity Provider fehlen")
	}
	var cfg map[string]string
	if _, err := p.aufruf(ctx, http.MethodPost, "/identity-provider/import-config",
		map[string]string{"providerId": providerID, "fromUrl": quelle}, &cfg); err != nil {
		return fmt.Errorf("Konfiguration von %s nicht lesbar: %w", quelle, err)
	}
	if providerID == "oidc" {
		cfg["clientId"], cfg["clientSecret"] = n.ClientID, n.Secret
		cfg["clientAuthMethod"] = "client_secret_post"
		cfg["defaultScope"] = "openid profile email"
		cfg["pkceEnabled"], cfg["pkceMethod"] = "true", "S256"
		cfg["validateSignature"], cfg["useJwksUrl"] = "true", "true"
		cfg["syncMode"] = "IMPORT"
	} else {
		cfg["syncMode"] = "IMPORT"
		cfg["principalType"] = "SUBJECT"
		cfg["nameIDPolicyFormat"] = "urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified"
		cfg["wantAssertionsSigned"] = "true"
		cfg["validateSignature"] = "true"
	}
	x := idpJSON{Alias: n.Alias, DisplayName: strings.TrimSpace(n.Anzeige), ProviderID: providerID, Enabled: true, Config: cfg}
	if x.DisplayName == "" {
		x.DisplayName = n.Alias
	}
	if p.flowVorhanden(ctx, PostBrokerFlow) {
		x.PostBrokerLoginFlowAlias = PostBrokerFlow
	}
	res, err := p.aufruf(ctx, http.MethodPost, "/identity-provider/instances", x, nil)
	if res != nil && res.StatusCode == http.StatusConflict {
		return ErrVorhanden
	}
	return err
}

func (p *Provisioner) flowVorhanden(ctx context.Context, alias string) bool {
	var fs []struct {
		Alias string `json:"alias"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/authentication/flows", nil, &fs); err != nil {
		return false
	}
	for _, f := range fs {
		if f.Alias == alias {
			return true
		}
	}
	return false
}

// IdPAktiv switches an identity provider on or off.
func (p *Provisioner) IdPAktiv(ctx context.Context, alias string, aktiv bool) error {
	var x idpJSON
	pfad := "/identity-provider/instances/" + url.PathEscape(alias)
	if _, err := p.aufruf(ctx, http.MethodGet, pfad, nil, &x); err != nil {
		return err
	}
	x.Enabled = aktiv
	_, err := p.aufruf(ctx, http.MethodPut, pfad, x, nil)
	return err
}

// IdPEntfernen disconnects an identity provider. Accounts created through
// it stay, but can no longer sign in through it.
func (p *Provisioner) IdPEntfernen(ctx context.Context, alias string) error {
	_, err := p.aufruf(ctx, http.MethodDelete, "/identity-provider/instances/"+url.PathEscape(alias), nil, nil)
	return err
}

// ZuordnungAnlegen maps people of an IdP to a group (tenant role) or a
// realm role: all of them, or those whose claim/attribute has the value.
// The assignment is re-applied at every sign-in (sync mode FORCE): taking
// someone out of the group at the IdP takes the role away in Basalt.
func (p *Provisioner) ZuordnungAnlegen(ctx context.Context, alias string, z Zuordnung) error {
	var x idpJSON
	if _, err := p.aufruf(ctx, http.MethodGet, "/identity-provider/instances/"+url.PathEscape(alias), nil, &x); err != nil {
		return err
	}
	if (z.Gruppe == "") == (z.Rolle == "") {
		return errors.New("entweder Gruppe oder Rolle")
	}
	m := mapperJSON{Name: z.Name, IdentityProviderAlias: alias, Config: map[string]string{"syncMode": "FORCE"}}
	if z.Gruppe != "" {
		m.Config["group"] = z.Gruppe
	} else {
		m.Config["role"] = z.Rolle
	}
	bedingung := func() string {
		b, _ := json.Marshal([]map[string]string{{"key": z.Merkmal, "value": z.Wert}})
		return string(b)
	}
	switch {
	case z.Wert == "" && z.Gruppe != "":
		m.IdentityProviderMapper = "hardcoded-group-idp-mapper"
	case z.Wert == "":
		m.IdentityProviderMapper = "oidc-hardcoded-role-idp-mapper"
	case x.ProviderID == "saml":
		m.Config["attributes"], m.Config["are.attribute.values.regex"] = bedingung(), "false"
		m.IdentityProviderMapper = map[bool]string{true: "saml-advanced-group-idp-mapper", false: "saml-advanced-role-idp-mapper"}[z.Gruppe != ""]
	default:
		m.Config["claims"], m.Config["are.claim.values.regex"] = bedingung(), "false"
		m.IdentityProviderMapper = map[bool]string{true: "oidc-advanced-group-idp-mapper", false: "oidc-advanced-role-idp-mapper"}[z.Gruppe != ""]
	}
	if z.Wert != "" && z.Merkmal == "" {
		return errors.New("Name des Claims bzw. Attributs fehlt (bei Entra ID: groups)")
	}
	_, err := p.aufruf(ctx, http.MethodPost, "/identity-provider/instances/"+url.PathEscape(alias)+"/mappers", m, nil)
	return err
}

// ZuordnungEntfernen removes a role assignment of an IdP.
func (p *Provisioner) ZuordnungEntfernen(ctx context.Context, alias, id string) error {
	_, err := p.aufruf(ctx, http.MethodDelete, "/identity-provider/instances/"+url.PathEscape(alias)+"/mappers/"+url.PathEscape(id), nil, nil)
	return err
}
