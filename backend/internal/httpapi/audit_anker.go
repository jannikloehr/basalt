package httpapi

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

type AuditAnker struct {
	Mandant      string    `json:"mandant"`
	LetzteID     int64     `json:"letzteId"`
	Hash         string    `json:"hash"`
	Anzahl       int64     `json:"anzahl"`
	Aktualisiert time.Time `json:"aktualisiert"`
}

// getAuditAnker handles GET /audit/anker: the current head of the tenant's
// audit chain, to be compared with the heads reported to the SIEM.
func (s *Server) getAuditAnker(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	var k db.AuditKopf
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		k, err = q.GetAuditKopf(r.Context(), sc.TenantID)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, http.StatusOK, AuditAnker{Mandant: sc.TenantID})
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, AuditAnker{Mandant: k.TenantID, LetzteID: k.LetzteID, Hash: hex.EncodeToString(k.Hash), Anzahl: k.Anzahl, Aktualisiert: k.Aktualisiert})
	}
}

// AuditAnkerQuelle lists the chain heads of all tenants.
type AuditAnkerQuelle interface {
	AuditKoepfe(ctx context.Context) ([]db.AuditKopf, error)
}

// AuditAnkern reports the chain heads periodically as security events, so
// that the log management (SIEM) holds an external, independent copy.
func AuditAnkern(ctx context.Context, src AuditAnkerQuelle, log *slog.Logger, interval time.Duration) {
	if interval <= 0 {
		return
	}
	melden := func() {
		ks, err := src.AuditKoepfe(ctx)
		if err != nil {
			log.Error("audit anchoring failed", "err", err)
			return
		}
		for _, k := range ks {
			log.Info("security", "event", "audit_anker", "tenant", k.TenantID, "letzte_id", k.LetzteID,
				"hash", hex.EncodeToString(k.Hash), "anzahl", k.Anzahl)
		}
	}
	melden()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			melden()
		}
	}
}
