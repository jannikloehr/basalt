package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
	"github.com/jannikloehr/grisma/backend/internal/importer/vna"
)

// Round trip of a real verinice archive (GRC_VNA_SAMPLE, not part of the
// repository): requirements of nested user-defined catalogs stay on the
// objects they were modelled on in verinice, and the export writes them back
// there instead of collecting them at the Verbund.
func TestVnaEchteDatei(t *testing.T) {
	pfad := os.Getenv("GRC_VNA_SAMPLE")
	if pfad == "" {
		t.Skip("GRC_VNA_SAMPLE not set")
	}
	data, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	zo, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	orig, err := vna.Read(zo, vna.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	c, res, s := upload(t, ts, "alice", data, false)
	if c != 200 || len(res.Verbuende) != 1 || res.Verbuende[0].ID == nil {
		t.Fatalf("import: %d %.500s", c, s)
	}
	vid := res.Verbuende[0].ID.String()
	t.Logf("import: %+v", res.Verbuende[0])

	code, body := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/zielobjekte", "")
	objekte := mustJSON[[]Zielobjekt](t, code, 200, body)
	kuerzel := map[string]string{}
	for _, o := range objekte {
		kuerzel[o.ID.String()] = o.Kuerzel
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	// Requirement → targets it is modelled on.
	ziele := map[string][]string{}
	for _, z := range m.Ziele {
		k := "Verbund"
		if z.ZielobjektID != nil {
			k = kuerzel[z.ZielobjektID.String()]
		}
		for _, e := range z.Eintraege {
			a := m.Anforderungen[e.AnforderungID]
			ziele[a.Kennung] = append(ziele[a.Kennung], k)
		}
	}
	pruefe := func(kennung string, want ...string) {
		t.Helper()
		got := slices.Clone(ziele[kennung])
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s modelled on %v, want %v", kennung, got, want)
		}
	}
	pruefe("A5.bd.2.1.1", "A001", "GP001")
	if len(ziele) == 0 || ziele["SONSTIGE"] != nil {
		t.Errorf("modelling: %d requirements", len(ziele))
	}

	// Export: no placeholder Baustein, A5 below the objects.
	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export?format=vna", "")
	if code != 200 {
		t.Fatalf("export: %d", code)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	a, err := vna.Read(zr, vna.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	pv := vna.BuildPlan(a).Verbuende[0]
	var verbund, verbundOrig []string
	for _, b := range pv.Bausteine {
		verbund = append(verbund, b.Kennung)
	}
	for _, b := range vna.BuildPlan(orig).Verbuende[0].Bausteine {
		verbundOrig = append(verbundOrig, b.Kennung)
	}
	slices.Sort(verbund)
	slices.Sort(verbundOrig)
	if !slices.Equal(verbund, verbundOrig) {
		t.Errorf("Verbund: %v, in verinice %v", verbund, verbundOrig)
	}
	// Every object keeps exactly the Bausteine it had in verinice.
	want := map[string][]string{}
	for _, o := range vna.BuildPlan(orig).Verbuende[0].Objekte {
		for _, b := range o.Bausteine {
			want[o.Kuerzel] = append(want[o.Kuerzel], b.Kennung)
		}
	}
	for _, o := range pv.Objekte {
		var bs []string
		for _, b := range o.Bausteine {
			bs = append(bs, b.Kennung)
		}
		w := want[o.Kuerzel]
		slices.Sort(w)
		slices.Sort(bs)
		if !slices.Equal(bs, w) {
			t.Errorf("%s: %v, in verinice %v", o.Kuerzel, bs, w)
		}
	}
}
