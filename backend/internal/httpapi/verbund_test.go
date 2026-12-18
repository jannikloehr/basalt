package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// fakeDB is an in-memory db.Querier. It enforces tenant isolation the way
// the SQL queries do (tenant_id in every WHERE clause).
type fakeDB struct {
	db.Querier // unimplemented methods panic; audit logic is covered by integration tests
	rows       map[uuid.UUID]db.Informationsverbund
}

func (f *fakeDB) InTenant(_ context.Context, _ store.Scope, fn func(q db.Querier) error) error {
	return fn(f)
}

func (f *fakeDB) Ping(context.Context) error { return nil }

func (f *fakeDB) ListVerbuende(_ context.Context, tenant string) ([]db.Informationsverbund, error) {
	var out []db.Informationsverbund
	for _, v := range f.rows {
		if v.TenantID == tenant {
			out = append(out, v)
		}
	}
	return out, nil
}

func (f *fakeDB) ListVerbundKataloge(context.Context, db.ListVerbundKatalogeParams) ([]db.Katalog, error) {
	return nil, nil
}

func (f *fakeDB) GetVerbund(_ context.Context, a db.GetVerbundParams) (db.Informationsverbund, error) {
	v, ok := f.rows[a.ID]
	if !ok || v.TenantID != a.TenantID {
		return v, pgx.ErrNoRows
	}
	return v, nil
}

func (f *fakeDB) CreateVerbund(_ context.Context, a db.CreateVerbundParams) (db.Informationsverbund, error) {
	v := db.Informationsverbund{
		ID: uuid.New(), TenantID: a.TenantID, Name: a.Name, Beschreibung: a.Beschreibung,
		Vorgehensweise: a.Vorgehensweise, Version: 1, CreatedBy: a.CreatedBy,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	f.rows[v.ID] = v
	return v, nil
}

func (f *fakeDB) UpdateVerbund(_ context.Context, a db.UpdateVerbundParams) (db.Informationsverbund, error) {
	v, ok := f.rows[a.ID]
	if !ok || v.TenantID != a.TenantID || v.Version != a.Version {
		return db.Informationsverbund{}, pgx.ErrNoRows
	}
	v.Name, v.Beschreibung, v.Vorgehensweise = a.Name, a.Beschreibung, a.Vorgehensweise
	v.Version++
	f.rows[v.ID] = v
	return v, nil
}

func (f *fakeDB) DeleteVerbund(_ context.Context, a db.DeleteVerbundParams) (int64, error) {
	v, ok := f.rows[a.ID]
	if !ok || v.TenantID != a.TenantID {
		return 0, nil
	}
	delete(f.rows, a.ID)
	return 1, nil
}

// fakeVerifier maps the raw token string to a principal.
type fakeVerifier map[string]auth.Principal

func (f fakeVerifier) Verify(_ context.Context, raw string) (auth.Principal, error) {
	p, ok := f[raw]
	if !ok {
		return p, errors.New("bad token")
	}
	return p, nil
}

func newTestServer(t *testing.T) (*httptest.Server, *fakeDB) {
	t.Helper()
	f := &fakeDB{rows: map[uuid.UUID]db.Informationsverbund{}}
	v := fakeVerifier{
		"alice": {Username: "alice", TenantID: "acme", Roles: []string{auth.RoleISB}},
		"bob":   {Username: "bob", TenantID: "acme", Roles: []string{auth.RoleReader}},
		"carol": {Username: "carol", TenantID: "globex", Roles: []string{auth.RoleISB}},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(New(f, f, v, log).Routes())
	t.Cleanup(ts.Close)
	return ts, f
}

func do(t *testing.T, ts *httptest.Server, token, method, path, body string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func TestVerbundCRUD(t *testing.T) {
	ts, _ := newTestServer(t)

	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"  Zentrale  ","beschreibung":"HQ"}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	var v Verbund
	_ = json.Unmarshal(body, &v)
	if v.Name != "Zentrale" || v.Vorgehensweise != "standard" || v.Version != 1 || v.CreatedBy != "alice" {
		t.Fatalf("unexpected created verbund: %+v", v)
	}
	id := v.ID.String()

	if code, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+id, ""); code != http.StatusOK {
		t.Errorf("reader get: %d", code)
	}

	code, body = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+id, `{"name":"Zentrale Köln","vorgehensweise":"basis","version":1}`)
	if code != http.StatusOK {
		t.Fatalf("update: %d %s", code, body)
	}
	_ = json.Unmarshal(body, &v)
	if v.Version != 2 || v.Vorgehensweise != "basis" {
		t.Errorf("unexpected updated verbund: %+v", v)
	}

	// Stale version → 409.
	if code, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+id, `{"name":"x","version":1}`); code != http.StatusConflict {
		t.Errorf("stale update: got %d, want 409", code)
	}

	if code, _ := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+id, ""); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	if code, _ := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+id, ""); code != http.StatusNotFound {
		t.Errorf("get after delete: %d", code)
	}
}

func TestTenantIsolation(t *testing.T) {
	ts, _ := newTestServer(t)
	_, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Acme ISMS"}`)
	var v Verbund
	_ = json.Unmarshal(body, &v)

	if code, _ := do(t, ts, "carol", "GET", "/api/v1/verbuende/"+v.ID.String(), ""); code != http.StatusNotFound {
		t.Errorf("other tenant get: got %d, want 404", code)
	}
	if code, _ := do(t, ts, "carol", "DELETE", "/api/v1/verbuende/"+v.ID.String(), ""); code != http.StatusNotFound {
		t.Errorf("other tenant delete: got %d, want 404", code)
	}
	_, body = do(t, ts, "carol", "GET", "/api/v1/verbuende", "")
	if strings.TrimSpace(string(body)) != "[]" {
		t.Errorf("other tenant list leaked rows: %s", body)
	}
}

func TestAuthAndValidation(t *testing.T) {
	ts, _ := newTestServer(t)
	tests := []struct {
		name, token, method, path, body string
		want                            int
	}{
		{"no token", "", "GET", "/api/v1/verbuende", "", 401},
		{"bad token", "mallory", "GET", "/api/v1/verbuende", "", 401},
		{"reader cannot create", "bob", "POST", "/api/v1/verbuende", `{"name":"x"}`, 403},
		{"empty name", "alice", "POST", "/api/v1/verbuende", `{"name":"   "}`, 422},
		{"bad vorgehensweise", "alice", "POST", "/api/v1/verbuende", `{"name":"x","vorgehensweise":"turbo"}`, 422},
		{"unknown field", "alice", "POST", "/api/v1/verbuende", `{"name":"x","tenantId":"globex"}`, 400},
		{"invalid id", "alice", "GET", "/api/v1/verbuende/not-a-uuid", "", 400},
		{"update without version", "alice", "PUT", "/api/v1/verbuende/" + uuid.NewString(), `{"name":"x"}`, 422},
		{"update missing", "alice", "PUT", "/api/v1/verbuende/" + uuid.NewString(), `{"name":"x","version":1}`, 404},
		{"healthz is public", "", "GET", "/healthz", "", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, body := do(t, ts, tt.token, tt.method, tt.path, tt.body); code != tt.want {
				t.Errorf("got %d, want %d (%s)", code, tt.want, body)
			}
		})
	}
}

func newReq(url, token, body string) (*http.Request, error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func TestMFAPflicht(t *testing.T) {
	v := fakeVerifier{
		"alice":    {Username: "alice", TenantID: "acme", Roles: []string{auth.RoleISB}, AMR: []string{"pwd"}},
		"alicemfa": {Username: "alice", TenantID: "acme", Roles: []string{auth.RoleISB}, AMR: []string{"pwd", "otp"}},
		"eve":      {Username: "eve", TenantID: "acme", Roles: []string{auth.RoleEditor}, AMR: []string{"pwd"}},
	}
	srv := New(&fakeDB{}, &fakeDB{}, v, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.Options.MFAPflicht = true
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	call := func(token, method string) int {
		req, _ := http.NewRequest(method, ts.URL+"/api/v1/verbuende", strings.NewReader(`{"name":"x"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := call("alice", "POST"); c != 403 {
		t.Errorf("ISB without second factor may change: %d", c)
	}
	// The refusal is typed: the web app offers to sign in again.
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"x"}`); c != 403 || !strings.Contains(string(b), `"type":"`+problemMFA+`"`) {
		t.Errorf("mfa problem type: %d %s", c, b)
	}
	if c := call("alice", "GET"); c == 403 {
		t.Errorf("ISB without second factor may not read: %d", c)
	}
	if c := call("alicemfa", "POST"); c == 403 {
		t.Errorf("ISB with OTP rejected: %d", c)
	}
	if c := call("eve", "POST"); c == 403 {
		t.Errorf("editor needs no MFA: %d", c)
	}
}

// Contents of a Verbund (deleted before the Verbund itself).
func (f *fakeDB) DeleteVerbundTisax(context.Context, db.DeleteVerbundTisaxParams) error { return nil }
func (f *fakeDB) DeleteVerbundTisaxLabel(context.Context, db.DeleteVerbundTisaxLabelParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundSoa(context.Context, db.DeleteVerbundSoaParams) error { return nil }
func (f *fakeDB) DeleteVerbundBia(context.Context, db.DeleteVerbundBiaParams) error { return nil }
func (f *fakeDB) DeleteVerbundBcmRessourcen(context.Context, db.DeleteVerbundBcmRessourcenParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundRisiken(context.Context, db.DeleteVerbundRisikenParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundRisikoObjekte(context.Context, db.DeleteVerbundRisikoObjekteParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundUmsetzung(context.Context, db.DeleteVerbundUmsetzungParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundBausteinAusschluesse(context.Context, db.DeleteVerbundBausteinAusschluesseParams) error {
	return nil
}

func (f *fakeDB) DeleteVerbundAusnahmen(context.Context, db.DeleteVerbundAusnahmenParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundKataloge(context.Context, db.DeleteVerbundKatalogeParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundNetzplan(context.Context, db.DeleteVerbundNetzplanParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundBeziehungen(context.Context, db.DeleteVerbundBeziehungenParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundSchutzbedarf(context.Context, db.DeleteVerbundSchutzbedarfParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundZielobjekte(context.Context, db.DeleteVerbundZielobjekteParams) error {
	return nil
}
func (f *fakeDB) DeleteVerbundNachweise(context.Context, db.DeleteVerbundNachweiseParams) error {
	return nil
}
func (f *fakeDB) UpsertBenutzer(context.Context, db.UpsertBenutzerParams) error { return nil }

func (f *fakeDB) GetVerbundVorlage(context.Context, db.GetVerbundVorlageParams) (db.VerbundVorlage, error) {
	return db.VerbundVorlage{}, pgx.ErrNoRows
}
func (f *fakeDB) GetVerbundHerkunft(context.Context, db.GetVerbundHerkunftParams) (db.VerbundHerkunft, error) {
	return db.VerbundHerkunft{}, pgx.ErrNoRows
}
