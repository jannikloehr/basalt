package httpapi

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Catalogue updates: when a newer version of a catalogue is imported (a new
// Basalt release with a new Grundschutz++ edition, or an own catalogue
// imported again), Verbünde stay on their version until someone moves them.
// Moving carries everything documented over by requirement identifier.

// KatalogUpdateEintrag is a requirement with documentation in the Verbund
// that is dropped or changed by the update.
type KatalogUpdateEintrag struct {
	Kennung string   `json:"kennung"`
	Titel   string   `json:"titel"`
	Anzahl  int32    `json:"anzahl"` // documented entries
	Arten   []string `json:"arten"`  // umsetzung, nachweis, ausnahme, tisax, audit, risiko
}

type KatalogUpdate struct {
	Alt          Katalog `json:"alt"`
	Neu          Katalog `json:"neu"`
	Unveraendert int     `json:"unveraendert"`
	Geaendert    int     `json:"geaendert"`
	Hinzu        int     `json:"hinzu"`
	Entfallen    int     `json:"entfallen"`
	// Documented requirements that are carried over, and those of them
	// whose text changed (marked for review).
	Uebernommen int `json:"uebernommen"`
	// Changed and dropped requirements with documentation (max. 500 each).
	ZuPruefen      []KatalogUpdateEintrag `json:"zuPruefen"`
	OhneNachfolger []KatalogUpdateEintrag `json:"ohneNachfolger"`
}

const maxUpdateListe = 500

func katalogUpdate(r *http.Request, q db.Querier, tenant string, vid, altID, neuID uuid.UUID) (KatalogUpdate, error) {
	var out KatalogUpdate
	alt, err := q.GetKatalog(r.Context(), altID)
	if err != nil {
		return out, err
	}
	neu, err := q.GetKatalog(r.Context(), neuID)
	if err != nil {
		return out, err
	}
	out.Alt, out.Neu = toKatalog(alt), toKatalog(neu)
	diff, err := q.KatalogDiff(r.Context(), db.KatalogDiffParams{AltKatalog: altID, NeuKatalog: neuID})
	if err != nil {
		return out, err
	}
	daten, err := q.VerbundDatenJeAnforderung(r.Context(), db.VerbundDatenJeAnforderungParams{TenantID: tenant, VerbundID: vid, KatalogID: altID})
	if err != nil {
		return out, err
	}
	doku := map[uuid.UUID]db.VerbundDatenJeAnforderungRow{}
	for _, d := range daten {
		doku[d.AnforderungID] = d
	}
	out.ZuPruefen, out.OhneNachfolger = []KatalogUpdateEintrag{}, []KatalogUpdateEintrag{}
	for _, d := range diff {
		switch {
		case d.AltID == uuid.Nil:
			out.Hinzu++
			continue
		case d.NeuID == uuid.Nil:
			out.Entfallen++
		case d.Geaendert:
			out.Geaendert++
		default:
			out.Unveraendert++
		}
		x, ok := doku[d.AltID]
		if !ok {
			continue
		}
		e := KatalogUpdateEintrag{Kennung: d.Kennung, Titel: d.Titel, Anzahl: x.Anzahl, Arten: strings.Split(x.Arten, ",")}
		switch {
		case d.NeuID == uuid.Nil:
			if len(out.OhneNachfolger) < maxUpdateListe {
				out.OhneNachfolger = append(out.OhneNachfolger, e)
			}
		case d.Geaendert:
			out.Uebernommen++
			if len(out.ZuPruefen) < maxUpdateListe {
				out.ZuPruefen = append(out.ZuPruefen, e)
			}
		default:
			out.Uebernommen++
		}
	}
	for _, l := range [][]KatalogUpdateEintrag{out.ZuPruefen, out.OhneNachfolger} {
		sort.Slice(l, func(i, j int) bool { return l[i].Kennung < l[j].Kennung })
	}
	return out, nil
}

// getKatalogUpdates handles GET /verbuende/{id}/katalog-updates.
func (s *Server) getKatalogUpdates(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	out := []KatalogUpdate{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		ups, err := q.KatalogUpdates(r.Context(), db.KatalogUpdatesParams{TenantID: sc.TenantID, VerbundID: vid})
		if err != nil {
			return err
		}
		for _, u := range ups {
			k, err := katalogUpdate(r, q, sc.TenantID, vid, u.AltID, u.NeuID)
			if err != nil {
				return err
			}
			out = append(out, k)
		}
		return nil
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

type KatalogUpdateErgebnis struct {
	Umsetzung   int64 `json:"umsetzung"`
	Ausnahmen   int64 `json:"ausnahmen"`
	Nachweise   int64 `json:"nachweise"`
	Tisax       int64 `json:"tisax"`
	Pruefpunkte int64 `json:"pruefpunkte"`
	Risiken     int64 `json:"risiken"`
}

// postKatalogUpdate handles POST /verbuende/{id}/katalog-updates
// {altKatalogId}: moves the Verbund to the current version in one
// transaction (all changes in the audit trail).
func (s *Server) postKatalogUpdate(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		AltKatalogID uuid.UUID `json:"altKatalogId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var res KatalogUpdateErgebnis
	var neu Katalog
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ups, err := q.KatalogUpdates(r.Context(), db.KatalogUpdatesParams{TenantID: sc.TenantID, VerbundID: vid})
		if err != nil {
			return err
		}
		var neuID uuid.UUID
		for _, u := range ups {
			if u.AltID == in.AltKatalogID {
				neuID = u.NeuID
			}
		}
		if neuID == uuid.Nil {
			return pgx.ErrNoRows
		}
		k, err := q.GetKatalog(r.Context(), neuID)
		if err != nil {
			return err
		}
		neu = toKatalog(k)
		if err := q.KatalogUpdateModus(r.Context()); err != nil {
			return err
		}
		hinweis := "Anforderung mit dem Katalog-Update auf Version " + k.Version + " geändert – Umsetzung bitte prüfen"
		t, a := sc.TenantID, in.AltKatalogID
		if res.Umsetzung, err = q.UpdateUmsetzungKatalog(r.Context(), db.UpdateUmsetzungKatalogParams{Hinweis: hinweis, NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if res.Ausnahmen, err = q.UpdateAusnahmeKatalog(r.Context(), db.UpdateAusnahmeKatalogParams{NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if res.Nachweise, err = q.UpdateNachweisKatalog(r.Context(), db.UpdateNachweisKatalogParams{NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if res.Tisax, err = q.UpdateTisaxKatalog(r.Context(), db.UpdateTisaxKatalogParams{NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if res.Pruefpunkte, err = q.UpdatePruefpunktKatalog(r.Context(), db.UpdatePruefpunktKatalogParams{NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if res.Risiken, err = q.UpdateRisikoKatalog(r.Context(), db.UpdateRisikoKatalogParams{AltKatalog: a, NeuKatalog: neuID, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if _, err = q.UpdateKommentarKatalog(r.Context(), db.UpdateKommentarKatalogParams{NeuKatalog: neuID, AltKatalog: a, TenantID: t, VerbundID: vid}); err != nil {
			return err
		}
		if err := q.EntferneVerbundKatalog(r.Context(), db.EntferneVerbundKatalogParams{TenantID: t, VerbundID: vid, KatalogID: a}); err != nil {
			return err
		}
		return q.FuegeVerbundKatalogHinzu(r.Context(), db.FuegeVerbundKatalogHinzuParams{TenantID: t, VerbundID: vid, KatalogID: neuID, CreatedBy: principal(r).Username})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "no update available for this catalogue in this Verbund")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("katalog_update", "tenant", sc.TenantID, "verbund", vid, "alt", in.AltKatalogID, "neu", neu.ID, "umsetzung", res.Umsetzung)
	writeJSON(w, http.StatusOK, map[string]any{"neu": neu, "uebernommen": res})
}
