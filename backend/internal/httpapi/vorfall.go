package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Security incidents of the organisation with the reporting obligations
// of NIS2 Art. 23 / § 32 BSIG (vorfall_fristen.go). Basalt does not
// report to the authority: it computes the periods, drafts the text for
// the reporting portal and records what was sent, when and under which
// reference.

var vorfallKategorien = map[string]string{
	"schadsoftware": "Schadsoftware", "angriff": "Angriff (z. B. Einbruch, DDoS, Phishing)", "datenabfluss": "Datenabfluss",
	"ausfall": "Ausfall oder Störung", "fehlbedienung": "Fehlbedienung oder Fehlkonfiguration", "physisch": "Physisches Ereignis",
	"dienstleister": "Vorfall bei einem Dienstleister", "sonstiges": "Sonstiges",
}

var meldungArten = map[string]string{
	"fruehe_erstmeldung":  "Frühe Erstmeldung (§ 32 Abs. 1 Nr. 1 BSIG)",
	"meldung":             "Meldung (§ 32 Abs. 1 Nr. 2 BSIG)",
	"zwischenmeldung":     "Zwischenmeldung auf Ersuchen (§ 32 Abs. 1 Nr. 3 BSIG)",
	"fortschrittsmeldung": "Fortschrittsmeldung (§ 32 Abs. 2 BSIG)",
	"abschlussmeldung":    "Abschlussmeldung (§ 32 Abs. 1 Nr. 4 BSIG)",
	"dsgvo":               "Meldung an die Datenschutz-Aufsicht (Art. 33 DSGVO)",
}

// vorfallVerwalter decide on significance, record reports and see all
// incidents (with the auditors, who only read).
var vorfallVerwalter = []string{auth.RoleAdmin, auth.RoleISB}

type VorfallMeldungDTO struct {
	ID              uuid.UUID `json:"id"`
	Art             string    `json:"art"`
	UebermitteltAm  time.Time `json:"uebermitteltAm"`
	UebermitteltVon string    `json:"uebermitteltVon"`
	Empfaenger      string    `json:"empfaenger"`
	Aktenzeichen    string    `json:"aktenzeichen"`
	Inhalt          string    `json:"inhalt"`
}

type VorfallBezugDTO struct {
	ID           uuid.UUID  `json:"id"`
	VerbundID    uuid.UUID  `json:"verbundId"`
	Verbund      string     `json:"verbund"`
	ZielobjektID *uuid.UUID `json:"zielobjektId"`
	Zielobjekt   string     `json:"zielobjekt"`
}

type VorfallDTO struct {
	ID                   uuid.UUID  `json:"id"`
	Titel                string     `json:"titel"`
	Beschreibung         string     `json:"beschreibung"`
	Kategorie            string     `json:"kategorie"`
	Grundwerte           []string   `json:"grundwerte"`
	EntdecktAm           time.Time  `json:"entdecktAm"`
	Erheblich            *bool      `json:"erheblich"`
	ErheblichBegruendung string     `json:"erheblichBegruendung"`
	ErheblichVon         string     `json:"erheblichVon"`
	KenntnisAm           *time.Time `json:"kenntnisAm"`
	RechtswidrigVerdacht bool       `json:"rechtswidrigVerdacht"`
	Grenzueberschreitend bool       `json:"grenzueberschreitend"`
	Personenbezogen      bool       `json:"personenbezogen"`
	Schweregrad          string     `json:"schweregrad"`
	Auswirkungen         string     `json:"auswirkungen"`
	Indikatoren          string     `json:"indikatoren"`
	Ursache              string     `json:"ursache"`
	Massnahmen           string     `json:"massnahmen"`
	LessonsLearned       string     `json:"lessonsLearned"`
	Status               string     `json:"status"`
	AbgeschlossenAm      *time.Time `json:"abgeschlossenAm"`
	Zustaendig           string     `json:"zustaendig"`
	Version              int32      `json:"version"`
	CreatedBy            string     `json:"createdBy"`
	CreatedAt            time.Time  `json:"createdAt"`
	// Nis2: the organisation is a wichtige or besonders wichtige
	// Einrichtung, so the reporting periods apply to significant incidents.
	Nis2      bool                `json:"nis2"`
	Fristen   []VorfallFrist      `json:"fristen"`
	Meldungen []VorfallMeldungDTO `json:"meldungen,omitempty"`
	Bezuege   []VorfallBezugDTO   `json:"bezuege,omitempty"`
}

func toVorfallDTO(v db.Vorfall, nis2 bool, gesendet map[string]time.Time, jetzt time.Time) VorfallDTO {
	out := VorfallDTO{ID: v.ID, Titel: v.Titel, Beschreibung: v.Beschreibung, Kategorie: v.Kategorie, Grundwerte: v.Grundwerte,
		EntdecktAm: v.EntdecktAm, ErheblichBegruendung: v.ErheblichBegruendung, ErheblichVon: v.ErheblichVon,
		KenntnisAm: zeitPtr(v.KenntnisAm), RechtswidrigVerdacht: v.RechtswidrigVerdacht, Grenzueberschreitend: v.Grenzueberschreitend,
		Personenbezogen: v.Personenbezogen, Schweregrad: v.Schweregrad, Auswirkungen: v.Auswirkungen, Indikatoren: v.Indikatoren,
		Ursache: v.Ursache, Massnahmen: v.Massnahmen, LessonsLearned: v.LessonsLearned, Status: v.Status,
		AbgeschlossenAm: zeitPtr(v.AbgeschlossenAm), Zustaendig: v.Zustaendig, Version: v.Version, CreatedBy: v.CreatedBy,
		CreatedAt: v.CreatedAt, Nis2: nis2}
	if v.Grundwerte == nil {
		out.Grundwerte = []string{}
	}
	if v.Erheblich.Valid {
		out.Erheblich = &v.Erheblich.Bool
	}
	out.Fristen = meldefristen(fristVorfall{Nis2: nis2, Erheblich: v.Erheblich.Valid && v.Erheblich.Bool, KenntnisAm: out.KenntnisAm,
		EntdecktAm: v.EntdecktAm, Personenbezogen: v.Personenbezogen, Abgeschlossen: out.AbgeschlossenAm, Gesendet: gesendet}, jetzt)
	if out.Fristen == nil {
		out.Fristen = []VorfallFrist{}
	}
	return out
}

func vorfallAlle(p auth.Principal) bool { return p.HasAnyRole(auth.AuditRoles...) }

// nis2Betroffen: the tenant's NIS2 assessment says wichtig or besonders wichtig.
func nis2Betroffen(ctx context.Context, q db.Querier, tenant string) (bool, error) {
	k, err := q.GetNis2Kategorie(ctx, tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return k == "wichtig" || k == "besonders_wichtig", err
}

func (s *Server) listVorfaelle(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	p := principal(r)
	jetzt := time.Now()
	out := []VorfallDTO{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		nis2, err := nis2Betroffen(r.Context(), q, sc.TenantID)
		if err != nil {
			return err
		}
		vs, err := q.ListVorfaelle(r.Context(), db.ListVorfaelleParams{TenantID: sc.TenantID, Alle: vorfallAlle(p), Username: p.Username})
		if err != nil {
			return err
		}
		gesendet, err := gesendeteMeldungen(r.Context(), q, sc.TenantID, vs)
		if err != nil {
			return err
		}
		for _, v := range vs {
			out = append(out, toVorfallDTO(v, nis2, gesendet[v.ID], jetzt))
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func gesendeteMeldungen(ctx context.Context, q db.Querier, tenant string, vs []db.Vorfall) (map[uuid.UUID]map[string]time.Time, error) {
	ids := make([]uuid.UUID, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	out := map[uuid.UUID]map[string]time.Time{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListMeldungenFuerVorfaelle(ctx, db.ListMeldungenFuerVorfaelleParams{TenantID: tenant, Ids: ids})
	for _, m := range rows {
		if out[m.VorfallID] == nil {
			out[m.VorfallID] = map[string]time.Time{}
		}
		out[m.VorfallID][m.Art] = m.UebermitteltAm
	}
	return out, err
}

// ladeVorfall reads an incident the caller may see (404 otherwise).
func ladeVorfall(r *http.Request, q db.Querier, id uuid.UUID) (db.Vorfall, error) {
	p := principal(r)
	return q.GetVorfall(r.Context(), db.GetVorfallParams{TenantID: scope(r).TenantID, ID: id, Alle: vorfallAlle(p), Username: p.Username})
}

func vorfallDetail(r *http.Request, q db.Querier, v db.Vorfall) (VorfallDTO, error) {
	sc := scope(r)
	nis2, err := nis2Betroffen(r.Context(), q, sc.TenantID)
	if err != nil {
		return VorfallDTO{}, err
	}
	ms, err := q.ListVorfallMeldungen(r.Context(), db.ListVorfallMeldungenParams{TenantID: sc.TenantID, VorfallID: v.ID})
	if err != nil {
		return VorfallDTO{}, err
	}
	gesendet := map[string]time.Time{}
	meldungen := []VorfallMeldungDTO{}
	for _, m := range ms {
		if _, ok := gesendet[m.Art]; !ok {
			gesendet[m.Art] = m.UebermitteltAm
		}
		meldungen = append(meldungen, VorfallMeldungDTO{ID: m.ID, Art: m.Art, UebermitteltAm: m.UebermitteltAm, UebermitteltVon: m.UebermitteltVon,
			Empfaenger: m.Empfaenger, Aktenzeichen: m.Aktenzeichen, Inhalt: m.Inhalt})
	}
	bs, err := q.ListVorfallBezuege(r.Context(), db.ListVorfallBezuegeParams{TenantID: sc.TenantID, VorfallID: v.ID})
	if err != nil {
		return VorfallDTO{}, err
	}
	bezuege := []VorfallBezugDTO{}
	for _, b := range bs {
		bezuege = append(bezuege, VorfallBezugDTO{ID: b.ID, VerbundID: b.VerbundID, Verbund: b.Verbund, ZielobjektID: uuidPtr(b.ZielobjektID),
			Zielobjekt: strings.TrimSpace(b.ZielobjektKuerzel + " " + b.Zielobjekt)})
	}
	out := toVorfallDTO(v, nis2, gesendet, time.Now())
	out.Meldungen, out.Bezuege = meldungen, bezuege
	return out, nil
}

func vorfallID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return pathID(w, r)
}

func (s *Server) getVorfall(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	var out VorfallDTO
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	s.vorfallAntwort(w, r, err, http.StatusOK, out)
}

func (s *Server) vorfallAntwort(w http.ResponseWriter, r *http.Request, err error, status int, out any) {
	var vf verfolgungFehler
	switch {
	case errors.As(err, &vf):
		writeProblem(w, vf.status, vf.text)
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "vorfall not found")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "vorfall was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, status, out)
	}
}

type vorfallInput struct {
	Titel                string     `json:"titel"`
	Beschreibung         string     `json:"beschreibung"`
	Kategorie            string     `json:"kategorie"`
	Grundwerte           []string   `json:"grundwerte"`
	EntdecktAm           *time.Time `json:"entdecktAm"`
	RechtswidrigVerdacht bool       `json:"rechtswidrigVerdacht"`
	Grenzueberschreitend bool       `json:"grenzueberschreitend"`
	Personenbezogen      bool       `json:"personenbezogen"`
	Schweregrad          string     `json:"schweregrad"`
	Auswirkungen         string     `json:"auswirkungen"`
	Indikatoren          string     `json:"indikatoren"`
	Ursache              string     `json:"ursache"`
	Massnahmen           string     `json:"massnahmen"`
	LessonsLearned       string     `json:"lessonsLearned"`
	Status               string     `json:"status"`
	Zustaendig           string     `json:"zustaendig"`
	Version              int32      `json:"version"`
}

func (in *vorfallInput) pruefen(jetzt time.Time) string {
	in.Titel, in.Zustaendig = strings.TrimSpace(in.Titel), strings.TrimSpace(in.Zustaendig)
	in.Kategorie, in.Status = cmpOr(in.Kategorie, "sonstiges"), cmpOr(in.Status, "offen")
	switch {
	case in.Titel == "" || utf8.RuneCountInString(in.Titel) > 200:
		return "Titel (1–200 Zeichen) angeben"
	case vorfallKategorien[in.Kategorie] == "":
		return "unbekannte Kategorie"
	case !slices.Contains([]string{"", "gering", "mittel", "hoch", "kritisch"}, in.Schweregrad):
		return "unbekannter Schweregrad"
	case !slices.Contains([]string{"offen", "in_bearbeitung", "abgeschlossen"}, in.Status):
		return "unbekannter Status"
	case in.EntdecktAm != nil && in.EntdecktAm.After(jetzt.Add(5*time.Minute)):
		return "Der Zeitpunkt der Entdeckung liegt in der Zukunft"
	}
	for _, g := range in.Grundwerte {
		if grundwertName[g] == "" {
			return "unbekannter Grundwert"
		}
	}
	for _, t := range []string{in.Beschreibung} {
		if utf8.RuneCountInString(t) > 10000 {
			return "Text zu lang"
		}
	}
	for _, t := range []string{in.Auswirkungen, in.Indikatoren, in.Ursache, in.Massnahmen, in.LessonsLearned} {
		if utf8.RuneCountInString(t) > 4000 {
			return "Text zu lang"
		}
	}
	if in.Grundwerte == nil {
		in.Grundwerte = []string{}
	}
	return ""
}

// pruefeZustaendig: the person must be known in the tenant.
func pruefeZustaendig(r *http.Request, q db.Querier, username string) error {
	if username == "" {
		return nil
	}
	_, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: scope(r).TenantID, Username: username})
	if errors.Is(err, pgx.ErrNoRows) {
		return verfolgungFehler{http.StatusUnprocessableEntity, "Zuständig kann nur eine Person dieses Mandanten sein, die sich schon einmal angemeldet hat"}
	}
	return err
}

// createVorfall handles POST /vorfaelle: everyone who works in the tenant
// may record an incident (and then sees it).
func (s *Server) createVorfall(w http.ResponseWriter, r *http.Request) {
	var in vorfallInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	jetzt := time.Now()
	if msg := in.pruefen(jetzt); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	entdeckt := jetzt
	if in.EntdecktAm != nil {
		entdeckt = *in.EntdecktAm
	}
	sc := scope(r)
	sc.Reason = truncate("Sicherheitsvorfall erfasst: "+in.Titel, maxReasonLen)
	var out VorfallDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if err := pruefeZustaendig(r, q, in.Zustaendig); err != nil {
			return err
		}
		v, err := q.CreateVorfall(r.Context(), db.CreateVorfallParams{TenantID: sc.TenantID, Titel: in.Titel, Beschreibung: in.Beschreibung,
			Kategorie: in.Kategorie, Grundwerte: in.Grundwerte, EntdecktAm: entdeckt, Personenbezogen: in.Personenbezogen,
			Zustaendig: in.Zustaendig, CreatedBy: sc.Username})
		if err != nil {
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	if err == nil {
		s.vorfallMelden(r, out, "erfasst")
	}
	s.vorfallAntwort(w, r, err, http.StatusCreated, out)
}

// darfVorfallBearbeiten: ISB/administration or the person in charge.
func darfVorfallBearbeiten(p auth.Principal, v db.Vorfall) bool {
	return p.HasAnyRole(vorfallVerwalter...) || (v.Zustaendig != "" && v.Zustaendig == p.Username)
}

func (s *Server) updateVorfall(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	var in vorfallInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	jetzt := time.Now()
	if msg := in.pruefen(jetzt); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	sc := scope(r)
	p := principal(r)
	var out VorfallDTO
	neuZustaendig := false
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		alt, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		if !darfVorfallBearbeiten(p, alt) {
			return verfolgungFehler{http.StatusForbidden, "Vorfälle bearbeiten ISB, Administration und die zuständige Person"}
		}
		if in.Zustaendig != alt.Zustaendig {
			if err := pruefeZustaendig(r, q, in.Zustaendig); err != nil {
				return err
			}
			neuZustaendig = in.Zustaendig != ""
		}
		entdeckt := alt.EntdecktAm
		if in.EntdecktAm != nil {
			entdeckt = *in.EntdecktAm
		}
		if !entdeckt.Equal(alt.EntdecktAm) {
			if alt.KenntnisAm.Valid && entdeckt.After(alt.KenntnisAm.Time) {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Die Entdeckung kann nicht nach der Kenntnis vom erheblichen Vorfall liegen"}
			}
			ms, err := q.ListVorfallMeldungen(r.Context(), db.ListVorfallMeldungenParams{TenantID: sc.TenantID, VorfallID: id})
			if err != nil {
				return err
			}
			if slices.ContainsFunc(ms, func(m db.VorfallMeldung) bool { return m.Art == "dsgvo" }) {
				return verfolgungFehler{http.StatusConflict, "Nach der Meldung an die Datenschutz-Aufsicht bleibt der gemeldete Zeitpunkt der Entdeckung"}
			}
		}
		abgeschlossen := alt.AbgeschlossenAm
		switch {
		case in.Status == "abgeschlossen" && alt.Status != "abgeschlossen":
			abgeschlossen = pgtype.Timestamptz{Time: jetzt, Valid: true}
		case in.Status != "abgeschlossen":
			abgeschlossen = pgtype.Timestamptz{}
		}
		grund := "Sicherheitsvorfall bearbeitet"
		if in.Status != alt.Status {
			grund = "Sicherheitsvorfall: Status " + in.Status
		}
		if err := q.SetzeAenderungsgrund(r.Context(), cmpOr(changeReason(r), grund)); err != nil {
			return err
		}
		v, err := q.UpdateVorfall(r.Context(), db.UpdateVorfallParams{TenantID: sc.TenantID, ID: id, Version: in.Version,
			Titel: in.Titel, Beschreibung: in.Beschreibung, Kategorie: in.Kategorie, Grundwerte: in.Grundwerte, EntdecktAm: entdeckt,
			RechtswidrigVerdacht: in.RechtswidrigVerdacht, Grenzueberschreitend: in.Grenzueberschreitend, Personenbezogen: in.Personenbezogen,
			Schweregrad: in.Schweregrad, Auswirkungen: in.Auswirkungen, Indikatoren: in.Indikatoren, Ursache: in.Ursache,
			Massnahmen: in.Massnahmen, LessonsLearned: in.LessonsLearned, Status: in.Status, AbgeschlossenAm: abgeschlossen,
			Zustaendig: in.Zustaendig})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		if err != nil {
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	if err == nil && neuZustaendig {
		s.vorfallMelden(r, out, "zustaendig")
	}
	s.vorfallAntwort(w, r, err, http.StatusOK, out)
}

// putErheblichkeit handles PUT /vorfaelle/{id}/erheblichkeit: the reasoned
// decision whether the incident is significant (§ 2 Nr. 11 BSIG), by the
// ISB or the administration. kenntnisAm starts the reporting periods.
func (s *Server) putErheblichkeit(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	var in struct {
		Erheblich   *bool      `json:"erheblich"`
		Begruendung string     `json:"begruendung"`
		KenntnisAm  *time.Time `json:"kenntnisAm"`
		Version     int32      `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	jetzt := time.Now()
	switch {
	case in.Erheblich != nil && in.Begruendung == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Begründe die Entscheidung über die Erheblichkeit")
		return
	case utf8.RuneCountInString(in.Begruendung) > 4000:
		writeProblem(w, http.StatusUnprocessableEntity, "Text zu lang")
		return
	case in.KenntnisAm != nil && in.KenntnisAm.After(jetzt.Add(5*time.Minute)):
		writeProblem(w, http.StatusUnprocessableEntity, "Die Kenntnisnahme liegt in der Zukunft")
		return
	}
	sc := scope(r)
	p := principal(r)
	var out VorfallDTO
	wurdeErheblich := false
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		alt, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		ms, err := q.ListVorfallMeldungen(r.Context(), db.ListVorfallMeldungenParams{TenantID: sc.TenantID, VorfallID: id})
		if err != nil {
			return err
		}
		gemeldet := slices.ContainsFunc(ms, func(m db.VorfallMeldung) bool { return m.Art != "dsgvo" })
		// The authority has the case: the remaining reports stay due, and
		// the reported moment of awareness stays as reported.
		if gemeldet && !(in.Erheblich != nil && *in.Erheblich) {
			return verfolgungFehler{http.StatusConflict, "Es wurden bereits Meldungen nach § 32 BSIG übermittelt; die Erheblichkeit lässt sich nicht mehr zurücknehmen"}
		}
		if gemeldet && in.KenntnisAm != nil && alt.KenntnisAm.Valid && !in.KenntnisAm.Equal(alt.KenntnisAm.Time) {
			return verfolgungFehler{http.StatusConflict, "Nach übermittelten Meldungen bleibt der gemeldete Zeitpunkt der Kenntnisnahme"}
		}
		par := db.SetVorfallErheblichkeitParams{TenantID: sc.TenantID, ID: id, Version: in.Version, ErheblichBegruendung: in.Begruendung}
		grund := "Erheblichkeit offen"
		if in.Erheblich != nil {
			par.Erheblich = pgtype.Bool{Bool: *in.Erheblich, Valid: true}
			par.ErheblichVon = p.Username
			grund = "Kein erheblicher Sicherheitsvorfall"
		}
		if in.Erheblich != nil && *in.Erheblich {
			k := jetzt
			if in.KenntnisAm != nil {
				k = *in.KenntnisAm
			} else if alt.KenntnisAm.Valid {
				k = alt.KenntnisAm.Time
			}
			if k.Before(alt.EntdecktAm) {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Die Kenntnis vom erheblichen Vorfall kann nicht vor seiner Entdeckung liegen"}
			}
			par.KenntnisAm = pgtype.Timestamptz{Time: k, Valid: true}
			grund = "Erheblicher Sicherheitsvorfall: Meldefristen laufen ab " + k.In(berlin).Format("02.01.2006 15:04")
			wurdeErheblich = !(alt.Erheblich.Valid && alt.Erheblich.Bool)
		}
		if err := q.SetzeAenderungsgrund(r.Context(), cmpOr(changeReason(r), grund)); err != nil {
			return err
		}
		v, err := q.SetVorfallErheblichkeit(r.Context(), par)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		if err != nil {
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	if err == nil && wurdeErheblich {
		s.vorfallMelden(r, out, "erheblich")
	}
	s.vorfallAntwort(w, r, err, http.StatusOK, out)
}

// postVorfallMeldung handles POST /vorfaelle/{id}/meldungen: records a
// report as sent (it is not sent by Basalt).
func (s *Server) postVorfallMeldung(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	var in struct {
		Art            string     `json:"art"`
		UebermitteltAm *time.Time `json:"uebermitteltAm"`
		Empfaenger     string     `json:"empfaenger"`
		Aktenzeichen   string     `json:"aktenzeichen"`
		Inhalt         string     `json:"inhalt"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	jetzt := time.Now()
	gesendet := jetzt
	if in.UebermitteltAm != nil {
		gesendet = *in.UebermitteltAm
	}
	switch {
	case meldungArten[in.Art] == "":
		writeProblem(w, http.StatusUnprocessableEntity, "unbekannte Art der Meldung")
		return
	case gesendet.After(jetzt.Add(5 * time.Minute)):
		writeProblem(w, http.StatusUnprocessableEntity, "Der Zeitpunkt der Übermittlung liegt in der Zukunft")
		return
	case utf8.RuneCountInString(in.Empfaenger) > 200 || utf8.RuneCountInString(in.Aktenzeichen) > 200 || utf8.RuneCountInString(in.Inhalt) > 20000:
		writeProblem(w, http.StatusUnprocessableEntity, "Text zu lang")
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Übermittelt: "+meldungArten[in.Art], maxReasonLen)
	var out VorfallDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		if gesendet.Before(v.EntdecktAm) {
			return verfolgungFehler{http.StatusUnprocessableEntity, "Die Übermittlung kann nicht vor der Entdeckung liegen"}
		}
		if in.Art != "dsgvo" && !(v.Erheblich.Valid && v.Erheblich.Bool) {
			return verfolgungFehler{http.StatusUnprocessableEntity, "Meldungen nach § 32 BSIG gibt es für erhebliche Sicherheitsvorfälle; erst die Erheblichkeit festhalten"}
		}
		if _, err := q.CreateVorfallMeldung(r.Context(), db.CreateVorfallMeldungParams{TenantID: sc.TenantID, VorfallID: id, Art: in.Art,
			UebermitteltAm: gesendet, UebermitteltVon: sc.Username, Empfaenger: strings.TrimSpace(in.Empfaenger),
			Aktenzeichen: strings.TrimSpace(in.Aktenzeichen), Inhalt: in.Inhalt}); err != nil {
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	s.vorfallAntwort(w, r, err, http.StatusCreated, out)
}

// postVorfallBezug handles POST /vorfaelle/{id}/bezuege.
func (s *Server) postVorfallBezug(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	var in struct {
		VerbundID    uuid.UUID  `json:"verbundId"`
		ZielobjektID *uuid.UUID `json:"zielobjektId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	sc.Reason = "Bezug des Sicherheitsvorfalls"
	var out VorfallDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		if !darfVorfallBearbeiten(principal(r), v) {
			return verfolgungFehler{http.StatusForbidden, "Vorfälle bearbeiten ISB, Administration und die zuständige Person"}
		}
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: in.VerbundID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return verfolgungFehler{http.StatusUnprocessableEntity, "unbekannter Informationsverbund"}
			}
			return err
		}
		if err := q.AddVorfallBezug(r.Context(), db.AddVorfallBezugParams{TenantID: sc.TenantID, VorfallID: id, VerbundID: in.VerbundID,
			ZielobjektID: optUUID(in.ZielobjektID)}); err != nil {
			if pgCode(err) == pgForeignKeyViolation {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Das Zielobjekt gehört nicht zu diesem Informationsverbund"}
			}
			return err
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	s.vorfallAntwort(w, r, mapRLS(err), http.StatusOK, out)
}

func (s *Server) deleteVorfallBezug(w http.ResponseWriter, r *http.Request) {
	id, ok := vorfallID(w, r)
	if !ok {
		return
	}
	bid, err := uuid.Parse(chi.URLParam(r, "bid"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	sc := scope(r)
	sc.Reason = "Bezug des Sicherheitsvorfalls entfernt"
	var out VorfallDTO
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := ladeVorfall(r, q, id)
		if err != nil {
			return err
		}
		if !darfVorfallBearbeiten(principal(r), v) {
			return verfolgungFehler{http.StatusForbidden, "Vorfälle bearbeiten ISB, Administration und die zuständige Person"}
		}
		if n, err := q.DeleteVorfallBezug(r.Context(), db.DeleteVorfallBezugParams{TenantID: sc.TenantID, VorfallID: id, ID: bid}); err != nil {
			return err
		} else if n == 0 {
			return pgx.ErrNoRows
		}
		out, err = vorfallDetail(r, q, v)
		return err
	})
	s.vorfallAntwort(w, r, mapRLS(err), http.StatusOK, out)
}

// mapRLS turns a row level security violation (no write access to the
// Verbund) into a 403.
func mapRLS(err error) error {
	if pgCode(err) == "42501" {
		return verfolgungFehler{http.StatusForbidden, "Kein Schreibzugriff auf diesen Informationsverbund"}
	}
	return err
}

// vorfallMelden informs ISB and administration (and the person in charge)
// right away: the periods run in hours, the daily reminder is too late.
func (s *Server) vorfallMelden(r *http.Request, v VorfallDTO, anlass string) {
	if s.Mail == nil {
		return
	}
	p := principal(r)
	ctx := context.WithoutCancel(r.Context())
	var empfaenger []string
	_ = s.tx.InTenant(ctx, scope(r), func(q db.Querier) error {
		es, err := q.ListMailEmpfaenger(ctx, p.TenantID)
		for _, e := range es {
			// Roles are as of the last sign-in: people who left get nothing.
			if time.Since(e.ZuletztAktiv) > inaktivNach {
				continue
			}
			if slices.ContainsFunc(e.Rollen, func(x string) bool { return slices.Contains(vorfallVerwalter, x) }) || e.Username == v.Zustaendig {
				empfaenger = append(empfaenger, e.Username)
			}
		}
		return err
	})
	betreff, text := "", ""
	switch anlass {
	case "erfasst":
		betreff = "Basalt: Sicherheitsvorfall erfasst – " + v.Titel
		text = fmt.Sprintf("%s hat einen Sicherheitsvorfall erfasst: „%s“ (entdeckt %s).\n\nBitte bewerten, ob es ein erheblicher Sicherheitsvorfall ist: dann laufen Meldefristen von 24 und 72 Stunden.",
			cmpOr(p.Name, p.Username), v.Titel, v.EntdecktAm.In(berlin).Format("02.01.2006 15:04"))
	case "erheblich":
		betreff = "Basalt: ERHEBLICHER Sicherheitsvorfall – Meldefristen laufen"
		text = fmt.Sprintf("Der Sicherheitsvorfall „%s“ wurde als erheblich eingestuft.", v.Titel)
		for _, f := range v.Fristen {
			if f.Faellig != nil && f.Status != "erledigt" {
				text += fmt.Sprintf("\n  • %s: bis %s", meldungArten[f.Art], f.Faellig.In(berlin).Format("02.01.2006 15:04"))
			}
		}
		if !v.Nis2 {
			text += "\n\nDie NIS2-Betroffenheit ist nicht als wichtige oder besonders wichtige Einrichtung erfasst; prüfe, ob Meldepflichten bestehen."
		}
	case "zustaendig":
		betreff = "Basalt: Du bist für einen Sicherheitsvorfall zuständig"
		text = fmt.Sprintf("%s hat dich als zuständig für den Sicherheitsvorfall „%s“ eingetragen.", cmpOr(p.Name, p.Username), v.Titel)
		empfaenger = []string{v.Zustaendig}
	}
	if l := s.appLink("/vorfaelle/" + v.ID.String()); l != "" {
		text += "\n\nVorfall: " + l
	}
	for _, e := range empfaenger {
		if !strings.EqualFold(e, p.Username) || anlass == "erheblich" {
			s.benachrichtigen(ctx, p.TenantID, e, "vorfall", betreff, text)
		}
	}
}
