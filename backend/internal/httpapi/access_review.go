package httpapi

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Access Review: a snapshot of "Personen & Rechte" in which every right is
// confirmed or revoked by someone other than the person holding it.
//
//	offen ──(all entries decided)──► abgeschlossen ──(+ interval)──► next review due
//
// Revoking a right Basalt manages (Verbund access of a person, manual group
// membership) takes effect at once ("erledigt"). Rights in Keycloak are
// "angefordert": the review lists the kcadm command for the Keycloak
// administration; Basalt has no realm-wide write access.

// reviewRollen conduct reviews; auditors read them (independence).
var reviewRollen = []string{auth.RoleAdmin, auth.RoleISB}

type AccessReview struct {
	ID               uuid.UUID  `json:"id"`
	Titel            string     `json:"titel"`
	Quelle           string     `json:"quelle"`
	Status           string     `json:"status"`
	FaelligAm        *string    `json:"faelligAm,omitempty"`
	IntervallMonate  int32      `json:"intervallMonate"`
	ErstelltVon      string     `json:"erstelltVon"`
	ErstelltAm       time.Time  `json:"erstelltAm"`
	AbgeschlossenVon string     `json:"abgeschlossenVon,omitempty"`
	AbgeschlossenAm  *time.Time `json:"abgeschlossenAm,omitempty"`
	Eintraege        int        `json:"eintraege"`
	Entschieden      int        `json:"entschieden"`
	Entzogen         int        `json:"entzogen"`
}

type AccessReviewEintrag struct {
	ID             uuid.UUID  `json:"id"`
	Username       string     `json:"username"`
	Name           string     `json:"name"`
	Art            string     `json:"art"`
	Gegenstand     string     `json:"gegenstand"`
	Detail         string     `json:"detail"`
	Herkunft       string     `json:"herkunft"`
	Verwaltung     string     `json:"verwaltung"`
	Entscheidung   string     `json:"entscheidung,omitempty"`
	Kommentar      string     `json:"kommentar"`
	Entzug         string     `json:"entzug,omitempty"`
	EntschiedenVon string     `json:"entschiedenVon,omitempty"`
	EntschiedenAm  *time.Time `json:"entschiedenAm,omitempty"`
	// Befehl: kcadm command for a Keycloak right whose revocation is requested.
	Befehl string `json:"befehl,omitempty"`
}

type AccessReviewDetail struct {
	AccessReview
	Eintraege []AccessReviewEintrag `json:"eintraege"`
}

type AccessReviewListe struct {
	Reviews []AccessReview `json:"reviews"`
	// NaechsteFaelligkeit: due date of the open review, or last completed
	// review + interval; null = never reviewed.
	NaechsteFaelligkeit *string `json:"naechsteFaelligkeit"`
	Ueberfaellig        bool    `json:"ueberfaellig"`
}

func datumText(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format(time.DateOnly)
	return &s
}

func toAccessReview(r db.AccessReview) AccessReview {
	out := AccessReview{ID: r.ID, Titel: r.Titel, Quelle: r.Quelle, Status: r.Status, FaelligAm: datumText(r.FaelligAm),
		IntervallMonate: r.IntervallMonate, ErstelltVon: r.CreatedBy, ErstelltAm: r.CreatedAt, AbgeschlossenVon: r.AbgeschlossenVon}
	if r.AbgeschlossenAm.Valid {
		t := r.AbgeschlossenAm.Time
		out.AbgeschlossenAm = &t
	}
	return out
}

func (s *Server) listAccessReviews(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	var rows []db.ListAccessReviewsRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		rows, err = q.ListAccessReviews(r.Context(), sc.TenantID)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := AccessReviewListe{Reviews: []AccessReview{}}
	for _, x := range rows {
		a := toAccessReview(db.AccessReview{ID: x.ID, TenantID: x.TenantID, Titel: x.Titel, Quelle: x.Quelle, Status: x.Status, FaelligAm: x.FaelligAm,
			IntervallMonate: x.IntervallMonate, CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt, AbgeschlossenVon: x.AbgeschlossenVon, AbgeschlossenAm: x.AbgeschlossenAm})
		a.Eintraege, a.Entschieden, a.Entzogen = int(x.Eintraege), int(x.Entschieden), int(x.Entzogen)
		out.Reviews = append(out.Reviews, a)
	}
	out.NaechsteFaelligkeit = naechsteFaelligkeit(out.Reviews)
	out.Ueberfaellig = out.NaechsteFaelligkeit != nil && *out.NaechsteFaelligkeit < time.Now().Format(time.DateOnly)
	writeJSON(w, http.StatusOK, out)
}

// naechsteFaelligkeit: newest open review's due date, else the newest
// completed review plus its interval (reviews are sorted newest first).
func naechsteFaelligkeit(rs []AccessReview) *string {
	for _, a := range rs {
		if a.Status == "offen" {
			return a.FaelligAm
		}
		if a.AbgeschlossenAm != nil {
			d := a.AbgeschlossenAm.AddDate(0, int(a.IntervallMonate), 0).Format(time.DateOnly)
			return &d
		}
	}
	return nil
}

func (s *Server) createAccessReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Titel           string `json:"titel"`
		FaelligAm       string `json:"faelligAm"`
		IntervallMonate int32  `json:"intervallMonate"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Titel = truncateRunes(strings.TrimSpace(in.Titel), 200)
	if in.Titel == "" {
		in.Titel = "Access Review " + time.Now().Format("02.01.2006")
	}
	if in.IntervallMonate == 0 {
		in.IntervallMonate = 6
	}
	if in.IntervallMonate < 1 || in.IntervallMonate > 24 {
		writeProblem(w, http.StatusUnprocessableEntity, "intervallMonate: 1 bis 24")
		return
	}
	faellig := pgtype.Date{}
	if in.FaelligAm != "" {
		t, err := time.Parse(time.DateOnly, in.FaelligAm)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "faelligAm: JJJJ-MM-TT")
			return
		}
		faellig = pgtype.Date{Time: t, Valid: true}
	}
	pers, err := s.personenErmitteln(r)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Access Review angelegt: "+in.Titel, maxReasonLen)
	var rev db.AccessReview
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		rev, err = q.CreateAccessReview(r.Context(), db.CreateAccessReviewParams{TenantID: sc.TenantID, Titel: in.Titel, Quelle: pers.Quelle,
			FaelligAm: faellig, IntervallMonate: in.IntervallMonate, CreatedBy: sc.Username})
		if err != nil {
			return err
		}
		for _, p := range pers.Personen {
			for _, x := range p.Rechte {
				if err := q.CreateAccessReviewEintrag(r.Context(), db.CreateAccessReviewEintragParams{TenantID: sc.TenantID, ReviewID: rev.ID,
					Username: truncateRunes(p.Username, 200), Name: truncateRunes(p.Name, 200), Art: x.Art, Gegenstand: truncateRunes(x.Gegenstand, 300),
					Detail: truncateRunes(x.Detail, 500), Herkunft: truncateRunes(x.Herkunft, 300), Verwaltung: x.Verwaltung,
					Schluessel: truncateRunes(p.Username+"|"+x.Schluessel, 300)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "access_review_angelegt", "sub", sc.ActorSub, "tenant", sc.TenantID, "review", rev.ID,
		"quelle", pers.Quelle, "request_id", middleware.GetReqID(r.Context()))
	s.accessReviewSenden(w, r, rev.ID, http.StatusCreated)
}

func (s *Server) getAccessReview(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "rid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return
	}
	s.accessReviewSenden(w, r, id, http.StatusOK)
}

func (s *Server) ladeAccessReview(r *http.Request, id uuid.UUID) (*AccessReviewDetail, error) {
	sc := scope(r)
	var out AccessReviewDetail
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rev, err := q.GetAccessReview(r.Context(), db.GetAccessReviewParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		es, err := q.ListAccessReviewEintraege(r.Context(), db.ListAccessReviewEintraegeParams{TenantID: sc.TenantID, ReviewID: id})
		if err != nil {
			return err
		}
		out.AccessReview = toAccessReview(rev)
		out.Eintraege = make([]AccessReviewEintrag, 0, len(es))
		for _, e := range es {
			x := s.toEintrag(e)
			out.AccessReview.Eintraege++
			if x.Entscheidung != "" {
				out.AccessReview.Entschieden++
			}
			if x.Entscheidung == "entziehen" {
				out.AccessReview.Entzogen++
			}
			out.Eintraege = append(out.Eintraege, x)
		}
		return nil
	})
	return &out, err
}

func (s *Server) accessReviewSenden(w http.ResponseWriter, r *http.Request, id uuid.UUID, status int) {
	out, err := s.ladeAccessReview(r, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "access review not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, status, out)
}

func (s *Server) toEintrag(e db.AccessReviewEintrag) AccessReviewEintrag {
	x := AccessReviewEintrag{ID: e.ID, Username: e.Username, Name: e.Name, Art: e.Art, Gegenstand: e.Gegenstand, Detail: e.Detail,
		Herkunft: e.Herkunft, Verwaltung: e.Verwaltung, Kommentar: e.Kommentar, EntschiedenVon: e.EntschiedenVon}
	if e.Entscheidung.Valid {
		x.Entscheidung = e.Entscheidung.String
	}
	if e.Entzug.Valid {
		x.Entzug = e.Entzug.String
	}
	if e.EntschiedenAm.Valid {
		t := e.EntschiedenAm.Time
		x.EntschiedenAm = &t
	}
	if x.Entzug == "angefordert" {
		x.Befehl = s.entzugBefehl(e)
	}
	return x
}

// entzugBefehl returns the kcadm command that revokes a Keycloak right.
func (s *Server) entzugBefehl(e db.AccessReviewEintrag) string {
	realm := shellWort(cmpOr(s.Options.KeycloakRealm, "grc"))
	user := shellWort(e.Username)
	_, schluessel, _ := strings.Cut(e.Schluessel, "|")
	teile := strings.Split(schluessel, ":")
	if len(teile) >= 2 && teile[0] == "rolle" {
		rolle := teile[1]
		realmBefehl := fmt.Sprintf("kcadm.sh remove-roles -r %s --uusername %s --rolename %s", realm, user, shellWort(rolle))
		gruppe := e.Herkunft
		if i := strings.Index(gruppe, "/"); i >= 0 {
			gruppe = gruppe[i:]
		}
		if len(teile) >= 4 && teile[2] == "realmgruppe" {
			// The key carries the exact path (Herkunft may have notes appended).
			gruppe = strings.Join(teile[3:], ":")
		}
		gruppenBefehl := fmt.Sprintf("U=$(kcadm.sh get users -r %[1]s -q username=%[2]s -q exact=true --fields id --format csv --noquotes)\n"+
			"G=$(kcadm.sh get group-by-path%[3]s -r %[1]s --fields id --format csv --noquotes)\n"+
			"kcadm.sh delete users/$U/groups/$G -r %[1]s", realm, user, shellWort(gruppe))
		switch {
		case len(teile) == 3 && teile[2] == "realm":
			return realmBefehl
		case len(teile) == 3 && teile[2] == "gruppe", len(teile) >= 4 && teile[2] == "realmgruppe":
			return gruppenBefehl
		default:
			return "# Rolle aus Realm-Rolle oder Mandanten-Untergruppe – je nach Vergabe:\n" + realmBefehl
		}
	}
	return "# In der Gruppe des Identity Providers austragen: " + e.Herkunft
}

func shellWort(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

var (
	errReviewAbgeschlossen = errors.New("review closed")
	errEigeneRechte        = errors.New("own rights")
	errBereitsEntzogen     = errors.New("already revoked")
	errUeberGruppe         = errors.New("via group")
	errFremdeEntscheidung  = errors.New("decided by someone else")
)

func (s *Server) entscheideAccessReview(w http.ResponseWriter, r *http.Request) {
	rid, err1 := uuid.Parse(chi.URLParam(r, "rid"))
	eid, err2 := uuid.Parse(chi.URLParam(r, "eid"))
	if err1 != nil || err2 != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in struct {
		Entscheidung string `json:"entscheidung"`
		Kommentar    string `json:"kommentar"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Kommentar = strings.TrimSpace(in.Kommentar)
	switch {
	case in.Entscheidung != "bestaetigt" && in.Entscheidung != "entziehen":
		writeProblem(w, http.StatusUnprocessableEntity, "entscheidung: bestaetigt oder entziehen")
		return
	case in.Entscheidung == "entziehen" && in.Kommentar == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Für einen Entzug ist eine Begründung nötig")
		return
	case len([]rune(in.Kommentar)) > 2000:
		writeProblem(w, http.StatusUnprocessableEntity, "kommentar too long")
		return
	}
	sc := scope(r)
	var saved db.AccessReviewEintrag
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		// Lock the review: no decision lands after (or during) closing.
		rev, err := q.LockAccessReview(r.Context(), db.LockAccessReviewParams{TenantID: sc.TenantID, ID: rid})
		if err != nil {
			return err
		}
		if rev.Status != "offen" {
			return errReviewAbgeschlossen
		}
		e, err := q.GetAccessReviewEintrag(r.Context(), db.GetAccessReviewEintragParams{TenantID: sc.TenantID, ReviewID: rid, ID: eid})
		if err != nil {
			return err
		}
		if strings.EqualFold(e.Username, sc.Username) {
			return errEigeneRechte
		}
		if e.Entzug.Valid && e.Entzug.String == "erledigt" {
			return errBereitsEntzogen // executed: cannot be confirmed afterwards
		}
		// Another reviewer's decision is not silently replaced.
		if e.Entscheidung.Valid && !strings.EqualFold(e.EntschiedenVon, sc.Username) {
			return errFremdeEntscheidung
		}
		entzug := pgtype.Text{}
		if in.Entscheidung == "entziehen" {
			sc.Reason = truncate("Access Review „"+rev.Titel+"“: Entzug "+e.Gegenstand+" für "+e.Username+" – "+in.Kommentar, maxReasonLen)
			status, err := entziehen(r, q, sc.TenantID, e)
			if err != nil {
				return err
			}
			entzug = pgtype.Text{String: status, Valid: true}
		}
		saved, err = q.EntscheideAccessReviewEintrag(r.Context(), db.EntscheideAccessReviewEintragParams{
			Entscheidung: pgtype.Text{String: in.Entscheidung, Valid: true}, Kommentar: in.Kommentar, Entzug: entzug,
			EntschiedenVon: sc.Username, TenantID: sc.TenantID, ReviewID: rid, ID: eid})
		if errors.Is(err, pgx.ErrNoRows) {
			// Concurrent revocation or closing in between: roll back.
			return errBereitsEntzogen
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "access review or entry not found")
	case errors.Is(err, errReviewAbgeschlossen):
		writeProblem(w, http.StatusConflict, "Das Review ist abgeschlossen")
	case errors.Is(err, errEigeneRechte):
		writeProblem(w, http.StatusForbidden, "Eigene Rechte bestätigt oder entzieht eine andere Person (Vier-Augen-Prinzip)")
	case errors.Is(err, errBereitsEntzogen):
		writeProblem(w, http.StatusConflict, "Das Recht ist bereits entzogen oder das Review wurde zwischenzeitlich geändert – bitte neu laden")
	case errors.Is(err, errFremdeEntscheidung):
		writeProblem(w, http.StatusConflict, "Diesen Eintrag hat bereits eine andere Person entschieden")
	case errors.Is(err, errUeberGruppe):
		writeProblem(w, http.StatusUnprocessableEntity, "Dieser Zugriff kommt über eine Gruppe – entziehe die Mitgliedschaft in der Gruppe")
	case err != nil:
		s.internalError(w, r, err)
	default:
		if in.Entscheidung == "entziehen" {
			s.log.Info("security", "event", "access_review_entzug", "sub", sc.ActorSub, "tenant", sc.TenantID, "review", rid,
				"person", saved.Username, "gegenstand", saved.Gegenstand, "status", saved.Entzug.String, "request_id", middleware.GetReqID(r.Context()))
		}
		writeJSON(w, http.StatusOK, s.toEintrag(saved))
	}
}

// entziehen revokes a right Basalt manages; Keycloak rights are requested.
func entziehen(r *http.Request, q db.Querier, tenant string, e db.AccessReviewEintrag) (string, error) {
	if e.Verwaltung != "basalt" {
		return "angefordert", nil
	}
	_, schluessel, _ := strings.Cut(e.Schluessel, "|")
	teile := strings.Split(schluessel, ":")
	switch {
	case len(teile) == 2 && teile[0] == "verbund":
		vid, err := uuid.Parse(teile[1])
		if err != nil {
			return "", err
		}
		_, err = q.DeleteVerbundBerechtigungPerson(r.Context(), db.DeleteVerbundBerechtigungPersonParams{TenantID: tenant, VerbundID: vid, Username: e.Username})
		return "erledigt", err
	case len(teile) == 4 && teile[0] == "verbund":
		return "", errUeberGruppe
	case len(teile) == 2 && teile[0] == "gruppe":
		gid, err := uuid.Parse(teile[1])
		if err != nil {
			return "", err
		}
		n, err := q.DeleteGruppenMitgliedManuell(r.Context(), db.DeleteGruppenMitgliedManuellParams{TenantID: tenant, GruppeID: gid, Username: e.Username})
		if err != nil {
			return "", err
		}
		if n == 0 {
			// Membership now comes from the identity provider (or is gone):
			// nothing removed here.
			return "angefordert", nil
		}
		return "erledigt", nil
	}
	return "angefordert", nil
}

func (s *Server) abschliessenAccessReview(w http.ResponseWriter, r *http.Request) {
	rid, err := uuid.Parse(chi.URLParam(r, "rid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.ladeAccessReview(r, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "access review not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if d.Entschieden < d.AccessReview.Eintraege {
		writeProblem(w, http.StatusConflict, fmt.Sprintf("Noch %d Einträge ohne Entscheidung", d.AccessReview.Eintraege-d.Entschieden))
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Access Review abgeschlossen: "+d.Titel, maxReasonLen)
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.LockAccessReview(r.Context(), db.LockAccessReviewParams{TenantID: sc.TenantID, ID: rid}); err != nil {
			return err
		}
		_, err := q.AbschliessenAccessReview(r.Context(), db.AbschliessenAccessReviewParams{AbgeschlossenVon: sc.Username, TenantID: sc.TenantID, ID: rid})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusConflict, "Das Review ist bereits abgeschlossen oder hat Einträge ohne Entscheidung")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.accessReviewSenden(w, r, rid, http.StatusOK)
}

// exportAccessReview: CSV (Excel-compatible) as audit evidence.
func (s *Server) exportAccessReview(w http.ResponseWriter, r *http.Request) {
	rid, err := uuid.Parse(chi.URLParam(r, "rid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.ladeAccessReview(r, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "access review not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	var b bytes.Buffer
	b.WriteString("\xEF\xBB\xBF")
	cw := csv.NewWriter(&b)
	cw.Comma = ';'
	_ = cw.Write([]string{"Review", report.EntschaerfeFormel(d.Titel), "Status", d.Status, "Datenquelle", d.Quelle, "angelegt", d.ErstelltAm.Format("02.01.2006"), "von", report.EntschaerfeFormel(d.ErstelltVon)})
	_ = cw.Write([]string{"Person", "Name", "Art", "Recht", "Detail", "Herkunft", "verwaltet in", "Entscheidung", "Kommentar", "Entzug", "entschieden von", "am"})
	for _, e := range d.Eintraege {
		am := ""
		if e.EntschiedenAm != nil {
			am = e.EntschiedenAm.Format("02.01.2006 15:04")
		}
		_ = cw.Write([]string{report.EntschaerfeFormel(e.Username), report.EntschaerfeFormel(e.Name), e.Art, report.EntschaerfeFormel(e.Gegenstand), report.EntschaerfeFormel(e.Detail), report.EntschaerfeFormel(e.Herkunft), e.Verwaltung,
			e.Entscheidung, report.EntschaerfeFormel(e.Kommentar), e.Entzug, report.EntschaerfeFormel(e.EntschiedenVon), am})
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="access-review.csv"`)
	_, _ = w.Write(b.Bytes())
}
