package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

type Katalog struct {
	ID                  uuid.UUID `json:"id"`
	Kuerzel             string    `json:"kuerzel"`
	Titel               string    `json:"titel"`
	Version             string    `json:"version"`
	Typ                 string    `json:"typ"`
	Quelle              string    `json:"quelle"`
	Lizenz              string    `json:"lizenz"`
	Aktuell             bool      `json:"aktuell"`
	System              bool      `json:"system"` // shipped, read-only
	AnzahlAnforderungen int32     `json:"anzahlAnforderungen"`
	ImportiertAm        time.Time `json:"importiertAm"`
	// ZuKatalogID: threat list that belongs to this catalog (deleted with it).
	ZuKatalogID *uuid.UUID `json:"zuKatalogId,omitempty"`
}

func toKatalog(k db.Katalog) Katalog {
	return Katalog{
		ID: k.ID, Kuerzel: k.Kuerzel, Titel: k.Titel, Version: k.Version, Typ: k.Typ, Quelle: k.Quelle,
		Lizenz: k.Lizenz, Aktuell: k.Aktuell, System: !k.TenantID.Valid,
		AnzahlAnforderungen: k.AnzahlAnforderungen, ImportiertAm: k.ImportiertAm, ZuKatalogID: uuidPtr(k.ZuKatalogID),
	}
}

type KatalogGruppe struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parentId"`
	Kennung  string     `json:"kennung"`
	Titel    string     `json:"titel"`
	Anzahl   int32      `json:"anzahl"`
}

type AnforderungKurz struct {
	ID                   uuid.UUID       `json:"id"`
	GruppeID             *uuid.UUID      `json:"gruppeId"`
	ParentID             *uuid.UUID      `json:"parentId"`
	Kennung              string          `json:"kennung"`
	Titel                string          `json:"titel"`
	Modalverb            string          `json:"modalverb"`
	Sicherheitsniveau    string          `json:"sicherheitsniveau"`
	Aufwand              *int16          `json:"aufwand"`
	Relevanz             json.RawMessage `json:"relevanz"`
	ZielobjektKategorien []string        `json:"zielobjektKategorien"`
	Tags                 []string        `json:"tags"`
}

type Anforderung struct {
	AnforderungKurz
	KatalogID      uuid.UUID        `json:"katalogId"`
	KatalogKuerzel string           `json:"katalogKuerzel"`
	Text           string           `json:"text"`
	Erlaeuterung   string           `json:"erlaeuterung"`
	Gefaehrdungen  []string         `json:"gefaehrdungen"`
	Dokumentation  string           `json:"dokumentation"`
	Params         json.RawMessage  `json:"params"`
	Props          json.RawMessage  `json:"props"`
	Mappings       []KatalogMapping `json:"mappings"`
}

type KatalogMapping struct {
	QuelleKatalog string `json:"quelleKatalog"`
	QuelleKennung string `json:"quelleKennung"`
	ZielKatalog   string `json:"zielKatalog"`
	ZielKennung   string `json:"zielKennung"`
	Beziehung     string `json:"beziehung"`
}

func uuidPtr(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	id := uuid.UUID(u.Bytes)
	return &id
}

func int16Ptr(v pgtype.Int2) *int16 {
	if !v.Valid {
		return nil
	}
	return &v.Int16
}

func (s *Server) listKataloge(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	var rows []db.Katalog
	var stats []db.MappingStatistikRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if rows, err = q.ListKataloge(r.Context()); err != nil {
			return err
		}
		stats, err = q.MappingStatistik(r.Context())
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Kataloge []Katalog                `json:"kataloge"`
		Mappings []db.MappingStatistikRow `json:"mappings"`
	}{Kataloge: []Katalog{}, Mappings: stats}
	for _, k := range rows {
		out.Kataloge = append(out.Kataloge, toKatalog(k))
	}
	if out.Mappings == nil {
		out.Mappings = []db.MappingStatistikRow{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getKatalog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var (
		k       db.Katalog
		gruppen []db.ListKatalogGruppenRow
		kats    []string
	)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if k, err = q.GetKatalog(r.Context(), id); err != nil {
			return err
		}
		if gruppen, err = q.ListKatalogGruppen(r.Context(), id); err != nil {
			return err
		}
		kats, err = q.ZielobjektKategorien(r.Context(), id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "katalog not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Katalog
		Gruppen              []KatalogGruppe `json:"gruppen"`
		ZielobjektKategorien []string        `json:"zielobjektKategorien"`
	}{Katalog: toKatalog(k), Gruppen: []KatalogGruppe{}, ZielobjektKategorien: kats}
	if out.ZielobjektKategorien == nil {
		out.ZielobjektKategorien = []string{}
	}
	for _, g := range gruppen {
		out.Gruppen = append(out.Gruppen, KatalogGruppe{ID: g.ID, ParentID: uuidPtr(g.ParentID), Kennung: g.Kennung, Titel: g.Titel, Anzahl: g.Anzahl})
	}
	writeJSON(w, http.StatusOK, out)
}

func optText(v string) pgtype.Text {
	v = strings.TrimSpace(v)
	return pgtype.Text{String: v, Valid: v != ""}
}

func (s *Server) listAnforderungen(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	qp := r.URL.Query()
	params := db.ListAnforderungenParams{
		KatalogID: id, Suche: optText(qp.Get("q")), Modalverb: optText(qp.Get("modalverb")),
		Niveau: optText(qp.Get("niveau")), Zielobjekt: optText(qp.Get("zielobjekt")),
	}
	if utf8.RuneCountInString(params.Suche.String) > 200 {
		writeProblem(w, http.StatusBadRequest, "search term too long")
		return
	}
	if g := qp.Get("gruppe"); g != "" {
		gid, err := uuid.Parse(g)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid gruppe")
			return
		}
		params.GruppeID = pgtype.UUID{Bytes: gid, Valid: true}
	}
	sc := scope(r)
	var rows []db.ListAnforderungenRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		rows, err = q.ListAnforderungen(r.Context(), params)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]AnforderungKurz, 0, len(rows))
	for _, a := range rows {
		out = append(out, AnforderungKurz{
			ID: a.ID, GruppeID: uuidPtr(a.GruppeID), ParentID: uuidPtr(a.ParentID), Kennung: a.Kennung, Titel: a.Titel,
			Modalverb: a.Modalverb, Sicherheitsniveau: a.Sicherheitsniveau, Aufwand: int16Ptr(a.Aufwand),
			Relevanz: a.Relevanz, ZielobjektKategorien: a.ZielobjektKategorien, Tags: a.Tags,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getAnforderung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var a db.GetAnforderungRow
	var maps []db.KatalogMapping
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if a, err = q.GetAnforderung(r.Context(), id); err != nil {
			return err
		}
		maps, err = q.ListMappingsFuer(r.Context(), db.ListMappingsFuerParams{Katalog: a.KatalogKuerzel, Kennung: a.Kennung})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "anforderung not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := Anforderung{
		AnforderungKurz: AnforderungKurz{
			ID: a.ID, GruppeID: uuidPtr(a.GruppeID), ParentID: uuidPtr(a.ParentID), Kennung: a.Kennung, Titel: a.Titel,
			Modalverb: a.Modalverb, Sicherheitsniveau: a.Sicherheitsniveau, Aufwand: int16Ptr(a.Aufwand),
			Relevanz: a.Relevanz, ZielobjektKategorien: a.ZielobjektKategorien, Tags: a.Tags,
		},
		KatalogID: a.KatalogID, KatalogKuerzel: a.KatalogKuerzel, Text: a.Text, Erlaeuterung: a.Erlaeuterung,
		Gefaehrdungen: a.Gefaehrdungen, Dokumentation: a.Dokumentation, Params: a.Params, Props: a.Props,
		Mappings: []KatalogMapping{},
	}
	for _, m := range maps {
		out.Mappings = append(out.Mappings, KatalogMapping{
			QuelleKatalog: m.QuelleKatalog, QuelleKennung: m.QuelleKennung, ZielKatalog: m.ZielKatalog,
			ZielKennung: m.ZielKennung, Beziehung: m.Beziehung,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
