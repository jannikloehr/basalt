package httpapi

import (
	"net/http"

	"github.com/jannikloehr/grisma/backend/internal/risiko"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Gefährdungen are not a requirement catalog: the elementary threats of the
// Kompendium (G 0.x) and own threats from imported Bausteine or risk analyses
// are the reference list for Kreuzreferenzen and the risk analysis (200-3).

type Gefaehrdung struct {
	Kennung       string `json:"kennung"`
	Titel         string `json:"titel"`
	Text          string `json:"text,omitempty"`
	Elementar     bool   `json:"elementar"`
	Art           string `json:"art"`              // elementar, ki (AI threats, next to the elementary ones) or eigen
	Anforderungen int    `json:"anforderungen"`    // requirements mitigating it
	Risiken       int    `json:"risiken"`          // assessments in risk analyses (own threats)
	Quelle        string `json:"quelle,omitempty"` // catalog or own list it comes from
}

func (s *Server) listGefaehrdungen(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	var out []Gefaehrdung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		titel, err := q.ListGefaehrdungsTitel(r.Context())
		if err != nil {
			return err
		}
		verw, err := q.GefaehrdungsVerwendung(r.Context())
		if err != nil {
			return err
		}
		eigeneRisiko, err := q.EigeneGefaehrdungenRisiko(r.Context(), sc.TenantID)
		if err != nil {
			return err
		}
		n := map[string]int{}
		for _, v := range verw {
			n[v.Kennung] = int(v.Anforderungen)
		}
		seen := map[string]bool{}
		for k, t := range risiko.Elementare {
			out = append(out, Gefaehrdung{Kennung: k, Titel: t, Elementar: true, Anforderungen: n[k]})
			seen[k] = true
		}
		text := map[string]string{}
		for _, t := range titel {
			text[t.Kennung] = t.Text
		}
		for i := range out {
			out[i].Text = text[out[i].Kennung]
		}
		// Own threat lists (imported with typ "gefaehrdungen").
		for _, t := range titel {
			if t.Eigen && !seen[t.Kennung] {
				out = append(out, Gefaehrdung{Kennung: t.Kennung, Titel: t.Titel, Text: t.Text, Elementar: risiko.IstElementar(t.Kennung), Anforderungen: n[t.Kennung], Quelle: t.Quelle})
				seen[t.Kennung] = true
			}
		}
		for _, v := range verw {
			if !seen[v.Kennung] && !risiko.IstElementar(v.Kennung) {
				out = append(out, Gefaehrdung{Kennung: v.Kennung, Titel: v.Kennung, Anforderungen: int(v.Anforderungen)})
				seen[v.Kennung] = true
			}
		}
		for _, x := range eigeneRisiko {
			if seen[x.Gefaehrdung] {
				for i := range out {
					if out[i].Kennung == x.Gefaehrdung {
						out[i].Risiken = int(x.Risiken)
						if x.Titel != "" {
							out[i].Titel = x.Titel
						}
					}
				}
				continue
			}
			out = append(out, Gefaehrdung{Kennung: x.Gefaehrdung, Titel: cmpOr(x.Titel, x.Gefaehrdung), Risiken: int(x.Risiken)})
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	ks := make([]string, len(out))
	for i, g := range out {
		ks[i] = g.Kennung
	}
	risiko.SortKennungen(ks)
	pos := map[string]int{}
	for i, k := range ks {
		pos[k] = i
	}
	sorted := make([]Gefaehrdung, len(out))
	for _, g := range out {
		g.Art = risiko.Art(g.Kennung)
		sorted[pos[g.Kennung]] = g
	}
	writeJSON(w, http.StatusOK, sorted)
}
