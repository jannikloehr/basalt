package httpapi

import (
	"strings"
	"testing"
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
