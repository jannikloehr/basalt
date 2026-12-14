package keycloak

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeKeycloak keeps groups by path and role mappings per group id.
type fakeKeycloak struct {
	mu       sync.Mutex
	pfade    map[string]string // path -> id
	mappings map[string][]string
	tokens   int
}

func (f *fakeKeycloak) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.EscapedPath()
	if p == "/realms/grc/protocol/openid-connect/token" {
		_ = r.ParseForm()
		if r.Form.Get("client_secret") != "geheim" {
			w.WriteHeader(401)
			return
		}
		f.tokens++
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 300})
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(401)
		return
	}
	rest, ok := strings.CutPrefix(p, "/admin/realms/grc")
	if !ok {
		w.WriteHeader(404)
		return
	}
	neu := func(pfad string) {
		if _, da := f.pfade[pfad]; da {
			w.WriteHeader(409)
			return
		}
		f.pfade[pfad] = fmt.Sprintf("id%d", len(f.pfade))
		w.WriteHeader(201)
	}
	pfadVon := func(id string) string {
		for k, v := range f.pfade {
			if v == id {
				return k
			}
		}
		return ""
	}
	var g struct{ Name string }
	switch {
	case strings.HasPrefix(rest, "/group-by-path/"):
		pfad, _ := url.PathUnescape(strings.TrimPrefix(rest, "/group-by-path"))
		id, da := f.pfade[pfad]
		if !da {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "name": pfad})
	case rest == "/groups" && r.Method == "POST":
		_ = json.NewDecoder(r.Body).Decode(&g)
		neu("/" + g.Name)
	case strings.HasSuffix(rest, "/children") && r.Method == "POST":
		_ = json.NewDecoder(r.Body).Decode(&g)
		id := strings.TrimSuffix(strings.TrimPrefix(rest, "/groups/"), "/children")
		neu(pfadVon(id) + "/" + g.Name)
	case rest == "/roles/mfa-pflicht":
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "r1", "name": "mfa-pflicht"})
	case strings.HasSuffix(rest, "/role-mappings/realm"):
		id := strings.TrimSuffix(strings.TrimPrefix(rest, "/groups/"), "/role-mappings/realm")
		if r.Method == "POST" {
			f.mappings[id] = append(f.mappings[id], "mfa-pflicht")
			w.WriteHeader(204)
			return
		}
		out := []map[string]string{}
		for _, n := range f.mappings[id] {
			out = append(out, map[string]string{"name": n})
		}
		_ = json.NewEncoder(w).Encode(out)
	default:
		w.WriteHeader(404)
	}
}

func TestMandantGruppen(t *testing.T) {
	f := &fakeKeycloak{pfade: map[string]string{"/tenants": "id-t"}, mappings: map[string][]string{}}
	ts := httptest.NewServer(f)
	defer ts.Close()
	p := &Provisioner{BaseURL: ts.URL, Realm: "grc", ClientID: "grc-provisioning", ClientSecret: "geheim"}

	e, err := p.MandantGruppen(t.Context(), "/tenants/", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Angelegt) != 7 || !slices.Contains(e.Angelegt, "/tenants/acme/isb") {
		t.Errorf("angelegt: %v", e.Angelegt)
	}
	for _, r := range MFARollen {
		if m := f.mappings[f.pfade["/tenants/acme/"+r]]; !slices.Equal(m, []string{"mfa-pflicht"}) {
			t.Errorf("%s: mappings %v", r, m)
		}
	}
	if len(f.mappings[f.pfade["/tenants/acme/editor"]]) != 0 {
		t.Error("editor must not require MFA")
	}

	// Second run: nothing new, no duplicate mappings, token reused.
	e, err = p.MandantGruppen(t.Context(), "/tenants/", "acme")
	if err != nil || len(e.Angelegt) != 0 || len(e.Vorhanden) != 7 {
		t.Errorf("second run: %+v %v", e, err)
	}
	if m := f.mappings[f.pfade["/tenants/acme/isb"]]; len(m) != 1 {
		t.Errorf("duplicate mapping: %v", m)
	}
	if f.tokens != 1 {
		t.Errorf("tokens: %d", f.tokens)
	}

	// Without the parent group it is created as well.
	f2 := &fakeKeycloak{pfade: map[string]string{}, mappings: map[string][]string{}}
	ts2 := httptest.NewServer(f2)
	defer ts2.Close()
	p2 := &Provisioner{BaseURL: ts2.URL, Realm: "grc", ClientID: "c", ClientSecret: "geheim"}
	if _, err := p2.MandantGruppen(t.Context(), "/tenants/", "globex"); err != nil {
		t.Fatal(err)
	}
	if _, da := f2.pfade["/tenants"]; !da {
		t.Error("parent /tenants not created")
	}
	// Wrong secret fails cleanly.
	p3 := &Provisioner{BaseURL: ts2.URL, Realm: "grc", ClientID: "c", ClientSecret: "falsch"}
	if _, err := p3.MandantGruppen(t.Context(), "/tenants/", "x"); err == nil {
		t.Error("wrong secret accepted")
	}
}

func TestSkript(t *testing.T) {
	s := Skript("grc", "/tenants/", "acme")
	for _, w := range []string{"'/tenants/acme/isb'", "--rolename mfa-pflicht", `R="${REALM:-grc}"`, "G1=$(gruppe '/tenants/acme' 'acme' \"$G0\")"} {
		if !strings.Contains(s, w) {
			t.Errorf("script lacks %q", w)
		}
	}
	if strings.Count(s, "add-roles") != len(MFARollen) {
		t.Error("MFA mappings")
	}
}

// Members and realm role holders, read through the Admin API.
func TestMitgliederUndRealmRollen(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/grc/protocol/openid-connect/token", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"access_token":"t","expires_in":300}`)
	})
	gruppen := map[string]string{"/tenants/acme": "g0", "/tenants/acme/isb": "g1"}
	mux.HandleFunc("/admin/realms/grc/group-by-path/", func(w http.ResponseWriter, r *http.Request) {
		pfad, _ := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), "/admin/realms/grc/group-by-path"))
		id, ok := gruppen[pfad]
		if !ok {
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"id":%q,"name":"x"}`, id)
	})
	mux.HandleFunc("/admin/realms/grc/groups/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer t" {
			w.WriteHeader(401)
			return
		}
		switch {
		case strings.Contains(r.URL.Path, "/g0/members"):
			fmt.Fprint(w, `[{"username":"eva","firstName":"Eva","lastName":"Muster","enabled":true}]`)
		case strings.Contains(r.URL.Path, "/g1/members"):
			fmt.Fprint(w, `[{"username":"ida","firstName":"Ida","enabled":false}]`)
		default:
			w.WriteHeader(404)
		}
	})
	mux.HandleFunc("/admin/realms/grc/roles/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/isb/users") {
			fmt.Fprint(w, `[{"username":"olaf","enabled":true}]`)
			return
		}
		fmt.Fprint(w, `[]`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	p := &Provisioner{BaseURL: ts.URL, Realm: "grc", ClientID: "c", ClientSecret: "s"}

	m, err := p.Mitglieder(t.Context(), "/tenants/", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(m["/tenants/acme"]) != 1 || m["/tenants/acme"][0].Name != "Eva Muster" || len(m["/tenants/acme/isb"]) != 1 || m["/tenants/acme/isb"][0].Aktiv {
		t.Errorf("mitglieder: %+v", m)
	}
	r, err := p.RealmRollen(t.Context(), Rollen)
	if err != nil {
		t.Fatal(err)
	}
	if len(r["isb"]) != 1 || r["isb"][0].Username != "olaf" || len(r["editor"]) != 0 {
		t.Errorf("realm: %+v", r)
	}
}
