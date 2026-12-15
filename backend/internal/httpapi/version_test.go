package httpapi

import "testing"

func TestVersionVergleich(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.10", "1.9", 1}, {"2023", "2022", 1}, {"1", "1.0.1", -1}, {"v10", "v2", 1}, {"1.0", "1.0.0", 0},
		{"1.0", "1", 0}, {"Edition 2023", "Edition 2022", 1}, {"1.1", "1.beta", 1}, {"2.0rc1", "2.0rc2", -1},
		{"1.0", "1.0.1", -1}, {"99999999999999999999", "9", 1}, {"V1.2", "v1.2", 0}, {"", "1", -1}, {"", "", 0},
		{"1-2", "1.2", 0}, {"Änderung 2", "Änderung 10", -1},
		{"2.0rc1", "2.0", -1}, {"2.0-beta", "2.0", -1}, {"1a", "1", 1}, {"2.0.1", "2.0", 1},
	} {
		if got := versionVergleich(c.a, c.b); got != c.want {
			t.Errorf("%q vs %q: %d, want %d", c.a, c.b, got, c.want)
		}
		if got := versionVergleich(c.b, c.a); got != -c.want {
			t.Errorf("%q vs %q (reversed): %d", c.b, c.a, got)
		}
	}
}
