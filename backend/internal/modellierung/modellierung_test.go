package modellierung

import (
	"slices"
	"testing"
)

func ids(z []Zuordnung) []string {
	var out []string
	for _, x := range z {
		out = append(out, x.AnforderungID)
	}
	slices.Sort(out)
	return out
}

var katalog = []Anforderung{
	{ID: "ISMS", Modalverb: "MUSS", Niveau: "normal-SdT"},                                        // organisational
	{ID: "SYS-H", Kategorien: []string{"IT-Systeme"}, Modalverb: "SOLLTE", Niveau: "normal-SdT"}, // all servers
	{ID: "SYS-E", Kategorien: []string{"IT-Systeme"}, Modalverb: "SOLLTE", Niveau: "erhöht",
		Relevanz: map[string]int{"vertraulichkeit": 2}}, // only confidential systems
	{ID: "WEB", Kategorien: []string{"Webserver"}, Modalverb: "MUSS", Niveau: "normal-SdT"},
	{ID: "APP", Kategorien: []string{"Anwendungen"}, Modalverb: "KANN", Niveau: "normal-SdT"},
	{ID: "WLAN", Kategorien: []string{"WLANs"}, Modalverb: "MUSS", Niveau: "normal-SdT"}, // nobody has WLAN
	{ID: "ORG-E", Modalverb: "SOLLTE", Niveau: "erhöht", Relevanz: map[string]int{"verfuegbarkeit": 1}},
}

func TestBerechne(t *testing.T) {
	objekte := []Objekt{
		{ID: "srv1", Typ: "it_system", Kategorien: []string{"Webserver"}, Schutz: map[string]int{"vertraulichkeit": 4}},
		{ID: "srv2", Typ: "it_system", Schutz: map[string]int{"vertraulichkeit": 2, "verfuegbarkeit": 3}},
		{ID: "app", Typ: "anwendung"},
		{ID: "gp", Typ: "geschaeftsprozess"},
	}
	res := Berechne(katalog, objekte, nil, "standard")

	want := map[string][]string{
		VerbundZiel: {"ISMS", "ORG-E", "WLAN"}, // ORG-E: Verbund has availability hoch (srv2)
		"srv1":      {"SYS-E", "SYS-H", "WEB"},
		"srv2":      {"SYS-H"}, // confidentiality only normal → no SYS-E
		"app":       {"APP"},
		"gp":        nil,
	}
	for ziel, w := range want {
		if got := ids(res.Ziele[ziel]); !slices.Equal(got, w) {
			t.Errorf("%q: got %v, want %v", ziel, got, w)
		}
	}
	if !slices.Equal(res.OhneObjekt, []string{"WLANs"}) {
		t.Errorf("categories without object: %v", res.OhneObjekt)
	}
	for _, z := range res.Ziele[VerbundZiel] {
		if z.AnforderungID == "WLAN" && (z.Grund != GrundFallback || z.Kategorie != "WLANs") {
			t.Errorf("fallback reason: %+v", z)
		}
	}
}

func TestBasisAbsicherungNurMuss(t *testing.T) {
	res := Berechne(katalog, []Objekt{{ID: "srv", Typ: "it_system", Kategorien: []string{"Webserver"}}}, nil, "basis")
	if got := ids(res.Ziele["srv"]); !slices.Equal(got, []string{"WEB"}) {
		t.Errorf("basis srv: %v", got)
	}
	if got := ids(res.Ziele[VerbundZiel]); !slices.Equal(got, []string{"ISMS", "WLAN"}) {
		t.Errorf("basis verbund: %v", got)
	}
}

func TestAusnahmen(t *testing.T) {
	objekte := []Objekt{{ID: "srv", Typ: "it_system"}, {ID: "app", Typ: "anwendung"}}
	aus := []Ausnahme{
		{ZielID: "srv", AnforderungID: "SYS-H", Ausgeschlossen: true}, // not applicable
		{ZielID: "app", AnforderungID: "WEB"},                         // added manually
		{ZielID: "app", AnforderungID: "WEB"},                         // duplicates ignored
	}
	res := Berechne(katalog, objekte, aus, "standard")
	if got := ids(res.Ziele["srv"]); len(got) != 0 {
		t.Errorf("excluded requirement still assigned: %v", got)
	}
	if got := ids(res.Ziele["app"]); !slices.Equal(got, []string{"APP", "WEB"}) {
		t.Errorf("manual addition: %v", got)
	}
	if !slices.Equal(res.Ausgeschlossen["srv"], []string{"SYS-H"}) {
		t.Errorf("ausgeschlossen: %v", res.Ausgeschlossen)
	}
}

func TestKategorienDefaultsAndExtras(t *testing.T) {
	got := Kategorien(Objekt{Typ: "raum", Kategorien: []string{"Serverräume", "Räume"}})
	if !slices.Equal(got, []string{"Räume", "Serverräume"}) {
		t.Errorf("kategorien: %v", got)
	}
}

func TestOhneFallbackKompendium(t *testing.T) {
	anf := []Anforderung{
		{ID: "APP.1.1.A2", Kategorien: []string{"APP.1.1 Office-Produkte"}, Modalverb: "MUSS", Niveau: "basis", OhneFallback: true},
		{ID: "APP.1.2.A1", Kategorien: []string{"APP.1.2 Webbrowser"}, Modalverb: "MUSS", Niveau: "basis", OhneFallback: true},
		{ID: "ISMS.1.A1", Modalverb: "MUSS", Niveau: "basis"},
	}
	objs := []Objekt{{ID: "office", Typ: "anwendung", Kategorien: []string{"APP.1.1 Office-Produkte"}}}
	res := Berechne(anf, objs, nil, "standard")
	if got := ids(res.Ziele["office"]); !slices.Equal(got, []string{"APP.1.1.A2"}) {
		t.Errorf("office: %v", got)
	}
	if got := ids(res.Ziele[VerbundZiel]); !slices.Equal(got, []string{"ISMS.1.A1"}) {
		t.Errorf("verbund must not get unmodelled Bausteine: %v", got)
	}
	if !slices.Equal(res.NichtModelliert, []string{"APP.1.2 Webbrowser"}) || len(res.OhneObjekt) != 0 {
		t.Errorf("nicht modelliert: %v, ohne Objekt: %v", res.NichtModelliert, res.OhneObjekt)
	}
}
