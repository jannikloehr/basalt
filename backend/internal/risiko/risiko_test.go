package risiko

import "testing"

func TestDefaultMatrix(t *testing.T) {
	m := Default()
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	p := func(i int) *int { return &i }
	if m.Kategorie(p(4), p(4)) != 4 || m.Kategorie(p(1), p(1)) != 1 || m.Kategorie(p(2), p(3)) != 2 || m.Kategorie(nil, p(1)) != 0 {
		t.Error("kategorie")
	}
	var back Matrix
	back.FromFlat(m.Flat())
	if back.Zellen != m.Zellen {
		t.Error("flat roundtrip")
	}
	bad := Default()
	bad.Zellen[3][3] = 1
	if bad.Validate() == nil {
		t.Error("non-monotonic matrix accepted")
	}
	if len(Elementare) != 47 {
		t.Errorf("elementare: %d", len(Elementare))
	}
	ks := []string{"KI-1", "G 0.10", "G 0.2"}
	SortKennungen(ks)
	if ks[0] != "G 0.2" || ks[2] != "KI-1" {
		t.Errorf("sort: %v", ks)
	}
}

func TestElementareEN(t *testing.T) {
	for k := range Elementare {
		if ElementareEN[k] == "" {
			t.Errorf("%s without English title", k)
		}
	}
	if len(ElementareEN) != len(Elementare) {
		t.Errorf("%d English, %d German", len(ElementareEN), len(Elementare))
	}
}
