package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Stände of a Verbund: the complete Basalt archive at a moment (e.g.
// "Stand Zertifizierungsaudit 2027") with key figures for trends, frozen
// and comparable with each other or with today. The archive is the same
// lossless format as the export, so a Stand can be downloaded and imported
// as a Verbund of its own. Only people with full access to the Verbund
// (all Regelwerke) take or read Stände: the archive holds everything.

const (
	standFormat = 1
	// maxStandGroesse bounds the uncompressed archive of a Stand.
	maxStandGroesse = 64 << 20
)

// StandKennzahlen are stored with every Stand (trend without unpacking).
type StandKennzahlen struct {
	Zielobjekte           int            `json:"zielobjekte"`
	Beziehungen           int            `json:"beziehungen"`
	Check                 CheckStatistik `json:"check"`
	Umsetzungsgrad        int            `json:"umsetzungsgrad"`
	MussNichtUmgesetzt    int            `json:"mussNichtUmgesetzt"`
	SehrHoherSchutzbedarf int            `json:"sehrHoherSchutzbedarf"`
	Risiken               int            `json:"risiken"`
	RisikenJeBehandlung   map[string]int `json:"risikenJeBehandlung"`
	OffeneFeststellungen  int            `json:"offeneFeststellungen"`
}

func standKennzahlen(d *VerbundDaten, a *Archiv, offeneFeststellungen int) StandKennzahlen {
	m := d.Modellierung
	k := StandKennzahlen{Zielobjekte: len(d.Objekte), Beziehungen: len(d.Beziehungen), Check: m.Statistik,
		Umsetzungsgrad: grad(m.Statistik), Risiken: len(a.Risiken), RisikenJeBehandlung: map[string]int{},
		OffeneFeststellungen: offeneFeststellungen}
	for _, z := range m.Ziele {
		for _, e := range z.Eintraege {
			if e.Status == "nein" && m.Anforderungen[e.AnforderungID].Modalverb == "MUSS" {
				k.MussNichtUmgesetzt++
			}
		}
	}
	for _, o := range d.Schutzbedarf {
		if o.Gesamt != nil && *o.Gesamt == 4 {
			k.SehrHoherSchutzbedarf++
		}
	}
	for _, r := range a.Risiken {
		k.RisikenJeBehandlung[cmpOr(r.Behandlung, "offen")]++
	}
	return k
}

type StandDTO struct {
	ID            uuid.UUID       `json:"id"`
	Titel         string          `json:"titel"`
	Anlass        string          `json:"anlass"`
	AuditID       *uuid.UUID      `json:"auditId"`
	InhaltSha256  string          `json:"inhaltSha256"`
	InhaltGroesse int32           `json:"inhaltGroesse"`
	KetteLetzteID *int64          `json:"ketteLetzteId"`
	Kennzahlen    StandKennzahlen `json:"kennzahlen"`
	ErstelltVon   string          `json:"erstelltVon"`
	ErstelltAm    time.Time       `json:"erstelltAm"`
}

func toStandDTO(s db.VerbundStand) StandDTO {
	out := StandDTO{ID: s.ID, Titel: s.Titel, Anlass: s.Anlass, AuditID: uuidPtr(s.AuditID), InhaltSha256: s.InhaltSha256,
		InhaltGroesse: s.InhaltGroesse, ErstelltVon: s.ErstelltVon, ErstelltAm: s.ErstelltAm}
	if s.KetteLetzteID.Valid {
		out.KetteLetzteID = &s.KetteLetzteID.Int64
	}
	_ = json.Unmarshal(s.Kennzahlen, &out.Kennzahlen)
	return out
}

func (s *Server) listStaende(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	out := []StandDTO{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.ListVerbundStaende(r.Context(), db.ListVerbundStaendeParams{TenantID: sc.TenantID, VerbundID: vid})
		for _, x := range rows {
			out = append(out, toStandDTO(x))
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// aktuellerStand exports the Verbund as it is now, with its key figures.
func aktuellerStand(r *http.Request, q db.Querier, vid uuid.UUID) (*Archiv, StandKennzahlen, error) {
	a, err := exportArchiv(r, q, vid)
	if err != nil {
		return nil, StandKennzahlen{}, err
	}
	// A Stand records the state of the ISMS, not the discussion about it.
	a.Kommentare = nil
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, StandKennzahlen{}, err
	}
	offen, err := q.OffeneFeststellungenImVerbund(r.Context(), db.OffeneFeststellungenImVerbundParams{TenantID: scope(r).TenantID, VerbundID: vid})
	if err != nil {
		return nil, StandKennzahlen{}, err
	}
	return a, standKennzahlen(d, a, int(offen)), nil
}

var errStandZuGross = errors.New("Der Stand ist zu groß")

// vergleichPlaetze bounds concurrent comparisons (memory).
var vergleichPlaetze = make(chan struct{}, 2)

// createStand handles POST /verbuende/{id}/staende.
func (s *Server) createStand(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Titel   string     `json:"titel"`
		Anlass  string     `json:"anlass"`
		AuditID *uuid.UUID `json:"auditId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Titel, in.Anlass = strings.TrimSpace(in.Titel), strings.TrimSpace(in.Anlass)
	if in.Titel == "" || utf8.RuneCountInString(in.Titel) > 200 || utf8.RuneCountInString(in.Anlass) > 2000 {
		writeProblem(w, http.StatusUnprocessableEntity, "Titel (1–200 Zeichen) angeben, Anlass höchstens 2000 Zeichen")
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Stand festgehalten: "+in.Titel, maxReasonLen)
	var st db.VerbundStand
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if in.AuditID != nil {
			a, err := q.GetAuditVorhaben(r.Context(), db.GetAuditVorhabenParams{TenantID: sc.TenantID, ID: *in.AuditID})
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.VerbundID != vid) {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Das Audit gehört nicht zu diesem Informationsverbund"}
			}
			if err != nil {
				return err
			}
		}
		a, k, err := aktuellerStand(r, q, vid)
		if err != nil {
			return err
		}
		inhalt, err := json.Marshal(a)
		if err != nil {
			return err
		}
		if len(inhalt) > maxStandGroesse {
			return errStandZuGross
		}
		var gz bytes.Buffer
		zw := gzip.NewWriter(&gz)
		if _, err := zw.Write(inhalt); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		kz, err := json.Marshal(k)
		if err != nil {
			return err
		}
		summe := sha256.Sum256(inhalt)
		par := db.CreateVerbundStandParams{TenantID: sc.TenantID, VerbundID: vid, Titel: in.Titel, Anlass: in.Anlass,
			AuditID: optUUID(in.AuditID), FormatVersion: standFormat, InhaltSha256: hex.EncodeToString(summe[:]),
			InhaltGroesse: int32(len(inhalt)), Kennzahlen: kz, ErstelltVon: sc.Username}
		// Position of the audit chain: the Stand belongs to this history (a
		// lower bound: transactions running in parallel may add later).
		if kopf, err := q.GetAuditKopf(r.Context(), sc.TenantID); err == nil {
			par.KetteLetzteID = pgtype.Int8{Int64: kopf.LetzteID, Valid: true}
			par.KetteHash = pgtype.Text{String: hex.EncodeToString(kopf.Hash), Valid: true}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if st, err = q.CreateVerbundStand(r.Context(), par); err != nil {
			return err
		}
		return q.CreateVerbundStandInhalt(r.Context(), db.CreateVerbundStandInhaltParams{StandID: st.ID, TenantID: sc.TenantID, Archiv: gz.Bytes()})
	})
	var vf verfolgungFehler
	switch {
	case errors.As(err, &vf):
		writeProblem(w, vf.status, vf.text)
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errStandZuGross):
		writeProblem(w, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, toStandDTO(st))
	}
}

// ladeStand reads a Stand with its archive (JSON as stored, unpacked).
func ladeStand(r *http.Request, q db.Querier, vid, sid uuid.UUID) (db.VerbundStand, []byte, error) {
	sc := scope(r)
	st, err := q.GetVerbundStand(r.Context(), db.GetVerbundStandParams{TenantID: sc.TenantID, VerbundID: vid, ID: sid})
	if err != nil {
		return st, nil, err
	}
	gz, err := q.GetVerbundStandInhalt(r.Context(), db.GetVerbundStandInhaltParams{TenantID: sc.TenantID, StandID: sid})
	if err != nil {
		return st, nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return st, nil, err
	}
	inhalt, err := io.ReadAll(io.LimitReader(zr, maxStandGroesse+1))
	if err != nil {
		return st, nil, err
	}
	if summe := sha256.Sum256(inhalt); hex.EncodeToString(summe[:]) != st.InhaltSha256 {
		return st, nil, fmt.Errorf("stand %s: content does not match its checksum", sid)
	}
	return st, inhalt, nil
}

func standID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "stand not found")
		return uuid.Nil, false
	}
	return id, true
}

// getStandArchiv handles GET /verbuende/{id}/staende/{sid}/archiv: the
// Basalt archive of the Stand, byte for byte as checksummed.
func (s *Server) getStandArchiv(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := standID(w, r, "sid")
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = "Export eines Stands"
	var st db.VerbundStand
	var inhalt []byte
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		if st, inhalt, err = ladeStand(r, q, vid, sid); err != nil {
			return err
		}
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		// The whole Verbund (as it was) leaves the tool: record it.
		return q.CreateVerbundWeitergabe(r.Context(), db.CreateVerbundWeitergabeParams{TenantID: sc.TenantID, VerbundID: vid,
			VerbundName: truncateRunes(v.Name, 200), Art: "export", Umfang: truncateRunes("Stand: "+st.Titel, 100), CreatedBy: sc.Username})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "stand not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		name := fmt.Sprintf("%s - Basalt-Archiv - %s.json", st.Titel, st.ErstelltAm.Format("2006-01-02"))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
		_, _ = w.Write(inhalt)
	}
}

// StandSeite is one side of a comparison.
type StandSeite struct {
	ID         *uuid.UUID      `json:"id"` // nil = today
	Titel      string          `json:"titel"`
	Zeitpunkt  time.Time       `json:"zeitpunkt"`
	Kennzahlen StandKennzahlen `json:"kennzahlen"`
}

type StandVergleich struct {
	Von StandSeite `json:"von"`
	Bis StandSeite `json:"bis"`
	ArchivVergleich
}

// vergleichSeite loads a side: a Stand id or "aktuell".
func vergleichSeite(r *http.Request, q db.Querier, vid uuid.UUID, wert string) (StandSeite, *Archiv, error) {
	if wert == "aktuell" {
		a, k, err := aktuellerStand(r, q, vid)
		if err != nil {
			return StandSeite{}, nil, err
		}
		return StandSeite{Titel: "heute", Zeitpunkt: time.Now(), Kennzahlen: k}, a, nil
	}
	sid, err := uuid.Parse(wert)
	if err != nil {
		return StandSeite{}, nil, pgx.ErrNoRows
	}
	st, inhalt, err := ladeStand(r, q, vid, sid)
	if err != nil {
		return StandSeite{}, nil, err
	}
	var a Archiv
	if err := json.Unmarshal(inhalt, &a); err != nil {
		return StandSeite{}, nil, err
	}
	d := toStandDTO(st)
	return StandSeite{ID: &d.ID, Titel: d.Titel, Zeitpunkt: d.ErstelltAm, Kennzahlen: d.Kennzahlen}, &a, nil
}

func (s *Server) standVergleich(w http.ResponseWriter, r *http.Request) (StandVergleich, bool) {
	vid, ok := pathID(w, r)
	if !ok {
		return StandVergleich{}, false
	}
	von, bis := r.URL.Query().Get("von"), cmpOr(r.URL.Query().Get("bis"), "aktuell")
	if von == "aktuell" {
		writeProblem(w, http.StatusUnprocessableEntity, "Der Ausgangsstand ist ein festgehaltener Stand")
		return StandVergleich{}, false
	}
	// Each side may unpack a large archive: only a few comparisons at once.
	select {
	case vergleichPlaetze <- struct{}{}:
		defer func() { <-vergleichPlaetze }()
	case <-r.Context().Done():
		return StandVergleich{}, false
	}
	var out StandVergleich
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		v, alt, err := vergleichSeite(r, q, vid, von)
		if err != nil {
			return err
		}
		b, neu, err := vergleichSeite(r, q, vid, bis)
		if err != nil {
			return err
		}
		out = StandVergleich{Von: v, Bis: b, ArchivVergleich: vergleicheArchive(alt, neu)}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "stand not found")
		return out, false
	case err != nil:
		s.internalError(w, r, err)
		return out, false
	}
	return out, true
}

// getStandVergleich handles GET /verbuende/{id}/staende/vergleich?von=&bis=
// (a Stand id or "aktuell").
func (s *Server) getStandVergleich(w http.ResponseWriter, r *http.Request) {
	if v, ok := s.standVergleich(w, r); ok {
		writeJSON(w, http.StatusOK, v)
	}
}

// getStandVergleichReport handles GET …/staende/vergleich/report?format=.
func (s *Server) getStandVergleichReport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	ctype, okFormat := reportFormate[format]
	if !okFormat {
		writeProblem(w, http.StatusNotFound, "unknown format")
		return
	}
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	v, ok := s.standVergleich(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var branding report.Branding
	var verbund string
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		vb, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		verbund = vb.Name
		branding, err = reportBranding(r, q, sc.TenantID, vid)
		return err
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	doc := standVergleichDokument(v, verbund, sc.ActorName, branding)
	s.sendeDokument(w, r, doc, format, ctype, "stand", "vergleich", vid)
}

func seitenTitel(s StandSeite) string {
	return s.Titel + ", " + s.Zeitpunkt.Format("02.01.2006")
}

func standVergleichDokument(v StandVergleich, verbund, von string, b report.Branding) *report.Dokument {
	doc := &report.Dokument{Titel: "Vergleich der Stände", Verbund: verbund, Erstellt: time.Now(), ErstelltVon: von, Branding: b}
	a, n := v.Von.Kennzahlen, v.Bis.Kennzahlen
	diff := func(x, y int) report.Zelle {
		d := y - x
		switch {
		case d > 0:
			return report.Zelle{Text: fmt.Sprintf("+%d", d)}
		case d < 0:
			return report.Zelle{Text: fmt.Sprint(d)}
		}
		return report.Zelle{Text: "±0"}
	}
	zeile := func(titel string, x, y int) []report.Zelle {
		return []report.Zelle{{Text: titel}, {Text: fmt.Sprint(x)}, {Text: fmt.Sprint(y)}, diff(x, y)}
	}
	kz := report.Tabelle{Titel: "Kennzahlen", Spalten: []string{"Kennzahl", "Ausgangsstand", "Vergleichsstand", "Veränderung"},
		Breiten: []int{6, 4, 4, 3}, BlattName: "Kennzahlen", Zeilen: [][]report.Zelle{
			zeile("Umsetzungsgrad (%)", a.Umsetzungsgrad, n.Umsetzungsgrad),
			zeile("Anforderungen", a.Check.Gesamt, n.Check.Gesamt),
			zeile("umgesetzt", a.Check.Ja, n.Check.Ja),
			zeile("teilweise", a.Check.Teilweise, n.Check.Teilweise),
			zeile("nicht umgesetzt", a.Check.Nein, n.Check.Nein),
			zeile("noch nicht bewertet", a.Check.Offen, n.Check.Offen),
			zeile("MUSS nicht umgesetzt", a.MussNichtUmgesetzt, n.MussNichtUmgesetzt),
			zeile("Zielobjekte", a.Zielobjekte, n.Zielobjekte),
			zeile("Objekte mit Schutzbedarf „sehr hoch“", a.SehrHoherSchutzbedarf, n.SehrHoherSchutzbedarf),
			zeile("Risiken", a.Risiken, n.Risiken),
			zeile("Offene Audit-Feststellungen", a.OffeneFeststellungen, n.OffeneFeststellungen),
		}}
	fazit := fmt.Sprintf("Vergleich von „%s“ mit „%s“. Der Umsetzungsgrad hat sich von %d %% auf %d %% verändert.",
		seitenTitel(v.Von), seitenTitel(v.Bis), a.Umsetzungsgrad, n.Umsetzungsgrad)
	if v.Bis.ID == nil {
		fazit = fmt.Sprintf("Vergleich von „%s“ mit dem heutigen Stand. Der Umsetzungsgrad hat sich von %d %% auf %d %% verändert.",
			seitenTitel(v.Von), a.Umsetzungsgrad, n.Umsetzungsgrad)
	}
	abs := []report.Abschnitt{{Titel: "Überblick", Absaetze: []string{fazit}, Kennzahlen: []report.Kennzahl{
		{Titel: "Umsetzungsgrad", Wert: fmt.Sprintf("%d %%", n.Umsetzungsgrad), Ton: gradTon(n.Umsetzungsgrad),
			Hinweis: fmt.Sprintf("vorher %d %%", a.Umsetzungsgrad)},
		{Titel: "Geänderte Umsetzungen", Wert: fmt.Sprint(v.Anzahl["umsetzung"])},
		{Titel: "Neue Zielobjekte", Wert: fmt.Sprint(v.Anzahl["objekteNeu"])},
		{Titel: "Neue Risiken", Wert: fmt.Sprint(v.Anzahl["risikenNeu"])},
	}, Tabellen: []report.Tabelle{kz}}}
	aenderungen := func(titel, blatt string, xs []Aenderung, gesamt int) {
		if len(xs) == 0 {
			return
		}
		t := report.Tabelle{Titel: titel, Spalten: []string{"Zielobjekt", "Was", "vorher", "nachher"}, Breiten: []int{5, 5, 3, 3}, BlattName: blatt}
		for _, x := range xs {
			t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: x.Objekt}, {Text: x.Was}, {Text: x.Vorher}, {Text: x.Nachher}})
		}
		var absaetze []string
		if gesamt > len(xs) {
			absaetze = []string{fmt.Sprintf("Die ersten %d von %d Änderungen.", len(xs), gesamt)}
		}
		abs = append(abs, report.Abschnitt{Titel: titel, Absaetze: absaetze, Tabellen: []report.Tabelle{t}})
	}
	liste := func(titel string, xs []string) string {
		if len(xs) == 0 {
			return ""
		}
		return titel + ": " + strings.Join(xs, ", ") + "."
	}
	var struktur []string
	for _, s := range []string{liste("Neu", v.ObjekteNeu), liste("Entfernt", v.ObjekteEntfernt)} {
		if s != "" {
			struktur = append(struktur, s)
		}
	}
	if len(struktur) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Zielobjekte", Absaetze: struktur})
	}
	aenderungen("Geänderte Zielobjekte", "Objekte", v.ObjekteGeaendert, v.Anzahl["objekteGeaendert"])
	aenderungen("Schutzbedarf", "Schutzbedarf", v.Schutzbedarf, v.Anzahl["schutzbedarf"])
	aenderungen("Umsetzung", "Umsetzung", v.Umsetzung, v.Anzahl["umsetzung"])
	var risiken []string
	for _, s := range []string{liste("Neue Risiken", v.RisikenNeu), liste("Entfallene Risiken", v.RisikenEntfernt)} {
		if s != "" {
			risiken = append(risiken, s)
		}
	}
	if len(risiken) > 0 {
		abs = append(abs, report.Abschnitt{Titel: "Risiken", Absaetze: risiken})
	}
	aenderungen("Geänderte Risiken", "Risiken", v.RisikenGeaendert, v.Anzahl["risikenGeaendert"])
	doc.Abschnitte = abs
	return doc
}
