package vna

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/google/uuid"
)

func ip(n int) *int { return &n }

// Every Basalt value survives encode → parse.
func TestEncodeParse(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4} {
		if l, err := ParseProtectionLevel(EncodeProtectionLevel(ip(w))); err != nil || int(l) != w {
			t.Errorf("level %d: %v %v", w, l, err)
		}
	}
	if l, _ := ParseProtectionLevel(EncodeProtectionLevel(nil)); l != ProtectionUnedited {
		t.Errorf("nil level: %v", l)
	}
	want := map[string]DerivationMethod{"maximum": DerivedMaximum, "manuell": ManualNoEffect, "verteilung": ManualDistribution, "kumulation": ManualAccumulation}
	for m, d := range want {
		vm, mm := EncodeDerivation(m)
		if got, err := ParseDerivation("bp_itsystem", vm, mm); err != nil || got != d {
			t.Errorf("%s: %v %v", m, got, err)
		}
	}
	for _, s := range []string{"ja", "teilweise", "nein", "entbehrlich", "offen"} {
		st, err := ParseImplementationStatus(EncodeImplementationStatus(s))
		if err != nil || statusMapping[st] != s {
			t.Errorf("status %s: %v %v", s, st, err)
		}
	}
	for _, v := range []string{"basis", "standard", "kern"} {
		if got := vorgehensweiseAus(EncodeVorgehensweise(v)); got != v {
			t.Errorf("vorgehensweise %s: %q", v, got)
		}
	}
}

// A Verbund exported as VNA is read back by the VNA import with objects,
// protection requirements, relations, modelling and implementation.
func TestExportRundreise(t *testing.T) {
	gp, app, srv, netz, raum, info := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	termin := "2027-03-31"
	v := ExportVerbund{ID: uuid.New(), Name: "Werk", Beschreibung: "Produktion", Vorgehensweise: "kern",
		Objekte: []ExportObjekt{
			{ID: gp, Typ: "geschaeftsprozess", Kuerzel: "GP-001", Name: "Auftragsannahme",
				Schutz: map[string]ExportSchutz{"vertraulichkeit": {Methode: "manuell", Wert: ip(3), Begruendung: "Kundendaten"}}},
			{ID: app, Typ: "anwendung", Kuerzel: "A-001", Name: "Shop", Anzahl: 1,
				Bausteine: []ExportBaustein{{Kennung: "APP.3.1", Titel: "Webanwendungen", Anforderungen: []ExportAnforderung{
					{Kennung: "APP.3.1.A1", Titel: "Authentisierung", Text: "Text", Niveau: "basis", Status: "teilweise", Beschreibung: "MFA fehlt", Termin: &termin},
					{Kennung: "APP.3.1.A4", Titel: "Dateien", Niveau: "standard", Status: "offen"},
				}}}},
			{ID: srv, Typ: "it_system", Kuerzel: "S-001", Name: "Server", Anzahl: 4,
				Schutz: map[string]ExportSchutz{"verfuegbarkeit": {Methode: "verteilung", Wert: ip(2), Begruendung: "redundant"}}},
			{ID: netz, Typ: "netz", Kuerzel: "N-001", Name: "LAN"},
			{ID: raum, Typ: "raum", Kuerzel: "R-001", Name: "RZ"},
			{ID: info, Typ: "information", Kuerzel: "INF-001", Name: "Kundendaten"},
		},
		Bausteine: []ExportBaustein{{Kennung: "ISMS.1", Titel: "Sicherheitsmanagement", Anforderungen: []ExportAnforderung{
			{Kennung: "ISMS.1.A1", Titel: "Übernahme", Niveau: "basis", Status: "ja"}}}},
		Beziehungen: []ExportBeziehung{
			{Quelle: gp, Ziel: app, Typ: "nutzt"}, {Quelle: app, Ziel: srv, Typ: "laeuft_auf"}, {Quelle: srv, Ziel: netz, Typ: "angebunden_an"},
			{Quelle: srv, Ziel: raum, Typ: "befindet_sich_in"}, {Quelle: srv, Ziel: netz, Typ: "kommuniziert_mit"}, {Quelle: app, Ziel: info, Typ: "verarbeitet"},
		},
	}
	var b bytes.Buffer
	hinweise, err := WriteVNA(&b, v, "basalt:test")
	if err != nil {
		t.Fatal(err)
	}
	if len(hinweise) != 2 {
		t.Errorf("notes: %v", hinweise)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(zr, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	p := BuildPlan(a)
	if len(p.Verbuende) != 1 {
		t.Fatalf("plan: %+v", p)
	}
	pv := p.Verbuende[0]
	if pv.Name != "Werk" || pv.Vorgehensweise != "kern" || len(pv.Objekte) != 5 || len(pv.Bausteine) != 1 || len(pv.Umsetzung) != 1 || pv.Umsetzung[0].Status != "ja" {
		t.Fatalf("verbund: %+v", pv)
	}
	obj := map[string]PlanObjekt{}
	for _, o := range pv.Objekte {
		obj[o.ExtID] = o
	}
	if o := obj[gp.String()]; o.Typ != "geschaeftsprozess" || o.Schutzbedarf["vertraulichkeit"].Methode != "manuell" || *o.Schutzbedarf["vertraulichkeit"].Wert != 3 ||
		o.Schutzbedarf["vertraulichkeit"].Begruendung != "Kundendaten" {
		t.Errorf("process: %+v", o)
	}
	if o := obj[srv.String()]; o.Anzahl != 4 || o.Schutzbedarf["verfuegbarkeit"].Methode != "verteilung" || *o.Schutzbedarf["verfuegbarkeit"].Wert != 2 ||
		o.Schutzbedarf["vertraulichkeit"].Methode != "maximum" {
		t.Errorf("server: %+v", o)
	}
	o := obj[app.String()]
	if len(o.Bausteine) != 1 || o.Bausteine[0].Kennung != "APP.3.1" || len(o.Umsetzung) != 2 {
		t.Fatalf("app modelling: %+v", o)
	}
	for _, u := range o.Umsetzung {
		if u.Kennung == "APP.3.1.A1" && (u.Status != "teilweise" || u.Beschreibung != "MFA fehlt" || u.Termin == nil || *u.Termin != termin || u.Kategorie != "B" || u.Baustein != "APP.3.1") {
			t.Errorf("requirement: %+v", u)
		}
	}
	typen := map[string]bool{}
	for _, r := range pv.Beziehungen {
		typen[r.Typ] = true
	}
	if len(pv.Beziehungen) != 4 || !typen["nutzt"] || !typen["laeuft_auf"] || !typen["angebunden_an"] || !typen["befindet_sich_in"] {
		t.Errorf("relations: %+v", pv.Beziehungen)
	}
}
