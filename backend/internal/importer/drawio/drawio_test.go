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

// Shapes grouped inside a network belong to it; Grisma's own export keeps
// name and Kürzel as data, also when they do not look like a Kürzel.
func TestZeilenGruppeUndEigeneDaten(t *testing.T) {
	data := []byte(`<mxfile><diagram name="Netz"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>
<mxCell id="lan" value="LAN" style="swimlane;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell>
<mxCell id="grp" value="" style="group;" vertex="1" connectable="0" parent="lan"><mxGeometry as="geometry"/></mxCell>
<mxCell id="s1" value="srv-a" style="shape=mxgraph.networks.server;" vertex="1" parent="grp"><mxGeometry as="geometry"/></mxCell>
<object id="n11111111-2222-3333-4444-555555555555" label="FREI-1 Kasse Filiale" grisma_kuerzel="FREI-1" grisma_name="Kasse Filiale" grisma_typ="anwendung"><mxCell style="rounded=1;grisma=anwendung;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell></object>
<object id="n11111111-2222-3333-4444-666666666666" label="SRV-1 Exchange&#xa;IT-System" grisma_kuerzel="SRV-1" grisma_name="Mailserver" grisma_typ="it_system"><mxCell style="rounded=1;grisma=it_system;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell></object>
<object id="kopie7" label="SRV-2 Backup" grisma_kuerzel="SRV-1" grisma_name="Mailserver" grisma_typ="it_system"><mxCell style="rounded=1;grisma=it_system;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell></object>
</root></mxGraphModel></diagram></mxfile>`)
	rows, _, err := Zeilen(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]string{}
	for _, r := range rows[1:] {
		byName[r[2]] = r
	}
	if r := byName["srv-a"]; r == nil || r[4] != "LAN" {
		t.Errorf("grouped shape: %q", rows)
	}
	if r := byName["Kasse Filiale"]; r == nil || r[1] != "FREI-1" || r[3] != "anwendung" {
		t.Errorf("own data: %q", rows)
	}
	// Renamed in draw.io: the label wins, the Kürzel stays.
	if r := byName["Exchange"]; r == nil || r[1] != "SRV-1" || byName["Mailserver"] != nil {
		t.Errorf("renamed: %q", rows)
	}
	// A copy of an exported shape is a new object, not the original.
	if r := byName["SRV-2 Backup"]; r == nil || r[0] != "" || r[1] != "" {
		t.Errorf("copy: %q", rows)
	}
}

// Exports written before the rename to Grisma carry basalt_* attributes
// and "basalt=<typ>" in the style; they must still import as own data.
func TestZeilenAlterExport(t *testing.T) {
	in := `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>
<object id="n11111111-2222-3333-4444-555555555555" label="FREI-1 Kasse Filiale" basalt_kuerzel="FREI-1" basalt_name="Kasse Filiale" basalt_typ="anwendung"><mxCell style="rounded=1;basalt=anwendung;" vertex="1" parent="1"><mxGeometry as="geometry"/></mxCell></object>
</root></mxGraphModel>`
	rows, _, err := Zeilen([]byte(in), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows: %v", rows)
	}
	r := rows[1]
	if r[0] != "11111111-2222-3333-4444-555555555555" || r[1] != "FREI-1" || r[2] != "Kasse Filiale" || r[3] != "anwendung" {
		t.Errorf("row: %q", r)
	}
}
