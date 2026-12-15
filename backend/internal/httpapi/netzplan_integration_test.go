package httpapi

import (
	"bytes"
	"encoding/xml"
	"github.com/xuri/excelize/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestNetzplan(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Netz"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name, attr string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`","anzahl":1,"attribute":`+attr+`}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"netz","name":"x","attribute":{"zone":"mars"}}`); c != 422 {
		t.Errorf("invalid zone: %d", c)
	}
	dmz := mk("netz", "DMZ", `{"zone":"dmz"}`)
	lan := mk("netz", "Server-LAN", `{"zone":"server"}`)
	inet := mk("netz", "Internet", `{"zone":"extern"}`)
	web := mk("it_system", "Webserver <b>", `{}`)
	db := mk("it_system", "Datenbank", `{}`)
	client := mk("it_system", "Clients", `{}`)
	rel := func(q, z, typ, attr string) Beziehung {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`","attribute":`+attr+`}`)
		return mustJSON[Beziehung](t, code, 201, body)
	}
	rel(web, dmz, "angebunden_an", `{}`)
	rel(web, lan, "angebunden_an", `{}`)
	rel(db, lan, "angebunden_an", `{}`)
	k1 := rel(web, db, "kommuniziert_mit", `{"protokoll":"TLS/5432","verschluesselt":true}`)
	k2 := rel(inet, web, "kommuniziert_mit", `{"protokoll":"HTTP","extern":true}`)

	load := func() NetzplanResponse {
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan", "")
		return mustJSON[NetzplanResponse](t, code, 200, body)
	}
	p := load()
	if len(p.Netze) != 3 || len(p.Knoten) != 3 || len(p.Verbindungen) != 3 {
		t.Fatalf("plan: netze=%d knoten=%d verbindungen=%d", len(p.Netze), len(p.Knoten), len(p.Verbindungen))
	}
	if len(p.Positionen) != 6 || p.Gespeichert {
		t.Errorf("auto layout: %d", len(p.Positionen))
	}
	if strings.Join(p.Pruefung["ohneNetz"], "") == "" || !strings.Contains(strings.Join(p.Pruefung["ohneNetz"], ""), "Clients") ||
		len(p.Pruefung["externUnverschluesselt"]) != 1 || len(p.Pruefung["ohneRaum"]) != 3 {
		t.Errorf("pruefung: %+v", p.Pruefung)
	}
	_ = client

	// Edit the external link: encrypted now.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/beziehungen/"+k2.ID.String(), `{"beschreibung":"Kundenportal","attribute":{"protokoll":"HTTPS","extern":true,"verschluesselt":true},"version":1}`); c != 200 {
		t.Fatalf("putBeziehung: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/beziehungen/"+k2.ID.String(), `{"attribute":{},"version":1}`); c != 409 {
		t.Errorf("stale relation version: %d", c)
	}
	if c, _ := do(t, ts, "carol", "PUT", "/api/v1/beziehungen/"+k1.ID.String(), `{"attribute":{},"version":1}`); c != 404 {
		t.Errorf("cross-tenant relation update: %d", c)
	}
	if p = load(); len(p.Pruefung["externUnverschluesselt"]) != 0 {
		t.Errorf("still unencrypted: %+v", p.Pruefung)
	}

	// Save layout, conflict, reload.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/netzplan/layout", `{"positionen":{"`+db+`":{"x":321,"y":45}},"version":0}`); c != 200 {
		t.Fatalf("layout: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/netzplan/layout", `{"positionen":{},"version":0}`); c != 409 {
		t.Errorf("layout conflict: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/netzplan/layout", `{"positionen":{"x":{"x":1,"y":1}},"version":1}`); c != 422 {
		t.Errorf("invalid key: %d", c)
	}
	if p = load(); !p.Gespeichert || p.Positionen[db].X != 321 || p.LayoutVersion != 1 {
		t.Errorf("saved layout: %+v %v", p.Positionen[db], p.Gespeichert)
	}

	// Exports.
	code, drawio := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan.drawio", "")
	type mxCell struct {
		ID     string `xml:"id,attr"`
		Parent string `xml:"parent,attr"`
		Edge   string `xml:"edge,attr"`
	}
	var mx struct {
		Cells   []mxCell `xml:"diagram>mxGraphModel>root>mxCell"`
		Objekte []struct {
			Name string `xml:"basalt_name,attr"`
			Cell mxCell `xml:"mxCell"`
		} `xml:"diagram>mxGraphModel>root>object"`
	}
	if code != 200 || xml.Unmarshal(drawio, &mx) != nil || len(mx.Cells) != 2+3 || len(mx.Objekte) != 6 {
		t.Fatalf("drawio: %d %d cells %d objects %.300s", code, len(mx.Cells), len(mx.Objekte), drawio)
	}
	nested := 0
	for _, o := range mx.Objekte {
		if o.Cell.Parent == "n"+lan || o.Cell.Parent == "n"+dmz {
			nested++
		}
	}
	if nested != 2 || strings.Contains(string(drawio), "<b>") {
		t.Errorf("drawio nesting/escaping: nested=%d", nested)
	}
	for _, f := range []string{"xlsx", "docx", "csv"} {
		if c, b := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/netzplan?format="+f, ""); c != 200 || len(b) < 50 {
			t.Errorf("netzplan report %s: %d", f, c)
		}
	}
	// The draw.io export comes back: into the same Verbund without change,
	// into a new one as the same plan.
	c, res, raw := uploadStruktur(t, ts, "alice", vid, "netzplan.drawio", string(drawio), false)
	if c != 200 || res.Neu != 0 || res.Aktualisiert != 0 || res.Beziehungen != 0 {
		t.Errorf("drawio into same Verbund: %d %s", c, raw)
	}
	// draw.io may write the label differently (line break as space): the
	// object data stay authoritative, nothing is renamed.
	umbenannt := strings.ReplaceAll(string(drawio), "&#xa;", " ")
	c, res, raw = uploadStruktur(t, ts, "alice", vid, "netzplan.drawio", umbenannt, false)
	if c != 200 || res.Neu != 0 || res.Aktualisiert != 0 || res.Beziehungen != 0 {
		t.Errorf("drawio with changed labels: %d %s", c, raw)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Netz aus draw.io"}`)
	vid2 := mustJSON[Verbund](t, code, 201, body).ID.String()
	c, res, raw = uploadStruktur(t, ts, "alice", vid2, "netzplan.drawio", string(drawio), false)
	if c != 200 || res.Neu != 6 {
		t.Fatalf("drawio into new Verbund: %d %s", c, raw)
	}
	// Again into the new Verbund: the objects are found (by Kürzel), the
	// relations of the file resolve through the foreign ids – nothing new.
	c, res, raw = uploadStruktur(t, ts, "alice", vid2, "netzplan.drawio", string(drawio), false)
	if c != 200 || res.Neu != 0 || res.Aktualisiert != 0 || res.Beziehungen != 0 {
		t.Errorf("drawio into new Verbund again: %d %s", c, raw)
	}
	alt, neu := load(), func() NetzplanResponse {
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid2+"/netzplan", "")
		return mustJSON[NetzplanResponse](t, code, 200, body)
	}()
	kommAlt, kommNeu := 0, 0
	for _, v := range alt.Verbindungen {
		if v.Typ == "kommuniziert_mit" {
			kommAlt++
		}
	}
	for _, v := range neu.Verbindungen {
		if v.Typ == "kommuniziert_mit" {
			kommNeu++
		}
	}
	if len(neu.Netze) != len(alt.Netze) || len(neu.Knoten) != len(alt.Knoten) || kommNeu != kommAlt || len(neu.Verbindungen) != len(alt.Verbindungen) {
		t.Errorf("plan from drawio: netze %d/%d knoten %d/%d verbindungen %d/%d", len(neu.Netze), len(alt.Netze), len(neu.Knoten), len(alt.Knoten), len(neu.Verbindungen), len(alt.Verbindungen))
	}

	// A.1 contains the bereinigte Netzplan (BSI 200-2).
	if c, b := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/strukturanalyse?format=xlsx", ""); c != 200 {
		t.Errorf("A.1: %d", c)
	} else if f, err := excelize.OpenReader(bytes.NewReader(b)); err != nil {
		t.Errorf("A.1 xlsx: %v", err)
	} else if !slices.Contains(f.GetSheetList(), "Netzplan-Prüfung") {
		t.Errorf("A.1 without the network plan: %v", f.GetSheetList())
	}
	code, svg := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan.svg", "")
	if code != 200 || !strings.Contains(string(svg), "&lt;b&gt;") || strings.Count(string(svg), "<line") != 3 {
		t.Errorf("svg: %d %s", code, strconv.Itoa(strings.Count(string(svg), "<line")))
	}

	// Section for a business process: only what it depends on (web server
	// via the application), the networks it sits in, connections among them.
	gp := mk("geschaeftsprozess", "Auftragsannahme", `{}`)
	app := mk("anwendung", "Shop", `{}`)
	rel(gp, app, "nutzt", `{}`)
	rel(app, web, "laeuft_auf", `{}`)
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan?prozess="+gp, "")
	a := mustJSON[NetzplanResponse](t, code, 200, body)
	if a.Ausschnitt == nil || a.Ausschnitt.Name == "" || len(a.Knoten) != 1 || a.Knoten[0].ID.String() != web || len(a.Netze) != 2 {
		t.Fatalf("section: %+v", a)
	}
	for _, v := range a.Verbindungen {
		if v.Quelle.String() == db || v.Ziel.String() == db || v.Quelle.String() == inet {
			t.Errorf("connection outside the section: %+v", v)
		}
	}
	code, drawio2 := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan.drawio?prozess="+gp, "")
	if code != 200 || !strings.Contains(string(drawio2), "Webserver") || strings.Contains(string(drawio2), "Datenbank") {
		t.Errorf("drawio section: %d", code)
	}
	for _, x := range []string{"kaputt", "00000000-0000-0000-0000-000000000001"} {
		if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/netzplan?prozess="+x, ""); c != 400 {
			t.Errorf("prozess=%s: %d", x, c)
		}
	}
}
