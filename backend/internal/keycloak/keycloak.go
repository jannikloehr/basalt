// Package keycloak creates the groups of a tenant in Keycloak: the tenant
// group /tenants/<id> and its role subgroups. Without credentials it only
// writes a kcadm.sh script for the operator (Skript); with a service account
// (Provisioner) it creates the groups through the Admin REST API.
package keycloak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Rollen are the role subgroups of a tenant (see auth.tenantRoles).
var Rollen = []string{"grc-admin", "isb", "editor", "berater", "auditor", "reader"}

// MFARollen: subgroups that carry the realm role mfa-pflicht, so Keycloak
// asks for a second factor also for roles granted per tenant.
var MFARollen = []string{"grc-admin", "isb", "berater"}

const mfaRolle = "mfa-pflicht"

// Pfade lists the groups of a tenant: the tenant group, then its role
// subgroups. prefix is the tenant group prefix ("/tenants/").
func Pfade(prefix, mandant string) []string {
	basis := strings.TrimRight(prefix, "/") + "/" + mandant
	out := []string{basis}
	for _, r := range Rollen {
		out = append(out, basis+"/"+r)
	}
	return out
}

func segmente(pfad string) []string {
	return strings.Split(strings.Trim(pfad, "/"), "/")
}

// shellWort quotes s for a POSIX shell.
func shellWort(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Skript returns a kcadm.sh script that creates the groups of a tenant
// (idempotent: existing groups are kept). The operator runs it with an
// admin session; Basalt itself needs no Keycloak credentials for this.
func Skript(realm, prefix, mandant string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `#!/bin/sh
# Keycloak-Gruppen für den Basalt-Mandanten %[1]s.
# Vorher anmelden, z. B.:
#   kcadm.sh config credentials --server https://keycloak.example --realm master --user admin
# Bereits vorhandene Gruppen bleiben unverändert.
set -eu
K="${KCADM:-kcadm.sh}"
R="${REALM:-%[2]s}"

# gruppe <pfad> <name> <eltern-id oder leer>: gibt die Gruppen-ID aus.
gruppe() {
  id=$("$K" get "group-by-path$1" -r "$R" --fields id --format csv --noquotes 2>/dev/null || true)
  if [ -z "$id" ]; then
    if [ -z "$3" ]; then
      id=$("$K" create groups -r "$R" -s name="$2" -i)
    else
      id=$("$K" create "groups/$3/children" -r "$R" -s name="$2" -i)
    fi
    echo "angelegt: $1" >&2
  fi
  echo "$id"
}

`, mandant, realm)
	// Parents first (e.g. /tenants), then the tenant group.
	segs := segmente(Pfade(prefix, mandant)[0])
	eltern := `""`
	for i := range segs {
		pfad := "/" + strings.Join(segs[:i+1], "/")
		fmt.Fprintf(&b, "G%d=$(gruppe %s %s %s)\n", i, shellWort(pfad), shellWort(segs[i]), eltern)
		eltern = fmt.Sprintf(`"$G%d"`, i)
	}
	basis := Pfade(prefix, mandant)[0]
	for _, r := range Rollen {
		v := "R_" + strings.ReplaceAll(r, "-", "_")
		fmt.Fprintf(&b, "%s=$(gruppe %s %s %s)\n", v, shellWort(basis+"/"+r), shellWort(r), eltern)
	}
	b.WriteString("\n# Zweiter Faktor auch für Rollen je Mandant.\n")
	for _, r := range MFARollen {
		v := "R_" + strings.ReplaceAll(r, "-", "_")
		fmt.Fprintf(&b, "\"$K\" add-roles -r \"$R\" --gid \"$%s\" --rolename %s\n", v, mfaRolle)
	}
	fmt.Fprintf(&b, "echo \"Gruppen für %s sind vorhanden.\"\n", mandant)
	return b.String()
}

// Provisioner creates the groups through the Admin REST API with a
// service account (client credentials). The account needs the
// realm-management roles query-groups, view-realm and manage-users.
type Provisioner struct {
	BaseURL      string // e.g. http://keycloak:8080 (without /realms/…)
	Realm        string
	ClientID     string
	ClientSecret string
	HTTP         *http.Client

	mu     sync.Mutex
	token  string
	ablauf time.Time
	rmID   string // client realm-management (person management)
}

// Ergebnis lists the groups of a tenant after provisioning.
type Ergebnis struct {
	Angelegt  []string `json:"angelegt"`
	Vorhanden []string `json:"vorhanden"`
}

var errNichtGefunden = errors.New("not found")

func (p *Provisioner) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *Provisioner) zugang(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token != "" && time.Now().Before(p.ablauf) {
		return p.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {p.ClientID}, "client_secret": {p.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.BaseURL+"/realms/"+url.PathEscape(p.Realm)+"/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := p.client().Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keycloak token: status %d", res.StatusCode)
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t); err != nil {
		return "", fmt.Errorf("keycloak token: %w", err)
	}
	p.token, p.ablauf = t.AccessToken, time.Now().Add(time.Duration(t.ExpiresIn)*time.Second-30*time.Second)
	return p.token, nil
}

// aufruf calls the Admin API; out (optional) receives the JSON answer.
func (p *Provisioner) aufruf(ctx context.Context, method, pfad string, body, out any) (*http.Response, error) {
	tok, err := p.zugang(ctx)
	if err != nil {
		return nil, err
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+"/admin/realms/"+url.PathEscape(p.Realm)+pfad, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return res, errNichtGefunden
	case res.StatusCode >= 300:
		return res, fmt.Errorf("keycloak %s %s: status %d", method, pfad, res.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil {
			return res, err
		}
	}
	return res, nil
}

func pfadURL(pfad string) string {
	var b strings.Builder
	for _, s := range segmente(pfad) {
		b.WriteString("/" + url.PathEscape(s))
	}
	return b.String()
}

type gruppe struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// sicherstellen returns the id of the group at pfad, creating it (and its
// parents) if needed.
func (p *Provisioner) sicherstellen(ctx context.Context, pfad string, e *Ergebnis) (string, error) {
	var g gruppe
	_, err := p.aufruf(ctx, http.MethodGet, "/group-by-path"+pfadURL(pfad), nil, &g)
	if err == nil {
		e.Vorhanden = append(e.Vorhanden, pfad)
		return g.ID, nil
	}
	if !errors.Is(err, errNichtGefunden) {
		return "", err
	}
	segs := segmente(pfad)
	ziel := "/groups"
	if len(segs) > 1 {
		eltern, err := p.sicherstellen(ctx, "/"+strings.Join(segs[:len(segs)-1], "/"), e)
		if err != nil {
			return "", err
		}
		ziel = "/groups/" + url.PathEscape(eltern) + "/children"
	}
	res, err := p.aufruf(ctx, http.MethodPost, ziel, gruppe{Name: segs[len(segs)-1]}, nil)
	if err != nil && (res == nil || res.StatusCode != http.StatusConflict) {
		return "", err
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/group-by-path"+pfadURL(pfad), nil, &g); err != nil {
		return "", err
	}
	e.Angelegt = append(e.Angelegt, pfad)
	return g.ID, nil
}

// MandantGruppen creates the tenant group and its role subgroups and maps
// the realm role mfa-pflicht to the privileged ones. Idempotent.
func (p *Provisioner) MandantGruppen(ctx context.Context, prefix, mandant string) (Ergebnis, error) {
	e := Ergebnis{Angelegt: []string{}, Vorhanden: []string{}}
	ids := map[string]string{}
	for _, pfad := range Pfade(prefix, mandant) {
		id, err := p.sicherstellen(ctx, pfad, &e)
		if err != nil {
			return e, err
		}
		ids[pfad] = id
	}
	var mfa struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/roles/"+mfaRolle, nil, &mfa); errors.Is(err, errNichtGefunden) {
		return e, nil // realm without MFA role
	} else if err != nil {
		return e, err
	}
	basis := Pfade(prefix, mandant)[0]
	for _, r := range MFARollen {
		id := ids[basis+"/"+r]
		var vorhanden []struct {
			Name string `json:"name"`
		}
		if _, err := p.aufruf(ctx, http.MethodGet, "/groups/"+url.PathEscape(id)+"/role-mappings/realm", nil, &vorhanden); err != nil {
			return e, err
		}
		hat := false
		for _, v := range vorhanden {
			hat = hat || v.Name == mfaRolle
		}
		if !hat {
			if _, err := p.aufruf(ctx, http.MethodPost, "/groups/"+url.PathEscape(id)+"/role-mappings/realm", []any{mfa}, nil); err != nil {
				return e, err
			}
		}
	}
	return e, nil
}

// Konto is a Keycloak account as seen by the access overview.
type Konto struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Aktiv    bool   `json:"aktiv"`
	// Ueber: the group that grants a realm role ("" = assigned directly).
	Ueber string `json:"ueber,omitempty"`
}

type kontoJSON struct {
	Username  string `json:"username"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Enabled   bool   `json:"enabled"`
}

func (k kontoJSON) konto() Konto {
	return Konto{Username: k.Username, Name: strings.TrimSpace(k.FirstName + " " + k.LastName), Aktiv: k.Enabled}
}

// seite is the page size of Admin API listings; maxMitglieder bounds the
// total so a misconfigured realm cannot exhaust memory.
const (
	seite         = 500
	maxMitglieder = 20000
)

// ErrZuViele: a listing exceeded maxMitglieder (results would be partial).
var ErrZuViele = errors.New("keycloak: too many accounts for one listing")

// seitenweise reads a paged Admin API listing completely.
func (p *Provisioner) seitenweise(ctx context.Context, pfad string) ([]Konto, error) {
	var out []Konto
	for first := 0; ; first += seite {
		var ks []kontoJSON
		if _, err := p.aufruf(ctx, http.MethodGet, fmt.Sprintf("%s&first=%d&max=%d", pfad, first, seite), nil, &ks); err != nil {
			return nil, err
		}
		for _, k := range ks {
			out = append(out, k.konto())
		}
		if len(ks) < seite {
			return out, nil
		}
		if len(out) >= maxMitglieder {
			return nil, ErrZuViele
		}
	}
}

// Mitglieder lists the members of a tenant's groups, live from Keycloak:
// group path → accounts (the tenant group itself and its role subgroups).
// Missing groups are skipped.
func (p *Provisioner) Mitglieder(ctx context.Context, prefix, mandant string) (map[string][]Konto, error) {
	out := map[string][]Konto{}
	for _, pfad := range Pfade(prefix, mandant) {
		var g gruppe
		if _, err := p.aufruf(ctx, http.MethodGet, "/group-by-path"+pfadURL(pfad), nil, &g); err != nil {
			if errors.Is(err, errNichtGefunden) {
				continue
			}
			return nil, err
		}
		ks, err := p.seitenweise(ctx, "/groups/"+url.PathEscape(g.ID)+"/members?briefRepresentation=true")
		if err != nil {
			return nil, err
		}
		out[pfad] = append(out[pfad], ks...)
	}
	return out, nil
}

// RealmRollen lists the holders of realm roles: directly assigned and
// through a group that carries the role, including its subgroups:
// role → accounts.
func (p *Provisioner) RealmRollen(ctx context.Context, rollen []string) (map[string][]Konto, error) {
	out := map[string][]Konto{}
	for _, r := range rollen {
		ks, err := p.seitenweise(ctx, "/roles/"+url.PathEscape(r)+"/users?briefRepresentation=true")
		if errors.Is(err, errNichtGefunden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[r] = append(out[r], ks...)
		// Roles granted to groups reach their members and the members of
		// all subgroups (Keycloak inherits role mappings downwards).
		gs, err := p.gruppenSeitenweise(ctx, "/roles/"+url.PathEscape(r)+"/groups?briefRepresentation=true")
		if err != nil {
			return nil, err
		}
		besucht := map[string]bool{}
		for len(gs) > 0 {
			g := gs[0]
			gs = gs[1:]
			if besucht[g.ID] {
				continue
			}
			besucht[g.ID] = true
			if len(besucht) > maxGruppen {
				return nil, ErrZuViele
			}
			ms, err := p.seitenweise(ctx, "/groups/"+url.PathEscape(g.ID)+"/members?briefRepresentation=true")
			if err != nil {
				return nil, err
			}
			for _, k := range ms {
				k.Ueber = g.Path // the group the person is a member of
				out[r] = append(out[r], k)
			}
			if len(out[r]) > maxMitglieder {
				return nil, ErrZuViele
			}
			kinder, err := p.gruppenSeitenweise(ctx, "/groups/"+url.PathEscape(g.ID)+"/children?briefRepresentation=true")
			if err != nil && !errors.Is(err, errNichtGefunden) {
				return nil, err
			}
			gs = append(gs, kinder...)
		}
	}
	return out, nil
}

// maxGruppen bounds the groups visited per realm role.
const maxGruppen = 2000

type gruppeKurz struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func (p *Provisioner) gruppenSeitenweise(ctx context.Context, pfad string) ([]gruppeKurz, error) {
	var out []gruppeKurz
	for first := 0; ; first += seite {
		var gs []gruppeKurz
		if _, err := p.aufruf(ctx, http.MethodGet, fmt.Sprintf("%s&first=%d&max=%d", pfad, first, seite), nil, &gs); err != nil {
			return nil, err
		}
		out = append(out, gs...)
		if len(gs) < seite {
			return out, nil
		}
		if len(out) >= maxGruppen {
			return nil, ErrZuViele
		}
	}
}
