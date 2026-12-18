package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/storetest"
)

// The runtime role must not be able to switch off tenant isolation or the
// audit trail, even if the application were compromised.
func TestRuntimeRoleLeastPrivilege(t *testing.T) {
	_, tdb := newDBServer(t)
	ctx := context.Background()
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	for _, stmt := range []string{
		"ALTER TABLE zielobjekt DISABLE ROW LEVEL SECURITY",
		"ALTER TABLE zielobjekt NO FORCE ROW LEVEL SECURITY",
		"DROP POLICY tenant_isolation ON zielobjekt",
		"DROP TRIGGER zielobjekt_audit ON zielobjekt",
		"ALTER TABLE change_event DISABLE TRIGGER change_event_no_update",
		"CREATE TABLE evil (id int)",
		"CREATE FUNCTION evil() RETURNS int LANGUAGE sql AS 'SELECT 1'",
	} {
		if _, err := app.Exec(ctx, stmt); err == nil {
			t.Errorf("runtime role could execute: %s", stmt)
		}
	}

	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CheckRuntimeRole(ctx); err != nil {
		t.Errorf("runtime role rejected: %v", err)
	}
	owner, err := store.New(ctx, tdb.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if err := owner.CheckRuntimeRole(ctx); !errors.Is(err, store.ErrPrivilegedRole) {
		t.Errorf("owner role accepted as runtime role: %v", err)
	}
	admin, err := store.New(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if err := admin.CheckRuntimeRole(ctx); err == nil || !strings.Contains(err.Error(), "superuser") {
		t.Errorf("superuser accepted as runtime role: %v", err)
	}
}

// Anonymizing display names (erasure request) keeps the hash chain valid,
// because the chain covers only the pseudonymous subject.
func TestAnonymizeActorKeepsChainValid(t *testing.T) {
	ts, tdb := newDBServer(t)
	do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"A"}`)
	do(t, ts, "eve", "POST", "/api/v1/verbuende", `{"name":"B"}`)

	ctx := context.Background()
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	if _, err := app.Exec(ctx, `BEGIN; SELECT set_config('app.tenant_id','acme',true);
		UPDATE change_event SET actor_name = '[anonymisiert]' WHERE actor_sub = 'sub-eve'; COMMIT;`); err != nil {
		t.Fatalf("anonymize: %v", err)
	}
	// Any other rename is still rejected.
	if _, err := app.Exec(ctx, `BEGIN; SELECT set_config('app.tenant_id','acme',true);
		UPDATE change_event SET actor_name = 'Mallory' WHERE actor_sub = 'sub-alice'; COMMIT;`); err == nil {
		t.Error("arbitrary rename of actor_name allowed")
	}
	_, _ = app.Exec(ctx, "ROLLBACK")

	code, body := do(t, ts, "alice", "GET", "/api/v1/audit/verify", "")
	var res struct {
		Valid  bool  `json:"valid"`
		Events int64 `json:"events"`
	}
	if code != 200 || json.Unmarshal(body, &res) != nil || !res.Valid || res.Events != 2 {
		t.Errorf("chain after anonymization: %d %s", code, body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?actor=sub-eve", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) != 1 || ev[0].Actor.Name != "[anonymisiert]" {
		t.Errorf("anonymized event: %+v", ev)
	}
}

func TestSecurityHeadersAndErrors(t *testing.T) {
	ts, _ := newDBServer(t)
	req, _ := newReq(ts.URL+"/api/v1/verbuende", "alice", `{"name":`)
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	for h, want := range map[string]string{
		"Cache-Control":           "no-store",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	} {
		if got := res.Header.Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
	var p map[string]any
	_ = json.NewDecoder(res.Body).Decode(&p)
	if res.StatusCode != 400 || p["detail"] != "invalid JSON body" {
		t.Errorf("malformed JSON: %d %v (must not leak parser details)", res.StatusCode, p)
	}
}

// Azure Database for PostgreSQL: schema public belongs to azure_pg_admin and
// grants CREATE to everyone. The migrations still run as grc_owner (with
// CREATE granted by the admin); the runtime role is rejected as long as it
// may create objects there, and accepted after the documented REVOKE.
func TestSchemaPublicFremderEigentuemer(t *testing.T) {
	ctx := context.Background()
	azure := func(revoke bool) func(context.Context, *pgx.Conn) error {
		return func(ctx context.Context, c *pgx.Conn) error {
			stmts := []string{
				`DO $$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'sim_pg_admin') THEN CREATE ROLE sim_pg_admin NOLOGIN; END IF; END $$`,
				`ALTER SCHEMA public OWNER TO sim_pg_admin`,
				`GRANT CREATE, USAGE ON SCHEMA public TO PUBLIC`,
				`GRANT CREATE, USAGE ON SCHEMA public TO grc_test_owner`,
			}
			if revoke { // docs/aks.md, as the server admin
				stmts = append(stmts, `REVOKE CREATE ON SCHEMA public FROM PUBLIC`, `GRANT USAGE ON SCHEMA public TO grc_runtime`)
			}
			for _, s := range stmts {
				if _, err := c.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		}
	}
	for _, revoke := range []bool{false, true} {
		tdb := storetest.NewVorbereitet(t, 0, azure(revoke))
		st, err := store.New(ctx, tdb.AppURL)
		if err != nil {
			t.Fatal(err)
		}
		err = st.CheckRuntimeRole(ctx)
		st.Close()
		if revoke && err != nil {
			t.Errorf("after REVOKE: %v", err)
		}
		if !revoke && (err == nil || !strings.Contains(err.Error(), "schema public")) {
			t.Errorf("CREATE on public accepted: %v", err)
		}
	}
}
