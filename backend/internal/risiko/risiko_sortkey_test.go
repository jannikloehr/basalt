package risiko

import (
	"slices"
	"testing"
)

func TestSortKennungenNatuerlich(t *testing.T) {
	ks := []string{"A-1", "KI-G 0.10", "G 0.10", "KI-G 0.2", "G 0.2", "KI-G.01"}
	SortKennungen(ks)
	if want := []string{"G 0.2", "G 0.10", "KI-G 0.2", "KI-G 0.10", "KI-G.01", "A-1"}; !slices.Equal(ks, want) {
		t.Errorf("%v", ks)
	}
}

func TestArt(t *testing.T) {
	for k, want := range map[string]string{"G 0.14": "elementar", "KI-G 0.3": "ki", "KI-G.03": "ki", "KIKK-1": "eigen", "R-7": "eigen"} {
		if got := Art(k); got != want {
			t.Errorf("Art(%q) = %q, want %q", k, got, want)
		}
	}
}
