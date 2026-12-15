package httpapi

import (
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
	code, body = do(t, ts, "alice", "GET", pfad, "")
	a := mustJSON[VorlageAktualisierung](t, code, 200, body)
	if !a.Verfuegbar || a.VersionHier != "1.0" || a.VersionNeu != "1.1" || a.Vorschau == nil || a.Vorschau.Neu != 1 || a.Vorschau.Beziehungen != 1 {
		t.Fatalf("check: %s", body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+ziel+"/zielobjekte", "")
	if n := len(mustJSON[[]Zielobjekt](t, code, 200, body)); n != 3 {
		t.Fatalf("preview wrote: %d objects", n)
	}
	if c, _ := do(t, ts, "bob", "POST", pfad, ""); c != 403 {
		t.Errorf("reader takes over: %d", c)
	}
	code, body = do(t, ts, "alice", "POST", pfad, "")
	if a := mustJSON[VorlageAktualisierung](t, code, 200, body); a.Vorschau == nil || a.Vorschau.Neu != 1 || a.Vorschau.Probelauf {
		t.Fatalf("take over: %s", body)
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
	if c, _ := do(t, ts, "alice", "POST", pfad, ""); c != 409 {
		t.Errorf("second take-over: %d", c)
	}
}
