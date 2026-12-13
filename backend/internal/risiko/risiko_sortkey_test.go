package risiko

import (
	"slices"
	"testing"
)

func TestSortKennungenNatuerlich(t *testing.T) {
	ks := []string{"KI-G 0.10", "G 0.10", "KI-G 0.2", "G 0.2", "KI-G.01"}
	SortKennungen(ks)
	if want := []string{"G 0.2", "G 0.10", "KI-G 0.2", "KI-G 0.10", "KI-G.01"}; !slices.Equal(ks, want) {
		t.Errorf("%v", ks)
	}
}
