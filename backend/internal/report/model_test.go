package report

import "testing"

func TestFarbeNurHex(t *testing.T) {
	for in, want := range map[string]string{"#30A4af": "30A4af", "#;}*{x:": "1F4E5F", "#3044AF</": "1F4E5F", "": "1F4E5F"} {
		if got := (Branding{Primaerfarbe: in}).farbe(); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
