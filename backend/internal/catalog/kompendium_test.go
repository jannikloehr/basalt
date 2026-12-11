package catalog

import (
	"os"
	"strings"
	"testing"
)

const sampleKompendium = `<?xml version="1.0" encoding="UTF-8"?>
<book xmlns="http://docbook.org/ns/docbook" version="5.0">
 <info><title>IT-Grundschutz-Kompendium</title><subtitle>Edition 2023</subtitle></info>
 <chapter><title>Elementare Gefährdungen</title>
  <section><title>G 0.1 Feuer</title><para>Feuer kann <emphasis>erhebliche</emphasis> Schäden verursachen.</para></section>
 </chapter>
 <chapter><title>ISMS Sicherheitsmanagement</title>
  <section><title>ISMS.1 Sicherheitsmanagement</title>
   <section><title>Anforderungen</title>
    <section><title>Basis-Anforderungen</title>
     <section><title>ISMS.1.A1 Übernahme der Gesamtverantwortung (B) [Institutionsleitung]</title>
      <para>Die Institutionsleitung <emphasis>MUSS</emphasis> die Verantwortung übernehmen.</para></section>
    </section></section></section>
 </chapter>
 <chapter><title>APP Anwendungen</title>
  <section><title>APP.1.1 Office-Produkte</title>
   <section><title>Anforderungen</title>
    <section><title>Basis-Anforderungen</title>
     <section><title>APP.1.1.A1 ENTFALLEN (B)</title><para>Diese Anforderung ist entfallen.</para></section>
     <section><title>APP.1.1.A2 Einschränken von Aktiven Inhalten (B)</title>
      <para>Aktive Inhalte <emphasis>MÜSSEN</emphasis> deaktiviert werden:</para>
      <itemizedlist><listitem><para>Makros</para></listitem><listitem><para>OLE</para></listitem></itemizedlist></section>
    </section>
    <section><title>Anforderungen bei erhöhtem Schutzbedarf</title>
     <section><title>APP.1.1.A15 Einsatz von Verschlüsselung (H)</title><para>Daten SOLLTEN verschlüsselt werden.</para></section>
    </section>
   </section></section>
 </chapter>
</book>`

func TestParseKompendium(t *testing.T) {
	k, g, err := ParseKompendium(strings.NewReader(sampleKompendium))
	if err != nil {
		t.Fatal(err)
	}
	if k.Version != "2023" || k.Title != "IT-Grundschutz-Kompendium Edition 2023" || k.Requirements != 3 {
		t.Fatalf("catalog: %+v", k)
	}
	isms := k.Groups[0].Groups[0].Controls[0]
	if isms.Text != "Die Institutionsleitung MUSS die Verantwortung übernehmen." {
		t.Errorf("inline order lost: %q", isms.Text)
	}
	if isms.Modalverb != "MUSS" || isms.Sicherheitsniveau != "basis" || isms.Props["zustaendig"] != "Institutionsleitung" || len(isms.ZielobjektKategorien) != 0 {
		t.Errorf("ISMS requirement: %+v", isms)
	}
	app := k.Groups[1].Groups[0]
	if app.Kennung != "APP.1.1" || len(app.Controls) != 2 {
		t.Fatalf("APP.1.1 (ENTFALLEN must be skipped): %+v", app)
	}
	a2 := app.Controls[0]
	if !strings.Contains(a2.Text, "• Makros") || !strings.Contains(a2.Text, "MÜSSEN deaktiviert") {
		t.Errorf("prose: %q", a2.Text)
	}
	if len(a2.ZielobjektKategorien) != 1 || a2.ZielobjektKategorien[0] != "APP.1.1 Office-Produkte" {
		t.Errorf("baustein category: %v", a2.ZielobjektKategorien)
	}
	if h := app.Controls[1]; h.Sicherheitsniveau != "erhöht" || h.Modalverb != "SOLLTE" {
		t.Errorf("H requirement: %+v", h)
	}
	if g.Requirements != 1 || g.Groups[0].Controls[0].Text != "Feuer kann erhebliche Schäden verursachen." {
		t.Errorf("threats: %+v", g.Groups[0].Controls[0])
	}
}

// Runs against the real BSI file if present (not part of the repository).
func TestParseKompendiumRealFile(t *testing.T) {
	path := os.Getenv("GRC_KOMPENDIUM_XML")
	if path == "" {
		t.Skip("GRC_KOMPENDIUM_XML not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	k, g, err := ParseKompendium(f)
	if err != nil {
		t.Fatal(err)
	}
	bausteine := 0
	for _, s := range k.Groups {
		bausteine += len(s.Groups)
	}
	t.Logf("%s: %d Schichten, %d Bausteine, %d Anforderungen, %d Gefährdungen", k.Title, len(k.Groups), bausteine, k.Requirements, g.Requirements)
	if len(k.Groups) != 10 || bausteine < 100 || k.Requirements < 1500 || g.Requirements != 47 {
		t.Errorf("unexpected counts")
	}
}
