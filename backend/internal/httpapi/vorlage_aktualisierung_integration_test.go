package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// A Verbund built from a template of the tenant learns of a newer template
// version and takes over what is new; nothing of its own is lost.
func TestVorlageAktualisierung(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Muster Handwerk"}`)
	src := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(vid, typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	app, srv := mk(src, "anwendung", "Warenwirtschaft"), mk(src, "it_system", "Server")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+src+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+srv+`","typ":"laeuft_auf"}`)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/vorlage", `{"titel":"Handwerk","herausgeber":"Beratung","version":"1.0"}`); c != 200 {
		t.Fatalf("vorlage: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+src+`","name":"Tischlerei"}`)
	ziel := mustJSON[ArchivImportErgebnis](t, code, 201, body).VerbundID.String()
	pfad := "/api/v1/verbuende/" + ziel + "/vorlage-aktualisierung"
	code, body = do(t, ts, "alice", "GET", pfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Verfuegbar {
		t.Fatalf("no newer version yet: %+v", a)
	}
	// The Verbund has its own object; the template gets a new one (v1.1).
	mk(ziel, "raum", "Werkstatt")
	nas := mk(src, "it_system", "NAS")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+src+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+nas+`","typ":"laeuft_auf"}`)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/vorlage", `{"titel":"Handwerk","herausgeber":"Beratung","version":"1.1"}`); c != 200 {
		t.Fatalf("vorlage 1.1: %d %s", c, b)
	}
	// Another template of the same title with a higher version is not the
	// template this Verbund came from.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Anderes Muster"}`)
	fremd := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+fremd+"/vorlage", `{"titel":"Handwerk","herausgeber":"Beratung","version":"2.0"}`); c != 200 {
		t.Fatalf("other template: %d %s", c, b)
	}
	// The check alone is cheap (no preview) …
	code, body = do(t, ts, "alice", "GET", pfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); !a.Verfuegbar || a.VersionNeu != "1.1" || a.Vorschau != nil {
		t.Fatalf("check: %s", body)
	}
	// … the preview on request.
	code, body = do(t, ts, "alice", "GET", pfad+"?vorschau=1", "")
	a := mustJSON[VorlageAktualisierung](t, code, 200, body)
	if !a.Verfuegbar || a.VersionHier != "1.0" || a.VersionNeu != "1.1" || a.Vorschau == nil || a.Vorschau.Neu != 1 || a.Vorschau.Beziehungen != 1 {
		t.Fatalf("preview: %s", body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+ziel+"/zielobjekte", "")
	if n := len(mustJSON[[]Zielobjekt](t, code, 200, body)); n != 3 {
		t.Fatalf("preview wrote: %d objects", n)
	}
	if c, _ := do(t, ts, "bob", "POST", pfad, `{"versionNeu":"1.1"}`); c != 403 {
		t.Errorf("reader takes over: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", pfad, ""); c != 400 {
		t.Errorf("take over without version: %d", c)
	}
	// The preview showed 1.1; a template changed meanwhile is not taken blindly.
	if c, _ := do(t, ts, "alice", "POST", pfad, `{"versionNeu":"1.0.9"}`); c != 409 {
		t.Errorf("take over other version: %d", c)
	}
	// Two take-overs at once (double click, two tabs): one wins, the other
	// finds the version already taken over.
	type antwort struct {
		code int
		body []byte
	}
	ch := make(chan antwort, 2)
	for range 2 {
		go func() {
			c, b := do(t, ts, "alice", "POST", pfad, `{"versionNeu":"1.1"}`)
			ch <- antwort{c, b}
		}()
	}
	x, y := <-ch, <-ch
	if x.code != 200 {
		x, y = y, x
	}
	if x.code != 200 || y.code != 409 {
		t.Fatalf("parallel take-over: %d %s / %d %s", x.code, x.body, y.code, y.body)
	}
	if a := mustJSON[VorlageAktualisierung](t, x.code, 200, x.body); a.Vorschau == nil || a.Vorschau.Neu != 1 || a.Vorschau.Probelauf {
		t.Fatalf("take over: %s", x.body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+ziel+"/zielobjekte", "")
	namen := map[string]bool{}
	for _, o := range mustJSON[[]Zielobjekt](t, code, 200, body) {
		namen[o.Name] = true
	}
	if !namen["NAS"] || !namen["Werkstatt"] || len(namen) != 4 {
		t.Errorf("after take-over: %v", namen)
	}
	code, body = do(t, ts, "alice", "GET", pfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Verfuegbar {
		t.Errorf("still offered after take-over: %s", body)
	}
	if c, _ := do(t, ts, "alice", "POST", pfad, `{"versionNeu":"1.1"}`); c != 409 {
		t.Errorf("second take-over: %d", c)
	}
}

// Relation types the structure import does not carry are named.
func TestVorlageZeilenWarnung(t *testing.T) {
	a := &Archiv{Objekte: []ArchivObjekt{{ID: "a", Typ: "anwendung", Name: "App"}, {ID: "p", Typ: "person", Name: "Pia"}},
		Beziehungen: []ArchivBeziehung{{Quelle: "p", Ziel: "a", Typ: "verantwortlich_fuer"}}}
	rows, warn := vorlageZeilen(a)
	if len(rows) != 3 || len(warn) != 1 || !strings.Contains(warn[0], "verantwortlich_fuer") {
		t.Errorf("%q %q", rows, warn)
	}
}

// A newer template version also brings its modelling decisions (with the
// neutral justification), and a template of another tenant is offered only
// to people who may read it there; the source tenant notes the use.
func TestVorlageAktualisierungEntscheidungenUndMandant(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var kat struct {
		Kataloge []Katalog `json:"kataloge"`
	}
	_ = json.Unmarshal(body, &kat)
	komp := ""
	for _, k := range kat.Kataloge {
		if k.Typ == "kompendium" {
			komp = k.ID.String()
		}
	}
	if code != 200 || komp == "" {
		t.Fatalf("kompendium: %d", code)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Muster Büro","katalogIds":["`+komp+`"]}`)
	src := mustJSON[Verbund](t, code, 201, body).ID.String()
	api := "/api/v1/verbuende/" + src
	code, body = do(t, ts, "alice", "POST", api+"/zielobjekte", `{"typ":"anwendung","name":"Office","attribute":{"kategorien":["APP.1.1 Office-Produkte"]}}`)
	app := mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	vorlage := func(version string) {
		if c, b := do(t, ts, "alice", "PUT", api+"/vorlage", `{"titel":"Büro","herausgeber":"Beratung","version":"`+version+`"}`); c != 200 {
			t.Fatalf("vorlage %s: %d %s", version, c, b)
		}
	}
	vorlage("1")
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+src+`","name":"Büro Kunde","details":true}`)
	hier := mustJSON[ArchivImportErgebnis](t, code, 201, body).VerbundID.String()
	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+src+`","name":"Büro Globex","details":true}`)
	fremd := mustJSON[ArchivImportErgebnis](t, code, 201, body).VerbundID.String()

	// Version 2 of the template decides: APP.1.1 not relevant, APP.1.2.A1 added.
	if c, b := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","begruendung":"Bei Acme kein Office"}`); c != 201 && c != 200 {
		t.Fatalf("ausschluss: %d %s", c, b)
	}
	code, body = do(t, ts, "bob", "GET", api+"/modellierung", "")
	for id, a := range mustJSON[ModellierungResponse](t, code, 200, body).Anforderungen {
		if a.Kennung == "APP.1.2.A1" {
			if c, b := do(t, ts, "alice", "POST", api+"/ausnahmen", `{"zielobjektId":"`+app+`","anforderungId":"`+id.String()+`","art":"hinzugefuegt","begruendung":"Browser bei Acme"}`); c != 201 {
				t.Fatalf("ausnahme: %d %s", c, b)
			}
		}
	}
	vorlage("2")

	pfad := "/api/v1/verbuende/" + hier + "/vorlage-aktualisierung"
	code, body = do(t, ts, "alice", "GET", pfad+"?vorschau=1", "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); !a.Verfuegbar || a.Entscheidungen != 2 {
		t.Fatalf("preview: %s", body)
	}
	code, body = do(t, ts, "alice", "POST", pfad, `{"versionNeu":"2"}`)
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Entscheidungen != 2 {
		t.Fatalf("take over: %s", body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+hier+"/export", "")
	var a Archiv
	if code != 200 || json.Unmarshal(body, &a) != nil || len(a.Ausnahmen) != 1 || len(a.BausteinAusschluesse) != 1 ||
		a.Ausnahmen[0].Begruendung != begruendungAusVorlage || a.BausteinAusschluesse[0].Begruendung != begruendungAusVorlage {
		t.Fatalf("decisions after take-over: %+v %+v", a.Ausnahmen, a.BausteinAusschluesse)
	}

	// Another tenant: kai may read the template at acme, carol may not.
	fpfad := "/api/v1/verbuende/" + fremd + "/vorlage-aktualisierung"
	code, body = do(t, ts, "carol", "GET", fpfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Verfuegbar {
		t.Errorf("offered without access to the source: %s", body)
	}
	code, body = doMandant(t, ts, "kai", "globex", "GET", fpfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); !a.Verfuegbar || a.VersionNeu != "2" || a.Titel != "Verbund aus einem anderen Mandanten" {
		t.Fatalf("other tenant: %s", body)
	}
	code, body = doMandant(t, ts, "kai", "globex", "POST", fpfad, `{"versionNeu":"2"}`)
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Entscheidungen != 2 {
		t.Fatalf("other tenant take over: %s", body)
	}
	// The origin shows no free text of the other client.
	code, body = doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/"+fremd, "")
	if v := mustJSON[Verbund](t, code, 200, body); v.Herkunft == nil || v.Herkunft.Version != "" || strings.Contains(string(body), "acme") {
		t.Errorf("herkunft: %s", body)
	}
	// The change log of globex (ISB, auditors) names neither the source
	// tenant nor its Verbund or template version.
	code, body = do(t, ts, "carol", "GET", "/api/v1/audit?entityType=verbund_herkunft", "")
	if code != 200 || strings.Contains(string(body), "acme") || strings.Contains(string(body), src) || !strings.Contains(string(body), fremd) {
		t.Errorf("audit of globex: %d %.600s", code, body)
	}
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM verbund_weitergabe WHERE tenant_id = 'acme' AND verbund_id = $1 AND anderer_mandant`, src).Scan(&n); err != nil || n != 2 {
		t.Errorf("weitergabe at acme: %d %v", n, err)
	}
}
