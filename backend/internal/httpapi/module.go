package httpapi

import (
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Module of a Verbund depend on its catalogs: the UI only offers pages and
// reports whose catalogs are assigned, and reports are refused otherwise.
type Module struct {
	Grundschutz bool     `json:"grundschutz"` // Grundschutz++, Kompendium or Bausteine from verinice
	ISO27001    bool     `json:"iso27001"`
	TISAX       bool     `json:"tisax"`
	NIS2        bool     `json:"nis2"`
	DORA        bool     `json:"dora"`
	BCM         bool     `json:"bcm"` // BCM after BSI 200-4 (needs no catalogue)
	Typen       []string `json:"typen"`
	// Eingeschraenkt: the caller's access is limited to Regelwerke.
	Eingeschraenkt bool     `json:"eingeschraenkt"`
	Regelwerke     []string `json:"regelwerke,omitempty"`
}

func moduleAus(ks []db.Katalog) Module {
	m := Module{Typen: []string{}, BCM: true}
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
	case "kreuzreferenz", "risikoanalyse", "methodik":
		return m.Grundschutz
	case "bia":
		return m.BCM
	}
	return true
}

func ladeModule(r *http.Request, q db.Querier, vid uuid.UUID) (Module, error) {
	sc := scope(r)
	v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
	if err != nil {
		return Module{}, err
	}
	ks, err := verbundKataloge(r, q, sc.TenantID, vid)
	if err != nil {
		return Module{}, err
	}
	m := moduleAus(ks)
	ich, err := meineRechte(r, q, v)
	if err != nil {
		return Module{}, err
	}
	if ich.Regelwerke != nil {
		m.Eingeschraenkt, m.Regelwerke, m.BCM = true, ich.Regelwerke, ich.Erlaubt("bcm")
	}
	return m, nil
}

// requireRegelwerk refuses requests to a module of the Verbund {id} whose
// framework is outside the caller's access (row level security enforces
// the same for the module tables).
func (s *Server) requireRegelwerk(rw string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			vid, err := uuid.Parse(chi.URLParam(r, "id"))
			if err != nil {
				writeProblem(w, http.StatusBadRequest, "invalid id")
				return
			}
			var erlaubt bool
			err = s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
				v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: scope(r).TenantID, ID: vid})
				if err != nil {
					return err
				}
				ich, err := meineRechte(r, q, v)
				if r.Method == http.MethodGet || r.Method == http.MethodHead {
					erlaubt = ich.Erlaubt(rw)
				} else {
					// Read-only access overall is left to the database (403
					// as for every other table of the Verbund).
					erlaubt = ich.Zugriff == "lesen" || ich.ErlaubtSchreiben(rw)
				}
				return err
			})
			if !s.handleLadeFehler(w, r, err) {
				return
			}
			if !erlaubt {
				p := principal(r)
				s.log.Warn("security", "event", "authz_denied", "reason", "regelwerk", "regelwerk", rw, "sub", p.Subject,
					"tenant", p.TenantID, "method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
				writeProblem(w, http.StatusForbidden, "Dieses Regelwerk ist für dich in diesem Informationsverbund nicht freigegeben")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireVollzugriff refuses requests (exports of the whole Verbund) when the
// caller's access is limited to some frameworks.
func (s *Server) requireVollzugriff(next http.Handler) http.Handler {
	return s.requireRegelwerk("")(next)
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
