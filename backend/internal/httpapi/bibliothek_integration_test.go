package httpapi

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

func TestBeraterBibliothek(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	daten, err := os.ReadFile("../../../docs/beispiele/eigener-katalog-ki.oscal.json")
	if err != nil {
		t.Fatal(err)
	}
	// The consultancy maintains its catalogue (with own threats) in acme.
	code, kat, raw := uploadKatalog(t, ts, "isa", "eigener-katalog-ki.oscal.json", daten, false, map[string]string{"titel": "KI-Bausteine", "version": "1"})
	if code != 200 || kat.EigeneGefaehrdungen != 2 {
		t.Fatalf("upload: %d %s", code, raw)
	}

	// Listed in globex, not yet present there.
	code, body := doMandant(t, ts, "isa", "globex", "GET", "/api/v1/kataloge/bibliothek", "")
	qs := mustJSON[[]BibliothekQuelle](t, code, 200, body)
	if len(qs) != 1 || qs[0].Mandant != "acme" || len(qs[0].Kataloge) != 1 {
		t.Fatalf("bibliothek: %s", body)
	}
	k := qs[0].Kataloge[0]
	if k.Vorhanden || k.Gefaehrdungen != 2 || k.Anforderungen != 3 {
		t.Errorf("entry: %+v", k)
	}
	kopie := `{"quelleMandant":"acme","katalogId":"` + k.ID.String() + `"}`

	// A consultant (no managing role in acme) cannot pull acme catalogues.
	if c, _ := doMandant(t, ts, "kai", "globex", "POST", "/api/v1/kataloge/aus-mandant", kopie); c != 403 {
		t.Errorf("berater source: %d", c)
	}
	if _, b := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/kataloge/bibliothek", ""); strings.Contains(string(b), "KI-Bausteine") {
		t.Error("berater sees source catalogue")
	}

	code, body = doMandant(t, ts, "isa", "globex", "POST", "/api/v1/kataloge/aus-mandant", kopie)
	neu := mustJSON[Katalog](t, code, 201, body)
	if neu.System || neu.AnzahlAnforderungen != 3 {
		t.Errorf("copy: %+v", neu)
	}
	// The threats came along and appear in globex.
	code, body = do(t, ts, "carol", "GET", "/api/v1/gefaehrdungen", "")
	if code != 200 || !strings.Contains(string(body), "KI-G 1") {
		t.Errorf("threats in target: %d", code)
	}
	if strings.Contains(string(body), "acme") {
		t.Error("source tenant named in target")
	}
	// Second copy: conflict; list shows it as present.
	if c, _ := doMandant(t, ts, "isa", "globex", "POST", "/api/v1/kataloge/aus-mandant", kopie); c != 409 {
		t.Errorf("duplicate: %d", c)
	}
	_, body = doMandant(t, ts, "isa", "globex", "GET", "/api/v1/kataloge/bibliothek", "")
	if q := mustJSON[[]BibliothekQuelle](t, 200, 200, body); !q[0].Kataloge[0].Vorhanden {
		t.Error("not marked present")
	}
	// Unknown or system catalogue id: 404.
	if c, _ := doMandant(t, ts, "isa", "globex", "POST", "/api/v1/kataloge/aus-mandant", `{"quelleMandant":"acme","katalogId":"`+neu.ID.String()+`"}`); c != 404 {
		t.Errorf("foreign id: %d", c)
	}

	// Brandings: the consultancy's corporate design travels the same way.
	code, body = do(t, ts, "isa", "POST", "/api/v1/brandings", `{"name":"Beratung","organisation":"Beratung GmbH","primaerfarbe":"#2E363E","fusszeile":"","einstufung":"Vertraulich","logo":null}`)
	br := mustJSON[BrandingDTO](t, code, 201, body)
	_, body = doMandant(t, ts, "isa", "globex", "GET", "/api/v1/kataloge/bibliothek", "")
	q := mustJSON[[]BibliothekQuelle](t, 200, 200, body)
	if len(q) != 1 || !slices.ContainsFunc(q[0].Brandings, func(b BibliothekBranding) bool { return b.Name == "Beratung" && !b.Vorhanden }) {
		t.Fatalf("brandings: %+v", q)
	}
	kopieB := `{"quelleMandant":"acme","brandingId":"` + br.ID.String() + `"}`
	if c, _ := doMandant(t, ts, "kai", "globex", "POST", "/api/v1/brandings/aus-mandant", kopieB); c != 403 {
		t.Errorf("consultant without ISB copied a branding: %d", c)
	}
	code, body = doMandant(t, ts, "isa", "globex", "POST", "/api/v1/brandings/aus-mandant", kopieB)
	if b := mustJSON[BrandingDTO](t, code, 201, body); b.Primaerfarbe != "#2E363E" || b.Einstufung != "Vertraulich" {
		t.Errorf("copied branding: %+v", b)
	}
	if c, _ := doMandant(t, ts, "isa", "globex", "POST", "/api/v1/brandings/aus-mandant", kopieB); c != 409 {
		t.Errorf("duplicate branding: %d", c)
	}
}
