package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// A Verbund can follow other frameworks than IT-Grundschutz (NIS2, DORA,
// ISO 27001, TISAX); the catalogs are chosen when it is created.
func TestVerbundMitRegelwerken(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	ids := map[string]string{}
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}

	// NIS2 and DORA only: no IT-Grundschutz approach.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Bank","katalogIds":["`+ids["NIS2"]+`","`+ids["DORA"]+`"]}`)
	v := mustJSON[Verbund](t, code, 201, body)
	if v.Vorgehensweise != "keine" {
		t.Errorf("vorgehensweise: %s", v.Vorgehensweise)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+v.ID.String()+"/module", "")
	if m := mustJSON[Module](t, code, 200, body); !m.NIS2 || !m.DORA || m.Grundschutz {
		t.Errorf("module: %+v", m)
	}

	// Grundschutz++ gets an approach (default standard) ...
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"GS","katalogIds":["`+ids["GSPP"]+`"]}`)
	if v := mustJSON[Verbund](t, code, 201, body); v.Vorgehensweise != "standard" {
		t.Errorf("gspp: %s", v.Vorgehensweise)
	}
	// ... and cannot be combined with "keine".
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"X","vorgehensweise":"keine","katalogIds":["`+ids["GSPP"]+`"]}`); c != 422 {
		t.Errorf("keine + GSPP: %d %s", c, b)
	}
	// Unknown catalog and nothing half-created.
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Y","katalogIds":["00000000-0000-4000-8000-000000000000"]}`); c != 422 {
		t.Errorf("unknown catalog: %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende", "")
	if vs := mustJSON[[]Verbund](t, code, 200, body); len(vs) != 2 {
		t.Errorf("verbuende: %d", len(vs))
	}
	// Without catalogs everything stays as before.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Alt"}`)
	if v := mustJSON[Verbund](t, code, 201, body); v.Vorgehensweise != "standard" {
		t.Errorf("default: %s", v.Vorgehensweise)
	}
}
