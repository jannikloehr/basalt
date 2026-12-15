package drawio

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"testing"
)

func vsdx(t *testing.T, teile map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for n, inhalt := range teile {
		f, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(inhalt))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func vForm(id, master, text string, x, y, w, h float64, extra string) string {
	n := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return `<Shape ID="` + id + `" Type="Shape" Master="` + master + `"><Cell N="PinX" V="` + n(x) + `"/><Cell N="PinY" V="` + n(y) + `"/>` +
		`<Cell N="Width" V="` + n(w) + `"/><Cell N="Height" V="` + n(h) + `"/>` + extra + `<Text>` + text + `</Text></Shape>`
}

const vContainer = `<Section N="User"><Row N="msvStructureType"><Cell N="Value" V="&quot;Container&quot;"/></Row></Section>`

func visioPlan(t *testing.T) []byte {
	seite := `<PageContents xmlns="http://schemas.microsoft.com/office/visio/2012/main"><Shapes>` +
		vForm("1", "", "Büro-LAN", 5, 5, 8, 8, vContainer) +
		vForm("2", "10", "<cp IX=\"0\"/>srv-db01\nDatenbank", 3, 4, 1, 1, "") +
		vForm("3", "11", "Firewall 1", 7, 4, 1, 1, "") +
		vForm("4", "12", "Internet", 20, 4, 2, 2, "") +
		vForm("5", "", "Kasse &amp; Filiale", 20, 20, 1, 1, "") +
		// A plain group inside the LAN holding a PC.
		`<Shape ID="6" Type="Group"><Cell N="PinX" V="5"/><Cell N="PinY" V="7"/><Cell N="Width" V="2"/><Cell N="Height" V="2"/><Shapes>` +
		vForm("7", "13", "PC Empfang", 1, 1, 1, 1, "") + `</Shapes></Shape>` +
		vForm("8", "14", "", 0, 0, 0, 0, "") +
		vForm("9", "14", "", 0, 0, 0, 0, "") +
		vForm("15", "14", "", 0, 0, 0, 0, "") +
		`</Shapes><Connects>` +
		`<Connect FromSheet="8" FromCell="BeginX" ToSheet="2"/><Connect FromSheet="8" FromCell="EndX" ToSheet="3"/>` +
		`<Connect FromSheet="9" FromCell="BeginX" ToSheet="3"/><Connect FromSheet="9" FromCell="EndX" ToSheet="4"/>` +
		`<Connect FromSheet="15" FromCell="BeginX" ToSheet="5"/>` +
		`</Connects></PageContents>`
	return vsdx(t, map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"visio/document.xml":  `<VisioDocument/>`,
		"visio/pages/pages.xml": `<Pages xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<Page ID="0" NameU="Hintergrund" Background="1"><Rel r:id="rId3"/></Page>` +
			`<Page ID="1" NameU="Netz"><Rel r:id="rId1"/></Page><Page ID="2" NameU="Standorte"><Rel r:id="rId2"/></Page></Pages>`,
		"visio/pages/_rels/pages.xml.rels": `<Relationships><Relationship Id="rId1" Target="page1.xml"/><Relationship Id="rId2" Target="page2.xml"/><Relationship Id="rId3" Target="page3.xml"/></Relationships>`,
		"visio/pages/page1.xml":            seite,
		"visio/pages/page2.xml":            `<PageContents/>`,
		"visio/masters/masters.xml": `<Masters><Master ID="10" NameU="Server" Name="Server"/><Master ID="11" NameU="Firewall" Name="Firewall"/>` +
			`<Master ID="12" NameU="Cloud" Name="Wolke"/><Master ID="13" NameU="PC" Name="PC"/><Master ID="14" NameU="Dynamic connector" Name="Dynamischer Verbinder"/></Masters>`,
	})
}

func TestZeilenVisio(t *testing.T) {
	data := visioPlan(t)
	if !IstVisio("plan.vsdx", nil) || !IstVisio("plan.bin", data) || IstVisio("x.xlsx", vsdx(t, map[string]string{"xl/workbook.xml": "<w/>"})) {
		t.Error("detection")
	}
	rows, hinweise, err := ZeilenVisio(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]string{}
	for _, r := range rows[1:] {
		byName[r[2]] = r
	}
	want := map[string][2]string{"Büro-LAN": {"netz", ""}, "srv-db01": {"it_system", "Büro-LAN"}, "Firewall 1": {"geraet", "Büro-LAN\nInternet"},
		"Internet": {"netz", ""}, "Kasse & Filiale": {"it_system", ""}, "PC Empfang": {"it_system", "Büro-LAN"}}
	if len(rows) != 1+len(want) {
		t.Fatalf("rows: %q", rows)
	}
	for n, w := range want {
		if r := byName[n]; r == nil || r[3] != w[0] || r[4] != w[1] {
			t.Errorf("%s: %q", n, byName[n])
		}
	}
	if byName["srv-db01"][5] != "Firewall 1" {
		t.Errorf("communication: %q", byName["srv-db01"])
	}
	h := strings.Join(hinweise, "|")
	if !strings.Contains(h, "Standorte") || strings.Contains(h, "Hintergrund") || !strings.Contains(h, "1 Linie(n)") || !strings.Contains(h, "1 Form(en) ohne erkennbaren Typ") {
		t.Errorf("notes: %v", hinweise)
	}
	if _, _, err := ZeilenVisio(data, 3); err == nil {
		t.Error("shape limit")
	}
	if _, _, err := ZeilenVisio([]byte("PK\x03\x04kaputt"), 100); err == nil {
		t.Error("broken file")
	}
}

func FuzzZeilenVisio(f *testing.F) {
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = ZeilenVisio(data, 100)
	})
}
