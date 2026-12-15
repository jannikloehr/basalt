package httpapi

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Update from a newer template version: a Verbund built from a template
// (shipped, of the same tenant or of another tenant of the person) learns
// that the template has a newer version and can take over what is new: the
// structure through the structure import (objects matched by type and
// name, relations added, no cycles) and the modelling decisions the
// Verbund does not have yet. Nothing is deleted or overwritten.
//
// A template of another tenant is recorded without its name; the update is
// offered only to people who may read it completely there, and the source
// tenant notes the use as Weitergabe.

type VorlageAktualisierung struct {
	Verfuegbar  bool   `json:"verfuegbar"`
	Titel       string `json:"titel,omitempty"`
	VersionHier string `json:"versionHier,omitempty"`
	VersionNeu  string `json:"versionNeu,omitempty"`
	// Vorschau: what taking it over would add (dry run of the import).
	Vorschau *StrukturImportErgebnis `json:"vorschau,omitempty"`
	// Entscheidungen: new modelling decisions (exceptions, Bausteine not
	// relevant) from the template.
	Entscheidungen int `json:"entscheidungen"`
}

// vorlageKandidat: a newer version of the template; loading its contents
// costs an export, so it happens only for preview and taking over.
type vorlageKandidat struct {
	version string
	laden   func() (*Archiv, error)
	// genutzt: after taking over (Weitergabe in the source tenant).
	genutzt func()
}

// neuereVorlage finds the newest version of the template a Verbund came
// from, if newer than the recorded one. Without a recorded version there is
// nothing to compare.
func (s *Server) neuereVorlage(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) (*vorlageKandidat, db.VerbundHerkunft, error) {
	h, err := q.GetVerbundHerkunft(r.Context(), db.GetVerbundHerkunftParams{TenantID: tenant, VerbundID: vid})
	if err != nil || h.ProfilVersion == "" {
		return nil, h, err
	}
	switch h.Art {
	case "mitgeliefert":
		var best *Archiv
		for _, k := range mitgelieferteSchluessel() {
			a, err := mitgelieferteVorlage(k)
			if err != nil || a.Vorlage.Titel != h.Titel || a.Vorlage.Herausgeber != h.Herausgeber ||
				versionVergleich(a.Vorlage.Version, h.ProfilVersion) <= 0 {
				continue
			}
			if best == nil || versionVergleich(a.Vorlage.Version, best.Vorlage.Version) > 0 {
				best = a
			}
		}
		if best != nil {
			return &vorlageKandidat{version: best.Vorlage.Version, laden: func() (*Archiv, error) { return best, nil }}, h, nil
		}
	case "mandant":
		vls, err := q.ListVerbundVorlagen(r.Context(), tenant)
		if err != nil {
			return nil, h, err
		}
		// The template it was built from; for Verbünde from before this
		// was recorded, a template of the same title and publisher.
		var kandidaten []db.VerbundVorlage
		for _, vl := range vls {
			gleich := vl.VerbundID == uuid.UUID(h.QuelleVerbundID.Bytes)
			if !h.QuelleVerbundID.Valid {
				gleich = vl.VerbundID != vid && vl.Titel == h.Titel && vl.Herausgeber == h.Herausgeber
			}
			if gleich && versionVergleich(vl.ProfilVersion, h.ProfilVersion) > 0 {
				kandidaten = append(kandidaten, vl)
			}
		}
		slices.SortFunc(kandidaten, func(a, b db.VerbundVorlage) int { return versionVergleich(b.ProfilVersion, a.ProfilVersion) })
		for _, vl := range kandidaten {
			// Only from a template the person may read completely.
			v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: tenant, ID: vl.VerbundID})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, h, err
			}
			ich, err := meineRechte(r, q, v)
			if err != nil {
				return nil, h, err
			}
			if !ich.Erlaubt("") {
				continue
			}
			quelle := vl.VerbundID
			return &vorlageKandidat{version: vl.ProfilVersion, laden: func() (*Archiv, error) {
				a, err := exportArchiv(r, q, quelle)
				if err == nil {
					vorlageFiltern(a, VorlageInput{})
				}
				return a, err
			}}, h, nil
		}
	case "anderer_mandant":
		if h.QuelleMandant.Valid && h.QuelleVerbundID.Valid {
			return s.vorlageAndererMandant(r, h)
		}
	}
	return nil, h, nil
}

// vorlageAndererMandant: the template in the source tenant, read with the
// person's own rights there (as when the Verbund was built from it).
func (s *Server) vorlageAndererMandant(r *http.Request, h db.VerbundHerkunft) (*vorlageKandidat, db.VerbundHerkunft, error) {
	mandant, quelle := h.QuelleMandant.String, uuid.UUID(h.QuelleVerbundID.Bytes)
	pq, err := principal(r).Select(mandant)
	if err != nil || !pq.HasAnyRole(auth.ReadRoles...) {
		return nil, h, nil // no access there: no hint
	}
	rq := r.WithContext(auth.WithPrincipal(r.Context(), pq))
	var version, name string
	err = s.tx.InTenant(r.Context(), scope(rq), func(q db.Querier) error {
		vl, err := q.GetVerbundVorlage(r.Context(), db.GetVerbundVorlageParams{TenantID: mandant, VerbundID: quelle})
		if err != nil {
			return err
		}
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: mandant, ID: quelle})
		if err != nil {
			return err
		}
		ich, err := meineRechte(rq, q, v)
		if err != nil || !ich.Erlaubt("") {
			return cmpOrErr(err, pgx.ErrNoRows)
		}
		version, name = vl.ProfilVersion, v.Name
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && versionVergleich(version, h.ProfilVersion) <= 0 {
		return nil, h, nil
	}
	if err != nil {
		return nil, h, err
	}
	return &vorlageKandidat{
		version: version,
		laden: func() (*Archiv, error) {
			var a *Archiv
			err := s.tx.InTenant(r.Context(), scope(rq), func(q db.Querier) error {
				var err error
				a, err = exportArchiv(rq, q, quelle)
				return err
			})
			if err == nil {
				vorlageFiltern(a, VorlageInput{})
			}
			return a, err
		},
		genutzt: func() {
			s.weitergabeVermerken(rq, VorlageInput{QuelleMandant: mandant, QuelleVerbundID: leereUUID(quelle)}, name, true)
		},
	}, h, nil
}

func cmpOrErr(err, sonst error) error {
	if err != nil {
		return err
	}
	return sonst
}

// entscheidungenUebernehmen adds the template's modelling decisions the
// Verbund does not have yet: exceptions and Bausteine decided as not
// relevant, for objects found by type and name and requirements of the
// catalogs the Verbund uses. Existing decisions stay as they are.
func entscheidungenUebernehmen(r *http.Request, q db.Querier, tenant, user string, vid uuid.UUID, a *Archiv) (int, []string, error) {
	ctx := r.Context()
	objs, err := q.ListZielobjekte(ctx, db.ListZielobjekteParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return 0, nil, err
	}
	schluessel := func(typ, name string) string { return typ + "\x1f" + strings.ToLower(strings.TrimSpace(name)) }
	hier := map[string]uuid.UUID{}
	doppelt := map[string]bool{}
	for _, o := range objs {
		k := schluessel(o.Typ, o.Name)
		if _, ok := hier[k]; ok {
			doppelt[k] = true
		}
		hier[k] = o.ID
	}
	vorlageObj := map[string]string{}
	for _, o := range a.Objekte {
		vorlageObj[o.ID] = schluessel(o.Typ, o.Name)
	}
	// zid: "" (Verbund) or an object found exactly once.
	zid := func(id string) (pgtype.UUID, bool) {
		if id == "" {
			return pgtype.UUID{}, true
		}
		k, ok := vorlageObj[id]
		if !ok || doppelt[k] {
			return pgtype.UUID{}, false
		}
		x, ok := hier[k]
		return pgtype.UUID{Bytes: x, Valid: ok}, ok
	}
	kats, err := q.ListVerbundKataloge(ctx, db.ListVerbundKatalogeParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return 0, nil, err
	}
	anf := map[AnfRef]uuid.UUID{}
	if len(a.Ausnahmen) > 0 {
		for _, k := range kats {
			rows, err := q.ListModellierungsAnforderungen(ctx, []uuid.UUID{k.ID})
			if err != nil {
				return 0, nil, err
			}
			for _, x := range rows {
				anf[AnfRef{Katalog: k.Kuerzel, Kennung: x.Kennung}] = x.ID
			}
		}
	}
	key := func(z pgtype.UUID, rest string) string { return uuidStr(z) + "|" + rest }
	da := map[string]bool{}
	aus, err := q.ListAusnahmen(ctx, db.ListAusnahmenParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return 0, nil, err
	}
	for _, x := range aus {
		da[key(x.ZielobjektID, x.AnforderungID.String())] = true
	}
	bas, err := q.ListBausteinAusschluesse(ctx, db.ListBausteinAusschluesseParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return 0, nil, err
	}
	for _, x := range bas {
		da[key(x.ZielobjektID, "b:"+x.Baustein)] = true
	}
	n, ohne := 0, 0
	for _, x := range a.Ausnahmen {
		z, ok1 := zid(x.Zielobjekt)
		aid, ok2 := anf[x.Anforderung]
		if !ok1 || !ok2 {
			ohne++
			continue
		}
		if da[key(z, aid.String())] {
			continue
		}
		if _, err := q.CreateAusnahme(ctx, db.CreateAusnahmeParams{TenantID: tenant, VerbundID: vid, ZielobjektID: z, AnforderungID: aid,
			Art: x.Art, Begruendung: truncateRunes(cmpOr(x.Begruendung, begruendungAusVorlage), 4000), CreatedBy: user}); err != nil {
			return 0, nil, err
		}
		da[key(z, aid.String())] = true
		n++
	}
	for _, x := range a.BausteinAusschluesse {
		z, ok := zid(x.Zielobjekt)
		if !ok || !reBausteinKennung.MatchString(x.Baustein) {
			ohne++
			continue
		}
		if da[key(z, "b:"+x.Baustein)] {
			continue
		}
		if _, err := q.CreateBausteinAusschluss(ctx, db.CreateBausteinAusschlussParams{TenantID: tenant, VerbundID: vid, ZielobjektID: z,
			Baustein: x.Baustein, Begruendung: truncateRunes(cmpOr(x.Begruendung, begruendungAusVorlage), 4000), CreatedBy: user}); err != nil {
			return 0, nil, err
		}
		da[key(z, "b:"+x.Baustein)] = true
		n++
	}
	var warn []string
	if ohne > 0 {
		warn = append(warn, fmt.Sprintf("%d Modellierungsentscheidung(en) der Vorlage nicht übernommen (Zielobjekt nicht eindeutig oder Katalog im Verbund nicht verwendet)", ohne))
	}
	return n, warn, nil
}

// vorlageZeilen: the structure of a template as rows of the structure
// import – names, types and relations only (no descriptions, no state).
func vorlageZeilen(a *Archiv) ([][]string, []string) {
	spalten := map[string]int{"angebunden_an": 2, "befindet_sich_in": 3, "laeuft_auf": 4, "abhaengig_von": 5, "nutzt": 5, "kommuniziert_mit": 6}
	rows := [][]string{{"Name", "Typ", "Netz", "Raum", "Läuft auf", "Hängt ab von", "Kommuniziert mit"}}
	zeile := map[string]int{}
	name := map[string]string{}
	for _, o := range a.Objekte {
		zeile[o.ID] = len(rows)
		name[o.ID] = o.Name
		rows = append(rows, []string{o.Name, o.Typ, "", "", "", "", ""})
	}
	ohne := map[string]int{}
	for _, b := range a.Beziehungen {
		i, ok := zeile[b.Quelle]
		sp, ok2 := spalten[b.Typ]
		if !ok || name[b.Ziel] == "" {
			continue
		}
		if !ok2 {
			ohne[b.Typ]++
			continue
		}
		if rows[i][sp] != "" {
			rows[i][sp] += "\n"
		}
		rows[i][sp] += name[b.Ziel]
	}
	var warn []string
	for _, typ := range slices.Sorted(maps.Keys(ohne)) {
		warn = append(warn, fmt.Sprintf("%d Beziehung(en) vom Typ „%s“ werden nicht übernommen – bei Bedarf von Hand ergänzen", ohne[typ], typ))
	}
	return rows, warn
}

// vorlageAktualisierung handles GET (check; with ?vorschau=1 also what
// taking over would add) and POST (take over the version named in the body,
// as shown in the preview) of /verbuende/{id}/vorlage-aktualisierung.
func (s *Server) vorlageAktualisierung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	uebernehmen := r.Method == http.MethodPost
	var in struct {
		VersionNeu string `json:"versionNeu"`
	}
	if uebernehmen {
		if err := decodeJSON(r, &in); err != nil || in.VersionNeu == "" {
			writeProblem(w, http.StatusBadRequest, "versionNeu fehlt")
			return
		}
	}
	vorschau := uebernehmen || r.URL.Query().Get("vorschau") == "1"
	sc := scope(r)
	sc.Reason = "Aktualisierung aus neuerer Vorlage"
	out := VorlageAktualisierung{}
	errRollback := errors.New("dry run")
	errVersion := errors.New("version changed")
	var genutzt func()
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		k, h, err := s.neuereVorlage(r, q, sc.TenantID, vid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // not built from a template
		}
		if err != nil || k == nil {
			return err
		}
		out = VorlageAktualisierung{Verfuegbar: true, Titel: h.Titel, VersionHier: h.ProfilVersion, VersionNeu: k.version}
		genutzt = k.genutzt
		if uebernehmen && in.VersionNeu != k.version {
			return errVersion
		}
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		if ich, err := meineRechte(r, q, v); err != nil {
			return err
		} else if ich.Zugriff == "lesen" || ich.Zugriff == "" {
			if uebernehmen {
				return errKeinSchreibrecht
			}
			return nil // the hint, without preview
		}
		if !vorschau {
			return nil
		}
		if uebernehmen {
			// A second take-over at the same time waits here and then finds
			// the version already taken over.
			jetzt, err := q.SperreVerbundHerkunft(r.Context(), db.SperreVerbundHerkunftParams{TenantID: sc.TenantID, VerbundID: vid})
			if err != nil {
				return err
			}
			if jetzt != h.ProfilVersion {
				return errVersion
			}
		}
		a, err := k.laden()
		if err != nil {
			return err
		}
		rows, ohne := vorlageZeilen(a)
		zeilen, warn, uebersprungen, err := strukturZeilen(rows)
		if err != nil {
			return err
		}
		res := StrukturImportErgebnis{Probelauf: !uebernehmen, NichtInDatei: []string{}, Warnungen: append(ohne, warn...), Uebersprungen: uebersprungen}
		if err := strukturEinspielen(r, q, sc.TenantID, vid, zeilen, &res); err != nil {
			return err
		}
		res.NichtInDatei = []string{} // objects of the Verbund itself, not of the template
		n, warnE, err := entscheidungenUebernehmen(r, q, sc.TenantID, sc.Username, vid, a)
		if err != nil {
			return err
		}
		out.Entscheidungen = n
		res.Warnungen = append(res.Warnungen, warnE...)
		out.Vorschau = &res
		if !uebernehmen {
			return errRollback
		}
		return q.UpdateVerbundHerkunftVersion(r.Context(), db.UpdateVerbundHerkunftVersionParams{TenantID: sc.TenantID, VerbundID: vid,
			ProfilVersion: k.version})
	})
	switch {
	case errors.Is(err, errRollback):
	case errors.Is(err, errVersion):
		writeProblem(w, http.StatusConflict, "Die Vorlage hat sich inzwischen geändert – Vorschau neu laden")
		return
	case errors.Is(err, errKeinSchreibrecht):
		writeProblem(w, http.StatusForbidden, "Keine Schreibrechte für diesen Informationsverbund")
		return
	case pgCode(err) == pgCheckViolation || pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "Die Vorlage enthält Angaben, die hier nicht passen (z. B. zu lange Namen) – bitte von Hand übernehmen")
		return
	case err != nil:
		if !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	if uebernehmen && out.Verfuegbar && genutzt != nil {
		genutzt()
	}
	if uebernehmen && !out.Verfuegbar {
		writeProblem(w, http.StatusConflict, "Keine neuere Version der Vorlage verfügbar")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
