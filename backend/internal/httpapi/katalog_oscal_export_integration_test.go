package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// An own catalog survives OSCAL export and import, also with identifiers
// that are no OSCAL tokens ("1.2.A1").
func TestKatalogOscalExport(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	csv := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n" +
		"KI.1;KI-Betrieb;KI.1.A1;Einsatzzwecke;Zwecke festlegen;MUSS;basis;Anwendung;G 0.18, G 0.29\n" +
		"KI.1;;KI.1.A2;Freigabe;Modelle freigeben;SOLLTE;standard;;\n" +
		"1.2;Werk;1.2.A1;Zutritt;Zutritt regeln;KANN;erhöht;Raum;G 0.1\n"
	code, k, raw := uploadKatalog(t, ts, "alice", "ki.csv", []byte(csv), false, map[string]string{"titel": "Hauskatalog", "version": "3"})
	if code != 200 {
		t.Fatalf("katalog: %s", raw)
	}
	kid := k.Katalog.ID.String()
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge/"+kid+"/export?format=oscal", "")
	if code != 200 {
		t.Fatalf("export: %d %s", code, body)
	}
	var doc struct {
		Catalog struct {
			UUID     string `json:"uuid"`
			Metadata struct {
				Version      string `json:"version"`
				OSCALVersion string `json:"oscal-version"`
			} `json:"metadata"`
			Groups []struct {
				ID string `json:"id"`
			} `json:"groups"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Catalog.Metadata.OSCALVersion != "1.1.3" || doc.Catalog.Metadata.Version != "3" || len(doc.Catalog.Groups) != 2 {
		t.Fatalf("oscal: %v %s", err, body)
	}
	for _, g := range doc.Catalog.Groups {
		if g.ID == "1.2" {
			t.Errorf("group id is no OSCAL token: %s", g.ID)
		}
	}
	// Stable uuid for the same catalog version.
	_, body2 := do(t, ts, "alice", "GET", "/api/v1/kataloge/"+kid+"/export?format=oscal", "")
	var doc2 struct {
		Catalog struct {
			UUID string `json:"uuid"`
		} `json:"catalog"`
	}
	_ = json.Unmarshal(body2, &doc2)
	if doc2.Catalog.UUID != doc.Catalog.UUID {
		t.Errorf("uuid changes between exports")
	}

	// Import the export as a new catalog: same requirements.
	code, k2, raw := uploadKatalog(t, ts, "alice", "haus.oscal.json", body, false, map[string]string{"titel": "Hauskatalog Kopie", "kuerzel": "HAUS2"})
	if code != 200 || k2.Anforderungen != 3 {
		t.Fatalf("reimport: %d %s", code, raw)
	}
	liste := func(id string) map[string]Anforderung {
		code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge/"+id+"/anforderungen", "")
		out := map[string]Anforderung{}
		for _, a := range mustJSON[[]AnforderungKurz](t, code, 200, body) {
			c, b := do(t, ts, "alice", "GET", "/api/v1/anforderungen/"+a.ID.String(), "")
			out[a.Kennung] = mustJSON[Anforderung](t, c, 200, b)
		}
		return out
	}
	alt, neu := liste(kid), liste(k2.Katalog.ID.String())
	if len(neu) != 3 {
		t.Fatalf("requirements after reimport: %v", neu)
	}
	for kennung, a := range alt {
		b, ok := neu[kennung]
		if !ok {
			t.Errorf("%s missing after reimport", kennung)
			continue
		}
		if a.Titel != b.Titel || a.Text != b.Text || a.Modalverb != b.Modalverb || a.Sicherheitsniveau != b.Sicherheitsniveau ||
			!slices.Equal(a.Gefaehrdungen, b.Gefaehrdungen) || !slices.Equal(a.ZielobjektKategorien, b.ZielobjektKategorien) {
			t.Errorf("%s differs:\\n%+v\\n%+v", kennung, a, b)
		}
	}
	// Supplied catalogs are not exported (licence of their publisher).
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, x := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if x.Kuerzel == "GSPP" {
			if c, _ := do(t, ts, "alice", "GET", "/api/v1/kataloge/"+x.ID.String()+"/export?format=oscal", ""); c != 422 {
				t.Errorf("system catalog exported: %d", c)
			}
		}
	}
}
