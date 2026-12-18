package httpapi

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// The example files in docs/beispiele are templates for users: they must
// import as documented, so they are imported here on every test run.
func TestBeispieldateien(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	lies := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile("../../../docs/beispiele/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	// Own catalogue with its own threats (OSCAL).
	code, kat, raw := uploadKatalog(t, ts, "alice", "eigener-katalog-ki.oscal.json", lies("eigener-katalog-ki.oscal.json"), false,
		map[string]string{"titel": "KI-Bausteine", "version": "1"})
	if code != 200 || kat.Anforderungen != 3 || kat.EigeneGefaehrdungen != 2 {
		t.Fatalf("eigener Katalog: %d %s", code, raw)
	}
	// Separate threat list (OSCAL, type gefaehrdungen).
	if code, _, raw := uploadKatalog(t, ts, "alice", "gefaehrdungen-ki.oscal.json", lies("gefaehrdungen-ki.oscal.json"), false,
		map[string]string{"typ": "gefaehrdungen", "titel": "KI-Gefährdungen 2"}); code != 200 {
		t.Fatalf("gefährdungsliste: %d %s", code, raw)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/gefaehrdungen", "")
	var kennungen []string
	for _, g := range mustJSON[[]Gefaehrdung](t, code, 200, body) {
		kennungen = append(kennungen, g.Kennung)
	}
	for _, want := range []string{"KI-G 1", "KI-G 2", "KI-G 3", "KI-G 4"} {
		if !slices.Contains(kennungen, want) {
			t.Errorf("threat %s missing: %v", want, kennungen)
		}
	}

	// Musterverbund as Grisma-Archiv.
	code, res, raw2 := uploadArchiv(t, ts, "alice", lies("musterverbund-handwerk.grisma.json"), false)
	if code != 200 || res.Zaehler["objekte"] != 8 || res.Zaehler["beziehungen"] != 8 || res.Zaehler["schutzbedarf"] != 3 || res.Uebersprungen != 0 {
		t.Fatalf("musterverbund: %d %s", code, raw2)
	}
	if len(res.Warnungen) > 0 {
		t.Logf("Hinweise: %s", strings.Join(res.Warnungen, "; "))
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String(), "")
	if v := mustJSON[Verbund](t, code, 200, body); v.Vorgehensweise != "basis" {
		t.Errorf("vorgehensweise: %q", v.Vorgehensweise)
	}
}
