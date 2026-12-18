package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

const (
	entityZielobjekt = "zielobjekt"
	entityBeziehung  = "beziehung"
	maxAttrBytes     = 64 << 10
)

// --- DTOs -------------------------------------------------------------------

type Zielobjekt struct {
	ID             uuid.UUID       `json:"id"`
	VerbundID      uuid.UUID       `json:"verbundId"`
	Typ            string          `json:"typ"`
	Kuerzel        string          `json:"kuerzel"`
	Name           string          `json:"name"`
	Beschreibung   string          `json:"beschreibung"`
	Anzahl         int32           `json:"anzahl"`
	Verantwortlich string          `json:"verantwortlich"`
	Attribute      json.RawMessage `json:"attribute"`
	ExternalID     *string         `json:"externalId"`
	Version        int32           `json:"version"`
	CreatedBy      string          `json:"createdBy"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

func toZielobjekt(z db.Zielobjekt) Zielobjekt {
	out := Zielobjekt{
		ID: z.ID, VerbundID: z.VerbundID, Typ: z.Typ, Kuerzel: z.Kuerzel, Name: z.Name,
		Beschreibung: z.Beschreibung, Anzahl: z.Anzahl, Verantwortlich: z.Verantwortlich,
		Attribute: z.Attribute, Version: z.Version, CreatedBy: z.CreatedBy,
		CreatedAt: z.CreatedAt, UpdatedAt: z.UpdatedAt,
	}
	if z.ExternalID.Valid {
		out.ExternalID = &z.ExternalID.String
	}
	return out
}

type Beziehung struct {
	ID           uuid.UUID       `json:"id"`
	VerbundID    uuid.UUID       `json:"verbundId"`
	QuelleID     uuid.UUID       `json:"quelleId"`
	ZielID       uuid.UUID       `json:"zielId"`
	Typ          string          `json:"typ"`
	Beschreibung string          `json:"beschreibung"`
	Attribute    json.RawMessage `json:"attribute"`
	Version      int32           `json:"version"`
	CreatedBy    string          `json:"createdBy"`
	CreatedAt    time.Time       `json:"createdAt"`
}

func toBeziehung(b db.Beziehung) Beziehung {
	return Beziehung{
		ID: b.ID, VerbundID: b.VerbundID, QuelleID: b.QuelleID, ZielID: b.ZielID, Typ: b.Typ,
		Beschreibung: b.Beschreibung, Attribute: b.Attribute, Version: b.Version, CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt,
	}
}

// --- Postgres error mapping -------------------------------------------------

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// --- Registry ---------------------------------------------------------------

func (s *Server) objekttypen(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"objekttypen":     registry.Objekttypen(),
		"beziehungstypen": registry.Beziehungstypen(),
	})
}

// --- Zielobjekte ------------------------------------------------------------

type zielobjektInput struct {
	Typ            string          `json:"typ"` // create only
	Kuerzel        string          `json:"kuerzel"`
	Name           string          `json:"name"`
	Beschreibung   string          `json:"beschreibung"`
	Anzahl         int32           `json:"anzahl"`
	Verantwortlich string          `json:"verantwortlich"`
	Attribute      json.RawMessage `json:"attribute"`
	Version        int32           `json:"version"`
}

func (in *zielobjektInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Kuerzel = strings.TrimSpace(in.Kuerzel)
	in.Verantwortlich = strings.TrimSpace(in.Verantwortlich)
	if in.Anzahl == 0 {
		in.Anzahl = 1
	}
	if len(bytes.TrimSpace(in.Attribute)) == 0 || bytes.Equal(bytes.TrimSpace(in.Attribute), []byte("null")) {
		in.Attribute = json.RawMessage("{}")
	}
	var obj map[string]any
	switch {
	case in.Name == "":
		return errors.New("name is required")
	case utf8.RuneCountInString(in.Name) > 200:
		return errors.New("name must be at most 200 characters")
	case utf8.RuneCountInString(in.Kuerzel) > 30:
		return errors.New("kuerzel must be at most 30 characters")
	case utf8.RuneCountInString(in.Beschreibung) > 10000:
		return errors.New("beschreibung must be at most 10000 characters")
	case utf8.RuneCountInString(in.Verantwortlich) > 200:
		return errors.New("verantwortlich must be at most 200 characters")
	case in.Anzahl < 1 || in.Anzahl > 1_000_000:
		return errors.New("anzahl must be between 1 and 1000000")
	case len(in.Attribute) > maxAttrBytes:
		return errors.New("attribute too large")
	case json.Unmarshal(in.Attribute, &obj) != nil || obj == nil:
		return errors.New("attribute must be a JSON object")
	}
	if raw, ok := obj["zone"]; ok {
		z, isStr := raw.(string)
		if !isStr || !slices.Contains(zonen, z) {
			return errors.New("attribute.zone must be one of " + strings.Join(zonen, ", "))
		}
	}
	if raw, ok := obj["kategorien"]; ok {
		list, ok := raw.([]any)
		if !ok || len(list) > 30 {
			return errors.New("attribute.kategorien must be a list of at most 30 strings")
		}
		for _, v := range list {
			if s, ok := v.(string); !ok || s == "" || utf8.RuneCountInString(s) > 100 {
				return errors.New("attribute.kategorien must contain non-empty strings (max. 100 characters)")
			}
		}
	}
	return nil
}

func (s *Server) listZielobjekte(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var rows []db.Zielobjekt
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		var err error
		rows, err = q.ListZielobjekte(r.Context(), db.ListZielobjekteParams{TenantID: sc.TenantID, VerbundID: vid})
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
	out := make([]Zielobjekt, 0, len(rows))
	for _, z := range rows {
		out = append(out, toZielobjekt(z))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createZielobjekt(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in zielobjektInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	typ, known := registry.ObjekttypByKey(in.Typ)
	if !known {
		writeProblem(w, http.StatusUnprocessableEntity, "unknown typ")
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	sc := scope(r)
	p := principal(r)
	var created db.Zielobjekt
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		// Check ownership first so that no other constraint can leak information.
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if in.Kuerzel == "" {
			n, err := q.NextKuerzelNumber(r.Context(), db.NextKuerzelNumberParams{
				Prefix: typ.Prefix, TenantID: sc.TenantID, VerbundID: vid,
			})
			if err != nil {
				return err
			}
			in.Kuerzel = fmt.Sprintf("%s-%03d", typ.Prefix, n+1)
		}
		var err error
		created, err = q.CreateZielobjekt(r.Context(), db.CreateZielobjektParams{
			TenantID: sc.TenantID, VerbundID: vid, Typ: typ.Key, Kuerzel: in.Kuerzel, Name: in.Name,
			Beschreibung: in.Beschreibung, Anzahl: in.Anzahl, Verantwortlich: in.Verantwortlich,
			Attribute: in.Attribute, CreatedBy: p.Username,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "kuerzel is already used in this informationsverbund")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/zielobjekte/"+created.ID.String())
	writeJSON(w, http.StatusCreated, toZielobjekt(created))
}

func (s *Server) getZielobjekt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var z db.Zielobjekt
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		z, err = q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toZielobjekt(z))
}

func (s *Server) updateZielobjekt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in zielobjektInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if in.Version < 1 {
		writeProblem(w, http.StatusUnprocessableEntity, "version is required")
		return
	}
	sc := scope(r)
	var updated db.Zielobjekt
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		cur, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if in.Typ != "" && in.Typ != cur.Typ {
			return errTypChange
		}
		updated, err = q.UpdateZielobjekt(r.Context(), db.UpdateZielobjektParams{
			TenantID: sc.TenantID, ID: id, Version: in.Version, Kuerzel: in.Kuerzel, Name: in.Name,
			Beschreibung: in.Beschreibung, Anzahl: in.Anzahl, Verantwortlich: in.Verantwortlich,
			Attribute: in.Attribute,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case errors.Is(err, errTypChange):
		writeProblem(w, http.StatusUnprocessableEntity, errTypChange.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "zielobjekt was modified by someone else; reload and retry")
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "kuerzel is already used in this informationsverbund")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toZielobjekt(updated))
	}
}

var errTypChange = errors.New("typ cannot be changed; create a new object instead")

func (s *Server) deleteZielobjekt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		// Audit findings in follow-up would go with the object (cascade).
		if k, err := q.FeststellungenInVerfolgungAmZielobjekt(r.Context(), db.FeststellungenInVerfolgungAmZielobjektParams{
			TenantID: sc.TenantID, ZielobjektID: pgtype.UUID{Bytes: id, Valid: true}}); err != nil {
			return err
		} else if k > 0 {
			return fmt.Errorf("%w: %d", errFeststellungenAmObjekt, k)
		}
		n, err = q.DeleteZielobjekt(r.Context(), db.DeleteZielobjektParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if errors.Is(err, errFeststellungenAmObjekt) {
		writeProblem(w, http.StatusConflict, "Am Zielobjekt hängen Audit-Feststellungen in Nachverfolgung; erst schließen oder zurücksetzen")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// zielobjektSnapshot mirrors to_jsonb(zielobjekt).
type zielobjektSnapshot struct {
	ID             uuid.UUID       `json:"id"`
	VerbundID      uuid.UUID       `json:"verbund_id"`
	Typ            string          `json:"typ"`
	Kuerzel        string          `json:"kuerzel"`
	Name           string          `json:"name"`
	Beschreibung   string          `json:"beschreibung"`
	Anzahl         int32           `json:"anzahl"`
	Verantwortlich string          `json:"verantwortlich"`
	Attribute      json.RawMessage `json:"attribute"`
	ExternalID     *string         `json:"external_id"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
}

type beziehungSnapshot struct {
	ID           uuid.UUID       `json:"id"`
	VerbundID    uuid.UUID       `json:"verbund_id"`
	QuelleID     uuid.UUID       `json:"quelle_id"`
	ZielID       uuid.UUID       `json:"ziel_id"`
	Typ          string          `json:"typ"`
	Beschreibung string          `json:"beschreibung"`
	Attribute    json.RawMessage `json:"attribute"`
	Version      int32           `json:"version"`
	CreatedBy    string          `json:"created_by"`
	CreatedAt    time.Time       `json:"created_at"`
}

// restoreZielobjekt restores an older state; for a deleted object it also
// restores the relationships that were deleted in the same transaction.
func (s *Server) restoreZielobjekt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		EventID int64  `json:"eventId"`
		Reason  string `json:"reason"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	sc.Restore = true
	sc.Reason = truncate(in.Reason, maxReasonLen)
	var restored db.Zielobjekt
	var restoredEdges int
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ev, err := q.GetChangeEvent(r.Context(), db.GetChangeEventParams{TenantID: sc.TenantID, ID: in.EventID})
		if err != nil {
			return err
		}
		if ev.EntityType != entityZielobjekt || ev.EntityID != id {
			return errEventMismatch
		}
		if len(ev.After) == 0 {
			return errNotRestorable
		}
		var snap zielobjektSnapshot
		if err := json.Unmarshal(ev.After, &snap); err != nil {
			return err
		}
		maxV, err := q.MaxEntityVersion(r.Context(), db.MaxEntityVersionParams{
			TenantID: sc.TenantID, EntityType: entityZielobjekt, EntityID: id,
		})
		if err != nil {
			return err
		}
		cur, err := q.LockZielobjekt(r.Context(), db.LockZielobjektParams{TenantID: sc.TenantID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			ext := pgtype.Text{}
			if snap.ExternalID != nil {
				ext = pgtype.Text{String: *snap.ExternalID, Valid: true}
			}
			restored, err = q.RestoreZielobjektInsert(r.Context(), db.RestoreZielobjektInsertParams{
				ID: id, TenantID: sc.TenantID, VerbundID: snap.VerbundID, Typ: snap.Typ, Kuerzel: snap.Kuerzel,
				Name: snap.Name, Beschreibung: snap.Beschreibung, Anzahl: snap.Anzahl,
				Verantwortlich: snap.Verantwortlich, Attribute: snap.Attribute, ExternalID: ext,
				NewVersion: maxV + 1, CreatedBy: snap.CreatedBy, CreatedAt: snap.CreatedAt,
			})
			if err != nil {
				return err
			}
			restoredEdges, err = s.restoreCascadedEdges(r, q, sc.TenantID, id)
			return err
		}
		if err != nil {
			return err
		}
		if cur.Kuerzel == snap.Kuerzel && cur.Name == snap.Name && cur.Beschreibung == snap.Beschreibung &&
			cur.Anzahl == snap.Anzahl && cur.Verantwortlich == snap.Verantwortlich && jsonEqual(cur.Attribute, snap.Attribute) {
			return errAlreadyCurrent
		}
		restored, err = q.RestoreZielobjektUpdate(r.Context(), db.RestoreZielobjektUpdateParams{
			TenantID: sc.TenantID, ID: id, Kuerzel: snap.Kuerzel, Name: snap.Name, Beschreibung: snap.Beschreibung,
			Anzahl: snap.Anzahl, Verantwortlich: snap.Verantwortlich, Attribute: snap.Attribute,
			NewVersion: max(maxV, cur.Version) + 1,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "change event not found")
	case errors.Is(err, errEventMismatch), errors.Is(err, errNotRestorable):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errAlreadyCurrent):
		writeProblem(w, http.StatusConflict, errAlreadyCurrent.Error())
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "kuerzel of the restored state is used by another object")
	case errors.Is(err, errSkipEdge):
		writeProblem(w, http.StatusConflict, errSkipEdge.Error())
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusConflict, "the informationsverbund of this object no longer exists")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.Header().Set("X-Restored-Relations", fmt.Sprint(restoredEdges))
		writeJSON(w, http.StatusOK, toZielobjekt(restored))
	}
}

// restoreCascadedEdges re-creates relationships removed together with the
// object (same transaction), as long as both endpoints exist again.
func (s *Server) restoreCascadedEdges(r *http.Request, q db.Querier, tenant string, objID uuid.UUID) (int, error) {
	hist, err := q.ListEntityHistory(r.Context(), db.ListEntityHistoryParams{
		TenantID: tenant, EntityType: entityZielobjekt, EntityID: objID,
	})
	if err != nil {
		return 0, err
	}
	// Newest first: hist[0] is the restore just written; find the deletion before it.
	var del *db.ChangeEvent
	for i := range hist {
		if hist[i].Action == "delete" {
			del = &hist[i]
			break
		}
	}
	if del == nil {
		return 0, nil
	}
	evs, err := q.ListTxDeletions(r.Context(), db.ListTxDeletionsParams{TenantID: tenant, Txid: del.Txid})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range evs {
		if e.EntityType != entityBeziehung {
			continue
		}
		var b beziehungSnapshot
		if err := json.Unmarshal(e.Before, &b); err != nil {
			return n, err
		}
		_, err := q.RestoreBeziehung(r.Context(), db.RestoreBeziehungParams{
			ID: b.ID, TenantID: tenant, VerbundID: b.VerbundID, QuelleID: b.QuelleID, ZielID: b.ZielID,
			Typ: b.Typ, Beschreibung: b.Beschreibung, Attribute: b.Attribute, NewVersion: b.Version + 1,
			CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt,
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows): // already exists (ON CONFLICT DO NOTHING)
		case pgCode(err) == pgForeignKeyViolation: // other endpoint still deleted
			return n, errSkipEdge
		case err != nil:
			return n, err
		default:
			n++
		}
	}
	return n, nil
}

// errSkipEdge aborts: a foreign-key error poisons the transaction, so the
// whole restore is rejected and the user restores the other endpoint first.
var errSkipEdge = errors.New("a related object is still deleted; restore it first")

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return bytes.Equal(ax, by)
}

// --- Beziehungen ------------------------------------------------------------

func (s *Server) listBeziehungen(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var rows []db.Beziehung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		rows, err = q.ListBeziehungen(r.Context(), db.ListBeziehungenParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]Beziehung, 0, len(rows))
	for _, b := range rows {
		out = append(out, toBeziehung(b))
	}
	writeJSON(w, http.StatusOK, out)
}

var (
	errRelationNotAllowed = errors.New("this relation type is not allowed between these object types")
	errCycle              = errors.New("this dependency would create a cycle")
	errWrongVerbund       = errors.New("both objects must belong to this informationsverbund")
)

func (s *Server) createBeziehung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		QuelleID     uuid.UUID       `json:"quelleId"`
		ZielID       uuid.UUID       `json:"zielId"`
		Typ          string          `json:"typ"`
		Beschreibung string          `json:"beschreibung"`
		Attribute    json.RawMessage `json:"attribute"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	bt, known := registry.BeziehungstypByKey(in.Typ)
	if !known {
		writeProblem(w, http.StatusUnprocessableEntity, "unknown typ")
		return
	}
	if in.QuelleID == in.ZielID {
		writeProblem(w, http.StatusUnprocessableEntity, "an object cannot relate to itself")
		return
	}
	if utf8.RuneCountInString(in.Beschreibung) > 2000 {
		writeProblem(w, http.StatusUnprocessableEntity, "beschreibung must be at most 2000 characters")
		return
	}
	if len(bytes.TrimSpace(in.Attribute)) == 0 {
		in.Attribute = json.RawMessage("{}")
	}
	var obj map[string]any
	if len(in.Attribute) > maxAttrBytes || json.Unmarshal(in.Attribute, &obj) != nil || obj == nil {
		writeProblem(w, http.StatusUnprocessableEntity, "attribute must be a JSON object")
		return
	}
	sc := scope(r)
	p := principal(r)
	var created db.Beziehung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		quelle, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: in.QuelleID})
		if err != nil {
			return err
		}
		ziel, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: in.ZielID})
		if err != nil {
			return err
		}
		if quelle.VerbundID != vid || ziel.VerbundID != vid {
			return errWrongVerbund
		}
		if !bt.Allowed(quelle.Typ, ziel.Typ) {
			return errRelationNotAllowed
		}
		if bt.Vererbung {
			cyc, err := q.WouldCreateCycle(r.Context(), db.WouldCreateCycleParams{
				QuelleID: in.QuelleID, ZielID: in.ZielID, TenantID: sc.TenantID, Typen: registry.VererbungTypen(),
			})
			if err != nil {
				return err
			}
			if cyc {
				return errCycle
			}
		}
		created, err = q.CreateBeziehung(r.Context(), db.CreateBeziehungParams{
			TenantID: sc.TenantID, VerbundID: vid, QuelleID: in.QuelleID, ZielID: in.ZielID, Typ: bt.Key,
			Beschreibung: in.Beschreibung, Attribute: in.Attribute, CreatedBy: p.Username,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case errors.Is(err, errWrongVerbund), errors.Is(err, errRelationNotAllowed), errors.Is(err, errCycle):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "this relation already exists")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, toBeziehung(created))
	}
}

func (s *Server) deleteBeziehung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteBeziehung(r.Context(), db.DeleteBeziehungParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "beziehung not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Overview ---------------------------------------------------------------

func (s *Server) verbundUebersicht(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var counts []db.CountZielobjekteByTypRow
	var edges []db.Beziehung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		var err error
		if counts, err = q.CountZielobjekteByTyp(r.Context(), db.CountZielobjekteByTypParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		edges, err = q.ListBeziehungen(r.Context(), db.ListBeziehungenParams{TenantID: sc.TenantID, VerbundID: vid})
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
	type typCount struct {
		Typ     string `json:"typ"`
		Objekte int32  `json:"objekte"`
		Gesamt  int32  `json:"gesamt"`
	}
	out := struct {
		Typen       []typCount `json:"typen"`
		Beziehungen int        `json:"beziehungen"`
	}{Typen: []typCount{}, Beziehungen: len(edges)}
	for _, c := range counts {
		out.Typen = append(out.Typen, typCount{Typ: c.Typ, Objekte: c.AnzahlObjekte, Gesamt: c.AnzahlGesamt})
	}
	writeJSON(w, http.StatusOK, out)
}

// entityHistory serves the change history of any audited entity type.
func (s *Server) entityHistory(entityType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		sc := scope(r)
		var events []db.ChangeEvent
		err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
			events, err = q.ListEntityHistory(r.Context(), db.ListEntityHistoryParams{
				TenantID: sc.TenantID, EntityType: entityType, EntityID: id,
			})
			return err
		})
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if len(events) == 0 {
			writeProblem(w, http.StatusNotFound, "no history for this object")
			return
		}
		out := make([]ChangeEvent, 0, len(events))
		for _, e := range events {
			out = append(out, toChangeEvent(e))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// restoreBeziehung undoes the deletion of a single relationship.
func (s *Server) restoreBeziehung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	sc.Restore = true
	sc.Reason = truncate(in.Reason, maxReasonLen)
	var restored db.Beziehung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		hist, err := q.ListEntityHistory(r.Context(), db.ListEntityHistoryParams{
			TenantID: sc.TenantID, EntityType: entityBeziehung, EntityID: id,
		})
		if err != nil {
			return err
		}
		if len(hist) == 0 {
			return pgx.ErrNoRows
		}
		if hist[0].Action != "delete" {
			return errAlreadyCurrent
		}
		var b beziehungSnapshot
		if err := json.Unmarshal(hist[0].Before, &b); err != nil {
			return err
		}
		restored, err = q.RestoreBeziehung(r.Context(), db.RestoreBeziehungParams{
			ID: b.ID, TenantID: sc.TenantID, VerbundID: b.VerbundID, QuelleID: b.QuelleID, ZielID: b.ZielID,
			Typ: b.Typ, Beschreibung: b.Beschreibung, Attribute: b.Attribute, NewVersion: b.Version + 1,
			CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt,
		})
		if errors.Is(err, pgx.ErrNoRows) { // ON CONFLICT: an equal relation exists again
			return errAlreadyCurrent
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "beziehung not found")
	case errors.Is(err, errAlreadyCurrent):
		writeProblem(w, http.StatusConflict, "this relation exists")
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusConflict, errSkipEdge.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toBeziehung(restored))
	}
}
