package nis2

import "testing"

func TestPruefen(t *testing.T) {
	for _, c := range []struct {
		a    Angaben
		want string
	}{
		{Angaben{Sektor: "energie", Beschaeftigte: 300}, "besonders_wichtig"},
		{Angaben{Sektor: "energie", Beschaeftigte: 80}, "wichtig"},
		{Angaben{Sektor: "energie", Beschaeftigte: 20, UmsatzMio: 60, BilanzMio: 50}, "besonders_wichtig"},
		{Angaben{Sektor: "energie", Beschaeftigte: 20, UmsatzMio: 5}, "nicht_betroffen"},
		{Angaben{Sektor: "chemie", Beschaeftigte: 900}, "wichtig"},
		{Angaben{Sektor: "chemie", Beschaeftigte: 10}, "nicht_betroffen"},
		{Angaben{Sektor: "keiner", Beschaeftigte: 5000}, "nicht_betroffen"},
		{Angaben{Sektor: "digitale_infrastruktur", Beschaeftigte: 3, Sonderfaelle: []Sonderfall{TLDDNS}}, "besonders_wichtig"},
		{Angaben{Sektor: "digitale_infrastruktur", Beschaeftigte: 3, Sonderfaelle: []Sonderfall{OeffentlicheTK}}, "wichtig"},
		{Angaben{Sektor: "gesundheit", Beschaeftigte: 10, Sonderfaelle: []Sonderfall{KRITIS}}, "besonders_wichtig"},
		{Angaben{Sektor: "keiner", Beschaeftigte: 10, Sonderfaelle: []Sonderfall{EinzigerAnbieter}}, "wichtig"},
	} {
		if got := Pruefen(c.a); got.Kategorie != c.want {
			t.Errorf("%+v: %s, want %s (%v)", c.a, got.Kategorie, c.want, got.Gruende)
		}
	}
}
