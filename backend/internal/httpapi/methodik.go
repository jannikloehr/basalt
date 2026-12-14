package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Methodik-Check: checks per Verbund whether the procedure of BSI-Standard
// 200-2/200-3 is complete and consistent. Every check has a traffic light;
// findings point to the object or requirement concerned.

type Ampel string

const (
	AmpelGruen Ampel = "gruen"
	AmpelGelb  Ampel = "gelb"
	AmpelRot   Ampel = "rot"
	AmpelInfo  Ampel = "info"
)

func (a Ampel) rang() int {
	return map[Ampel]int{AmpelGruen: 0, AmpelInfo: 0, AmpelGelb: 1, AmpelRot: 2}[a]
}

type Fundstelle struct {
	ZielobjektID  *uuid.UUID `json:"zielobjektId,omitempty"`
	AnforderungID *uuid.UUID `json:"anforderungId,omitempty"`
	Text          string     `json:"text"`
}

type Pruefung struct {
	Key          string       `json:"key"`
	Titel        string       `json:"titel"`
	Beschreibung string       `json:"beschreibung"`
	Ampel        Ampel        `json:"ampel"`
	Anzahl       int          `json:"anzahl"`
	Fundstellen  []Fundstelle `json:"fundstellen"` // at most maxFundstellen
}

type MethodikSchritt struct {
	Key        string     `json:"key"`
	Titel      string     `json:"titel"`
	Standard   string     `json:"standard"`
	Ampel      Ampel      `json:"ampel"`
	Pruefungen []Pruefung `json:"pruefungen"`
}

type MethodikResponse struct {
	Ampel    Ampel             `json:"ampel"`
	Schritte []MethodikSchritt `json:"schritte"`
	Geprueft time.Time         `json:"geprueft"`
}

const maxFundstellen = 200

// pruefung builds a check: rot/gelb when there are findings, otherwise grün.
func pruefung(key, titel, beschreibung string, schwere Ampel, f []Fundstelle) Pruefung {
	p := Pruefung{Key: key, Titel: titel, Beschreibung: beschreibung, Ampel: AmpelGruen, Anzahl: len(f), Fundstellen: f}
	if len(f) > 0 {
		p.Ampel = schwere
	}
	if len(p.Fundstellen) > maxFundstellen {
		p.Fundstellen = p.Fundstellen[:maxFundstellen]
	}
	if p.Fundstellen == nil {
		p.Fundstellen = []Fundstelle{}
	}
	return p
}

func schritt(key, titel, standard string, ps ...Pruefung) MethodikSchritt {
	s := MethodikSchritt{Key: key, Titel: titel, Standard: standard, Ampel: AmpelGruen, Pruefungen: ps}
	for _, p := range ps {
		if p.Ampel.rang() > s.Ampel.rang() {
			s.Ampel = p.Ampel
		}
	}
	return s
}

func (s *Server) getMethodik(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var res *MethodikResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		d, err := ladeVerbundDatenIn(r, q, vid)
		if err != nil {
			return err
		}
		ra, err := ladeRisikoanalyse(r, q, vid)
		if err != nil {
			return err
		}
		ks := d.Modellierung.Kataloge
		if ohneGrundschutzKataloge(len(ks), slices.ContainsFunc(ks, func(k Katalog) bool { return slices.Contains(bsiKatalogTypen, k.Typ) })) {
			return errKeinGrundschutz
		}
		b := &reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}, ra: ra}
		for _, o := range d.Objekte {
			b.objekte[o.ID] = o
		}
		res = b.methodik()
		return nil
	})
	if errors.Is(err, errKeinGrundschutz) {
		writeProblem(w, http.StatusConflict, err.Error())
		return
	}
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

var errKeinGrundschutz = errors.New("Der Methodik-Check prüft das Vorgehen nach BSI-Standard 200-2 und gilt nur für Verbünde mit IT-Grundschutz-Katalog (Kompendium, Grundschutz++ oder Bausteine aus verinice)")

// grundschutzKataloge are the catalogs the BSI 200-2 approach applies to;
// other frameworks of the same Verbund (NIS2, ISO ...) are not part of it.
func (b *reportBuilder) grundschutzKataloge() map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, k := range b.d.Modellierung.Kataloge {
		if slices.Contains(bsiKatalogTypen, k.Typ) {
			out[k.ID] = true
		}
	}
	return out
}

func (b *reportBuilder) methodik() *MethodikResponse {
	d := b.d
	heute := time.Now().Format(time.DateOnly)
	objs := b.sortedObjekte()
	ref := func(o db.Zielobjekt, text string) Fundstelle {
		id := o.ID
		return Fundstelle{ZielobjektID: &id, Text: o.Kuerzel + " " + o.Name + text}
	}

	// --- Strukturanalyse (200-2 Kap. 8.1) ---
	von, nach := map[uuid.UUID][]string{}, map[uuid.UUID][]string{}
	for _, e := range d.Beziehungen {
		von[e.QuelleID] = append(von[e.QuelleID], e.Typ)
		nach[e.ZielID] = append(nach[e.ZielID], e.Typ)
	}
	var leer, ohneBez, gpOhne, appOhne, sysOhne []Fundstelle
	if len(objs) == 0 {
		leer = append(leer, Fundstelle{Text: "Der Informationsverbund enthält keine Zielobjekte."})
	}
	for _, o := range objs {
		if len(von[o.ID]) == 0 && len(nach[o.ID]) == 0 {
			ohneBez = append(ohneBez, ref(o, ""))
		}
		switch o.Typ {
		case "geschaeftsprozess":
			if !slices.Contains(von[o.ID], "nutzt") && !slices.Contains(von[o.ID], "verarbeitet") {
				gpOhne = append(gpOhne, ref(o, ""))
			}
		case "anwendung":
			if !slices.Contains(von[o.ID], "laeuft_auf") {
				appOhne = append(appOhne, ref(o, ""))
			}
		case "it_system", "ics_system", "geraet":
			if !slices.Contains(von[o.ID], "befindet_sich_in") {
				sysOhne = append(sysOhne, ref(o, ""))
			}
		}
	}
	struktur := schritt("struktur", "Strukturanalyse", "BSI 200-2, Kap. 8.1",
		pruefung("zielobjekte", "Zielobjekte erfasst", "Der Informationsverbund muss seine Zielobjekte enthalten.", AmpelRot, leer),
		pruefung("ohne_beziehung", "Zielobjekte ohne Beziehung", "Ohne Abhängigkeiten kann der Schutzbedarf nicht vererbt werden.", AmpelGelb, ohneBez),
		pruefung("prozess_ohne_anwendung", "Geschäftsprozesse ohne Anwendung oder Information", "Prozesse sollten die unterstützenden Anwendungen bzw. verarbeiteten Informationen nennen.", AmpelGelb, gpOhne),
		pruefung("anwendung_ohne_system", "Anwendungen ohne IT-System", "Anwendungen sollten den IT-Systemen zugeordnet sein, auf denen sie laufen.", AmpelGelb, appOhne),
		pruefung("system_ohne_raum", "IT-Systeme ohne Raum", "Für Infrastruktur-Bausteine und die Vererbung auf Räume sollten Standorte erfasst sein.", AmpelInfo, sysOhne),
	)

	// --- Schutzbedarf (200-2 Kap. 8.2) ---
	sb := map[uuid.UUID]SchutzbedarfObjekt{}
	for _, x := range d.Schutzbedarf {
		sb[x.ZielobjektID] = x
	}
	var direktOffen, ohneBegr, unbestimmt []Fundstelle
	for _, o := range objs {
		x, ok := sb[o.ID]
		if !ok {
			continue // object type without protection requirement (e.g. persons)
		}
		for _, gw := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"} {
			v := x.Werte[gw]
			name := " – " + grundwertName[gw]
			switch {
			case (o.Typ == "geschaeftsprozess" || o.Typ == "information") && v.Effektiv == nil:
				direktOffen = append(direktOffen, ref(o, name))
			case v.Effektiv == nil:
				unbestimmt = append(unbestimmt, ref(o, name))
			}
			if v.Methode != "maximum" && v.Wert != nil && v.Begruendung == "" {
				ohneBegr = append(ohneBegr, ref(o, name))
			}
		}
	}
	vg := d.Verbund.Vorgehensweise
	var ohneKronjuwelen []Fundstelle
	if vg == "kern" {
		hoch := false
		for _, x := range d.Schutzbedarf {
			hoch = hoch || (x.Gesamt != nil && *x.Gesamt >= 3)
		}
		if !hoch && len(objs) > 0 {
			ohneKronjuwelen = append(ohneKronjuwelen, Fundstelle{Text: "Kein Zielobjekt mit hohem oder sehr hohem Schutzbedarf – die Kern-Absicherung setzt bei den Kronjuwelen an."})
		}
	}
	schutz := schritt("schutzbedarf", "Schutzbedarfsfeststellung", "BSI 200-2, Kap. 8.2",
		pruefung("kronjuwelen", "Kronjuwelen der Kern-Absicherung", "Bei der Kern-Absicherung umfasst der Verbund die Kronjuwelen (besonders schützenswerte Geschäftsprozesse und Informationen) und ihre Abhängigkeiten.", AmpelGelb, ohneKronjuwelen),
		pruefung("prozesse_bewertet", "Prozesse und Informationen bewertet", "Der Schutzbedarf wird bei Prozessen und Informationen festgelegt und von dort vererbt.", AmpelRot, direktOffen),
		pruefung("begruendung", "Festlegungen ohne Begründung", "Jede manuelle Festlegung (auch Kumulation/Verteilung) ist zu begründen.", AmpelGelb, ohneBegr),
		pruefung("unbestimmt", "Schutzbedarf nicht ermittelbar", "Zielobjekte ohne vererbten oder festgelegten Schutzbedarf.", AmpelGelb, unbestimmt),
	)

	// Basis-Absicherung (200-2 Kap. 7) has no protection requirements
	// assessment; the step is not a deficiency there.
	if vg == "basis" {
		schutz = schritt("schutzbedarf", "Schutzbedarfsfeststellung", "BSI 200-2, Kap. 7",
			pruefung("entfaellt", "Entfällt bei Basis-Absicherung", "Die Basis-Absicherung verzichtet auf die Schutzbedarfsfeststellung; modelliert werden die Basis-Anforderungen.", AmpelInfo, nil))
	}

	// --- Modellierung (200-2 Kap. 8.3) ---
	m := d.Modellierung
	var keinKatalog, ohneAnf, nichtMod []Fundstelle
	if len(m.Kataloge) == 0 {
		keinKatalog = append(keinKatalog, Fundstelle{Text: "Dem Informationsverbund ist kein Katalog zugeordnet."})
	}
	gs := b.grundschutzKataloge()
	for _, z := range m.Ziele {
		// Processes and information are modelled through the process
		// Bausteine of the whole Verbund (ISMS, ORP, CON, OPS), not on their
		// own: no Baustein of their own is the normal case (200-2, 8.3).
		if z.ZielobjektID != nil {
			if o, ok := b.objekte[*z.ZielobjektID]; ok && (o.Typ == "geschaeftsprozess" || o.Typ == "information") {
				continue
			}
		}
		if z.ZielobjektID != nil && !slices.ContainsFunc(z.Eintraege, func(e CheckEintrag) bool { return gs[m.Anforderungen[e.AnforderungID].KatalogID] }) {
			if o, ok := b.objekte[*z.ZielobjektID]; ok {
				ohneAnf = append(ohneAnf, ref(o, ""))
			}
		}
	}
	for _, n := range m.NichtModelliert {
		nichtMod = append(nichtMod, Fundstelle{Text: n})
	}
	modell := schritt("modellierung", "Modellierung", "BSI 200-2, Kap. 8.3",
		pruefung("katalog", "Katalog gewählt", "Für die Modellierung wird mindestens ein Katalog benötigt.", AmpelRot, keinKatalog),
		pruefung("ohne_anforderung", "Zielobjekte ohne Anforderung", "Zielobjekte (außer Prozessen und Informationen, die über den Verbund modelliert werden), für die kein Baustein bzw. keine Anforderung greift, sind Kandidaten für die Risikoanalyse.", AmpelGelb, ohneAnf),
		pruefung("nicht_modelliert", "Bausteine ohne Zielobjekt", "Bausteine, die keinem Zielobjekt zugeordnet sind – prüfen, ob sie zutreffen.", AmpelInfo, nichtMod),
	)

	// --- IT-Grundschutz-Check (200-2 Kap. 8.4) ---
	cz := func(c checkZeile, text string) Fundstelle {
		aid := c.e.AnforderungID
		return Fundstelle{ZielobjektID: c.ziel, AnforderungID: &aid, Text: b.zielName(c.ziel) + ": " + c.a.Kennung + " " + c.a.Titel + text}
	}
	var mussOffen, mussNein, unbearbeitet, ungeprueft []Fundstelle
	for _, c := range b.zeilen(func(c checkZeile) bool { return gs[c.a.KatalogID] }) {
		if c.hatU && c.u.UpdateHinweis != "" && c.e.Status != "offen" {
			ungeprueft = append(ungeprueft, cz(c, " ("+c.u.UpdateHinweis+")"))
		}
		switch {
		case c.a.Modalverb == "MUSS" && c.e.Status == "nein":
			mussNein = append(mussNein, cz(c, ""))
		case c.a.Modalverb == "MUSS" && c.e.Status == "offen":
			mussOffen = append(mussOffen, cz(c, ""))
		case c.e.Status == "offen":
			unbearbeitet = append(unbearbeitet, cz(c, ""))
		}
	}
	check := schritt("check", "IT-Grundschutz-Check", "BSI 200-2, Kap. 8.4",
		pruefung("muss_nein", "MUSS-Anforderungen nicht umgesetzt", "Basis-Anforderungen sind vorrangig umzusetzen oder die Abweichung ist im Risiko zu betrachten.", AmpelRot, mussNein),
		pruefung("muss_offen", "MUSS-Anforderungen nicht bewertet", "Für jede MUSS-Anforderung ist der Umsetzungsstand zu erheben.", AmpelGelb, mussOffen),
		pruefung("ungeprueft", "Übernommene oder geänderte Bewertungen nicht geprüft", "Bewertungen, die aus einem anderen Katalog übernommen wurden oder deren Anforderungstext sich durch ein Katalog-Update geändert hat, gelten erst nach Prüfung und Speichern als erhoben.", AmpelGelb, ungeprueft),
		pruefung("unbearbeitet", "Weitere Anforderungen nicht bewertet", "Der Check ist vollständig, wenn alle zugeordneten Anforderungen bewertet sind – auch die, die durch höheren Schutzbedarf oder neue Bausteine hinzukommen.", AmpelGelb, unbearbeitet),
	)

	// --- Risikoanalyse (200-3) ---
	ra := b.ra
	var ohneAnalyse, offenUeber, ohneEinstufung, ohneMassnahme, ohneRest, ohneFreigabe []Fundstelle
	for _, o := range ra.Objekte {
		if o.Erforderlich && o.Bewertet == 0 {
			ohneAnalyse = append(ohneAnalyse, Fundstelle{ZielobjektID: o.ZielobjektID, Text: b.zielName(o.ZielobjektID) + " (" + joinKurz(o.Gruende) + ")"})
		}
		for _, g := range o.Gefaehrdungen {
			x := g.Risiko
			if x == nil {
				continue
			}
			f := Fundstelle{ZielobjektID: o.ZielobjektID, Text: b.zielName(o.ZielobjektID) + ": " + g.Kennung + " " + g.Titel}
			switch {
			case x.Kategorie == 0:
				ohneEinstufung = append(ohneEinstufung, f)
			case x.Kategorie > ra.Matrix.AkzeptanzBis && x.Behandlung == "offen":
				offenUeber = append(offenUeber, f)
			}
			if x.Behandlung == "reduktion" && x.Massnahmen == "" && len(x.AnforderungIDs) == 0 {
				ohneMassnahme = append(ohneMassnahme, f)
			}
			if x.Behandlung != "offen" && x.Behandlung != "akzeptanz" && x.KategorieRest == 0 {
				ohneRest = append(ohneRest, f)
			}
			if x.Behandlung == "akzeptanz" && x.Freigabe != "erteilt" {
				g := f
				if x.Freigabe == "abgelehnt" {
					g.Text += " (abgelehnt)"
				}
				ohneFreigabe = append(ohneFreigabe, g)
			}
		}
	}
	risiko := schritt("risikoanalyse", "Risikoanalyse", "BSI 200-3",
		pruefung("durchgefuehrt", "Risikoanalyse für Zielobjekte mit Bedarf", "Für Zielobjekte mit hohem Schutzbedarf, ohne Baustein oder mit besonderen Einsatzbedingungen ist eine Risikoanalyse durchzuführen.", AmpelRot, ohneAnalyse),
		pruefung("unbehandelt", "Risiken über der Akzeptanzgrenze ohne Behandlung", "Nicht tragbare Risiken sind zu reduzieren, zu vermeiden, zu transferieren oder bewusst zu übernehmen.", AmpelRot, offenUeber),
		pruefung("einstufung", "Gefährdungen ohne Einstufung", "Jede betrachtete Gefährdung wird nach Häufigkeit und Auswirkung eingestuft.", AmpelGelb, ohneEinstufung),
		pruefung("massnahmen", "Reduktion ohne Maßnahmen", "Bei Risikoreduktion sind die zusätzlichen Maßnahmen zu benennen.", AmpelGelb, ohneMassnahme),
		pruefung("restrisiko", "Restrisiko nicht bewertet", "Nach der Behandlung ist das verbleibende Risiko erneut einzustufen.", AmpelGelb, ohneRest),
		pruefung("freigabe", "Risikoübernahme ohne Freigabe", "Übernommene Risiken muss die Leitung bzw. eine zweite berechtigte Person freigeben (Vier-Augen-Prinzip).", AmpelRot, ohneFreigabe),
	)

	if vg == "basis" {
		risiko = schritt("risikoanalyse", "Risikoanalyse", "BSI 200-2, Kap. 7",
			pruefung("entfaellt", "Entfällt bei Basis-Absicherung", "Die Basis-Absicherung sieht keine Risikoanalyse nach BSI 200-3 vor.", AmpelInfo, nil))
	}

	// --- Realisierungsplan (200-2 Kap. 9) ---
	var ohneVerantw, ohneTermin, ueberfaellig []Fundstelle
	for _, c := range b.zeilen(func(c checkZeile) bool {
		return gs[c.a.KatalogID] && (c.e.Status == "nein" || c.e.Status == "teilweise")
	}) {
		if c.u.Verantwortlich == "" {
			ohneVerantw = append(ohneVerantw, cz(c, ""))
		}
		switch {
		case c.u.Termin == nil:
			ohneTermin = append(ohneTermin, cz(c, ""))
		case *c.u.Termin < heute:
			ueberfaellig = append(ueberfaellig, cz(c, " (fällig "+*c.u.Termin+")"))
		}
	}
	for _, o := range ra.Objekte {
		for _, g := range o.Gefaehrdungen {
			if x := g.Risiko; x != nil && (x.Behandlung == "reduktion" || x.Behandlung == "vermeidung" || x.Behandlung == "transfer") {
				f := Fundstelle{ZielobjektID: o.ZielobjektID, Text: b.zielName(o.ZielobjektID) + ": Risiko " + g.Kennung}
				if x.Verantwortlich == "" {
					ohneVerantw = append(ohneVerantw, f)
				}
				if x.Termin == nil {
					ohneTermin = append(ohneTermin, f)
				} else if *x.Termin < heute {
					ueberfaellig = append(ueberfaellig, f)
				}
			}
		}
	}
	plan := schritt("realisierung", "Realisierungsplan", "BSI 200-2, Kap. 9",
		pruefung("ueberfaellig", "Überfällige Maßnahmen", "Maßnahmen, deren Termin überschritten ist.", AmpelRot, ueberfaellig),
		pruefung("verantwortlich", "Maßnahmen ohne Verantwortliche", "Jede offene Maßnahme braucht eine verantwortliche Person.", AmpelGelb, ohneVerantw),
		pruefung("termin", "Maßnahmen ohne Termin", "Jede offene Maßnahme braucht einen Umsetzungstermin.", AmpelGelb, ohneTermin),
	)

	res := &MethodikResponse{Ampel: AmpelGruen, Geprueft: time.Now(),
		Schritte: []MethodikSchritt{struktur, schutz, modell, check, risiko, plan}}
	for _, s := range res.Schritte {
		if s.Ampel.rang() > res.Ampel.rang() {
			res.Ampel = s.Ampel
		}
	}
	return res
}

func joinKurz(xs []string) string {
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += "; "
		}
		s += x
	}
	return s
}

var ampelTon = map[Ampel]report.Ton{AmpelGruen: report.TonGruen, AmpelGelb: report.TonGelb, AmpelRot: report.TonRot, AmpelInfo: report.TonBlau}
var ampelText = map[Ampel]string{AmpelGruen: "erfüllt", AmpelGelb: "prüfen", AmpelRot: "Mangel", AmpelInfo: "Hinweis"}

// methodikReport renders the Methodik-Check as report.
func (b *reportBuilder) methodikReport(doc *report.Dokument) {
	res := b.methodik()
	ueber := report.Tabelle{Titel: "Ergebnis je Schritt", Spalten: []string{"Schritt", "Grundlage", "Ergebnis", "Mängel", "zu prüfen"}, Breiten: []int{5, 4, 2, 2, 2}, BlattName: "Übersicht"}
	detail := report.Tabelle{Titel: "Prüfungen", Spalten: []string{"Schritt", "Prüfung", "Ergebnis", "Anzahl", "Erläuterung"}, Breiten: []int{3, 5, 2, 1, 8}, BlattName: "Prüfungen"}
	fund := report.Tabelle{Titel: "Fundstellen", Spalten: []string{"Schritt", "Prüfung", "Fundstelle"}, Breiten: []int{3, 5, 10}, BlattName: "Fundstellen"}
	for _, s := range res.Schritte {
		rot, gelb := 0, 0
		for _, p := range s.Pruefungen {
			switch p.Ampel {
			case AmpelRot:
				rot += p.Anzahl
			case AmpelGelb:
				gelb += p.Anzahl
			}
			detail.Zeilen = append(detail.Zeilen, []report.Zelle{{Text: s.Titel}, {Text: p.Titel}, {Text: ampelText[p.Ampel], Ton: ampelTon[p.Ampel]}, {Text: fmt.Sprint(p.Anzahl)}, {Text: p.Beschreibung}})
			if p.Ampel == AmpelRot || p.Ampel == AmpelGelb {
				for _, f := range p.Fundstellen {
					fund.Zeilen = append(fund.Zeilen, []report.Zelle{{Text: s.Titel}, {Text: p.Titel, Ton: ampelTon[p.Ampel]}, {Text: f.Text}})
				}
			}
		}
		ueber.Zeilen = append(ueber.Zeilen, []report.Zelle{{Text: s.Titel, Fett: true}, {Text: s.Standard}, {Text: ampelText[s.Ampel], Ton: ampelTon[s.Ampel]}, {Text: fmt.Sprint(rot)}, {Text: fmt.Sprint(gelb)}})
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Ergebnis", Absaetze: []string{
			"Der Methodik-Check prüft, ob die Vorgehensweise nach BSI-Standard 200-2 und 200-3 im Informationsverbund vollständig und schlüssig angewendet wurde. Er ersetzt keine fachliche Prüfung, zeigt aber Lücken vor einem Audit.",
			"Gesamtergebnis: " + ampelText[res.Ampel] + ".",
		}, Tabellen: []report.Tabelle{ueber}},
		{Titel: "Prüfungen", Tabellen: []report.Tabelle{detail}},
		{Titel: "Fundstellen", Tabellen: []report.Tabelle{fund}, Seitenumbruch: true},
	}
	doc.CSVTabelle = 2
}
