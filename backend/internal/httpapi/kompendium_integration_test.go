package httpapi

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

const miniKompendium = `<?xml version="1.0" encoding="UTF-8"?>
<book xmlns="http://docbook.org/ns/docbook" version="5.0"><info><title>IT-Grundschutz-Kompendium</title></info>
 <chapter><title>Vorwort</title><para>Edition 2023</para></chapter>
 <chapter><title>Elementare Gefährdungen</title><section><title>G 0.1 Feuer</title><para>Feuer.</para></section></chapter>
 <chapter><title>ISMS Sicherheitsmanagement</title><section><title>ISMS.1 Sicherheitsmanagement</title>
  <section><title>Anforderungen</title><section><title>ISMS.1.A1 Übernahme der Gesamtverantwortung (B)</title><para>MUSS.</para></section></section></section></chapter>
 <chapter><title>APP Anwendungen</title>
  <section><title>APP.1.1 Office-Produkte</title><section><title>Anforderungen</title>
   <section><title>APP.1.1.A2 Einschränken von Aktiven Inhalten (B)</title><para>MUSS.</para></section></section></section>
  <section><title>APP.1.2 Webbrowser</title><section><title>Anforderungen</title>
   <section><title>APP.1.2.A1 Verwendung von Sandboxing (B)</title><para>MUSS.</para></section></section></section>
 </chapter></book>`

func TestKompendiumModellierung(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}
	type listResp struct {
		Kataloge []Katalog `json:"kataloge"`
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	ids := map[string]string{}
	for _, k := range mustJSON[listResp](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}
	if ids["ITGS2023"] == "" || ids["G0-2023"] == "" {
		t.Fatalf("kompendium catalogs missing: %v", ids)
	}

	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"V"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"Office","attribute":{"kategorien":["APP.1.1 Office-Produkte"]}}`)
	office := mustJSON[Zielobjekt](t, code, 201, body).ID.String()

	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+ids["G0-2023"]+`"]}`); c != 422 {
		t.Errorf("threat catalog accepted for modelling: %d", c)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+ids["GSPP"]+`","`+ids["ITGS2023"]+`"]}`); c != 204 {
		t.Fatalf("set catalogs: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	if len(m.Kataloge) != 2 {
		t.Fatalf("kataloge: %d", len(m.Kataloge))
	}
	kennungen := func(id *string) []string {
		var out []string
		for _, z := range m.Ziele {
			if (id == nil && z.ZielobjektID == nil) || (id != nil && z.ZielobjektID != nil && z.ZielobjektID.String() == *id) {
				for _, e := range z.Eintraege {
					out = append(out, m.Anforderungen[e.AnforderungID].Kennung)
				}
			}
		}
		return out
	}
	off := kennungen(&office)
	verb := kennungen(nil)
	if !slices.Contains(off, "APP.1.1.A2") || slices.Contains(off, "APP.1.2.A1") {
		t.Errorf("office (Kompendium Bausteine): %v", off)
	}
	if !slices.Contains(off, "APP.2.1") && len(off) < 10 {
		t.Errorf("office should also get GS++ application requirements, got %d", len(off))
	}
	if !slices.Contains(verb, "ISMS.1.A1") || slices.Contains(verb, "APP.1.2.A1") {
		t.Errorf("verbund: ISMS present=%v, unmodelled Baustein leaked=%v", slices.Contains(verb, "ISMS.1.A1"), slices.Contains(verb, "APP.1.2.A1"))
	}
	if !slices.Contains(m.NichtModelliert, "APP.1.2 Webbrowser") {
		t.Errorf("nicht modelliert: %v", m.NichtModelliert)
	}
	if !slices.Contains(m.ZusatzKategorien["anwendung"], "APP.1.2 Webbrowser") {
		t.Errorf("Bausteine not offered for applications: %v", m.ZusatzKategorien["anwendung"])
	}

	// Mappings refer to implementation statements ("…-UA.n") of a requirement.
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge/"+ids["ITGS2023"]+"/anforderungen?q=APP.1.1.A2", "")
	app := mustJSON[[]AnforderungKurz](t, code, 200, body)
	if len(app) != 1 {
		t.Fatalf("search APP.1.1.A2: %d", len(app))
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/anforderungen/"+app[0].ID.String(), "")
	if d := mustJSON[Anforderung](t, code, 200, body); len(d.Mappings) == 0 {
		t.Error("no GS++ mapping for APP.1.1.A2 (expected via -UA statements)")
	}
}
