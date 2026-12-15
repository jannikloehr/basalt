package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
)

// AuditArchivErgebnis describes an archiving run.
type AuditArchivErgebnis struct {
	Mandant     string    `json:"mandant"`
	Stichtag    time.Time `json:"stichtag"`
	BisID       int64     `json:"bisId"`
	Archiviert  int64     `json:"archiviert"`
	Verbleibend int64     `json:"verbleibend"`
	SHA256      string    `json:"sha256"`
	Ausgefuehrt bool      `json:"ausgefuehrt"`
}

var ErrKetteDefekt = errors.New("audit: hash chain is broken, archiving refused")

// ArchiviereAudit moves the audit events of a tenant that occurred before
// the cut-off date into an archive (JSON lines written to w). It must run
// with the schema owner role. Steps, in one transaction: verify the chain,
// write the archive, record a checkpoint (last archived id and hash, SHA-256
// of the archive), delete the archived events, verify the remaining chain
// against the checkpoint. Without ausfuehren only the archive is written and
// the transaction is rolled back.
func ArchiviereAudit(ctx context.Context, url, mandant string, stichtag time.Time, w io.Writer, von string, ausfuehren bool) (*AuditArchivErgebnis, error) {
	if mandant == "" {
		return nil, errors.New("audit: tenant required")
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	res := &AuditArchivErgebnis{Mandant: mandant, Stichtag: stichtag, Ausgefuehrt: ausfuehren}
	errProbe := errors.New("probelauf")
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, mandant); err != nil {
			return err
		}
		pruefen := func() error {
			var broken int64
			if err := tx.QueryRow(ctx, `WITH chain AS (
				SELECT id, prev_hash, hash,
				       lag(hash, 1, (SELECT c.hash FROM audit_checkpoint c WHERE c.tenant_id = $1 ORDER BY c.bis_id DESC LIMIT 1)) OVER (ORDER BY id) AS expected_prev,
				       change_event_hash_v2(prev_hash, tenant_id, entity_type, entity_id, entity_version, action,
				                            actor_sub, reason, occurred_at, before, after) AS recomputed
				FROM change_event WHERE tenant_id = $1)
				SELECT coalesce(min(id) FILTER (WHERE hash <> recomputed OR prev_hash IS DISTINCT FROM expected_prev), 0) FROM chain`, mandant).Scan(&broken); err != nil {
				return err
			}
			if broken != 0 {
				return fmt.Errorf("%w (event %d)", ErrKetteDefekt, broken)
			}
			return nil
		}
		if err := pruefen(); err != nil {
			return err
		}
		var hash []byte
		// The newest event always stays: the next event links to its hash.
		// Events an active webhook has not delivered yet stay as well
		// (switched-off webhooks do not hold back the archiving).
		err := tx.QueryRow(ctx, `SELECT id, hash FROM change_event WHERE tenant_id = $1 AND occurred_at < $2
			AND id < (SELECT max(id) FROM change_event WHERE tenant_id = $1)
			AND id <= coalesce((SELECT min(z.cursor) FROM webhook_zustellung z JOIN webhook w ON w.id = z.webhook_id
			                    WHERE z.tenant_id = $1 AND w.aktiv), 9223372036854775807)
			ORDER BY id DESC LIMIT 1`,
			mandant, stichtag).Scan(&res.BisID, &hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return errProbe // nothing to archive
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT row_to_json(e)::text FROM change_event e WHERE tenant_id = $1 AND id <= $2 ORDER BY id`, mandant, res.BisID)
		if err != nil {
			return err
		}
		h := sha256.New()
		out := io.MultiWriter(w, h)
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				return err
			}
			if _, err := io.WriteString(out, line+"\n"); err != nil {
				rows.Close()
				return err
			}
			res.Archiviert++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		res.SHA256 = hex.EncodeToString(h.Sum(nil))
		if !ausfuehren {
			return errProbe
		}
		// The archive must be durable before anything is deleted.
		if sy, ok := w.(interface{ Sync() error }); ok {
			if err := sy.Sync(); err != nil {
				return fmt.Errorf("audit: archive not written: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO audit_checkpoint (tenant_id, bis_id, hash, archiviert, archiv_sha256, stichtag, erstellt_von)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, mandant, res.BisID, hash, res.Archiviert, res.SHA256, stichtag, von); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_archiv', 'on', true)`); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM change_event WHERE tenant_id = $1 AND id <= $2`, mandant, res.BisID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != res.Archiviert {
			return fmt.Errorf("audit: archived %d events but deleted %d", res.Archiviert, tag.RowsAffected())
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_archiv', 'off', true)`); err != nil {
			return err
		}
		if err := pruefen(); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE tenant_id = $1`, mandant).Scan(&res.Verbleibend)
	})
	if errors.Is(err, errProbe) {
		res.Ausgefuehrt = false
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}
