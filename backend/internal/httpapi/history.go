package httpapi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

const (
	maxReasonLen   = 1000
	entityVerbund  = "informationsverbund"
	defaultPageLen = 50
	maxPageLen     = 500
)

// ChangeEvent is the API view of an audit entry.
type ChangeEvent struct {
	ID            int64           `json:"id"`
	EntityType    string          `json:"entityType"`
	EntityID      uuid.UUID       `json:"entityId"`
	EntityVersion *int32          `json:"entityVersion"`
	Action        string          `json:"action"`
	Actor         Actor           `json:"actor"`
	At            time.Time       `json:"at"`
	Reason        string          `json:"reason"`
	Changes       []FieldChange   `json:"changes"`
	Snapshot      json.RawMessage `json:"snapshot,omitempty"` // state after the change (absent for deletes)
	Restorable    bool            `json:"restorable"`
	// Bezeichnung is a readable label for entities without a name of their
	// own (e.g. "APP.1.1.A2 · Office" for an implementation entry).
	Bezeichnung string `json:"bezeichnung,omitempty"`
}

type Actor struct {
	Sub  string `json:"sub"`
	Name string `json:"name"`
}

type FieldChange struct {
	Field  string          `json:"field"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

// Technical columns that change on every write and carry no business meaning.
var ignoredFields = []string{"tenant_id", "version", "updated_at"}

func toChangeEvent(e db.ChangeEvent) ChangeEvent {
	out := ChangeEvent{
		ID: e.ID, EntityType: e.EntityType, EntityID: e.EntityID, Action: e.Action,
		Actor: Actor{Sub: e.ActorSub, Name: e.ActorName}, At: e.OccurredAt, Reason: e.Reason,
		Changes: diff(e.Before, e.After), Restorable: len(e.After) > 0,
	}
	if e.EntityVersion.Valid {
		v := e.EntityVersion.Int32
		out.EntityVersion = &v
	}
	if len(e.After) > 0 {
		out.Snapshot = e.After
	}
	return out
}

// diff compares two flat JSON objects field by field.
func diff(before, after json.RawMessage) []FieldChange {
	var b, a map[string]json.RawMessage
	_ = json.Unmarshal(before, &b)
	_ = json.Unmarshal(after, &a)
	keys := map[string]bool{}
	for k := range b {
		keys[k] = true
	}
	for k := range a {
		keys[k] = true
	}
	changes := []FieldChange{}
	for k := range keys {
		if slices.Contains(ignoredFields, k) || bytes.Equal(b[k], a[k]) {
			continue
		}
		changes = append(changes, FieldChange{Field: k, Before: b[k], After: a[k]})
	}
	slices.SortFunc(changes, func(x, y FieldChange) int { return cmp.Compare(x.Field, y.Field) })
	return changes
}

func (s *Server) verbundHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var events []db.ChangeEvent
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		events, err = q.ListEntityHistory(r.Context(), db.ListEntityHistoryParams{
			TenantID: sc.TenantID, EntityType: entityVerbund, EntityID: id,
		})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if len(events) == 0 {
		writeProblem(w, http.StatusNotFound, "no history for this informationsverbund")
		return
	}
	out := make([]ChangeEvent, 0, len(events))
	for _, e := range events {
		out = append(out, toChangeEvent(e))
	}
	writeJSON(w, http.StatusOK, out)
}

// verbundSnapshot mirrors to_jsonb(informationsverbund) (snake_case keys).
type verbundSnapshot struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Beschreibung   string    `json:"beschreibung"`
	Vorgehensweise string    `json:"vorgehensweise"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
}

var (
	errEventMismatch  = errors.New("event does not belong to this informationsverbund")
	errNotRestorable  = errors.New("this entry records a deletion; choose an earlier state")
	errAlreadyCurrent = errors.New("this state is already current")
)

// restoreVerbund restores the state recorded by a change event as a new
// version. History is never rewritten; deleted objects are re-created with
// their original id.
func (s *Server) restoreVerbund(w http.ResponseWriter, r *http.Request) {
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
	if in.EventID < 1 {
		writeProblem(w, http.StatusUnprocessableEntity, "eventId is required")
		return
	}
	sc := scope(r)
	sc.Restore = true
	sc.Reason = truncate(in.Reason, maxReasonLen)

	var restored db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ev, err := q.GetChangeEvent(r.Context(), db.GetChangeEventParams{TenantID: sc.TenantID, ID: in.EventID})
		if err != nil {
			return err
		}
		if ev.EntityType != entityVerbund || ev.EntityID != id {
			return errEventMismatch
		}
		if len(ev.After) == 0 {
			return errNotRestorable
		}
		var snap verbundSnapshot
		if err := json.Unmarshal(ev.After, &snap); err != nil {
			return err
		}
		maxV, err := q.MaxEntityVersion(r.Context(), db.MaxEntityVersionParams{
			TenantID: sc.TenantID, EntityType: entityVerbund, EntityID: id,
		})
		if err != nil {
			return err
		}
		cur, err := q.LockVerbund(r.Context(), db.LockVerbundParams{TenantID: sc.TenantID, ID: id})
		switch {
		case errors.Is(err, pgx.ErrNoRows): // deleted → re-create
			restored, err = q.RestoreVerbundInsert(r.Context(), db.RestoreVerbundInsertParams{
				ID: id, TenantID: sc.TenantID, Name: snap.Name, Beschreibung: snap.Beschreibung,
				Vorgehensweise: snap.Vorgehensweise, NewVersion: maxV + 1,
				CreatedBy: snap.CreatedBy, CreatedAt: snap.CreatedAt,
			})
			return err
		case err != nil:
			return err
		}
		if cur.Name == snap.Name && cur.Beschreibung == snap.Beschreibung && cur.Vorgehensweise == snap.Vorgehensweise {
			return errAlreadyCurrent
		}
		restored, err = q.RestoreVerbundUpdate(r.Context(), db.RestoreVerbundUpdateParams{
			TenantID: sc.TenantID, ID: id, Name: snap.Name, Beschreibung: snap.Beschreibung,
			Vorgehensweise: snap.Vorgehensweise, NewVersion: max(maxV, cur.Version) + 1,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "change event not found")
	case errors.Is(err, errEventMismatch):
		writeProblem(w, http.StatusUnprocessableEntity, errEventMismatch.Error())
	case errors.Is(err, errNotRestorable):
		writeProblem(w, http.StatusUnprocessableEntity, errNotRestorable.Error())
	case errors.Is(err, errAlreadyCurrent):
		writeProblem(w, http.StatusConflict, errAlreadyCurrent.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toVerbund(restored))
	}
}

// listAudit returns the tenant-wide change log with optional filters
// (entityType, entityId, actor, action) and keyset pagination (beforeId, limit).
func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	qp := r.URL.Query()
	sc := scope(r)
	params := db.ListChangeEventsParams{TenantID: sc.TenantID, MaxRows: defaultPageLen}
	if v := qp.Get("entityType"); v != "" {
		params.EntityType = pgtype.Text{String: v, Valid: true}
	}
	if v := qp.Get("actor"); v != "" {
		params.ActorSub = pgtype.Text{String: v, Valid: true}
	}
	if v := qp.Get("action"); v != "" {
		params.Action = pgtype.Text{String: v, Valid: true}
	}
	if v := qp.Get("entityId"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid entityId")
			return
		}
		params.EntityID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if v := qp.Get("beforeId"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid beforeId")
			return
		}
		params.BeforeID = pgtype.Int8{Int64: n, Valid: true}
	}
	if v := qp.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageLen {
			writeProblem(w, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
		params.MaxRows = int32(n)
	}
	var out []ChangeEvent
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		events, err := q.ListChangeEvents(r.Context(), params)
		if err != nil {
			return err
		}
		out = make([]ChangeEvent, 0, len(events))
		for _, e := range events {
			out = append(out, toChangeEvent(e))
		}
		return bezeichnungen(r.Context(), q, sc.TenantID, events, out)
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// verweise are the reference fields of logged rows that carry no name.
type verweise struct {
	Name          string     `json:"name"`
	Titel         string     `json:"titel"`
	Dateiname     string     `json:"dateiname"`
	Grundwert     string     `json:"grundwert"`
	AnforderungID *uuid.UUID `json:"anforderung_id"`
	ZielobjektID  *uuid.UUID `json:"zielobjekt_id"`
	QuelleID      *uuid.UUID `json:"quelle_id"`
	ZielID        *uuid.UUID `json:"ziel_id"`
	KatalogID     *uuid.UUID `json:"katalog_id"`
}

// bezeichnungen fills Bezeichnung for entries without a name, resolving the
// referenced requirements, target objects and catalogs in three queries.
func bezeichnungen(ctx context.Context, q db.Querier, tenantID string, events []db.ChangeEvent, out []ChangeEvent) error {
	vs := make([]verweise, len(events))
	var anf, obj, kat []uuid.UUID
	for i, e := range events {
		src := e.After
		if len(src) == 0 {
			src = e.Before
		}
		_ = json.Unmarshal(src, &vs[i])
		v := vs[i]
		if v.Name != "" {
			continue
		}
		for _, p := range []*uuid.UUID{v.ZielobjektID, v.QuelleID, v.ZielID} {
			if p != nil {
				obj = append(obj, *p)
			}
		}
		if v.AnforderungID != nil {
			anf = append(anf, *v.AnforderungID)
		}
		if v.KatalogID != nil {
			kat = append(kat, *v.KatalogID)
		}
	}
	anfName, objName, katName := map[uuid.UUID]string{}, map[uuid.UUID]string{}, map[uuid.UUID]string{}
	if len(anf) > 0 {
		rows, err := q.AnforderungsNamen(ctx, anf)
		if err != nil {
			return err
		}
		for _, a := range rows {
			anfName[a.ID] = strings.TrimSpace(a.Kennung + " " + a.Titel)
		}
	}
	if len(obj) > 0 {
		rows, err := q.ZielobjektNamen(ctx, db.ZielobjektNamenParams{TenantID: tenantID, Ids: obj})
		if err != nil {
			return err
		}
		for _, z := range rows {
			objName[z.ID] = strings.TrimSpace(z.Kuerzel + " " + z.Name)
		}
	}
	if len(kat) > 0 {
		rows, err := q.KatalogNamen(ctx, kat)
		if err != nil {
			return err
		}
		for _, k := range rows {
			katName[k.ID] = k.Titel
		}
	}
	name := func(m map[uuid.UUID]string, id *uuid.UUID) string {
		if id == nil {
			return ""
		}
		if n, ok := m[*id]; ok && n != "" {
			return n
		}
		return "(gelöscht)" // referenced row no longer exists
	}
	for i, v := range vs {
		if v.Name != "" {
			continue
		}
		var teile []string
		switch {
		case v.QuelleID != nil && v.ZielID != nil:
			teile = []string{name(objName, v.QuelleID) + " → " + name(objName, v.ZielID)}
		case v.AnforderungID != nil:
			ziel := name(objName, v.ZielobjektID)
			if ziel == "" {
				ziel = "Verbund"
			}
			teile = []string{name(anfName, v.AnforderungID), ziel}
		case v.KatalogID != nil:
			teile = []string{name(katName, v.KatalogID)}
		case v.ZielobjektID != nil:
			teile = []string{name(objName, v.ZielobjektID), v.Grundwert}
		default:
			teile = []string{cmpOr(v.Titel, v.Dateiname)}
		}
		out[i].Bezeichnung = strings.Join(slices.DeleteFunc(teile, func(s string) bool { return s == "" }), " · ")
	}
	return nil
}

// verifyAudit recomputes the hash chain of the tenant's change log.
func (s *Server) verifyAudit(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	var res db.VerifyChangeChainRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		res, err = q.VerifyChangeChain(r.Context(), sc.TenantID)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := map[string]any{"events": res.Events, "valid": res.FirstBrokenID == 0}
	if res.FirstBrokenID != 0 {
		out["firstBrokenId"] = res.FirstBrokenID
	}
	writeJSON(w, http.StatusOK, out)
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
