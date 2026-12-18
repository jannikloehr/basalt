package httpapi

import (
	"context"
	"github.com/jackc/pgx/v5"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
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

	// Mappings of the catalogue in acme: one to Grundschutz++ (exists
	// everywhere) and one to another own catalogue of acme (does not).
	admin, err := pgx.Connect(context.Background(), tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	for _, ziel := range []string{"GSPP", "HAUSINTERN"} {
		if _, err := admin.Exec(context.Background(), `INSERT INTO katalog_mapping (tenant_id, quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung, beziehung)
			VALUES ('acme', $1, 'X.1', $2, 'Y.1', 'subset-of')`, kat.Katalog.Kuerzel, ziel); err != nil {
			t.Fatal(err)
		}
	}
	// The attached threat list has mappings too: to Grundschutz++ and to
	// its own catalogue (the latter is found from both sides, counted once).
	var liste string
	if err := admin.QueryRow(context.Background(), `SELECT kuerzel FROM katalog WHERE zu_katalog_id = $1`, kat.Katalog.ID).Scan(&liste); err != nil {
		t.Fatal(err)
	}
	for _, m := range [][2]string{{liste, "GSPP"}, {kat.Katalog.Kuerzel, liste}} {
		if _, err := admin.Exec(context.Background(), `INSERT INTO katalog_mapping (tenant_id, quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung, beziehung)
			VALUES ('acme', $1, 'G.1', $2, 'Z.1', 'intersects-with')`, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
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
	if z := mustJSON[struct{ Zuordnungen, ZuordnungenOhneZiel int }](t, code, 201, body); z.Zuordnungen != 3 || z.ZuordnungenOhneZiel != 1 {
		t.Errorf("mappings: %+v", z)
	}
	var n int
	if err := admin.QueryRow(context.Background(), `SELECT count(*) FROM katalog_mapping WHERE tenant_id = 'globex' AND ziel_katalog = 'GSPP' AND beziehung = 'subset-of'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("mapping in target: %d %v", n, err)
	}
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
	// A newer version in acme is offered as update in globex.
	if code, _, raw := uploadKatalog(t, ts, "isa", "eigener-katalog-ki.oscal.json", daten, false, map[string]string{"titel": "KI-Bausteine", "version": "1.10"}); code != 200 {
		t.Fatalf("v1.10: %s", raw)
	}
	_, body = doMandant(t, ts, "isa", "globex", "GET", "/api/v1/kataloge/bibliothek", "")
	for _, x := range mustJSON[[]BibliothekQuelle](t, 200, 200, body)[0].Kataloge {
		if x.Version == "1.10" && (!x.Neuer || len(x.HierVersionen) != 1 || x.HierVersionen[0] != "1" || x.Vorhanden) {
			t.Errorf("update not marked: %+v", x)
		}
	}
	if versionVergleich("1.10", "1.9") <= 0 || versionVergleich("2023", "2022") <= 0 || versionVergleich("1", "1.0.1") >= 0 {
		t.Error("version order")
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
