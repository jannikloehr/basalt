package httpapi

import (
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Module of a Verbund depend on its catalogs: the UI only offers pages and
// reports whose catalogs are assigned, and reports are refused otherwise.
type Module struct {
	Grundschutz bool     `json:"grundschutz"` // Grundschutz++, Kompendium or Bausteine from verinice
	ISO27001    bool     `json:"iso27001"`
	TISAX       bool     `json:"tisax"`
	NIS2        bool     `json:"nis2"`
	DORA        bool     `json:"dora"`
	Typen       []string `json:"typen"`
}

func moduleAus(ks []db.Katalog) Module {
	m := Module{Typen: []string{}}
	for _, k := range ks {
		if !slices.Contains(m.Typen, k.Typ) {
			m.Typen = append(m.Typen, k.Typ)
		}
		switch k.Typ {
		case "grundschutz++", "kompendium", "verinice":
			m.Grundschutz = true
		case "iso27001":
			m.ISO27001 = true
		case "tisax":
			m.TISAX = true
		case "nis2":
			m.NIS2 = true
		case "dora":
			m.DORA = true
		}
	}
	return m
}

// reportVerfuegbar tells whether a report can be generated for the modules.
func reportVerfuegbar(key string, m Module) bool {
	switch key {
	case "soa":
		return m.ISO27001
	case "tisax":
		return m.TISAX
	case "kreuzreferenz":
		return m.Grundschutz
	}
	return true
}

func ladeModule(r *http.Request, q db.Querier, vid uuid.UUID) (Module, error) {
	sc := scope(r)
	if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
		return Module{}, err
	}
	ks, err := verbundKataloge(r, q, sc.TenantID, vid)
	if err != nil {
		return Module{}, err
	}
	return moduleAus(ks), nil
}

func (s *Server) getModule(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var m Module
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		m, err = ladeModule(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, m)
}
