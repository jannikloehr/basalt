package httpapi

import (
	"bytes"
	"cmp"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/jannikloehr/grisma/backend/internal/importer/vna"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// vnaExport writes the Verbund as verinice archive (modernised IT-Grundschutz):
// structure, protection requirements as entered (verinice derives inherited
// values itself), relations, the modelling of every catalog with its
// implementation. Returns the archive and notes on what verinice cannot take.
func vnaExport(r *http.Request, q db.Querier, vid uuid.UUID, a *Archiv) ([]byte, []string, error) {
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, nil, err
	}
	m := d.Modellierung
	ids := make([]uuid.UUID, 0, len(m.Kataloge))
	for _, k := range m.Kataloge {
		ids = append(ids, k.ID)
	}
	texte := map[uuid.UUID]string{}
	if len(ids) > 0 {
		anf, err := q.ListAnforderungenVoll(r.Context(), ids)
		if err != nil {
			return nil, nil, err
		}
		for _, x := range anf {
			texte[x.ID] = x.Text
		}
	}

	// bausteineVon groups the modelled requirements of a target by
	// Baustein (Kompendium id) or else by the top group of the catalog.
	bausteineVon := func(z CheckZiel) []vna.ExportBaustein {
		key := zielKeyPtr(z.ZielobjektID)
		var out []vna.ExportBaustein
		idx := map[string]int{}
		for _, e := range z.Eintraege {
			an, ok := m.Anforderungen[e.AnforderungID]
			if !ok {
				continue
			}
			kennung, titel := bausteinVon(an.Kennung), ""
			if kennung != "" {
				titel = m.BausteinTitel[kennung]
			} else {
				kennung, titel = cmp.Or(an.Bereich, "Sonstige"), an.BereichTitel
			}
			i, ok := idx[kennung]
			if !ok {
				i = len(out)
				idx[kennung] = i
				out = append(out, vna.ExportBaustein{Kennung: kennung, Titel: cmp.Or(titel, kennung)})
			}
			u := m.Umsetzung[key+":"+e.AnforderungID.String()]
			out[i].Anforderungen = append(out[i].Anforderungen, vna.ExportAnforderung{Kennung: an.Kennung, Titel: an.Titel,
				Text: texte[e.AnforderungID], Niveau: cmp.Or(an.Sicherheitsniveau, e.Kategorie), Status: cmp.Or(e.Status, "offen"),
				Beschreibung: u.Beschreibung, Termin: u.Termin})
		}
		slices.SortFunc(out, func(x, y vna.ExportBaustein) int { return cmp.Compare(x.Kennung, y.Kennung) })
		return out
	}

	v := vna.ExportVerbund{ID: vid, Name: a.Verbund.Name, Beschreibung: a.Verbund.Beschreibung, Vorgehensweise: a.Verbund.Vorgehensweise}
	schutz := map[string]map[string]vna.ExportSchutz{}
	for _, s := range a.Schutzbedarf {
		if schutz[s.Zielobjekt] == nil {
			schutz[s.Zielobjekt] = map[string]vna.ExportSchutz{}
		}
		schutz[s.Zielobjekt][s.Grundwert] = vna.ExportSchutz{Methode: s.Methode, Wert: s.Wert, Begruendung: s.Begruendung}
	}
	ziele := map[string]CheckZiel{}
	for _, z := range m.Ziele {
		ziele[zielKeyPtr(z.ZielobjektID)] = z
	}
	for _, o := range a.Objekte {
		id, err := uuid.Parse(o.ID)
		if err != nil {
			continue
		}
		v.Objekte = append(v.Objekte, vna.ExportObjekt{ID: id, Typ: o.Typ, Kuerzel: o.Kuerzel, Name: o.Name, Beschreibung: o.Beschreibung,
			Anzahl: int(o.Anzahl), Schutz: schutz[o.ID], Bausteine: bausteineVon(ziele[o.ID])})
	}
	v.Bausteine = bausteineVon(ziele["verbund"])
	for _, b := range a.Beziehungen {
		q, err1 := uuid.Parse(b.Quelle)
		z, err2 := uuid.Parse(b.Ziel)
		if err1 == nil && err2 == nil {
			v.Beziehungen = append(v.Beziehungen, vna.ExportBeziehung{Quelle: q, Ziel: z, Typ: b.Typ})
		}
	}
	var buf bytes.Buffer
	hinweise, err := vna.WriteVNA(&buf, v, "basalt:"+vid.String())
	if err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), hinweise, nil
}
