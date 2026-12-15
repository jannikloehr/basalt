package drawio

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

const grafik = `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>
<mxCell id="lan" value="Büro-LAN" style="swimlane;startSize=30;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell>
<mxCell id="srv" value="&lt;b&gt;srv-db01&lt;/b&gt;&lt;br&gt;Datenbank" style="shape=mxgraph.networks.server;html=1;" vertex="1" parent="lan"><mxGeometry as="geometry"/></mxCell>
<mxCell id="fw" value="Firewall 1" style="shape=mxgraph.cisco.security.firewall;" vertex="1" parent="lan"><mxGeometry as="geometry"/></mxCell>
<mxCell id="inet" value="Internet" style="ellipse;shape=cloud;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell>
<mxCell id="box" value="Kasse, Filiale" style="rounded=1;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell>
<mxCell id="txt" value="Legende" style="text;html=1;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell>
<mxCell id="e1" edge="1" source="srv" target="fw" parent="1"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e2" edge="1" source="fw" target="inet" parent="1"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e3" edge="1" source="box" target="srv" parent="1"><mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e4" edge="1" source="box" parent="1"><mxGeometry relative="1" as="geometry"/></mxCell>
</root></mxGraphModel>`

func pruefe(t *testing.T, rows [][]string, hinweise []string) {
	t.Helper()
	byName := map[string][]string{}
	for _, r := range rows[1:] {
		byName[r[2]] = r
	}
	if len(rows) != 6 || byName["Legende"] != nil {
		t.Fatalf("rows: %q", rows)
	}
	want := map[string][2]string{"Büro-LAN": {"netz", ""}, "srv-db01": {"it_system", "Büro-LAN"}, "Firewall 1": {"geraet", "Büro-LAN\nInternet"},
		"Internet": {"netz", ""}, "Kasse, Filiale": {"it_system", ""}}
	for n, w := range want {
		r := byName[n]
		if r == nil || r[3] != w[0] || r[4] != w[1] {
			t.Errorf("%s: %q", n, r)
		}
	}
	if byName["srv-db01"][5] != "Firewall 1" || byName["Kasse, Filiale"][5] != "srv-db01" {
		t.Errorf("communication: %q / %q", byName["srv-db01"], byName["Kasse, Filiale"])
	}
	h := strings.Join(hinweise, "|")
	if !strings.Contains(h, "1 Form(en) ohne erkennbaren Typ") || !strings.Contains(h, "1 Linie(n)") {
		t.Errorf("notes: %v", hinweise)
	}
}

func TestZeilenFremdeZeichnung(t *testing.T) {
	data := []byte(`<mxfile host="app.diagrams.net"><diagram name="Netz">` + grafik + `</diagram><diagram name="Leer"/></mxfile>`)
	if !IstDrawio("plan.drawio", data) || !IstDrawio("plan.xml", data) || IstDrawio("x.csv", []byte("Name;Typ")) {
		t.Error("detection")
	}
	rows, hinweise, err := Zeilen(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	pruefe(t, rows, hinweise)
}

// draw.io stores pages compressed by default.
func TestZeilenKomprimiert(t *testing.T) {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	_, _ = w.Write([]byte(url.QueryEscape(grafik)))
	_ = w.Close()
	data := []byte(`<mxfile><diagram name="Netz">` + base64.StdEncoding.EncodeToString(b.Bytes()) + `</diagram></mxfile>`)
	rows, hinweise, err := Zeilen(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	pruefe(t, rows, hinweise)
	if _, _, err := Zeilen(data, 2); err == nil {
		t.Error("shape limit")
	}
}
