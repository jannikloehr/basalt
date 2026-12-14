package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Comments and questions on objects of a Verbund. Everyone who documents
// or audits may comment; @username mentions show up under "my tasks".

// KommentarRoles may write comments (documenting and auditing roles).
var KommentarRoles = append(slices.Clone(auth.WriteRoles), auth.RoleAuditor)

var reErwaehnung = regexp.MustCompile(`(?:^|[^\p{L}\p{N}._-])@([A-Za-z0-9._-]{1,60})`)

type KommentarZiel struct {
	Objekt        string     `json:"objekt"` // umsetzung | zielobjekt | risiko | pruefpunkt | verbund
	ZielobjektID  *uuid.UUID `json:"zielobjektId"`
	AnforderungID *uuid.UUID `json:"anforderungId"`
	RisikoID      *uuid.UUID `json:"risikoId"`
	PruefpunktID  *uuid.UUID `json:"pruefpunktId"`
}

type KommentarDTO struct {
	ID          uuid.UUID  `json:"id"`
	AntwortAuf  *uuid.UUID `json:"antwortAuf"`
	Text        string     `json:"text"`
	Erwaehnt    []string   `json:"erwaehnt"`
	Erledigt    bool       `json:"erledigt"`
	ErledigtVon string     `json:"erledigtVon"`
	ErledigtAm  *time.Time `json:"erledigtAm"`
	Autor       string     `json:"autor"`
	AutorName   string     `json:"autorName"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func toKommentarDTO(k db.Kommentar) KommentarDTO {
	d := KommentarDTO{ID: k.ID, AntwortAuf: uuidPtr(k.AntwortAuf), Text: k.Text, Erwaehnt: k.Erwaehnt, Erledigt: k.Erledigt,
		ErledigtVon: k.ErledigtVon, Autor: k.Autor, AutorName: k.AutorName, CreatedAt: k.CreatedAt}
	if k.ErledigtAm.Valid {
		t := k.ErledigtAm.Time
		d.ErledigtAm = &t
	}
	if d.Erwaehnt == nil {
		d.Erwaehnt = []string{}
	}
	return d
}

func zielAusQuery(r *http.Request) (KommentarZiel, error) {
	q := r.URL.Query()
	z := KommentarZiel{Objekt: q.Get("objekt")}
	for name, ziel := range map[string]**uuid.UUID{"zielobjekt": &z.ZielobjektID, "anforderung": &z.AnforderungID, "risiko": &z.RisikoID, "pruefpunkt": &z.PruefpunktID} {
		if s := q.Get(name); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				return z, errors.New("invalid " + name)
			}
			*ziel = &id
		}
	}
	return z, z.normalisieren()
}

// normalisieren checks the object kind and drops ids that do not belong to it.
func (z *KommentarZiel) normalisieren() error {
	switch z.Objekt {
	case "umsetzung":
		z.RisikoID, z.PruefpunktID = nil, nil
		if z.AnforderungID == nil {
			return errors.New("anforderungId is required")
		}
	case "zielobjekt":
		z.AnforderungID, z.RisikoID, z.PruefpunktID = nil, nil, nil
		if z.ZielobjektID == nil {
			return errors.New("zielobjektId is required")
		}
	case "risiko":
		z.ZielobjektID, z.AnforderungID, z.PruefpunktID = nil, nil, nil
		if z.RisikoID == nil {
			return errors.New("risikoId is required")
		}
	case "pruefpunkt":
		z.ZielobjektID, z.AnforderungID, z.RisikoID = nil, nil, nil
		if z.PruefpunktID == nil {
			return errors.New("pruefpunktId is required")
		}
	case "verbund":
		z.ZielobjektID, z.AnforderungID, z.RisikoID, z.PruefpunktID = nil, nil, nil, nil
	default:
		return errors.New("objekt must be umsetzung, zielobjekt, risiko, pruefpunkt or verbund")
	}
	return nil
}

var errFremdesObjekt = errors.New("object does not belong to this Verbund")

// pruefeZiel checks that the commented object belongs to the Verbund.
func pruefeZiel(r *http.Request, q db.Querier, tenant string, vid uuid.UUID, z KommentarZiel) error {
	if z.AnforderungID != nil {
		ks, err := verbundKataloge(r, q, tenant, vid)
		if err != nil {
			return err
		}
		ok, err := q.AnforderungInKatalogen(r.Context(), db.AnforderungInKatalogenParams{ID: *z.AnforderungID, KatalogIds: katalogIDs(ks)})
		if err != nil {
			return err
		}
		if !ok {
			return errFremdesObjekt
		}
	}
	if z.RisikoID != nil {
		x, err := q.GetRisiko(r.Context(), db.GetRisikoParams{TenantID: tenant, ID: *z.RisikoID})
		if err != nil || x.VerbundID != vid {
			return errFremdesObjekt
		}
	}
	if z.PruefpunktID != nil {
		x, err := q.GetAuditPruefpunkt(r.Context(), db.GetAuditPruefpunktParams{TenantID: tenant, ID: *z.PruefpunktID})
		if err != nil || x.VerbundID != vid {
			return errFremdesObjekt
		}
	}
	// Target objects are checked by the foreign key (zielobjekt_id, verbund_id).
	return nil
}

func (s *Server) listKommentare(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	z, err := zielAusQuery(r)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	out := []KommentarDTO{}
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		rows, err := q.ListKommentare(r.Context(), db.ListKommentareParams{TenantID: sc.TenantID, VerbundID: vid, Objekt: z.Objekt,
			ZielobjektID: optUUID(z.ZielobjektID), AnforderungID: optUUID(z.AnforderungID), RisikoID: optUUID(z.RisikoID), PruefpunktID: optUUID(z.PruefpunktID)})
		for _, k := range rows {
			out = append(out, toKommentarDTO(k))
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

type OffeneKommentare struct {
	KommentarZiel
	Anzahl int32 `json:"anzahl"`
}

// listOffeneKommentare returns the number of open comments per object.
func (s *Server) listOffeneKommentare(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	out := []OffeneKommentare{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.OffeneKommentare(r.Context(), db.OffeneKommentareParams{TenantID: sc.TenantID, VerbundID: vid})
		for _, x := range rows {
			out = append(out, OffeneKommentare{KommentarZiel{Objekt: x.Objekt, ZielobjektID: uuidPtr(x.ZielobjektID),
				AnforderungID: uuidPtr(x.AnforderungID), RisikoID: uuidPtr(x.RisikoID), PruefpunktID: uuidPtr(x.PruefpunktID)}, x.Anzahl})
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createKommentar(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		KommentarZiel
		Text       string     `json:"text"`
		AntwortAuf *uuid.UUID `json:"antwortAuf"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || utf8.RuneCountInString(in.Text) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "text must be 1-4000 characters")
		return
	}
	sc := scope(r)
	p := principal(r)
	var k db.Kommentar
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z := in.KommentarZiel
		if in.AntwortAuf != nil {
			// A reply belongs to the same object as its root comment.
			root, err := q.GetKommentar(r.Context(), db.GetKommentarParams{TenantID: sc.TenantID, ID: *in.AntwortAuf})
			if err != nil || root.VerbundID != vid {
				return errFremdesObjekt
			}
			if root.AntwortAuf.Valid {
				in.AntwortAuf = uuidPtr(root.AntwortAuf) // replies to replies go to the root
			}
			z = KommentarZiel{Objekt: root.Objekt, ZielobjektID: uuidPtr(root.ZielobjektID), AnforderungID: uuidPtr(root.AnforderungID),
				RisikoID: uuidPtr(root.RisikoID), PruefpunktID: uuidPtr(root.PruefpunktID)}
		} else {
			if err := z.normalisieren(); err != nil {
				return &eingabeFehler{err.Error()}
			}
			if err := pruefeZiel(r, q, sc.TenantID, vid, z); err != nil {
				return err
			}
		}
		// Mentions: only people known in this tenant.
		var namen []string
		for _, m := range reErwaehnung.FindAllStringSubmatch(in.Text, 20) {
			if !slices.Contains(namen, m[1]) {
				namen = append(namen, m[1])
			}
		}
		erwaehnt := []string{}
		if len(namen) > 0 {
			bekannt, err := q.BekannteBenutzer(r.Context(), db.BekannteBenutzerParams{TenantID: sc.TenantID, Usernames: namen})
			if err != nil {
				return err
			}
			// Only people who may see this Verbund: a mention must not
			// reveal a restricted Verbund (in "Rückfragen" or by mail).
			v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
			if err != nil {
				return err
			}
			for _, u := range bekannt {
				b, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: u})
				if err != nil {
					return err
				}
				x, err := rechteVon(r, q, v, u, b.Rollen)
				if err != nil {
					return err
				}
				if x.Zugriff != "" {
					erwaehnt = append(erwaehnt, u)
				}
			}
		}
		var err error
		k, err = q.InsertKommentar(r.Context(), db.InsertKommentarParams{TenantID: sc.TenantID, VerbundID: vid, Objekt: z.Objekt,
			ZielobjektID: optUUID(z.ZielobjektID), AnforderungID: optUUID(z.AnforderungID), RisikoID: optUUID(z.RisikoID),
			PruefpunktID: optUUID(z.PruefpunktID), AntwortAuf: optUUID(in.AntwortAuf), Text: in.Text, Erwaehnt: erwaehnt,
			Autor: p.Username, AutorName: p.Name})
		return err
	})
	var ef *eingabeFehler
	switch {
	case errors.As(err, &ef):
		writeProblem(w, http.StatusUnprocessableEntity, ef.msg)
	case errors.Is(err, errFremdesObjekt) || pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "Das Objekt gehört nicht zu diesem Informationsverbund")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.erwaehnungMelden(r, vid, k.Erwaehnt)
		writeJSON(w, http.StatusCreated, toKommentarDTO(k))
	}
}

type eingabeFehler struct{ msg string }

func (e *eingabeFehler) Error() string { return e.msg }

func (s *Server) setKommentarErledigt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Erledigt bool `json:"erledigt"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	var k db.Kommentar
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		k, err = q.SetKommentarErledigt(r.Context(), db.SetKommentarErledigtParams{Erledigt: in.Erledigt, Von: principal(r).Username,
			TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "comment not found (replies cannot be resolved)")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toKommentarDTO(k))
	}
}

// deleteKommentar: authors delete their own comments; ISB/administration any.
func (s *Server) deleteKommentar(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	p := principal(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		k, err := q.GetKommentar(r.Context(), db.GetKommentarParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if k.Autor != p.Username && !p.HasAnyRole(auth.DeleteRoles...) {
			return errNichtErlaubt
		}
		_, err = q.DeleteKommentar(r.Context(), db.DeleteKommentarParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "comment not found")
	case errors.Is(err, errNichtErlaubt):
		writeProblem(w, http.StatusForbidden, "Nur eigene Kommentare löschen (ISB: alle)")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

var errNichtErlaubt = errors.New("not allowed")

type Rueckfrage struct {
	ID        uuid.UUID `json:"id"`
	VerbundID uuid.UUID `json:"verbundId"`
	Verbund   string    `json:"verbund"`
	KommentarZiel
	AuditID    *uuid.UUID `json:"auditId"`
	Text       string     `json:"text"`
	AutorName  string     `json:"autorName"`
	CreatedAt  time.Time  `json:"createdAt"`
	Kennung    string     `json:"kennung"`
	Titel      string     `json:"titel"`
	Zielobjekt string     `json:"zielobjekt"`
}

// getRueckfragen handles GET /rueckfragen: open questions mentioning me.
func (s *Server) getRueckfragen(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []Rueckfrage{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.MeineRueckfragen(r.Context(), db.MeineRueckfragenParams{TenantID: sc.TenantID, Username: principal(r).Username})
		for _, x := range rows {
			rf := Rueckfrage{ID: x.ID, VerbundID: x.VerbundID, Verbund: x.Verbund, KommentarZiel: KommentarZiel{Objekt: x.Objekt,
				ZielobjektID: uuidPtr(x.ZielobjektID), AnforderungID: uuidPtr(x.AnforderungID), RisikoID: uuidPtr(x.RisikoID),
				PruefpunktID: uuidPtr(x.PruefpunktID)}, Text: x.Text, AutorName: x.AutorName, CreatedAt: x.CreatedAt,
				Kennung: x.Kennung, Titel: x.Titel, Zielobjekt: x.Zielobjekt}
			if a, err := uuid.Parse(x.AuditID); err == nil {
				rf.AuditID = &a
			}
			out = append(out, rf)
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
