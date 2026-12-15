package httpapi

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Audit preparation: an audit of a Verbund with checkpoints taken from the
// modelling (all or a random sample), the readiness of each checkpoint
// (implementation status, evidence) and, during the audit, result, finding
// and corrective action.

var (
	auditArten = map[string]string{
		"intern": "Internes Audit", "zertifizierung": "Zertifizierungsaudit", "ueberwachung": "Überwachungsaudit",
		"rezertifizierung": "Re-Zertifizierungsaudit", "extern": "Externes Audit", "lieferant": "Lieferantenaudit",
		"tisax": "TISAX-Assessment",
	}
	auditStatus = map[string]string{
		"planung": "Planung", "vorbereitung": "Vorbereitung", "durchfuehrung": "Durchführung", "abgeschlossen": "Abgeschlossen",
	}
	auditErgebnisse = map[string]string{
		"offen": "nicht geprüft", "konform": "konform", "hinweis": "Hinweis/Empfehlung",
		"nebenabweichung": "Nebenabweichung", "hauptabweichung": "Hauptabweichung", "nicht_anwendbar": "nicht anwendbar",
	}
	vorbereitungTexte = map[string]string{
		"bereit": "bereit", "nachweis_fehlt": "Nachweis fehlt", "luecke": "nicht umgesetzt",
	}
)

const maxPruefpunkte = 5000

var errNurAuditseite = errors.New("result and finding are recorded by the audit side")

type AuditDTO struct {
	ID           uuid.UUID  `json:"id"`
	VerbundID    uuid.UUID  `json:"verbundId"`
	Titel        string     `json:"titel"`
	Art          string     `json:"art"`
	KatalogID    *uuid.UUID `json:"katalogId"`
	Beginn       *string    `json:"beginn"`
	Ende         *string    `json:"ende"`
	Auditor      string     `json:"auditor"`
	Umfang       string     `json:"umfang"`
	Status       string     `json:"status"`
	Version      int32      `json:"version"`
	CreatedBy    string     `json:"createdBy"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	Pruefpunkte  int32      `json:"pruefpunkte"`
	Abweichungen int32      `json:"abweichungen"`
	// OffeneFeststellungen: findings not closed yet (follow-up).
	OffeneFeststellungen int32 `json:"offeneFeststellungen"`
}

func toAuditDTO(a db.AuditVorhaben) AuditDTO {
	return AuditDTO{ID: a.ID, VerbundID: a.VerbundID, Titel: a.Titel, Art: a.Art, KatalogID: uuidPtr(a.KatalogID),
		Beginn: dateStr(a.Beginn), Ende: dateStr(a.Ende), Auditor: a.Auditor, Umfang: a.Umfang, Status: a.Status,
		Version: a.Version, CreatedBy: a.CreatedBy, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
}

type PruefpunktDTO struct {
	ID             uuid.UUID  `json:"id"`
	ZielobjektID   *uuid.UUID `json:"zielobjektId"`
	AnforderungID  uuid.UUID  `json:"anforderungId"`
	Stichprobe     bool       `json:"stichprobe"`
	Ergebnis       string     `json:"ergebnis"`
	Feststellung   string     `json:"feststellung"`
	Massnahme      string     `json:"massnahme"`
	Verantwortlich string     `json:"verantwortlich"`
	Termin         *string    `json:"termin"`
	Version        int32      `json:"version"`
	UpdatedBy      string     `json:"updatedBy"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	Verfolgung
	// Readiness, derived from the Check.
	Umsetzung    string `json:"umsetzung"`    // implementation status
	Nachweise    int32  `json:"nachweise"`    // number of evidence files
	Vorbereitung string `json:"vorbereitung"` // bereit | nachweis_fehlt | luecke
}

type AuditObjekt struct {
	Kuerzel string `json:"kuerzel"`
	Name    string `json:"name"`
}

type AuditBereitschaft struct {
	Gesamt        int            `json:"gesamt"`
	Bereit        int            `json:"bereit"`
	NachweisFehlt int            `json:"nachweisFehlt"`
	Luecke        int            `json:"luecke"`
	Ergebnisse    map[string]int `json:"ergebnisse"`
}

type AuditDetail struct {
	Audit         AuditDTO                       `json:"audit"`
	Pruefpunkte   []PruefpunktDTO                `json:"pruefpunkte"`
	Anforderungen map[uuid.UUID]CheckAnforderung `json:"anforderungen"`
	Objekte       map[uuid.UUID]AuditObjekt      `json:"objekte"`
	Bereitschaft  AuditBereitschaft              `json:"bereitschaft"`
}

// Auswahl selects the checkpoints taken from the modelling.
type Auswahl struct {
	Modus        string      `json:"modus"`        // alle | stichprobe | keine
	Anzahl       int         `json:"anzahl"`       // sample size
	NurUmgesetzt bool        `json:"nurUmgesetzt"` // only implemented (ja/teilweise)
	Zielobjekte  []uuid.UUID `json:"zielobjekte"`  // empty = all
}

type auditInput struct {
	Titel     string     `json:"titel"`
	Art       string     `json:"art"`
	KatalogID *uuid.UUID `json:"katalogId"`
	Beginn    *string    `json:"beginn"`
	Ende      *string    `json:"ende"`
	Auditor   string     `json:"auditor"`
	Umfang    string     `json:"umfang"`
	Status    string     `json:"status"`
	Version   int32      `json:"version"`
	Auswahl   *Auswahl   `json:"auswahl"`
}

func (in *auditInput) pruefen() (beginn, ende pgtype.Date, msg string) {
	in.Titel, in.Auditor, in.Umfang = strings.TrimSpace(in.Titel), strings.TrimSpace(in.Auditor), strings.TrimSpace(in.Umfang)
	if in.Art == "" {
		in.Art = "intern"
	}
	if in.Status == "" {
		in.Status = "planung"
	}
	var err error
	switch {
	case in.Titel == "" || utf8.RuneCountInString(in.Titel) > 200:
		return beginn, ende, "titel must be 1-200 characters"
	case auditArten[in.Art] == "":
		return beginn, ende, "unknown art"
	case auditStatus[in.Status] == "":
		return beginn, ende, "unknown status"
	case utf8.RuneCountInString(in.Auditor) > 200 || utf8.RuneCountInString(in.Umfang) > 4000:
		return beginn, ende, "text too long"
	}
	if beginn, err = parseDate(in.Beginn); err != nil {
		return beginn, ende, "beginn must be YYYY-MM-DD"
	}
	if ende, err = parseDate(in.Ende); err != nil {
		return beginn, ende, "ende must be YYYY-MM-DD"
	}
	if beginn.Valid && ende.Valid && ende.Time.Before(beginn.Time) {
		return beginn, ende, "ende must not be before beginn"
	}
	return beginn, ende, ""
}

type pruefpaar struct {
	ziel pgtype.UUID
	anf  uuid.UUID
}

// waehlePruefpunkte returns the checkpoints for a selection from the
// modelling of the Verbund, limited to the audit's catalogue.
func waehlePruefpunkte(m ModellierungResponse, katalog *uuid.UUID, a Auswahl) ([]pruefpaar, error) {
	if a.Modus == "" || a.Modus == "keine" {
		return nil, nil
	}
	if a.Modus != "alle" && a.Modus != "stichprobe" {
		return nil, errors.New("auswahl.modus must be alle, stichprobe or keine")
	}
	nurZiele := map[uuid.UUID]bool{}
	for _, z := range a.Zielobjekte {
		nurZiele[z] = true
	}
	var paare []pruefpaar
	for _, z := range m.Ziele {
		if len(nurZiele) > 0 && (z.ZielobjektID == nil || !nurZiele[*z.ZielobjektID]) {
			continue
		}
		ziel := optUUID(z.ZielobjektID)
		for _, e := range z.Eintraege {
			if katalog != nil && m.Anforderungen[e.AnforderungID].KatalogID != *katalog {
				continue
			}
			if a.NurUmgesetzt && e.Status != "ja" && e.Status != "teilweise" {
				continue
			}
			paare = append(paare, pruefpaar{ziel, e.AnforderungID})
		}
	}
	if a.Modus == "stichprobe" {
		if a.Anzahl < 1 || a.Anzahl > 500 {
			return nil, errors.New("auswahl.anzahl must be 1-500")
		}
		// Fisher-Yates with a cryptographic source: the auditee cannot
		// predict the sample.
		for i := len(paare) - 1; i > 0; i-- {
			j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
			if err != nil {
				return nil, err
			}
			paare[i], paare[j.Int64()] = paare[j.Int64()], paare[i]
		}
		if len(paare) > a.Anzahl {
			paare = paare[:a.Anzahl]
		}
	}
	if len(paare) > maxPruefpunkte {
		return nil, fmt.Errorf("at most %d checkpoints per audit; choose a sample or a catalogue", maxPruefpunkte)
	}
	return paare, nil
}

func katalogImVerbund(m ModellierungResponse, id *uuid.UUID) bool {
	if id == nil {
		return true
	}
	for _, k := range m.Kataloge {
		if k.ID == *id {
			return true
		}
	}
	return false
}

func (s *Server) listAuditVorhaben(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	out := []AuditDTO{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		rows, err := q.ListAuditVorhaben(r.Context(), db.ListAuditVorhabenParams{TenantID: sc.TenantID, VerbundID: vid})
		for _, a := range rows {
			d := toAuditDTO(db.AuditVorhaben{ID: a.ID, VerbundID: a.VerbundID, Titel: a.Titel, Art: a.Art, KatalogID: a.KatalogID,
				Beginn: a.Beginn, Ende: a.Ende, Auditor: a.Auditor, Umfang: a.Umfang, Status: a.Status, Version: a.Version,
				CreatedBy: a.CreatedBy, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt})
			d.Pruefpunkte, d.Abweichungen, d.OffeneFeststellungen = a.Pruefpunkte, a.Abweichungen, a.OffeneFeststellungen
			out = append(out, d)
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createAuditVorhaben(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in auditInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	beginn, ende, msg := in.pruefen()
	if msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	d, err := s.ladeVerbundDaten(r, vid)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	if !katalogImVerbund(d.Modellierung, in.KatalogID) {
		writeProblem(w, http.StatusUnprocessableEntity, "katalogId is not assigned to this Verbund")
		return
	}
	var paare []pruefpaar
	if in.Auswahl != nil {
		if paare, err = waehlePruefpunkte(d.Modellierung, in.KatalogID, *in.Auswahl); err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	sc := scope(r)
	var a db.AuditVorhaben
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		a, err = q.CreateAuditVorhaben(r.Context(), db.CreateAuditVorhabenParams{TenantID: sc.TenantID, VerbundID: vid, Titel: in.Titel,
			Art: in.Art, KatalogID: optUUID(in.KatalogID), Beginn: beginn, Ende: ende, Auditor: in.Auditor, Umfang: in.Umfang,
			Status: in.Status, CreatedBy: principal(r).Username})
		if err != nil {
			return err
		}
		return fuegePruefpunkteHinzu(r, q, sc.TenantID, a, paare, in.Auswahl != nil && in.Auswahl.Modus == "stichprobe")
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAuditDTO(a))
}

func fuegePruefpunkteHinzu(r *http.Request, q db.Querier, tenant string, a db.AuditVorhaben, paare []pruefpaar, stichprobe bool) error {
	for _, p := range paare {
		if err := q.InsertAuditPruefpunkt(r.Context(), db.InsertAuditPruefpunktParams{TenantID: tenant, AuditID: a.ID, VerbundID: a.VerbundID,
			ZielobjektID: p.ziel, AnforderungID: p.anf, Stichprobe: stichprobe, UpdatedBy: principal(r).Username}); err != nil {
			return err
		}
	}
	return nil
}

// ladeAudit loads an audit of the caller's tenant.
func (s *Server) ladeAudit(w http.ResponseWriter, r *http.Request) (db.AuditVorhaben, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return db.AuditVorhaben{}, false
	}
	sc := scope(r)
	var a db.AuditVorhaben
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		a, err = q.GetAuditVorhaben(r.Context(), db.GetAuditVorhabenParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "audit not found")
		return a, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return a, false
	}
	return a, true
}

func vorbereitung(status string, nachweise int32) string {
	switch {
	case status == "entbehrlich":
		return "bereit"
	case status == "ja" && nachweise > 0:
		return "bereit"
	case status == "ja":
		return "nachweis_fehlt"
	default:
		return "luecke"
	}
}

// auditDetail assembles the checkpoints with their readiness.
func (s *Server) auditDetail(r *http.Request, a db.AuditVorhaben) (*AuditDetail, *VerbundDaten, error) {
	d, err := s.ladeVerbundDaten(r, a.VerbundID)
	if err != nil {
		return nil, nil, err
	}
	sc := scope(r)
	var pp []db.AuditPruefpunkt
	var na []db.NachweisAnzahlRow
	var fehlend []uuid.UUID
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		if pp, err = q.ListAuditPruefpunkte(r.Context(), db.ListAuditPruefpunkteParams{TenantID: sc.TenantID, AuditID: a.ID}); err != nil {
			return err
		}
		na, err = q.NachweisAnzahl(r.Context(), db.NachweisAnzahlParams{TenantID: sc.TenantID, VerbundID: a.VerbundID})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	nachweise := map[string]int32{}
	for _, n := range na {
		nachweise[zielKey(n.ZielobjektID)+":"+n.AnforderungID.String()] = n.Anzahl
	}
	out := &AuditDetail{Audit: toAuditDTO(a), Pruefpunkte: []PruefpunktDTO{}, Anforderungen: map[uuid.UUID]CheckAnforderung{},
		Objekte: map[uuid.UUID]AuditObjekt{}, Bereitschaft: AuditBereitschaft{Ergebnisse: map[string]int{}}}
	objekte := map[uuid.UUID]db.Zielobjekt{}
	for _, o := range d.Objekte {
		objekte[o.ID] = o
	}
	for _, p := range pp {
		key := zielKey(p.ZielobjektID) + ":" + p.AnforderungID.String()
		status := "offen"
		if u, ok := d.Modellierung.Umsetzung[key]; ok {
			status = u.Status
		}
		dto := pruefpunktDTO(p)
		dto.Umsetzung, dto.Nachweise = status, nachweise[key]
		dto.Vorbereitung = vorbereitung(status, dto.Nachweise)
		out.Pruefpunkte = append(out.Pruefpunkte, dto)
		if an, ok := d.Modellierung.Anforderungen[p.AnforderungID]; ok {
			out.Anforderungen[p.AnforderungID] = an
		} else {
			fehlend = append(fehlend, p.AnforderungID)
		}
		if dto.ZielobjektID != nil {
			o := objekte[*dto.ZielobjektID]
			out.Objekte[*dto.ZielobjektID] = AuditObjekt{Kuerzel: o.Kuerzel, Name: o.Name}
		}
		out.Bereitschaft.Gesamt++
		switch dto.Vorbereitung {
		case "bereit":
			out.Bereitschaft.Bereit++
		case "nachweis_fehlt":
			out.Bereitschaft.NachweisFehlt++
		default:
			out.Bereitschaft.Luecke++
		}
		out.Bereitschaft.Ergebnisse[p.Ergebnis]++
	}
	// Requirements no longer in the modelling (e.g. catalogue removed):
	// load their titles directly.
	if len(fehlend) > 0 {
		err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
			rows, err := q.ListAnforderungenByIDs(r.Context(), fehlend)
			for _, x := range rows {
				out.Anforderungen[x.ID] = CheckAnforderung{KatalogID: x.KatalogID, Kennung: x.Kennung, Titel: x.Titel, Modalverb: x.Modalverb}
			}
			return err
		})
		if err != nil {
			return nil, nil, err
		}
	}
	sort.SliceStable(out.Pruefpunkte, func(i, j int) bool {
		ki, kj := out.Anforderungen[out.Pruefpunkte[i].AnforderungID].Kennung, out.Anforderungen[out.Pruefpunkte[j].AnforderungID].Kennung
		if ki != kj {
			return ki < kj
		}
		return objektName(out.Objekte, out.Pruefpunkte[i].ZielobjektID) < objektName(out.Objekte, out.Pruefpunkte[j].ZielobjektID)
	})
	return out, d, nil
}

func objektName(m map[uuid.UUID]AuditObjekt, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	o := m[*id]
	if o.Kuerzel != "" {
		return o.Kuerzel + " " + o.Name
	}
	return o.Name
}

func (s *Server) getAuditVorhaben(w http.ResponseWriter, r *http.Request) {
	a, ok := s.ladeAudit(w, r)
	if !ok {
		return
	}
	out, _, err := s.auditDetail(r, a)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateAuditVorhaben(w http.ResponseWriter, r *http.Request) {
	a, ok := s.ladeAudit(w, r)
	if !ok {
		return
	}
	var in auditInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	beginn, ende, msg := in.pruefen()
	if msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if in.KatalogID != nil {
		d, err := s.ladeVerbundDaten(r, a.VerbundID)
		if !s.handleLadeFehler(w, r, err) {
			return
		}
		if !katalogImVerbund(d.Modellierung, in.KatalogID) {
			writeProblem(w, http.StatusUnprocessableEntity, "katalogId is not assigned to this Verbund")
			return
		}
	}
	sc := scope(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		a, err = q.UpdateAuditVorhaben(r.Context(), db.UpdateAuditVorhabenParams{Titel: in.Titel, Art: in.Art, KatalogID: optUUID(in.KatalogID),
			Beginn: beginn, Ende: ende, Auditor: in.Auditor, Umfang: in.Umfang, Status: in.Status, TenantID: sc.TenantID, ID: a.ID, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "audit was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toAuditDTO(a))
	}
}

func (s *Server) deleteAuditVorhaben(w http.ResponseWriter, r *http.Request) {
	a, ok := s.ladeAudit(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	offen := 0
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		n, err := q.OffeneFeststellungenImAudit(r.Context(), db.OffeneFeststellungenImAuditParams{TenantID: sc.TenantID, AuditID: a.ID})
		if err != nil || n > 0 {
			offen = int(n)
			return err
		}
		_, err = q.DeleteAuditVorhaben(r.Context(), db.DeleteAuditVorhabenParams{TenantID: sc.TenantID, ID: a.ID})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if offen > 0 {
		writeProblem(w, http.StatusConflict, fmt.Sprintf("Das Audit hat %d offene Feststellung(en); erst schließen, dann löschen", offen))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addPruefpunkte handles POST /audit-vorhaben/{id}/pruefpunkte with either a
// selection from the modelling or explicit checkpoints.
func (s *Server) addPruefpunkte(w http.ResponseWriter, r *http.Request) {
	a, ok := s.ladeAudit(w, r)
	if !ok {
		return
	}
	var in struct {
		Auswahl   *Auswahl `json:"auswahl"`
		Eintraege []struct {
			ZielobjektID  *uuid.UUID `json:"zielobjektId"`
			AnforderungID uuid.UUID  `json:"anforderungId"`
		} `json:"eintraege"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := s.ladeVerbundDaten(r, a.VerbundID)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	var paare []pruefpaar
	if in.Auswahl != nil {
		if paare, err = waehlePruefpunkte(d.Modellierung, uuidPtr(a.KatalogID), *in.Auswahl); err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	// Explicit checkpoints must be part of the Check of this Verbund.
	imCheck := map[string]bool{}
	for _, z := range d.Modellierung.Ziele {
		for _, e := range z.Eintraege {
			imCheck[zielKey(optUUID(z.ZielobjektID))+":"+e.AnforderungID.String()] = true
		}
	}
	for _, e := range in.Eintraege {
		z := optUUID(e.ZielobjektID)
		if !imCheck[zielKey(z)+":"+e.AnforderungID.String()] {
			writeProblem(w, http.StatusUnprocessableEntity, "checkpoint is not part of the Check of this Verbund")
			return
		}
		paare = append(paare, pruefpaar{z, e.AnforderungID})
	}
	if len(paare) > maxPruefpunkte {
		writeProblem(w, http.StatusUnprocessableEntity, "too many checkpoints")
		return
	}
	sc := scope(r)
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		return fuegePruefpunkteHinzu(r, q, sc.TenantID, a, paare, in.Auswahl != nil && in.Auswahl.Modus == "stichprobe")
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.getAuditVorhaben(w, r)
}

func (s *Server) updatePruefpunkt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Ergebnis       string  `json:"ergebnis"`
		Feststellung   string  `json:"feststellung"`
		Massnahme      string  `json:"massnahme"`
		Verantwortlich string  `json:"verantwortlich"`
		Termin         *string `json:"termin"`
		Version        int32   `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Feststellung, in.Massnahme, in.Verantwortlich = strings.TrimSpace(in.Feststellung), strings.TrimSpace(in.Massnahme), strings.TrimSpace(in.Verantwortlich)
	termin, err := parseDate(in.Termin)
	switch {
	case auditErgebnisse[in.Ergebnis] == "":
		writeProblem(w, http.StatusUnprocessableEntity, "unknown ergebnis")
		return
	case err != nil:
		writeProblem(w, http.StatusUnprocessableEntity, "termin must be YYYY-MM-DD")
		return
	case (in.Ergebnis == "nebenabweichung" || in.Ergebnis == "hauptabweichung") && in.Feststellung == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Eine Abweichung braucht eine Feststellung")
		return
	case utf8.RuneCountInString(in.Feststellung) > 10000 || utf8.RuneCountInString(in.Massnahme) > 4000 || utf8.RuneCountInString(in.Verantwortlich) > 200:
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return
	}
	sc := scope(r)
	darfErgebnis := principal(r).HasAnyRole(auth.AuditResultRoles...)
	var p db.AuditPruefpunkt
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		// Editors and consultants maintain the corrective action; result and
		// finding are recorded by the audit side (independence).
		alt, err := q.GetAuditPruefpunkt(r.Context(), db.GetAuditPruefpunktParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if !darfErgebnis && (alt.Ergebnis != in.Ergebnis || alt.Feststellung != in.Feststellung) {
			return errNurAuditseite
		}
		if istFeststellung(alt.Ergebnis, alt.Massnahme) {
			// A closed finding documents the checked state: reopen it first.
			if alt.Verfolgung == "geschlossen" &&
				(alt.Ergebnis != in.Ergebnis || alt.Feststellung != in.Feststellung || alt.Massnahme != in.Massnahme) {
				return errFeststellungGeschlossen
			}
			// While the effectiveness is checked, the finding stays as it is.
			if alt.Verfolgung == "umgesetzt" && (alt.Ergebnis != in.Ergebnis || alt.Feststellung != in.Feststellung || alt.Massnahme != in.Massnahme) {
				return errFeststellungUmgesetzt
			}
			// A finding in follow-up does not silently stop being one.
			if inVerfolgung(alt) && !istFeststellung(in.Ergebnis, in.Massnahme) {
				return errFeststellungAufgeben
			}
		}
		p, err = q.UpdateAuditPruefpunkt(r.Context(), db.UpdateAuditPruefpunktParams{Ergebnis: in.Ergebnis, Feststellung: in.Feststellung,
			Massnahme: in.Massnahme, Verantwortlich: in.Verantwortlich, Termin: termin, UpdatedBy: principal(r).Username,
			TenantID: sc.TenantID, ID: id, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, e := q.GetAuditPruefpunkt(r.Context(), db.GetAuditPruefpunktParams{TenantID: sc.TenantID, ID: id}); errors.Is(e, pgx.ErrNoRows) {
				return pgx.ErrNoRows
			}
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "checkpoint not found")
	case errors.Is(err, errNurAuditseite):
		writeProblem(w, http.StatusForbidden, "Ergebnis und Feststellung erfassen nur Auditoren und der ISB")
	case errors.Is(err, errFeststellungGeschlossen), errors.Is(err, errFeststellungUmgesetzt), errors.Is(err, errFeststellungAufgeben):
		writeProblem(w, http.StatusConflict, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "checkpoint was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, pruefpunktDTO(p))
	}
}

func (s *Server) deletePruefpunkt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		alt, err := q.GetAuditPruefpunkt(r.Context(), db.GetAuditPruefpunktParams{TenantID: sc.TenantID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// A finding in follow-up is not deleted silently.
		if istFeststellung(alt.Ergebnis, alt.Massnahme) && inVerfolgung(alt) {
			return errFeststellungInVerfolgung
		}
		n, err = q.DeleteAuditPruefpunkt(r.Context(), db.DeleteAuditPruefpunktParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case errors.Is(err, errFeststellungInVerfolgung):
		writeProblem(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internalError(w, r, err)
	case n == 0:
		writeProblem(w, http.StatusNotFound, "checkpoint not found")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// getAuditCheckliste exports the checklist (PDF/DOCX/XLSX/CSV).
func (s *Server) getAuditCheckliste(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	ctype, okFormat := reportFormate[format]
	if !okFormat {
		writeProblem(w, http.StatusNotFound, "unknown format")
		return
	}
	a, ok := s.ladeAudit(w, r)
	if !ok {
		return
	}
	det, d, err := s.auditDetail(r, a)
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	sc := scope(r)
	var branding report.Branding
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		branding, err = reportBranding(r, q, sc.TenantID, a.VerbundID)
		return err
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	doc := &report.Dokument{Titel: "Auditcheckliste – " + a.Titel, Verbund: d.Verbund.Name, Erstellt: time.Now(),
		ErstelltVon: sc.ActorName, Branding: branding, Querformat: true}
	katalog := "alle Kataloge des Informationsverbunds"
	for _, k := range d.Modellierung.Kataloge {
		if a.KatalogID.Valid && k.ID == uuid.UUID(a.KatalogID.Bytes) {
			katalog = k.Titel
		}
	}
	zeitraum := "offen"
	if b, e := dateStr(a.Beginn), dateStr(a.Ende); b != nil || e != nil {
		zeitraum = strings.TrimSpace(derefStr(b) + " – " + derefStr(e))
	}
	abs := []string{
		"Art: " + auditArten[a.Art] + " · Status: " + auditStatus[a.Status],
		"Zeitraum: " + zeitraum,
		"Katalog: " + katalog,
	}
	if a.Auditor != "" {
		abs = append(abs, "Auditierende Stelle: "+a.Auditor)
	}
	if a.Umfang != "" {
		abs = append(abs, "Umfang: "+a.Umfang)
	}
	b := det.Bereitschaft
	abw := b.Ergebnisse["nebenabweichung"] + b.Ergebnisse["hauptabweichung"]
	kz := []report.Kennzahl{
		{Titel: "Prüfpunkte", Wert: fmt.Sprint(b.Gesamt)},
		{Titel: "bereit", Wert: fmt.Sprint(b.Bereit), Ton: report.TonGruen},
		{Titel: "Nachweis fehlt", Wert: fmt.Sprint(b.NachweisFehlt), Ton: report.TonOrange},
		{Titel: "nicht umgesetzt", Wert: fmt.Sprint(b.Luecke), Ton: report.TonRot},
		{Titel: "Abweichungen", Wert: fmt.Sprint(abw), Ton: report.TonRot},
	}
	tab := report.Tabelle{Titel: "Checkliste", BlattName: "Checkliste",
		Spalten: []string{"Kennung", "Anforderung", "Zielobjekt", "Umsetzung", "Nachweise", "Vorbereitung", "Ergebnis", "Feststellung", "Maßnahme", "Verantwortlich", "Termin", "Nachverfolgung"},
		Breiten: []int{9, 19, 11, 8, 6, 8, 9, 13, 12, 8, 7, 9}}
	for _, p := range det.Pruefpunkte {
		an := det.Anforderungen[p.AnforderungID]
		ziel := "Informationsverbund"
		if p.ZielobjektID != nil {
			ziel = objektName(det.Objekte, p.ZielobjektID)
		}
		vb := report.TonGruen
		if p.Vorbereitung == "nachweis_fehlt" {
			vb = report.TonOrange
		} else if p.Vorbereitung == "luecke" {
			vb = report.TonRot
		}
		eb := report.TonKein
		switch p.Ergebnis {
		case "konform":
			eb = report.TonGruen
		case "hinweis":
			eb = report.TonBlau
		case "nebenabweichung":
			eb = report.TonOrange
		case "hauptabweichung":
			eb = report.TonRot
		}
		kennung := an.Kennung
		if p.Stichprobe {
			kennung += " (S)"
		}
		tab.Zeilen = append(tab.Zeilen, []report.Zelle{
			{Text: kennung, Fett: true}, {Text: an.Titel}, {Text: ziel}, {Text: statusText(p.Umsetzung)},
			{Text: fmt.Sprint(p.Nachweise)}, {Text: vorbereitungTexte[p.Vorbereitung], Ton: vb},
			{Text: auditErgebnisse[p.Ergebnis], Ton: eb}, {Text: p.Feststellung}, {Text: p.Massnahme},
			{Text: cmpOr(p.Verantwortlich, p.ZugewiesenAn)}, {Text: derefStr(p.Termin)}, nachverfolgungZelle(p),
		})
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: a.Titel, Absaetze: abs, Kennzahlen: kz},
		{Titel: "Checkliste", Absaetze: []string{"(S) = Stichprobe. „bereit“: umgesetzt mit mindestens einem Nachweis oder begründet entbehrlich."}, Tabellen: []report.Tabelle{tab}},
	}
	s.sendeDokument(w, r, doc, format, ctype, "audit", a.ID.String(), a.VerbundID)
}

func statusText(s string) string {
	switch s {
	case "ja":
		return "umgesetzt"
	case "teilweise":
		return "teilweise"
	case "nein":
		return "nicht umgesetzt"
	case "entbehrlich":
		return "entbehrlich"
	}
	return "offen"
}
