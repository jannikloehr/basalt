package httpapi

import (
	"archive/zip"
	"bytes"
	"testing"
)

// A Visio plan (.vsdx) comes in like a draw.io plan.
func TestStrukturImportVisio(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Netz aus Visio"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for n, inhalt := range map[string]string{
		"visio/document.xml":               `<VisioDocument/>`,
		"visio/pages/pages.xml":            `<Pages xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><Page ID="1" NameU="Netz"><Rel r:id="rId1"/></Page></Pages>`,
		"visio/pages/_rels/pages.xml.rels": `<Relationships><Relationship Id="rId1" Target="page1.xml"/></Relationships>`,
		"visio/masters/masters.xml":        `<Masters><Master ID="1" NameU="Server"/><Master ID="2" NameU="Dynamic connector"/></Masters>`,
		"visio/pages/page1.xml": `<PageContents><Shapes>` +
			`<Shape ID="1"><Cell N="PinX" V="5"/><Cell N="PinY" V="5"/><Cell N="Width" V="8"/><Cell N="Height" V="8"/>` +
			`<Section N="User"><Row N="msvStructureType"><Cell N="Value" V="&quot;Container&quot;"/></Row></Section><Text>Server-LAN</Text></Shape>` +
			`<Shape ID="2" Master="1"><Cell N="PinX" V="3"/><Cell N="PinY" V="3"/><Cell N="Width" V="1"/><Cell N="Height" V="1"/><Text>Web</Text></Shape>` +
			`<Shape ID="3" Master="1"><Cell N="PinX" V="6"/><Cell N="PinY" V="3"/><Cell N="Width" V="1"/><Cell N="Height" V="1"/><Text>DB</Text></Shape>` +
			`<Shape ID="4" Master="2"/></Shapes>` +
			`<Connects><Connect FromSheet="4" FromCell="BeginX" ToSheet="2"/><Connect FromSheet="4" FromCell="EndX" ToSheet="3"/></Connects></PageContents>`,
	} {
		f, _ := w.Create(n)
		_, _ = f.Write([]byte(inhalt))
	}
	_ = w.Close()
	c, res, raw := uploadStruktur(t, ts, "alice", vid, "netz.vsdx", b.String(), false)
	if c != 200 || res.Neu != 3 || res.Beziehungen != 3 { // 2× angebunden_an, 1× kommuniziert_mit
		t.Fatalf("visio: %d %s", c, raw)
	}
	if c, _, raw := uploadStruktur(t, ts, "alice", vid, "alt.vsd", "binär", false); c != 422 {
		t.Errorf(".vsd: %d %s", c, raw)
	}
}
