package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func uploadStruktur(t *testing.T, ts *httptest.Server, token, vid, name, inhalt string, probelauf bool) (int, StrukturImportErgebnis, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("datei", name)
	_, _ = fw.Write([]byte(inhalt))
	_ = mw.Close()
	pl := "false"
	if probelauf {
		pl = "true"
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/verbuende/"+vid+"/import/struktur?probelauf="+pl, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out StrukturImportErgebnis
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, string(raw)
}

// CMDB export into an existing Verbund: create, then update on the next
// import without duplicates; relations from the reference columns; nothing
// deleted; a dry run writes nothing.
func TestStrukturImport(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"CMDB"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	// An object that already exists (matched by name and type).
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"raum","name":"Serverraum"}`)
	mustJSON[Zielobjekt](t, code, 201, body)

	csv := "CMDB-ID;Name;Typ;Beschreibung;Anzahl;Netz;Raum;Läuft auf\n" +
		"CI-1;Server-LAN;VLAN;;;;;\n" +
		"CI-2;srv-db01;Server;Datenbankserver;;Server-LAN;Serverraum;\n" +
		"CI-3;Warenwirtschaft;Anwendung;;;;;srv-db01\n" +
		"CI-4;Clients Büro;Client;;40;Server-LAN;;\n" +
		"CI-5;Etwas;Kaffeemaschine;;;;;\n" +
		"CI-6;Drucker;Drucker;;;;Keller;\n"
	c, res, s := uploadStruktur(t, ts, "alice", vid, "cmdb.csv", csv, true)
	if c != 200 || res.Neu != 5 || res.Beziehungen != 4 {
		t.Fatalf("dry run: %d %s", c, s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/zielobjekte", "")
	if n := len(mustJSON[[]Zielobjekt](t, code, 200, body)); n != 1 {
		t.Fatalf("dry run wrote %d objects", n)
	}
	c, res, s = uploadStruktur(t, ts, "alice", vid, "cmdb.csv", csv, false)
	w := strings.Join(res.Warnungen, "|")
	if c != 200 || res.Neu != 5 || res.Beziehungen != 4 || !strings.Contains(w, "Kaffeemaschine") || !strings.Contains(w, "Keller") {
		t.Fatalf("import: %d %s", c, s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/zielobjekte", "")
	objs := mustJSON[[]Zielobjekt](t, code, 200, body)
	var clients *Zielobjekt
	for i := range objs {
		if objs[i].Name == "Clients Büro" {
			clients = &objs[i]
		}
	}
	if len(objs) != 6 || clients == nil || clients.Typ != "it_system" || clients.Anzahl != 40 || !strings.HasPrefix(clients.Kuerzel, "S-") {
		t.Fatalf("objects: %+v", objs)
	}
	// The network plan shows the server in the network.
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/netzplan", "")
	if np := mustJSON[NetzplanResponse](t, code, 200, body); len(np.Netze) != 1 || len(np.Knoten) != 3 {
		t.Errorf("netzplan: %+v", np)
	}

	// Second export of the CMDB: renamed host, one CI gone; no duplicates.
	csv2 := "CMDB-ID;Name;Typ;Beschreibung;Netz\n" +
		"CI-1;Server-LAN;VLAN;;\n" +
		"CI-2;srv-db01.intern;Server;;Server-LAN\n" +
		"CI-3;Warenwirtschaft;Anwendung;;\n"
	c, res, s = uploadStruktur(t, ts, "alice", vid, "cmdb2.csv", csv2, false)
	if c != 200 || res.Neu != 0 || res.Aktualisiert != 1 || res.Unveraendert != 2 || res.Beziehungen != 0 || len(res.NichtInDatei) != 2 {
		t.Fatalf("re-import: %d %s", c, s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/zielobjekte", "")
	for _, o := range mustJSON[[]Zielobjekt](t, code, 200, body) {
		if o.Name == "srv-db01.intern" && o.Beschreibung != "Datenbankserver" {
			t.Errorf("empty cell overwrote the description: %+v", o)
		}
	}
	// Reader: no write access; missing columns: 422.
	if c, _, _ := uploadStruktur(t, ts, "bob", vid, "x.csv", csv2, true); c != 403 {
		t.Errorf("reader import: %d", c)
	}
	if c, _, _ := uploadStruktur(t, ts, "alice", vid, "x.csv", "Hostname;IP\nsrv;1.2.3.4\n", true); c != 422 {
		t.Errorf("without type column: %d", c)
	}
}
