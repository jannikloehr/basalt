package keycloak

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
)

// Person management through the Admin REST API: create accounts, put them
// into the role groups of a tenant (or give realm roles in single-tenant
// operation), reset password and second factor, block. The service account
// needs manage-users (and query-groups, view-realm); identity providers
// additionally manage-identity-providers.

// ErrNichtGefunden: account, group or identity provider does not exist.
var ErrNichtGefunden = errNichtGefunden

// ErrVorhanden: an account with this user name or e-mail exists already.
var ErrVorhanden = errors.New("account exists")

// Person is an account with what person management needs to know.
type Person struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Email    string   `json:"email,omitempty"`
	Vorname  string   `json:"vorname,omitempty"`
	Nachname string   `json:"nachname,omitempty"`
	Aktiv    bool     `json:"aktiv"`
	Gruppen  []string `json:"gruppen"` // group paths
	Rollen   []string `json:"rollen"`  // realm roles assigned directly
	// Effektiv: realm roles in effect, also through groups and composites.
	Effektiv []string `json:"effektiv"`
	// Privilegiert: rights to administer the realm (realm-management) –
	// or unknown, then assumed. Dienstkonto: a client's service account.
	Privilegiert bool     `json:"privilegiert"`
	Dienstkonto  bool     `json:"dienstkonto"`
	Foederiert   []string `json:"foederiert"` // identity providers linked (aliases)
	Faktoren     []string `json:"faktoren"`   // credential types, e.g. password, otp
	Aktionen     []string `json:"aktionen"`   // required actions pending
}

type personJSON struct {
	ID              string   `json:"id"`
	Username        string   `json:"username"`
	Email           string   `json:"email"`
	FirstName       string   `json:"firstName"`
	LastName        string   `json:"lastName"`
	Enabled         bool     `json:"enabled"`
	RequiredActions []string `json:"requiredActions"`
	Federation      string   `json:"federationLink"`
}

// Finden returns the account with exactly this user name or e-mail.
func (p *Provisioner) Finden(ctx context.Context, wer string) (*Person, error) {
	wer = strings.TrimSpace(wer)
	if wer == "" {
		return nil, ErrNichtGefunden
	}
	feld := "username"
	if strings.Contains(wer, "@") {
		feld = "email"
	}
	var xs []personJSON
	if _, err := p.aufruf(ctx, http.MethodGet, "/users?exact=true&briefRepresentation=false&max=2&"+feld+"="+url.QueryEscape(wer), nil, &xs); err != nil {
		return nil, err
	}
	// Keycloak compares case-insensitively; two hits on an e-mail mean
	// duplicate e-mails, which is not a unique match.
	if len(xs) != 1 {
		if feld == "email" && len(xs) == 0 {
			// The user name may itself look like an e-mail address.
			if _, err := p.aufruf(ctx, http.MethodGet, "/users?exact=true&briefRepresentation=false&max=2&username="+url.QueryEscape(wer), nil, &xs); err != nil {
				return nil, err
			}
		}
		if len(xs) != 1 {
			return nil, ErrNichtGefunden
		}
	}
	return p.vervollstaendigen(ctx, xs[0])
}

// PersonMitID loads one account.
func (p *Provisioner) PersonMitID(ctx context.Context, id string) (*Person, error) {
	var x personJSON
	if _, err := p.aufruf(ctx, http.MethodGet, "/users/"+url.PathEscape(id), nil, &x); err != nil {
		return nil, err
	}
	return p.vervollstaendigen(ctx, x)
}

func (p *Provisioner) vervollstaendigen(ctx context.Context, x personJSON) (*Person, error) {
	out := &Person{ID: x.ID, Username: x.Username, Email: x.Email, Vorname: x.FirstName, Nachname: x.LastName, Aktiv: x.Enabled,
		Gruppen: []string{}, Rollen: []string{}, Foederiert: []string{}, Faktoren: []string{}, Aktionen: x.RequiredActions}
	if out.Aktionen == nil {
		out.Aktionen = []string{}
	}
	base := "/users/" + url.PathEscape(x.ID)
	var gs []struct {
		Path string `json:"path"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/groups?briefRepresentation=true&max=500", nil, &gs); err != nil {
		return nil, err
	}
	for _, g := range gs {
		out.Gruppen = append(out.Gruppen, g.Path)
	}
	var rs []struct {
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/role-mappings/realm", nil, &rs); err != nil {
		return nil, err
	}
	for _, r := range rs {
		out.Rollen = append(out.Rollen, r.Name)
	}
	var eff []struct {
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/role-mappings/realm/composite?briefRepresentation=true", nil, &eff); err != nil {
		return nil, err
	}
	out.Effektiv = []string{}
	for _, r := range eff {
		out.Effektiv = append(out.Effektiv, r.Name)
	}
	out.Dienstkonto = strings.HasPrefix(x.Username, "service-account-")
	out.Privilegiert = p.privilegiert(ctx, x.ID)
	var fs []struct {
		Provider string `json:"identityProvider"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/federated-identity", nil, &fs); err != nil {
		return nil, err
	}
	for _, f := range fs {
		out.Foederiert = append(out.Foederiert, f.Provider)
	}
	if x.Federation != "" {
		out.Foederiert = append(out.Foederiert, "ldap")
	}
	var cs []struct {
		Type string `json:"type"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/credentials", nil, &cs); err != nil {
		return nil, err
	}
	for _, c := range cs {
		if !slices.Contains(out.Faktoren, c.Type) && c.Type != "password-history" {
			out.Faktoren = append(out.Faktoren, c.Type)
		}
	}
	return out, nil
}

// NeuePerson describes an account to create.
type NeuePerson struct {
	Username, Email, Vorname, Nachname string
	// Aktionen: required actions at the first sign-in (e.g. UPDATE_PASSWORD,
	// CONFIGURE_TOTP, VERIFY_EMAIL).
	Aktionen []string
}

// Anlegen creates an account and returns its id.
func (p *Provisioner) Anlegen(ctx context.Context, n NeuePerson) (string, error) {
	body := map[string]any{"username": n.Username, "email": n.Email, "firstName": n.Vorname, "lastName": n.Nachname,
		"enabled": true, "emailVerified": false, "requiredActions": n.Aktionen}
	res, err := p.aufruf(ctx, http.MethodPost, "/users", body, nil)
	if res != nil && res.StatusCode == http.StatusConflict {
		return "", ErrVorhanden
	}
	if err != nil {
		return "", err
	}
	id := path.Base(res.Header.Get("Location"))
	if id == "" || id == "." || id == "/" {
		return "", errors.New("keycloak: no id for the new account")
	}
	return id, nil
}

// Kennwort sets a password (temporary: to be changed at the next sign-in).
func (p *Provisioner) Kennwort(ctx context.Context, id, kennwort string, temporaer bool) error {
	_, err := p.aufruf(ctx, http.MethodPut, "/users/"+url.PathEscape(id)+"/reset-password",
		map[string]any{"type": "password", "value": kennwort, "temporary": temporaer}, nil)
	return err
}

// Aktionen replaces the required actions of an account.
func (p *Provisioner) Aktionen(ctx context.Context, id string, aktionen []string) error {
	_, err := p.aufruf(ctx, http.MethodPut, "/users/"+url.PathEscape(id), map[string]any{"requiredActions": aktionen}, nil)
	return err
}

// Aktiv enables or disables an account; disabling ends its sessions.
func (p *Provisioner) Aktiv(ctx context.Context, id string, aktiv bool) error {
	if _, err := p.aufruf(ctx, http.MethodPut, "/users/"+url.PathEscape(id), map[string]any{"enabled": aktiv}, nil); err != nil {
		return err
	}
	if !aktiv {
		return p.Abmelden(ctx, id)
	}
	return nil
}

// Abmelden ends all sessions of an account (new rights apply at once).
func (p *Provisioner) Abmelden(ctx context.Context, id string) error {
	_, err := p.aufruf(ctx, http.MethodPost, "/users/"+url.PathEscape(id)+"/logout", nil, nil)
	return err
}

// ZweiterFaktorZuruecksetzen removes the OTP and WebAuthn credentials and
// asks for a new OTP at the next sign-in.
func (p *Provisioner) ZweiterFaktorZuruecksetzen(ctx context.Context, id string) error {
	base := "/users/" + url.PathEscape(id)
	var cs []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, base+"/credentials", nil, &cs); err != nil {
		return err
	}
	for _, c := range cs {
		if c.Type == "otp" || strings.HasPrefix(c.Type, "webauthn") {
			if _, err := p.aufruf(ctx, http.MethodDelete, base+"/credentials/"+url.PathEscape(c.ID), nil, nil); err != nil {
				return err
			}
		}
	}
	x, err := p.PersonMitID(ctx, id)
	if err != nil {
		return err
	}
	if !slices.Contains(x.Aktionen, "CONFIGURE_TOTP") {
		if err := p.Aktionen(ctx, id, append(x.Aktionen, "CONFIGURE_TOTP")); err != nil {
			return err
		}
	}
	return p.Abmelden(ctx, id)
}

// GruppeBeitreten adds the account to the group with this path.
func (p *Provisioner) GruppeBeitreten(ctx context.Context, id, gruppenPfad string) error {
	gid, err := p.gruppenID(ctx, gruppenPfad)
	if err != nil {
		return err
	}
	_, err = p.aufruf(ctx, http.MethodPut, "/users/"+url.PathEscape(id)+"/groups/"+url.PathEscape(gid), nil, nil)
	return err
}

// GruppeVerlassen removes the account from the group with this path.
func (p *Provisioner) GruppeVerlassen(ctx context.Context, id, gruppenPfad string) error {
	gid, err := p.gruppenID(ctx, gruppenPfad)
	if errors.Is(err, errNichtGefunden) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = p.aufruf(ctx, http.MethodDelete, "/users/"+url.PathEscape(id)+"/groups/"+url.PathEscape(gid), nil, nil)
	return err
}

func (p *Provisioner) gruppenID(ctx context.Context, pfad string) (string, error) {
	var g gruppe
	if _, err := p.aufruf(ctx, http.MethodGet, "/group-by-path"+pfadURL(pfad), nil, &g); err != nil {
		return "", err
	}
	return g.ID, nil
}

// RealmRolle gives (or takes) a realm role directly.
func (p *Provisioner) RealmRolle(ctx context.Context, id, rolle string, geben bool) error {
	var r struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/roles/"+url.PathEscape(rolle), nil, &r); err != nil {
		return err
	}
	method := http.MethodPost
	if !geben {
		method = http.MethodDelete
	}
	_, err := p.aufruf(ctx, method, "/users/"+url.PathEscape(id)+"/role-mappings/realm", []any{r}, nil)
	return err
}

// MailVerfuegbar reports whether the realm can send e-mail (invitations).
func (p *Provisioner) MailVerfuegbar(ctx context.Context) bool {
	var realm struct {
		SMTP map[string]any `json:"smtpServer"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "", nil, &realm); err != nil {
		return false
	}
	h, _ := realm.SMTP["host"].(string)
	return h != ""
}

// Einladen e-mails the account a link to do its required actions (set the
// password, set up the second factor). lebensdauer in seconds.
func (p *Provisioner) Einladen(ctx context.Context, id, clientID, redirect string, aktionen []string, lebensdauer int) error {
	q := url.Values{"lifespan": {itoa(lebensdauer)}}
	if clientID != "" && redirect != "" {
		q.Set("client_id", clientID)
		q.Set("redirect_uri", redirect)
	}
	_, err := p.aufruf(ctx, http.MethodPut, "/users/"+url.PathEscape(id)+"/execute-actions-email?"+q.Encode(), aktionen, nil)
	return err
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }

// Startkennwort makes a random temporary password: 20 characters from an
// alphabet without look-alikes, with each character class present.
func Startkennwort() (string, error) {
	const (
		gross = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		klein = "abcdefghijkmnopqrstuvwxyz"
		ziff  = "23456789"
		sonst = "-_.!?"
	)
	alle := gross + klein + ziff + sonst
	zufall := func(s string) (byte, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(s))))
		if err != nil {
			return 0, err
		}
		return s[n.Int64()], nil
	}
	b := make([]byte, 0, 20)
	for _, s := range []string{gross, klein, ziff, sonst} {
		c, err := zufall(s)
		if err != nil {
			return "", err
		}
		b = append(b, c)
	}
	for len(b) < 20 {
		c, err := zufall(alle)
		if err != nil {
			return "", err
		}
		b = append(b, c)
	}
	// Shuffle so the classes are not always in front.
	for i := len(b) - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		b[i], b[j.Int64()] = b[j.Int64()], b[i]
	}
	return string(b), nil
}

// privilegiert: the account holds a role of the client realm-management
// (directly, through a group or a composite) and with it rights to
// administer the realm. If that cannot be determined, the answer is yes:
// account-wide actions are then left to the operator.
func (p *Provisioner) privilegiert(ctx context.Context, id string) bool {
	rm, err := p.realmManagement(ctx)
	if err != nil {
		return true
	}
	var rs []struct {
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/users/"+url.PathEscape(id)+"/role-mappings/clients/"+url.PathEscape(rm)+"/composite?briefRepresentation=true", nil, &rs); err != nil {
		return true
	}
	return len(rs) > 0
}

// realmManagement: the id of the client realm-management (cached).
func (p *Provisioner) realmManagement(ctx context.Context) (string, error) {
	p.mu.Lock()
	id := p.rmID
	p.mu.Unlock()
	if id != "" {
		return id, nil
	}
	// The service account holds realm-management roles itself; its role
	// mappings name the client's id (listing clients would need
	// view-clients, which shows their configuration).
	var us []struct {
		ID string `json:"id"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/users?exact=true&briefRepresentation=true&username="+url.QueryEscape("service-account-"+p.ClientID), nil, &us); err != nil {
		return "", err
	}
	if len(us) != 1 {
		return "", errNichtGefunden
	}
	var rm struct {
		Clients map[string]struct {
			ID string `json:"id"`
		} `json:"clientMappings"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/users/"+url.PathEscape(us[0].ID)+"/role-mappings", nil, &rm); err != nil {
		return "", err
	}
	c, ok := rm.Clients["realm-management"]
	if !ok || c.ID == "" {
		return "", errNichtGefunden
	}
	p.mu.Lock()
	p.rmID = c.ID
	p.mu.Unlock()
	return c.ID, nil
}
