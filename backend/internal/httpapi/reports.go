package httpapi

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/report"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// ReportTypen lists the available reports (BSI reference documents A.x).
var ReportTypen = []struct {
	Key, Kennung, Titel, Beschreibung string
}{
	{"management", "", "Management Summary", "Umsetzungsgrad, Risiken und Entscheidungsbedarf für die Leitung"},
	{"strukturanalyse", "A.1", "Strukturanalyse", "Zielobjekte, Gruppierungen und Abhängigkeiten"},
	{"schutzbedarf", "A.2", "Schutzbedarfsfeststellung", "Schutzbedarf je Grundwert mit Begründung und Vererbung"},
	{"modellierung", "A.3", "Modellierung", "Zuordnung der Anforderungen bzw. Bausteine, Ausschlüsse"},
	{"check", "A.4", "IT-Grundschutz-Check", "Umsetzungsstand aller zugeordneten Anforderungen"},
	{"risikoanalyse", "A.5", "Risikoanalyse", "Bewertung und Behandlung der Risiken nach BSI-Standard 200-3"},
	{"realisierungsplan", "A.6", "Realisierungsplan", "Offene Anforderungen und Maßnahmen aus der Risikoanalyse mit Verantwortlichen und Terminen"},
	{"soa", "ISO 27001", "Erklärung zur Anwendbarkeit", "Statement of Applicability für Anhang A mit Umsetzungsstand aus dem IT-Grundschutz-Check"},
	{"tisax", "TISAX", "ISA-Ergebnis", "Reifegrade der VDA-ISA-Kontrollen mit Vorschlägen aus dem IT-Grundschutz-Check"},
	{"bia", "BSI 200-4", "Business-Impact-Analyse", "MTA, RTO/RPO der Geschäftsprozesse und Wiederanlauf der Ressourcen"},
	{"netzplan", "", "Bereinigter Netzplan", "Netze, Systeme und Kommunikationsverbindungen mit Vollständigkeitsprüfung"},
	{"kreuzreferenz", "", "Kreuzreferenztabellen", "Anforderungen × Gefährdungen je Zielobjekt mit Umsetzungsstand"},
	{"methodik", "", "Methodik-Check", "Vollständigkeit und Schlüssigkeit der Vorgehensweise nach BSI 200-2/200-3"},
}

var reportFormate = map[string]string{
	"pdf":  "application/pdf",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"csv":  "text/csv; charset=utf-8",
}

// listReports handles GET /reports and GET /verbuende/{id}/reports (only the
// reports available for the catalogs of the Verbund).
func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	type typ struct {
		Key          string   `json:"key"`
		Kennung      string   `json:"kennung"`
		Titel        string   `json:"titel"`
		Beschreibung string   `json:"beschreibung"`
		Formate      []string `json:"formate"`
	}
	formate := []string{"docx", "xlsx", "csv"}
	if s.PDF != nil && s.PDF.URL != "" {
		formate = append([]string{"pdf"}, formate...)
	}
	var mod *Module
	if id := chi.URLParam(r, "id"); id != "" {
		vid, ok := pathID(w, r)
		if !ok {
			return
		}
		err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
			m, err := ladeModule(r, q, vid)
			mod = &m
			return err
		})
		if !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	out := []typ{}
	for _, t := range ReportTypen {
		if mod != nil && !reportVerfuegbar(t.Key, *mod) {
			continue
		}
		out = append(out, typ{t.Key, t.Kennung, t.Titel, t.Beschreibung, formate})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	typ := chi.URLParam(r, "typ")
	format := r.URL.Query().Get("format")
	ctype, okFormat := reportFormate[format]
	idx := slices.IndexFunc(ReportTypen, func(t struct{ Key, Kennung, Titel, Beschreibung string }) bool { return t.Key == typ })
	if idx < 0 || !okFormat {
		writeProblem(w, http.StatusNotFound, "unknown report or format")
		return
	}
	d, err := s.ladeVerbundDaten(r, vid)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	sc := scope(r)
	var mod Module
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		mod, err = ladeModule(r, q, vid)
		return err
	}); !s.handleLadeFehler(w, r, err) {
		return
	}
	if !reportVerfuegbar(typ, mod) {
		writeProblem(w, http.StatusConflict, "Dieser Report setzt einen passenden Katalog im Informationsverbund voraus")
		return
	}
	var branding report.Branding
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		branding, err = reportBranding(r, q, sc.TenantID, vid)
		return err
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	if e := strings.TrimSpace(r.URL.Query().Get("einstufung")); e != "" && len([]rune(e)) <= 60 {
		branding.Einstufung = e
	}
	meta := ReportTypen[idx]
	doc := &report.Dokument{
		Kennung: meta.Kennung, Titel: meta.Titel, Verbund: d.Verbund.Name, Erstellt: time.Now(),
		ErstelltVon: sc.ActorName, Branding: branding,
	}
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	// A.1 contains the bereinigte Netzplan (BSI 200-2, 8.1.4).
	if typ == "netzplan" || typ == "strukturanalyse" {
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			var err error
			rn := r
			if typ == "strukturanalyse" {
				// A.1 always describes the whole Verbund (no ?prozess= section).
				rn = r.Clone(r.Context())
				u := *r.URL
				qs := u.Query()
				qs.Del("prozess")
				u.RawQuery = qs.Encode()
				rn.URL = &u
			}
			b.np, _, err = ladeNetzplan(rn, q, vid)
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	switch typ {
	case "check":
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			rows, err := q.ListNachweise(r.Context(), db.ListNachweiseParams{TenantID: sc.TenantID, VerbundID: vid})
			b.nachweise = map[string][]string{}
			for _, n := range rows {
				var ziel *uuid.UUID
				if n.ZielobjektID.Valid {
					z := uuid.UUID(n.ZielobjektID.Bytes)
					ziel = &z
				}
				k := nachweisSchluessel(ziel, n.AnforderungID)
				b.nachweise[k] = append(b.nachweise[k], n.Dateiname)
			}
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	switch typ {
	case "risikoanalyse", "kreuzreferenz", "realisierungsplan", "management", "methodik":
		if !mod.Grundschutz {
			break // risk analysis follows BSI 200-3: not in scope without Grundschutz
		}
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			var err error
			b.ra, err = ladeRisikoanalyse(r, q, vid)
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	// The trend compares with a Stand of the whole Verbund: only for people
	// who see all of it (a scoped person's figures cover their frameworks).
	if typ == "management" && !mod.Eingeschraenkt {
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			st, err := q.LetzterVerbundStand(r.Context(), db.LetzterVerbundStandParams{TenantID: sc.TenantID, VerbundID: vid})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			dto := toStandDTO(st)
			b.letzterStand = &dto
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	switch typ {
	case "management":
		b.management(doc)
		b.risikoManagement(doc)
	case "strukturanalyse":
		b.strukturanalyse(doc)
	case "schutzbedarf":
		doc.Querformat = true
		b.schutzbedarf(doc)
	case "modellierung":
		b.modellierung(doc)
	case "check":
		doc.Querformat = true
		b.check(doc)
	case "realisierungsplan":
		doc.Querformat = true
		b.realisierungsplan(doc)
		b.risikoMassnahmen(doc)
	case "risikoanalyse":
		doc.Querformat = true
		b.risikoanalyse(doc)
	case "methodik":
		b.methodikReport(doc)
	case "netzplan":
		doc.Querformat = true
		b.netzplanReport(doc)
	case "tisax":
		doc.Querformat = true
		var res *TisaxResponse
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			var err error
			res, err = ladeTisax(r, q, vid)
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
		b.tisaxReport(doc, res)
	case "bia":
		doc.Querformat = true
		var res *BcmResponse
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			var err error
			res, _, err = ladeBcm(r, q, vid)
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
		b.biaReport(doc, res)
	case "soa":
		doc.Querformat = true
		var res *SoaResponse
		if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			var err error
			res, err = ladeSoa(r, q, vid)
			return err
		}); !s.handleLadeFehler(w, r, err) {
			return
		}
		b.soaReport(doc, res)
	case "kreuzreferenz":
		doc.Querformat = true
		b.kreuzreferenz(doc, r.URL.Query().Get("umfang") == "erforderlich")
	}

	s.sendeDokument(w, r, doc, format, ctype, "report", typ, vid)
}

// sendeDokument renders doc in format and sends it as a download.
func (s *Server) sendeDokument(w http.ResponseWriter, r *http.Request, doc *report.Dokument, format, ctype, art, typ string, vid uuid.UUID) {
	sc := scope(r)
	uebersetzeDokument(doc, reportSprache(r), reportFehlt)
	var err error
	var buf bytes.Buffer
	switch format {
	case "pdf":
		err = s.PDF.PDF(r.Context(), &buf, doc)
	case "docx":
		err = report.DOCX(&buf, doc)
	case "xlsx":
		err = report.XLSX(&buf, doc)
	case "csv":
		err = report.CSV(&buf, doc)
	}
	if err == report.ErrNoPDF {
		writeProblem(w, http.StatusNotImplemented, err.Error())
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "report_export", "sub", sc.ActorSub, "tenant", sc.TenantID,
		"verbund", vid, art, typ, "format", format, "bytes", buf.Len(), "request_id", middleware.GetReqID(r.Context()))
	name := doc.Dateiname(format)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func asciiName(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, s)
}

// --- Builders ---------------------------------------------------------------

type reportBuilder struct {
	d       *VerbundDaten
	objekte map[uuid.UUID]db.Zielobjekt
	ra      *RisikoanalyseResponse // loaded for risk related reports
	np      *NetzplanResponse      // loaded for A.1
	// nachweise: file names of the evidence per "<ziel|verbund>:<anforderung>" (A.4).
	nachweise map[string][]string
	// letzterStand: the latest Stand, for the trend in the management summary.
	letzterStand *StandDTO
}

func nachweisSchluessel(ziel *uuid.UUID, anf uuid.UUID) string {
	z := "verbund"
	if ziel != nil {
		z = ziel.String()
	}
	return z + ":" + anf.String()
}

// nachweisText lists up to three file names, then "+n".
func nachweisText(namen []string) string {
	if len(namen) <= 3 {
		return strings.Join(namen, "\n")
	}
	return strings.Join(namen[:3], "\n") + fmt.Sprintf("\n+%d", len(namen)-3)
}

// zielSort orders the Verbund first, then objects by type and Kürzel.
func (b *reportBuilder) zielSort(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	o := b.objekte[*id]
	i := slices.IndexFunc(registry.Objekttypen(), func(t registry.Objekttyp) bool { return t.Key == o.Typ })
	return fmt.Sprintf("%02d|%s", i+1, naturalKey(o.Kuerzel))
}

// naturalKey pads digit runs so that "A-10" sorts after "A-9".
func naturalKey(s string) string {
	var out strings.Builder
	digits := ""
	flush := func() {
		if digits != "" {
			out.WriteString(strings.Repeat("0", max(0, 8-len(digits))) + digits)
			digits = ""
		}
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits += string(r)
			continue
		}
		flush()
		out.WriteRune(r)
	}
	flush()
	return out.String()
}

func compareKennung(a, b string) int { return strings.Compare(naturalKey(a), naturalKey(b)) }

var stufen = map[int]struct {
	label string
	ton   report.Ton
}{1: {"unkritisch", report.TonGrau}, 2: {"normal", report.TonGruen}, 3: {"hoch", report.TonOrange}, 4: {"sehr hoch", report.TonRot}}

var statusLabel = map[string]struct {
	label string
	ton   report.Ton
}{
	"ja": {"umgesetzt", report.TonGruen}, "teilweise": {"teilweise", report.TonGelb}, "nein": {"nicht umgesetzt", report.TonRot},
	"entbehrlich": {"entbehrlich", report.TonBlau}, "offen": {"offen", report.TonGrau},
}

var methodeLabel = map[string]string{"maximum": "vererbt", "manuell": "manuell", "kumulation": "Kumulation", "verteilung": "Verteilung"}

func stufeZelle(v *int) report.Zelle {
	if v == nil {
		return report.Zelle{Text: "offen", Ton: report.TonGrau}
	}
	s := stufen[*v]
	return report.Zelle{Text: s.label, Ton: s.ton}
}

func (b *reportBuilder) typLabel(typ string) string {
	if t, ok := registry.ObjekttypByKey(typ); ok {
		return t.Label
	}
	return typ
}

func (b *reportBuilder) zielName(id *uuid.UUID) string {
	if id == nil {
		return "Informationsverbund (übergreifend)"
	}
	if o, ok := b.objekte[*id]; ok {
		return o.Kuerzel + " " + o.Name
	}
	return id.String()
}

// sortedObjekte returns objects in BSI order (registry order, then Kürzel).
func (b *reportBuilder) sortedObjekte() []db.Zielobjekt {
	order := func(typ string) int {
		return slices.IndexFunc(registry.Objekttypen(), func(t registry.Objekttyp) bool { return t.Key == typ })
	}
	out := slices.Clone(b.d.Objekte)
	slices.SortFunc(out, func(a, c db.Zielobjekt) int {
		return cmp.Or(cmp.Compare(order(a.Typ), order(c.Typ)), cmp.Compare(a.Kuerzel, c.Kuerzel))
	})
	return out
}

func pct(n, total int) string {
	if total == 0 {
		return "–"
	}
	return fmt.Sprintf("%d %%", (n*100+total/2)/total)
}

func grad(s CheckStatistik) int {
	if s.Gesamt == 0 {
		return 0
	}
	return int((float64(s.Ja+s.Entbehrlich) + float64(s.Teilweise)*0.5) / float64(s.Gesamt) * 100)
}

func gradTon(g int) report.Ton {
	switch {
	case g >= 80:
		return report.TonGruen
	case g >= 50:
		return report.TonGelb
	}
	return report.TonRot
}

func statusBalken(titel string, s CheckStatistik) report.Balken {
	part := func(n int, t report.Ton) report.Anteil {
		if s.Gesamt == 0 {
			return report.Anteil{Ton: t}
		}
		return report.Anteil{Wert: float64(n) * 100 / float64(s.Gesamt), Ton: t}
	}
	return report.Balken{Titel: titel, Text: fmt.Sprintf("%d %%", grad(s)), Anteile: []report.Anteil{
		part(s.Ja, report.TonGruen), part(s.Entbehrlich, report.TonBlau), part(s.Teilweise, report.TonGelb), part(s.Nein, report.TonRot),
	}}
}

func (b *reportBuilder) verbundAbsatz() []string {
	v := b.d.Verbund
	var out []string
	// Verbünde without a Grundschutz approach (e.g. ISO 27001 only) have none.
	if vg := map[string]string{"basis": "Basis", "standard": "Standard", "kern": "Kern"}[v.Vorgehensweise]; vg != "" {
		out = append(out, fmt.Sprintf("Vorgehensweise: %s-Absicherung nach BSI-Standard 200-2.", vg))
	}
	if strings.TrimSpace(v.Beschreibung) != "" {
		out = append(out, "Geltungsbereich: "+v.Beschreibung)
	}
	var kat []string
	for _, k := range b.d.Modellierung.Kataloge {
		kat = append(kat, k.Titel)
	}
	if len(kat) > 0 {
		out = append(out, "Grundlage: "+strings.Join(kat, ", ")+".")
	}
	return out
}

func (b *reportBuilder) strukturanalyse(doc *report.Dokument) {
	objs := b.sortedObjekte()
	var kz []report.Kennzahl
	for _, t := range registry.Objekttypen() {
		n, units := 0, 0
		for _, o := range objs {
			if o.Typ == t.Key {
				n++
				units += int(o.Anzahl)
			}
		}
		if n > 0 {
			h := ""
			if units > n {
				h = fmt.Sprintf("%d Einheiten in Gruppen", units)
			}
			kz = append(kz, report.Kennzahl{Titel: t.Plural, Wert: fmt.Sprint(n), Hinweis: h})
		}
	}
	tab := report.Tabelle{Titel: "Zielobjekte", Spalten: []string{"Kürzel", "Name", "Typ", "Anzahl", "Verantwortlich", "Beschreibung"},
		Breiten: []int{2, 4, 3, 1, 3, 7}}
	for _, o := range objs {
		tab.Zeilen = append(tab.Zeilen, []report.Zelle{{Text: o.Kuerzel}, {Text: o.Name, Fett: true}, {Text: b.typLabel(o.Typ)},
			{Text: fmt.Sprint(o.Anzahl)}, {Text: o.Verantwortlich}, {Text: o.Beschreibung}})
	}
	rel := report.Tabelle{Titel: "Beziehungen", Spalten: []string{"Quelle", "Beziehung", "Ziel", "Vererbung"}, Breiten: []int{5, 3, 5, 2}, BlattName: "Beziehungen"}
	for _, e := range b.d.Beziehungen {
		bt, _ := registry.BeziehungstypByKey(e.Typ)
		v := ""
		if bt.Vererbung {
			v = "ja"
		}
		rel.Zeilen = append(rel.Zeilen, []report.Zelle{{Text: b.zielName(&e.QuelleID)}, {Text: bt.Label}, {Text: b.zielName(&e.ZielID)}, {Text: v}})
	}
	slices.SortFunc(rel.Zeilen, func(a, c []report.Zelle) int { return cmp.Compare(a[0].Text+a[2].Text, c[0].Text+c[2].Text) })

	// Per object: what it depends on and what depends on it, by layer.
	ab := report.Tabelle{Titel: "Abhängigkeiten je Zielobjekt", Spalten: []string{"Ebene", "Zielobjekt", "hängt ab von", "wird benötigt von"},
		Breiten: []int{3, 5, 7, 7}, BlattName: "Abhängigkeiten"}
	von, fuer := map[uuid.UUID][]string{}, map[uuid.UUID][]string{}
	for _, e := range b.d.Beziehungen {
		bt, _ := registry.BeziehungstypByKey(e.Typ)
		von[e.QuelleID] = append(von[e.QuelleID], b.zielName(&e.ZielID)+" ("+bt.Label+")")
		fuer[e.ZielID] = append(fuer[e.ZielID], b.zielName(&e.QuelleID)+" ("+bt.Label+")")
	}
	ohne := 0
	for _, o := range objs {
		slices.Sort(von[o.ID])
		slices.Sort(fuer[o.ID])
		z := []report.Zelle{{Text: ebeneLabel(o.Typ)}, {Text: o.Kuerzel + " " + o.Name, Fett: true},
			{Text: cmp.Or(strings.Join(von[o.ID], "\n"), "–")}, {Text: cmp.Or(strings.Join(fuer[o.ID], "\n"), "–")}}
		if len(von[o.ID]) == 0 && len(fuer[o.ID]) == 0 {
			z[1].Ton = report.TonGelb
			ohne++
		}
		ab.Zeilen = append(ab.Zeilen, z)
	}
	grafik := report.Grafik{Titel: "Abhängigkeitsgraph (durchgezogen: schutzbedarfsrelevante Vererbung, gestrichelt: sonstige Beziehung)"}
	if len(objs) <= 120 {
		grafik.SVG = b.abhaengigkeitsSVG()
		grafik.Hinweis = "Der Abhängigkeitsgraph ist im PDF-Report und als SVG (Abhängigkeiten → Export) enthalten."
	} else {
		grafik.Hinweis = "Der Abhängigkeitsgraph ist für den Report zu groß; er steht als SVG zum Download bereit (Abhängigkeiten → Export)."
	}
	abs := []string{"Vererbungsrelevante Abhängigkeiten bestimmen den Schutzbedarf nach dem Maximumprinzip."}
	if ohne > 0 {
		abs = append(abs, plural(ohne, "Ein Zielobjekt ist ohne Beziehung", "%d Zielobjekte sind ohne Beziehung")+" (gelb markiert) – bitte prüfen, ob Abhängigkeiten fehlen.")
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Informationsverbund", Absaetze: b.verbundAbsatz(), Kennzahlen: kz},
		{Titel: "Zielobjekte", Absaetze: []string{"Gleichartige Objekte sind als Gruppe mit Anzahl erfasst (bereinigte Strukturanalyse)."}, Tabellen: []report.Tabelle{tab}},
		{Titel: "Abhängigkeiten", Absaetze: abs, Grafiken: []report.Grafik{grafik}, Tabellen: []report.Tabelle{ab, rel}, Seitenumbruch: true},
	}
	if a, ok := b.netzplanAbschnitt(); ok {
		a.Absaetze = append(a.Absaetze, "Der Netzplan steht auch als draw.io-Datei zum Bearbeiten und als eigener Report mit Systemen je Netz bereit.")
		doc.Abschnitte = append(doc.Abschnitte, a)
	} else {
		doc.Abschnitte[len(doc.Abschnitte)-1].Absaetze = append(doc.Abschnitte[len(doc.Abschnitte)-1].Absaetze,
			"Ein bereinigter Netzplan entsteht, sobald Netze und IT-Systeme mit „ist angebunden an“ erfasst sind.")
	}
}

// netzplanReport is the standalone report of the bereinigte Netzplan.
func (b *reportBuilder) netzplanReport(doc *report.Dokument) {
	p := b.np
	kz := []report.Kennzahl{{Titel: "Netze / Segmente", Wert: fmt.Sprint(len(p.Netze))}, {Titel: "Systeme und Gruppen", Wert: fmt.Sprint(len(p.Knoten))}}
	n := 0
	for _, v := range p.Verbindungen {
		if v.Typ == "kommuniziert_mit" {
			n++
		}
	}
	kz = append(kz, report.Kennzahl{Titel: "Kommunikationsverbindungen", Wert: fmt.Sprint(n)})
	offen := len(p.Pruefung["externUnverschluesselt"])
	kz = append(kz, report.Kennzahl{Titel: "Extern unverschlüsselt", Wert: fmt.Sprint(offen), Ton: tonWenn(offen > 0, report.TonRot)})
	doc.Abschnitte = []report.Abschnitt{{Titel: "Übersicht", Kennzahlen: kz, Absaetze: []string{
		"Der bereinigte Netzplan nach BSI-Standard 200-2 wird aus der Strukturanalyse erzeugt: Netze und Segmente bilden Bereiche, gleichartige Komponenten sind zu Gruppen mit Anzahl zusammengefasst.",
	}}}
	if a, ok := b.netzplanAbschnitt(); ok {
		a.Seitenumbruch = false
		doc.Abschnitte = append(doc.Abschnitte, a)
	}
	sys := report.Tabelle{Titel: "Systeme und Gruppen", Spalten: []string{"Netz", "Kürzel", "System", "Typ", "Anzahl", "Raum", "weitere Netze"},
		Breiten: []int{5, 2, 5, 3, 1, 4, 5}, BlattName: "Systeme"}
	netzName := map[uuid.UUID]string{}
	for _, x := range p.Netze {
		netzName[x.ID] = strings.TrimSpace(x.Kuerzel + " " + x.Name)
	}
	for _, k := range p.Knoten {
		netz, weitere := "– (ohne Netz)", []string{}
		for i, id := range k.Netze {
			if i == 0 {
				netz = netzName[id]
			} else {
				weitere = append(weitere, netzName[id])
			}
		}
		sys.Zeilen = append(sys.Zeilen, []report.Zelle{{Text: netz}, {Text: k.Kuerzel}, {Text: k.Name, Fett: true}, {Text: b.typLabel(k.Typ)},
			{Text: fmt.Sprint(k.Anzahl)}, {Text: cmp.Or(k.Raum, "–")}, {Text: strings.Join(weitere, ", ")}})
	}
	slices.SortStableFunc(sys.Zeilen, func(x, y []report.Zelle) int { return cmp.Compare(x[0].Text, y[0].Text) })
	doc.Abschnitte = append(doc.Abschnitte, report.Abschnitt{Titel: "Systeme je Netz", Tabellen: []report.Tabelle{sys}, Seitenumbruch: true})
}

// netzplanAbschnitt renders the bereinigte Netzplan with its completeness check.
func (b *reportBuilder) netzplanAbschnitt() (report.Abschnitt, bool) {
	p := b.np
	if p == nil || len(p.Netze)+len(p.Knoten) == 0 {
		return report.Abschnitt{}, false
	}
	a := report.Abschnitt{Titel: "Bereinigter Netzplan", Seitenumbruch: true,
		Absaetze: []string{"Netze bzw. Segmente als Bereiche, gleichartige Komponenten als Gruppe mit Anzahl; rot: externe, unverschlüsselte Verbindung, gestrichelt: Anbindung an weitere Netze."}}
	g := report.Grafik{Titel: "Bereinigter Netzplan", Hinweis: "Der Netzplan ist im PDF-Report enthalten und als draw.io- bzw. SVG-Datei exportierbar (Netzplan → Export)."}
	if len(p.Knoten)+len(p.Netze) <= 150 {
		g.SVG = p.svg()
	}
	a.Grafiken = []report.Grafik{g}
	t := report.Tabelle{Titel: "Kommunikationsverbindungen", Spalten: []string{"Von", "Nach", "Protokoll", "verschlüsselt", "extern", "Beschreibung"},
		Breiten: []int{5, 5, 3, 2, 2, 5}, BlattName: "Verbindungen"}
	for _, v := range p.Verbindungen {
		if v.Typ != "kommuniziert_mit" {
			continue
		}
		vs := report.Zelle{Text: "unbekannt", Ton: report.TonGrau}
		if v.Verschluesselt != nil {
			vs = report.Zelle{Text: map[bool]string{true: "ja", false: "nein"}[*v.Verschluesselt]}
			if !*v.Verschluesselt && v.Extern {
				vs.Ton = report.TonRot
			}
		}
		t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: b.zielName(&v.Quelle)}, {Text: b.zielName(&v.Ziel)}, {Text: cmp.Or(v.Protokoll, "–")}, vs,
			{Text: map[bool]string{true: "ja", false: ""}[v.Extern]}, {Text: v.Beschreibung}})
	}
	pr := report.Tabelle{Titel: "Vollständigkeit des Netzplans", Spalten: []string{"Prüfung", "Fundstellen"}, Breiten: []int{5, 12}, BlattName: "Netzplan-Prüfung"}
	for _, k := range []struct{ key, titel string }{{"ohneNetz", "Systeme ohne Netzanbindung"}, {"ohneRaum", "Systeme ohne Raum"}, {"netzOhneSysteme", "Netze ohne Systeme oder Verbindungen"},
		{"externUnverschluesselt", "Externe Verbindungen ohne Verschlüsselung"}, {"ohneProtokoll", "Verbindungen ohne Protokollangabe"}} {
		if f := p.Pruefung[k.key]; len(f) > 0 {
			pr.Zeilen = append(pr.Zeilen, []report.Zelle{{Text: k.titel, Ton: report.TonGelb}, {Text: strings.Join(f, "\n")}})
		}
	}
	if len(t.Zeilen) > 0 {
		a.Tabellen = append(a.Tabellen, t)
	}
	if len(pr.Zeilen) > 0 {
		a.Tabellen = append(a.Tabellen, pr)
	}
	return a, true
}

var ebenen = []struct {
	kat   registry.Kategorie
	titel string
}{
	{registry.KatProzesse, "Prozesse & Informationen"}, {registry.KatAnwendungen, "Anwendungen"}, {registry.KatSysteme, "IT-Systeme"},
	{registry.KatNetze, "Netze"}, {registry.KatInfrastruktur, "Infrastruktur"}, {registry.KatOrganisation, "Organisation"},
}

func ebeneIndex(typ string) int {
	t, _ := registry.ObjekttypByKey(typ)
	for i, e := range ebenen {
		if e.kat == t.Kategorie {
			return i
		}
	}
	return len(ebenen) - 1
}

func ebeneLabel(typ string) string { return ebenen[ebeneIndex(typ)].titel }

func (b *reportBuilder) abhaengigkeitsSVG() string {
	titel := make([]string, len(ebenen))
	for i, e := range ebenen {
		titel[i] = e.titel
	}
	var kn []report.GraphKnoten
	for _, o := range b.sortedObjekte() {
		sub := b.typLabel(o.Typ)
		if o.Kuerzel != "" {
			sub = o.Kuerzel + " · " + sub
		}
		if o.Anzahl > 1 {
			sub += fmt.Sprintf(" · %d×", o.Anzahl)
		}
		kn = append(kn, report.GraphKnoten{ID: o.ID.String(), Titel: o.Name, Untertitel: sub, Ebene: ebeneIndex(o.Typ)})
	}
	var ka []report.GraphKante
	for _, e := range b.d.Beziehungen {
		bt, _ := registry.BeziehungstypByKey(e.Typ)
		ka = append(ka, report.GraphKante{Von: e.QuelleID.String(), Nach: e.ZielID.String(), Label: bt.Label, Vererbung: bt.Vererbung})
	}
	return report.AbhaengigkeitsSVG(kn, ka, titel)
}

// getAbhaengigkeitenSVG handles GET /verbuende/{id}/abhaengigkeiten.svg.
func (s *Server) getAbhaengigkeitenSVG(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.ladeVerbundDaten(r, vid)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	name := "Abhaengigkeiten_" + asciiName(d.Verbund.Name) + ".svg"
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", strings.ReplaceAll(name, " ", "_")))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + b.abhaengigkeitsSVG()))
}

func (b *reportBuilder) schutzbedarf(doc *report.Dokument) {
	gws := []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"}
	tab := report.Tabelle{Titel: "Schutzbedarf der Zielobjekte", Spalten: []string{"Kürzel", "Zielobjekt", "Vertraulichkeit", "Integrität", "Verfügbarkeit", "Methode / Herkunft", "Begründung"},
		Breiten: []int{2, 4, 2, 2, 2, 4, 6}, BlattName: "Schutzbedarf"}
	counts := map[int]int{}
	byObj := map[uuid.UUID]SchutzbedarfObjekt{}
	for _, s := range b.d.Schutzbedarf {
		byObj[s.ZielobjektID] = s
	}
	for _, o := range b.sortedObjekte() {
		s, ok := byObj[o.ID]
		if !ok {
			continue
		}
		if s.Gesamt != nil {
			counts[*s.Gesamt]++
		}
		row := []report.Zelle{{Text: o.Kuerzel}, {Text: o.Name, Fett: true}}
		var herkunft, begr []string
		for _, gw := range gws {
			w := s.Werte[gw]
			row = append(row, stufeZelle(w.Effektiv))
			label := map[string]string{"vertraulichkeit": "V", "integritaet": "I", "verfuegbarkeit": "A"}[gw]
			h := label + ": " + methodeLabel[string(w.Methode)]
			if len(w.Quellen) > 0 && w.Methode == "maximum" {
				var qs []string
				for _, q := range w.Quellen {
					if qo, ok := b.objekte[q]; ok {
						qs = append(qs, qo.Kuerzel)
					}
				}
				h += " von " + strings.Join(qs, ", ")
			}
			herkunft = append(herkunft, h)
			if w.Begruendung != "" {
				begr = append(begr, label+": "+w.Begruendung)
			}
		}
		row = append(row, report.Zelle{Text: strings.Join(herkunft, "\n")}, report.Zelle{Text: strings.Join(begr, "\n")})
		tab.Zeilen = append(tab.Zeilen, row)
	}
	var kz []report.Kennzahl
	for lvl := 4; lvl >= 1; lvl-- {
		if counts[lvl] > 0 {
			kz = append(kz, report.Kennzahl{Titel: "Schutzbedarf " + stufen[lvl].label, Wert: fmt.Sprint(counts[lvl]), Hinweis: "Zielobjekte (höchster Grundwert)", Ton: stufen[lvl].ton})
		}
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Schutzbedarfskategorien", Absaetze: []string{
			"normal: Die Schadensauswirkungen sind begrenzt und überschaubar.",
			"hoch: Die Schadensauswirkungen können beträchtlich sein.",
			"sehr hoch: Die Schadensauswirkungen können ein existenziell bedrohliches, katastrophales Ausmaß erreichen.",
			"Geschäftsprozesse und Informationen werden direkt bewertet; Anwendungen, IT-Systeme, Netze und Räume erben den Schutzbedarf nach dem Maximumprinzip. Abweichungen (Kumulations- und Verteilungseffekt) sind begründet.",
		}, Kennzahlen: kz},
		{Titel: "Schutzbedarf der Zielobjekte", Tabellen: []report.Tabelle{tab}, Seitenumbruch: true},
	}
}

func (b *reportBuilder) modellierung(doc *report.Dokument) {
	m := b.d.Modellierung
	// A.3 after BSI 200-2: which Bausteine apply to which target object.
	// Bausteine come from the requirements actually modelled (also for
	// the Verbund itself: ISMS.1, ORP …); catalogues without Bausteine
	// (Grundschutz++, NIS2 …) show the target object categories instead.
	tab := report.Tabelle{Titel: "Zuordnung je Zielobjekt", Spalten: []string{"Zielobjekt", "Bausteine", "Anforderungen", "davon MUSS", "manuell", "ausgeschlossen"},
		Breiten: []int{5, 8, 2, 2, 2, 2}, BlattName: "Modellierung"}
	bst := report.Tabelle{Titel: "Bausteine und Zielobjekte", Spalten: []string{"Baustein", "Titel", "Zielobjekte", "Anforderungen"},
		Breiten: []int{2, 5, 8, 2}, BlattName: "Bausteine"}
	excl := report.Tabelle{Titel: "Nicht anwendbare Anforderungen", Spalten: []string{"Zielobjekt", "Anforderung", "Begründung"}, Breiten: []int{4, 5, 7}, BlattName: "Ausschlüsse"}
	type bausteinZeile struct {
		ziele  []string
		anzahl int
	}
	bausteine := map[string]*bausteinZeile{}
	for _, z := range m.Ziele {
		muss, manuell := 0, 0
		jeBaustein := map[string]int{}
		for _, e := range z.Eintraege {
			a := m.Anforderungen[e.AnforderungID]
			if a.Modalverb == "MUSS" {
				muss++
			}
			if e.Grund == "manuell" {
				manuell++
			}
			if bs := bausteinVon(a.Kennung); bs != "" {
				jeBaustein[bs]++
			}
		}
		ids := make([]string, 0, len(jeBaustein))
		for bs := range jeBaustein {
			ids = append(ids, bs)
		}
		slices.SortFunc(ids, func(x, y string) int { return strings.Compare(naturalKey(x), naturalKey(y)) })
		var namen []string
		for _, bs := range ids {
			namen = append(namen, strings.TrimSpace(bs+" "+m.BausteinTitel[bs]))
			bz := bausteine[bs]
			if bz == nil {
				bz = &bausteinZeile{}
				bausteine[bs] = bz
			}
			bz.ziele = append(bz.ziele, b.zielName(z.ZielobjektID))
			bz.anzahl += jeBaustein[bs]
		}
		spalte := strings.Join(namen, ", ")
		if spalte == "" {
			// Catalogues without Bausteine: the categories of the object.
			spalte = strings.Join(z.Kategorien, ", ")
		}
		if spalte == "" && z.ZielobjektID == nil {
			spalte = "übergreifende Anforderungen"
		}
		tab.Zeilen = append(tab.Zeilen, []report.Zelle{{Text: b.zielName(z.ZielobjektID), Fett: true}, {Text: spalte},
			{Text: fmt.Sprint(len(z.Eintraege))}, {Text: fmt.Sprint(muss)}, {Text: fmt.Sprint(manuell)}, {Text: fmt.Sprint(len(z.Ausgeschlossen))}})
		for _, x := range z.Ausgeschlossen {
			a := m.Anforderungen[x.AnforderungID]
			excl.Zeilen = append(excl.Zeilen, []report.Zelle{{Text: b.zielName(z.ZielobjektID)}, {Text: a.Kennung + " " + a.Titel}, {Text: x.Begruendung}})
		}
	}
	ids := make([]string, 0, len(bausteine))
	for bs := range bausteine {
		ids = append(ids, bs)
	}
	slices.SortFunc(ids, func(x, y string) int { return strings.Compare(naturalKey(x), naturalKey(y)) })
	for _, bs := range ids {
		bz := bausteine[bs]
		bst.Zeilen = append(bst.Zeilen, []report.Zelle{{Text: bs, Fett: true}, {Text: m.BausteinTitel[bs]},
			{Text: strings.Join(bz.ziele, ", ")}, {Text: fmt.Sprint(bz.anzahl)}})
	}
	abs := []report.Abschnitt{{Titel: "Grundlagen", Absaetze: append(b.verbundAbsatz(),
		"Anforderungen werden regelbasiert über Zielobjekt-Kategorien bzw. Bausteine zugeordnet; Anforderungen für erhöhten Schutzbedarf nur bei Schutzbedarf „hoch“ oder „sehr hoch“."),
		Tabellen: []report.Tabelle{tab}}}
	if len(bst.Zeilen) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Bausteine und Zielobjekte", Tabellen: []report.Tabelle{bst}})
	}
	if len(m.NichtModelliert) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Nicht modellierte Bausteine", Absaetze: []string{strings.Join(m.NichtModelliert, ", ")}})
	}
	if len(m.OhneObjekt) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Kategorien ohne Zielobjekt", Absaetze: []string{
			"Für diese Kategorien existiert kein Zielobjekt; die Anforderungen wurden dem Informationsverbund zugeordnet: " + strings.Join(m.OhneObjekt, ", ") + "."}})
	}
	if len(excl.Zeilen) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Nicht anwendbare Anforderungen", Tabellen: []report.Tabelle{excl}})
	}
	doc.Abschnitte = abs
}

type checkZeile struct {
	ziel *uuid.UUID
	e    CheckEintrag
	a    CheckAnforderung
	u    UmsetzungDTO
	hatU bool
}

func (b *reportBuilder) zeilen(filter func(checkZeile) bool) []checkZeile {
	m := b.d.Modellierung
	var out []checkZeile
	for _, z := range m.Ziele {
		key := "verbund"
		if z.ZielobjektID != nil {
			key = z.ZielobjektID.String()
		}
		for _, e := range z.Eintraege {
			u, ok := m.Umsetzung[key+":"+e.AnforderungID.String()]
			c := checkZeile{ziel: z.ZielobjektID, e: e, a: m.Anforderungen[e.AnforderungID], u: u, hatU: ok}
			if filter == nil || filter(c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func (b *reportBuilder) check(doc *report.Dokument) {
	m := b.d.Modellierung
	tab := report.Tabelle{Titel: "IT-Grundschutz-Check", Spalten: []string{"Zielobjekt", "Kennung", "Anforderung", "Modalverb", "Status", "Umsetzung", "Nachweise", "Verantwortlich", "Termin"},
		Breiten: []int{5, 3, 7, 2, 3, 8, 4, 4, 3}, BlattName: "Check"}
	ungeprueft := 0
	for _, c := range b.zeilen(nil) {
		st := statusLabel[c.e.Status]
		termin := ""
		if c.u.Termin != nil {
			termin = *c.u.Termin
		}
		umsetzung := c.u.Beschreibung
		if c.u.Begruendung != "" {
			umsetzung = strings.TrimSpace(umsetzung + "\nBegründung: " + c.u.Begruendung)
		}
		label := st.label
		if c.hatU && c.u.UpdateHinweis != "" && c.e.Status != "offen" {
			// Taken over from another catalogue or text changed by a
			// catalogue update: not yet reviewed – say so in the evidence.
			label += " (ungeprüft)"
			ungeprueft++
		}
		tab.Zeilen = append(tab.Zeilen, []report.Zelle{{Text: b.zielName(c.ziel)}, {Text: c.a.Kennung}, {Text: c.a.Titel},
			{Text: c.a.Modalverb}, {Text: label, Ton: st.ton}, {Text: umsetzung},
			{Text: nachweisText(b.nachweise[nachweisSchluessel(c.ziel, c.e.AnforderungID)])}, {Text: c.u.Verantwortlich}, {Text: termin}})
	}
	s := m.Statistik
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Zusammenfassung", Absaetze: b.verbundAbsatz(), Kennzahlen: []report.Kennzahl{
			{Titel: "Umsetzungsgrad", Wert: fmt.Sprintf("%d %%", grad(s)), Ton: gradTon(grad(s)), Hinweis: "umgesetzt + entbehrlich, teilweise zur Hälfte"},
			{Titel: "Zugeordnete Anforderungen", Wert: fmt.Sprint(s.Gesamt)},
			{Titel: "Nicht umgesetzt", Wert: fmt.Sprint(s.Nein), Ton: tonWenn(s.Nein > 0, report.TonRot)},
			{Titel: "Noch nicht bewertet", Wert: fmt.Sprint(s.Offen), Ton: report.TonGrau},
			{Titel: "Übernommen, ungeprüft", Wert: fmt.Sprint(ungeprueft), Ton: tonWenn(ungeprueft > 0, report.TonGelb),
				Hinweis: "aus anderem Katalog oder nach Katalog-Update; erst nach Prüfung belastbar"},
		}},
		{Titel: "Umsetzungsstand je Anforderung", Tabellen: []report.Tabelle{tab}, Seitenumbruch: true},
	}
}

func (b *reportBuilder) realisierungsplan(doc *report.Dokument) {
	heute := time.Now().Format(time.DateOnly)
	rows := b.zeilen(func(c checkZeile) bool { return c.e.Status == "nein" || c.e.Status == "teilweise" })
	slices.SortFunc(rows, func(x, y checkZeile) int {
		tx, ty := "9999", "9999"
		if x.u.Termin != nil {
			tx = *x.u.Termin
		}
		if y.u.Termin != nil {
			ty = *y.u.Termin
		}
		// MUSS first within the same date, then Kennung.
		return cmp.Or(cmp.Compare(tx, ty), cmp.Compare(prioModal(x.a.Modalverb), prioModal(y.a.Modalverb)), cmp.Compare(x.a.Kennung, y.a.Kennung))
	})
	tab := report.Tabelle{Titel: "Maßnahmen", Spalten: []string{"Termin", "Zielobjekt", "Kennung", "Anforderung", "Modalverb", "Status", "Geplante Umsetzung", "Verantwortlich"},
		Breiten: []int{3, 5, 3, 7, 2, 3, 9, 4}, BlattName: "Realisierungsplan"}
	ueber, ohneVerantw, ohneTermin := 0, 0, 0
	for _, c := range rows {
		st := statusLabel[c.e.Status]
		termin := report.Zelle{Text: "ohne Termin", Ton: report.TonGrau}
		if c.u.Termin != nil {
			termin = report.Zelle{Text: *c.u.Termin}
			if *c.u.Termin < heute {
				termin.Ton = report.TonRot
				ueber++
			}
		} else {
			ohneTermin++
		}
		if c.u.Verantwortlich == "" {
			ohneVerantw++
		}
		tab.Zeilen = append(tab.Zeilen, []report.Zelle{termin, {Text: b.zielName(c.ziel)}, {Text: c.a.Kennung}, {Text: c.a.Titel},
			{Text: c.a.Modalverb}, {Text: st.label, Ton: st.ton}, {Text: c.u.Beschreibung}, {Text: c.u.Verantwortlich}})
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Übersicht", Absaetze: []string{"Der Realisierungsplan enthält alle nicht oder nur teilweise umgesetzten Anforderungen, sortiert nach Termin und Verbindlichkeit (MUSS vor SOLLTE)."},
			Kennzahlen: []report.Kennzahl{
				{Titel: "Offene Maßnahmen", Wert: fmt.Sprint(len(rows))},
				{Titel: "Überfällig", Wert: fmt.Sprint(ueber), Ton: tonWenn(ueber > 0, report.TonRot)},
				{Titel: "Ohne Termin", Wert: fmt.Sprint(ohneTermin), Ton: tonWenn(ohneTermin > 0, report.TonGelb)},
				{Titel: "Ohne Verantwortliche", Wert: fmt.Sprint(ohneVerantw), Ton: tonWenn(ohneVerantw > 0, report.TonGelb)},
			}},
		{Titel: "Maßnahmen", Tabellen: []report.Tabelle{tab}},
	}
}

func tonWenn(c bool, t report.Ton) report.Ton {
	if c {
		return t
	}
	return report.TonGruen
}

func prioModal(m string) int {
	switch m {
	case "MUSS":
		return 0
	case "SOLLTE":
		return 1
	}
	return 2
}

func (b *reportBuilder) management(doc *report.Dokument) {
	m := b.d.Modellierung
	s := m.Statistik
	g := grad(s)
	heute := time.Now().Format(time.DateOnly)
	luecken := b.zeilen(func(c checkZeile) bool { return c.e.Status == "nein" && c.a.Modalverb == "MUSS" })
	ueber := b.zeilen(func(c checkZeile) bool {
		return (c.e.Status == "nein" || c.e.Status == "teilweise") && c.u.Termin != nil && *c.u.Termin < heute
	})
	sehrHoch := 0
	for _, o := range b.d.Schutzbedarf {
		if o.Gesamt != nil && *o.Gesamt == 4 {
			sehrHoch++
		}
	}

	// Implementation per area (top level group), largest first.
	type bereich struct {
		titel string
		stat  CheckStatistik
	}
	byB := map[string]*bereich{}
	for _, c := range b.zeilen(nil) {
		key := c.a.Bereich + " " + c.a.BereichTitel
		if strings.TrimSpace(key) == "" {
			key = "Sonstige"
		}
		if byB[key] == nil {
			byB[key] = &bereich{titel: key}
		}
		byB[key].stat.add(c.e.Status)
	}
	var bs []*bereich
	for _, x := range byB {
		bs = append(bs, x)
	}
	slices.SortFunc(bs, func(x, y *bereich) int {
		return cmp.Or(cmp.Compare(grad(x.stat), grad(y.stat)), cmp.Compare(x.titel, y.titel))
	})
	var balken []report.Balken
	for _, x := range bs[:min(len(bs), 15)] {
		balken = append(balken, statusBalken(fmt.Sprintf("%s (%d)", x.titel, x.stat.Gesamt), x.stat))
	}
	bereichTab := report.Tabelle{Titel: "Kennzahlen nach Bereichen", BlattName: "Bereiche", NurDaten: true,
		Spalten: []string{"Bereich", "Anforderungen", "umgesetzt", "teilweise", "nicht umgesetzt", "entbehrlich", "offen", "Umsetzungsgrad"},
		Breiten: []int{6, 2, 2, 2, 2, 2, 2, 2}}
	for _, x := range bs {
		g := grad(x.stat)
		bereichTab.Zeilen = append(bereichTab.Zeilen, []report.Zelle{{Text: x.titel}, {Text: fmt.Sprint(x.stat.Gesamt)}, {Text: fmt.Sprint(x.stat.Ja)},
			{Text: fmt.Sprint(x.stat.Teilweise)}, {Text: fmt.Sprint(x.stat.Nein)}, {Text: fmt.Sprint(x.stat.Entbehrlich)}, {Text: fmt.Sprint(x.stat.Offen)},
			{Text: fmt.Sprintf("%d %%", g), Ton: gradTon(g)}})
	}

	fazit := fmt.Sprintf("Der Informationsverbund „%s“ umfasst %d Zielobjekte mit %d zugeordneten Anforderungen. Der Umsetzungsgrad liegt bei %d %%.",
		b.d.Verbund.Name, len(b.d.Objekte), s.Gesamt, g)
	if len(luecken) > 0 {
		fazit += plural(len(luecken), " 1 verbindliche Anforderung (MUSS) ist nicht umgesetzt und sollte priorisiert werden.",
			" %d verbindliche Anforderungen (MUSS) sind nicht umgesetzt und sollten priorisiert werden.")
	}
	if len(ueber) > 0 {
		fazit += plural(len(ueber), " 1 Maßnahme hat ihren Termin überschritten.", " %d Maßnahmen haben ihren Termin überschritten.")
	}
	if s.Offen > 0 {
		fazit += plural(s.Offen, " 1 Anforderung ist noch nicht bewertet.", " %d Anforderungen sind noch nicht bewertet.")
	}

	gap := report.Tabelle{Titel: "Wesentliche Lücken (MUSS, nicht umgesetzt)", Spalten: []string{"Kennung", "Anforderung", "Zielobjekt", "Verantwortlich", "Termin"},
		Breiten: []int{2, 6, 4, 3, 2}, BlattName: "Lücken"}
	for _, c := range luecken[:min(len(luecken), 25)] {
		t := ""
		if c.u.Termin != nil {
			t = *c.u.Termin
		}
		gap.Zeilen = append(gap.Zeilen, []report.Zelle{{Text: c.a.Kennung}, {Text: c.a.Titel}, {Text: b.zielName(c.ziel)}, {Text: c.u.Verantwortlich}, {Text: t}})
	}
	abs := []report.Abschnitt{
		{Titel: "Lagebild", Absaetze: []string{fazit}, Kennzahlen: []report.Kennzahl{
			{Titel: "Umsetzungsgrad", Wert: fmt.Sprintf("%d %%", g), Ton: gradTon(g)},
			{Titel: "MUSS nicht umgesetzt", Wert: fmt.Sprint(len(luecken)), Ton: tonWenn(len(luecken) > 0, report.TonRot)},
			{Titel: "Überfällige Maßnahmen", Wert: fmt.Sprint(len(ueber)), Ton: tonWenn(len(ueber) > 0, report.TonOrange)},
			{Titel: "Objekte „sehr hoch“", Wert: fmt.Sprint(sehrHoch), Hinweis: "Schutzbedarf"},
		}},
		{Titel: "Umsetzung nach Bereichen", Absaetze: []string{"Bereiche mit dem niedrigsten Umsetzungsgrad zuerst (grün umgesetzt, blau entbehrlich, gelb teilweise, rot nicht umgesetzt)."},
			Balken: balken, Tabellen: []report.Tabelle{bereichTab}},
	}
	if st := b.letzterStand; st != nil {
		k := st.Kennzahlen
		datum := st.ErstelltAm.Format("02.01.2006")
		satz := fmt.Sprintf("Seit dem Stand „%s“ vom %s ist der Umsetzungsgrad unverändert bei %d %%.", st.Titel, datum, g)
		switch {
		case g > k.Umsetzungsgrad:
			satz = fmt.Sprintf("Seit dem Stand „%s“ vom %s ist der Umsetzungsgrad von %d %% auf %d %% gestiegen.", st.Titel, datum, k.Umsetzungsgrad, g)
		case g < k.Umsetzungsgrad:
			satz = fmt.Sprintf("Seit dem Stand „%s“ vom %s ist der Umsetzungsgrad von %d %% auf %d %% gesunken.", st.Titel, datum, k.Umsetzungsgrad, g)
		}
		zeile := func(titel string, vorher, jetzt int) []report.Zelle {
			d := jetzt - vorher
			txt := "±0"
			if d > 0 {
				txt = fmt.Sprintf("+%d", d)
			} else if d < 0 {
				txt = fmt.Sprint(d)
			}
			return []report.Zelle{{Text: titel}, {Text: fmt.Sprint(vorher)}, {Text: fmt.Sprint(jetzt)}, {Text: txt}}
		}
		trend := report.Tabelle{Titel: "Entwicklung seit dem letzten Stand", Spalten: []string{"Kennzahl", "Ausgangsstand", "heute", "Veränderung"},
			Breiten: []int{6, 3, 3, 3}, BlattName: "Trend", Zeilen: [][]report.Zelle{
				zeile("Umsetzungsgrad (%)", k.Umsetzungsgrad, g),
				zeile("MUSS nicht umgesetzt", k.MussNichtUmgesetzt, len(luecken)),
				zeile("noch nicht bewertet", k.Check.Offen, s.Offen),
				zeile("Objekte mit Schutzbedarf „sehr hoch“", k.SehrHoherSchutzbedarf, sehrHoch),
			}}
		abs = append(abs, report.Abschnitt{Titel: "Entwicklung seit dem letzten Stand",
			Absaetze: []string{satz}, Tabellen: []report.Tabelle{trend}})
	}
	if len(gap.Zeilen) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Entscheidungsbedarf", Absaetze: []string{"Die folgenden verbindlichen Anforderungen sind nicht umgesetzt. Die Leitung entscheidet über Ressourcen oder die bewusste Übernahme des Risikos."}, Tabellen: []report.Tabelle{gap}})
	}
	doc.Abschnitte = abs
}

func plural(n int, eins, mehrere string) string {
	if n == 1 {
		return eins
	}
	return fmt.Sprintf(mehrere, n)
}
