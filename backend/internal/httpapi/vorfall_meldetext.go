package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Draft text of a report, structured by the content § 32 BSIG (and Art. 33
// GDPR) asks for, to be checked and copied into the reporting portal of
// the BSI (or the data protection authority). Placeholders in brackets
// mark what Basalt does not know.

func janein(b bool) string {
	if b {
		return "ja"
	}
	return "nein"
}

func zeitText(t *time.Time) string {
	if t == nil {
		return "[ergänzen]"
	}
	return t.In(berlin).Format("02.01.2006, 15:04 Uhr")
}

func oderLuecke(s string) string {
	if strings.TrimSpace(s) == "" {
		return "[ergänzen]"
	}
	return strings.TrimSpace(s)
}

func meldetext(v VorfallDTO, art, organisation string) string {
	var b strings.Builder
	abs := func(titel, inhalt string) { fmt.Fprintf(&b, "%s:\n%s\n\n", titel, inhalt) }
	fmt.Fprintf(&b, "%s\n%s\n\n", meldungArten[art], strings.Repeat("=", utf8Len(meldungArten[art])))
	abs("Einrichtung", oderLuecke(organisation))
	abs("Sicherheitsvorfall", v.Titel)
	entdeckt := v.EntdecktAm
	abs("Entdeckt am", zeitText(&entdeckt))
	if art != "dsgvo" {
		abs("Kenntnis vom erheblichen Sicherheitsvorfall am", zeitText(v.KenntnisAm))
	}
	bezug := []string{}
	for _, x := range v.Bezuege {
		bezug = append(bezug, strings.TrimSpace(x.Verbund+" "+x.Zielobjekt))
	}
	betroffen := "[ergänzen]"
	if len(bezug) > 0 {
		betroffen = strings.Join(bezug, "; ")
	}
	grundwerte := []string{}
	for _, g := range v.Grundwerte {
		grundwerte = append(grundwerte, grundwertName[g])
	}
	switch art {
	case "fruehe_erstmeldung":
		abs("Verdacht auf rechtswidrige oder böswillige Handlungen", janein(v.RechtswidrigVerdacht))
		abs("Mögliche grenzüberschreitende Auswirkungen", janein(v.Grenzueberschreitend))
		abs("Kurzbeschreibung", oderLuecke(v.Beschreibung))
	case "meldung", "zwischenmeldung":
		abs("Bestätigung bzw. Aktualisierung der frühen Erstmeldung", oderLuecke(v.Beschreibung))
		abs("Verdacht auf rechtswidrige oder böswillige Handlungen", janein(v.RechtswidrigVerdacht))
		abs("Mögliche grenzüberschreitende Auswirkungen", janein(v.Grenzueberschreitend))
		abs("Erste Bewertung – Schweregrad", oderLuecke(v.Schweregrad))
		abs("Erste Bewertung – Auswirkungen", oderLuecke(v.Auswirkungen))
		abs("Betroffene Grundwerte", oderLuecke(strings.Join(grundwerte, ", ")))
		abs("Betroffene Bereiche und Systeme", betroffen)
		abs("Kompromittierungsindikatoren", oderLuecke(v.Indikatoren))
	case "fortschrittsmeldung":
		abs("Stand der Bewältigung", "Der Vorfall ist noch nicht abgeschlossen.")
		abs("Bisher getroffene und laufende Abhilfemaßnahmen", oderLuecke(v.Massnahmen))
		abs("Schweregrad und Auswirkungen", oderLuecke(strings.TrimSpace(v.Schweregrad+"\n"+v.Auswirkungen)))
		abs("Erkenntnisse zur Ursache", oderLuecke(v.Ursache))
	case "abschlussmeldung":
		abs("Ausführliche Beschreibung", oderLuecke(v.Beschreibung))
		abs("Schweregrad und Auswirkungen", oderLuecke(strings.TrimSpace(v.Schweregrad+"\n"+v.Auswirkungen)))
		abs("Art der Bedrohung bzw. zugrunde liegende Ursache", oderLuecke(strings.TrimSpace(vorfallKategorien[v.Kategorie]+"\n"+v.Ursache)))
		abs("Getroffene und laufende Abhilfemaßnahmen", oderLuecke(v.Massnahmen))
		abs("Grenzüberschreitende Auswirkungen", janein(v.Grenzueberschreitend))
		abs("Betroffene Bereiche und Systeme", betroffen)
	case "dsgvo":
		abs("Art der Verletzung des Schutzes personenbezogener Daten", oderLuecke(strings.TrimSpace(vorfallKategorien[v.Kategorie]+"\n"+v.Beschreibung)))
		abs("Kategorien und ungefähre Zahl der betroffenen Personen und Datensätze", "[ergänzen]")
		abs("Name und Kontaktdaten der oder des Datenschutzbeauftragten", "[ergänzen]")
		abs("Wahrscheinliche Folgen", oderLuecke(v.Auswirkungen))
		abs("Ergriffene oder vorgeschlagene Maßnahmen", oderLuecke(v.Massnahmen))
	}
	b.WriteString("Hinweis: Entwurf aus Basalt. Vor dem Übermitteln prüfen und die Felder des Meldeportals beachten; Betreiber kritischer Anlagen geben zusätzlich die Art der betroffenen Anlage und der kritischen Dienstleistung an (§ 32 Abs. 3 BSIG).\n")
	return b.String()
}

func utf8Len(s string) int { return len([]rune(s)) }

// getVorfallMeldetext handles GET /vorfaelle/{id}/meldetext?art=.
func (s *Server) getVorfallMeldetext(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	art := r.URL.Query().Get("art")
	if meldungArten[art] == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "unbekannte Art der Meldung")
		return
	}
	sc := scope(r)
	var text string
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		d, err := vorfallDetail(r, q, v)
		if err != nil {
			return err
		}
		organisation := sc.TenantID
		if m, err := q.GetMandant(r.Context(), sc.TenantID); err == nil && m.Name != "" {
			organisation = m.Name
		}
		text = meldetext(d, art, organisation)
		return nil
	})
	s.vorfallAntwort(w, r, err, http.StatusOK, map[string]string{"text": text})
}

// OffeneFrist is an open reporting period, for the banner and the cockpit.
type OffeneFrist struct {
	VorfallID string    `json:"vorfallId"`
	Titel     string    `json:"titel"`
	Art       string    `json:"art"`
	Faellig   time.Time `json:"faellig"`
	Status    string    `json:"status"`
}

// offeneFristen lists the open (dated) reporting periods of the incidents
// the caller sees.
func offeneFristen(r *http.Request, q db.Querier) ([]OffeneFrist, error) {
	p := principal(r)
	return offeneFristenFuer(r.Context(), q, scope(r).TenantID, p.Username, vorfallAlle(p))
}

func offeneFristenFuer(ctx context.Context, q db.Querier, tenant, username string, alle bool) ([]OffeneFrist, error) {
	nis2, err := nis2Betroffen(ctx, q, tenant)
	if err != nil {
		return nil, err
	}
	vs, err := q.ListVorfaelle(ctx, db.ListVorfaelleParams{TenantID: tenant, Alle: alle, Username: username})
	if err != nil {
		return nil, err
	}
	gesendet, err := gesendeteMeldungen(ctx, q, tenant, vs)
	if err != nil {
		return nil, err
	}
	out := []OffeneFrist{}
	jetzt := time.Now()
	for _, v := range vs {
		for _, f := range toVorfallDTO(v, nis2, gesendet[v.ID], jetzt).Fristen {
			if f.Faellig != nil && (f.Status == "offen" || f.Status == "ueberfaellig") {
				out = append(out, OffeneFrist{VorfallID: v.ID.String(), Titel: v.Titel, Art: f.Art, Faellig: *f.Faellig, Status: f.Status})
			}
		}
	}
	return out, nil
}

// getVorfallFristen handles GET /vorfaelle/fristen.
func (s *Server) getVorfallFristen(w http.ResponseWriter, r *http.Request) {
	var out []OffeneFrist
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) (err error) {
		out, err = offeneFristen(r, q)
		return err
	})
	s.vorfallAntwort(w, r, err, http.StatusOK, out)
}

// getVorfallBericht handles GET /vorfaelle/{id}/bericht?format=: the
// incident report with periods, sent reports and lessons learned.
func (s *Server) getVorfallBericht(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	ctype, okFormat := reportFormate[format]
	if !okFormat {
		writeProblem(w, http.StatusNotFound, "unknown format")
		return
	}
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var d VorfallDTO
	var branding report.Branding
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		if d, err = vorfallDetail(r, q, v); err != nil {
			return err
		}
		vid := uuid.Nil
		if len(d.Bezuege) > 0 {
			vid = d.Bezuege[0].VerbundID
		}
		branding, err = reportBranding(r, q, sc.TenantID, vid)
		return err
	})
	if err != nil {
		s.vorfallAntwort(w, r, err, 0, nil)
		return
	}
	if branding.Einstufung == "" || branding.Einstufung == "Intern" {
		branding.Einstufung = "Vertraulich"
	}
	doc := vorfallBericht(d, sc.ActorName, branding)
	s.sendeDokument(w, r, doc, format, ctype, "vorfall", d.ID.String(), uuid.Nil)
}

var vorfallStatusText = map[string]string{"offen": "offen", "in_bearbeitung": "in Bearbeitung", "abgeschlossen": "abgeschlossen"}

var fristStatusText = map[string]string{"offen": "offen", "ueberfaellig": "überfällig", "erledigt": "erledigt", "spaeter": "noch nicht bestimmt"}

func vorfallBericht(v VorfallDTO, von string, b report.Branding) *report.Dokument {
	doc := &report.Dokument{Titel: "Sicherheitsvorfall – " + v.Titel, Verbund: "Organisation", Erstellt: time.Now(), ErstelltVon: von, Branding: b}
	erheblich := "noch nicht bewertet"
	if v.Erheblich != nil {
		erheblich = map[bool]string{true: "erheblicher Sicherheitsvorfall", false: "kein erheblicher Sicherheitsvorfall"}[*v.Erheblich]
	}
	grundwerte := []string{}
	for _, g := range v.Grundwerte {
		grundwerte = append(grundwerte, grundwertName[g])
	}
	entdeckt := v.EntdecktAm
	stamm := report.Tabelle{Titel: "Angaben", Spalten: []string{"Merkmal", "Angabe"}, Breiten: []int{4, 9}, BlattName: "Angaben", Zeilen: [][]report.Zelle{
		{{Text: "Beschreibung"}, {Text: v.Beschreibung}},
		{{Text: "Kategorie"}, {Text: vorfallKategorien[v.Kategorie]}},
		{{Text: "Entdeckt am"}, {Text: zeitText(&entdeckt)}},
		{{Text: "Status"}, {Text: vorfallStatusText[v.Status]}},
		{{Text: "Zuständig"}, {Text: v.Zustaendig}},
		{{Text: "Betroffene Grundwerte"}, {Text: strings.Join(grundwerte, ", ")}},
		{{Text: "Schweregrad"}, {Text: v.Schweregrad}},
		{{Text: "Erheblichkeit"}, {Text: erheblich}},
		{{Text: "Kenntnis vom erheblichen Vorfall"}, {Text: zeitText(v.KenntnisAm)}},
		{{Text: "Personenbezogene Daten betroffen"}, {Text: janein(v.Personenbezogen)}},
	}}
	if v.Erheblich != nil {
		stamm.Zeilen = append(stamm.Zeilen, []report.Zelle{{Text: "Begründung der Erheblichkeit"}, {Text: v.ErheblichBegruendung}},
			[]report.Zelle{{Text: "Entschieden von"}, {Text: v.ErheblichVon}})
	}
	abs := []report.Abschnitt{{Titel: "Überblick", Tabellen: []report.Tabelle{stamm}}}
	if len(v.Fristen) > 0 {
		t := report.Tabelle{Titel: "Meldefristen", Spalten: []string{"Art der Meldung", "fällig", "übermittelt", "Status"}, Breiten: []int{6, 3, 3, 3}, BlattName: "Meldefristen"}
		for _, f := range v.Fristen {
			ton := report.TonKein
			switch f.Status {
			case "erledigt":
				ton = report.TonGruen
			case "ueberfaellig":
				ton = report.TonRot
			}
			faellig := f.Hinweis
			if f.Faellig != nil {
				faellig = zeitText(f.Faellig)
			}
			erf := ""
			if f.Erfuellt != nil {
				erf = zeitText(f.Erfuellt)
			}
			t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: meldungArten[f.Art]}, {Text: faellig}, {Text: erf}, {Text: fristStatusText[f.Status], Ton: ton}})
		}
		abs = append(abs, report.Abschnitt{Titel: "Meldefristen", Tabellen: []report.Tabelle{t}})
	}
	if len(v.Meldungen) > 0 {
		t := report.Tabelle{Titel: "Übermittelte Meldungen", Spalten: []string{"Art der Meldung", "übermittelt", "übermittelt durch", "übermittelt an", "Aktenzeichen"},
			Breiten: []int{5, 3, 2, 3, 3}, BlattName: "Meldungen"}
		for _, m := range v.Meldungen {
			am := m.UebermitteltAm
			t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: meldungArten[m.Art]}, {Text: zeitText(&am)}, {Text: m.UebermitteltVon},
				{Text: m.Empfaenger}, {Text: m.Aktenzeichen}})
		}
		abs = append(abs, report.Abschnitt{Titel: "Übermittelte Meldungen", Tabellen: []report.Tabelle{t}})
	}
	if len(v.Bezuege) > 0 {
		t := report.Tabelle{Titel: "Betroffene Bereiche", Spalten: []string{"Informationsverbund", "Zielobjekt"}, Breiten: []int{5, 5}, BlattName: "Betroffen"}
		for _, x := range v.Bezuege {
			t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: x.Verbund}, {Text: x.Zielobjekt}})
		}
		abs = append(abs, report.Abschnitt{Titel: "Betroffene Bereiche", Tabellen: []report.Tabelle{t}})
	}
	// Free texts as table cells: they are the organisation's content.
	bewertung := report.Tabelle{Titel: "Bewertung und Maßnahmen", Spalten: []string{"Merkmal", "Angabe"}, Breiten: []int{4, 9}, BlattName: "Bewertung"}
	for _, x := range []struct{ titel, text string }{
		{"Auswirkungen", v.Auswirkungen}, {"Kompromittierungsindikatoren", v.Indikatoren}, {"Ursache", v.Ursache},
		{"Maßnahmen", v.Massnahmen}, {"Lessons Learned", v.LessonsLearned},
	} {
		if strings.TrimSpace(x.text) != "" {
			bewertung.Zeilen = append(bewertung.Zeilen, []report.Zelle{{Text: x.titel}, {Text: x.text}})
		}
	}
	if len(bewertung.Zeilen) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Bewertung und Maßnahmen", Tabellen: []report.Tabelle{bewertung}})
	}
	doc.Abschnitte = abs
	return doc
}
