package httpapi

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
	"github.com/jannikloehr/grisma/backend/internal/zeitstempel"
)

// RFC 3161 time stamps of the audit chain heads: in addition to the SIEM
// anchor (audit_anker.go), a time stamp authority signs each new head. A
// chain recomputed later no longer matches the signed hash, and the proof
// can be checked with openssl, without Grisma.

// zeitstempelSperre is the advisory lock of the stamping run ("basalt-z"):
// with several replicas only one asks the TSA.
const zeitstempelSperre int64 = 0x62617361_6c742d7a

// ZeitstempelQuelle is the store side of the stamping run.
type ZeitstempelQuelle interface {
	AuditZeitstempelOffen(ctx context.Context) ([]store.OffenerKopf, error)
	AuditZeitstempelSpeichern(ctx context.Context, p db.AuditZeitstempelSpeichernParams) (int64, error)
	MitSperre(ctx context.Context, key int64, fn func() error) (bool, error)
}

// ZeitstempelRunde stamps every chain head that moved since its last time
// stamp and returns the number of stored stamps. On a TSA error it stops;
// the next round tries again.
func ZeitstempelRunde(ctx context.Context, src ZeitstempelQuelle, c *zeitstempel.Client, log *slog.Logger) (int, error) {
	n := 0
	_, err := src.MitSperre(ctx, zeitstempelSperre, func() error {
		koepfe, err := src.AuditZeitstempelOffen(ctx)
		if err != nil {
			return err
		}
		for _, k := range koepfe {
			st, err := c.Stempeln(ctx, zeitstempel.Daten(k.TenantID, k.LetzteID, k.Hash))
			if err != nil {
				return fmt.Errorf("TSA %s: %w", c.URL, err)
			}
			id, err := src.AuditZeitstempelSpeichern(ctx, db.AuditZeitstempelSpeichernParams{TenantID: k.TenantID, LetzteID: k.LetzteID,
				Hash: k.Hash, Anzahl: k.Anzahl, GenTime: st.Zeit, TsaUrl: c.URL, Antwort: st.Antwort})
			if err != nil {
				return err
			}
			if id != 0 {
				n++
				log.Info("security", "event", "audit_zeitstempel", "tenant", k.TenantID, "letzte_id", k.LetzteID,
					"hash", hex.EncodeToString(k.Hash), "gen_time", st.Zeit, "kette", st.Kette)
			}
		}
		return nil
	})
	return n, err
}

// AuditZeitstempeln runs ZeitstempelRunde at start and then every interval.
func AuditZeitstempeln(ctx context.Context, src ZeitstempelQuelle, c *zeitstempel.Client, log *slog.Logger, interval time.Duration) {
	if c == nil || interval <= 0 {
		return
	}
	runde := func() {
		if _, err := ZeitstempelRunde(ctx, src, c, log); err != nil && ctx.Err() == nil {
			log.Error("audit time stamp failed", "err", err)
		}
	}
	runde()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runde()
		}
	}
}

// Status of a stored time stamp compared with the chain today.
const (
	// The chain holds the stamped hash at the stamped position.
	zsBestaetigt = "bestaetigt"
	// The chain holds another hash there: it was recomputed or altered.
	zsAbweichung = "abweichung"
	// The stamped event is gone, without an archiving checkpoint.
	zsFehlt = "fehlt"
	// The stamped event was archived (grc audit-archiv); the archive file
	// holds it.
	zsArchiviert = "archiviert"
	// The stored answer is not a valid time stamp for this head.
	zsTokenUngueltig = "token_ungueltig"
)

type AuditZeitstempel struct {
	ID       int64     `json:"id"`
	LetzteID int64     `json:"letzteId"`
	Hash     string    `json:"hash"`
	Anzahl   int64     `json:"anzahl"`
	Zeit     time.Time `json:"zeit"`
	TSA      string    `json:"tsa"`
	Status   string    `json:"status"`
	// Kette: "geprueft" against the configured TSA roots, else "ungeprueft".
	Kette string `json:"kette,omitempty"`
}

type AuditZeitstempelListe struct {
	// Aktiv: a TSA is configured, new heads are stamped.
	Aktiv     bool               `json:"aktiv"`
	TSA       string             `json:"tsa,omitempty"`
	Eintraege []AuditZeitstempel `json:"eintraege"`
}

// listAuditZeitstempel handles GET /audit/zeitstempel: the latest time
// stamps of the tenant, each checked against the chain as it is today.
func (s *Server) listAuditZeitstempel(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := AuditZeitstempelListe{Aktiv: s.Options.Zeitstempel != nil, Eintraege: []AuditZeitstempel{}}
	if out.Aktiv {
		out.TSA = s.Options.Zeitstempel.URL
	}
	var rows []db.ListAuditZeitstempelRow
	var archiviertBis int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		if rows, err = q.ListAuditZeitstempel(r.Context(), db.ListAuditZeitstempelParams{TenantID: sc.TenantID, Grenze: 50}); err != nil {
			return err
		}
		cp, err := q.LatestAuditCheckpoint(r.Context(), sc.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		archiviertBis = cp.BisID
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	for _, z := range rows {
		e := AuditZeitstempel{ID: z.ID, LetzteID: z.LetzteID, Hash: hex.EncodeToString(z.Hash), Anzahl: z.Anzahl,
			Zeit: z.GenTime, TSA: z.TsaUrl}
		e.Status, e.Kette = s.zeitstempelStatus(sc.TenantID, z, archiviertBis)
		out.Eintraege = append(out.Eintraege, e)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) zeitstempelStatus(tenant string, z db.ListAuditZeitstempelRow, archiviertBis int64) (string, string) {
	st, _, err := zeitstempel.Pruefen(z.Antwort, zeitstempel.Daten(tenant, z.LetzteID, z.Hash), s.zeitstempelRoots())
	if err != nil {
		return zsTokenUngueltig, ""
	}
	switch {
	case z.EreignisHash != nil:
		if bytes.Equal(z.EreignisHash, z.Hash) {
			return zsBestaetigt, string(st.Kette)
		}
		return zsAbweichung, string(st.Kette)
	case z.CheckpointHash != nil:
		if bytes.Equal(z.CheckpointHash, z.Hash) {
			return zsBestaetigt, string(st.Kette)
		}
		return zsAbweichung, string(st.Kette)
	case z.LetzteID <= archiviertBis:
		return zsArchiviert, string(st.Kette)
	default:
		return zsFehlt, string(st.Kette)
	}
}

func (s *Server) zeitstempelRoots() *x509.CertPool {
	if s.Options.Zeitstempel == nil {
		return nil
	}
	return s.Options.Zeitstempel.Roots
}

func (s *Server) auditZeitstempel(w http.ResponseWriter, r *http.Request) (db.AuditZeitstempel, bool) {
	sc := scope(r)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return db.AuditZeitstempel{}, false
	}
	var z db.AuditZeitstempel
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z, err = q.GetAuditZeitstempel(r.Context(), db.GetAuditZeitstempelParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "not found")
		return z, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return z, false
	}
	return z, true
}

// getAuditZeitstempelAntwort downloads the TSA response as received, for
// openssl ts -verify -in <datei> -data <daten.txt> -CAfile <TSA-CA>.
func (s *Server) getAuditZeitstempelAntwort(w http.ResponseWriter, r *http.Request) {
	z, ok := s.auditZeitstempel(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/timestamp-reply")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="grisma-zeitstempel-%d.tsr"`, z.LetzteID))
	_, _ = w.Write(z.Antwort)
}

// getAuditZeitstempelDaten downloads the time-stamped text.
func (s *Server) getAuditZeitstempelDaten(w http.ResponseWriter, r *http.Request) {
	z, ok := s.auditZeitstempel(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="grisma-zeitstempel-%d.txt"`, z.LetzteID))
	_, _ = w.Write(zeitstempel.Daten(z.TenantID, z.LetzteID, z.Hash))
}
