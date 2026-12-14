package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// An own catalogue goes out as XLSX in the template layout and comes back
// in unchanged (new version); shipped catalogues are not exported.
func TestKatalogExport(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	var vorlage bytes.Buffer
	if err := catalog.Vorlage(&vorlage); err != nil {
		t.Fatal(err)
	}
	code, v1, raw := uploadKatalog(t, ts, "alice", "ki.xlsx", vorlage.Bytes(), false, map[string]string{"titel": "KI-Bausteine", "kuerzel": "KI", "version": "1"})
	if code != 200 || v1.Anforderungen != 3 {
		t.Fatalf("import: %d %s", code, raw)
	}
	code, xlsx := do(t, ts, "bob", "GET", "/api/v1/kataloge/"+v1.Katalog.ID.String()+"/export", "")
	if code != 200 || len(xlsx) < 1000 {
		t.Fatalf("export: %d", code)
	}
	code, v2, raw := uploadKatalog(t, ts, "alice", "ki-v2.xlsx", xlsx, false, map[string]string{"titel": "KI-Bausteine", "kuerzel": "KI", "version": "2"})
	if code != 200 || v2.Anforderungen != v1.Anforderungen || v2.Bausteine != v1.Bausteine || v2.MitGefaehrdung != v1.MitGefaehrdung {
		t.Fatalf("re-import differs: v1 %+v\nv2 %d %s", v1, code, raw)
	}
	// Shipped catalogue (Grundschutz++): refused.
	_, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, 200, 200, body).Kataloge {
		if k.Kuerzel == "GSPP" {
			if c, _ := do(t, ts, "alice", "GET", "/api/v1/kataloge/"+k.ID.String()+"/export", ""); c != 422 {
				t.Errorf("shipped catalogue exported: %d", c)
			}
		}
	}
}
