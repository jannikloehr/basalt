package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// OffboardingErgebnis is the deletion record of a tenant offboarding.
type OffboardingErgebnis struct {
	Mandant       string           `json:"mandant"`
	Zeitpunkt     time.Time        `json:"zeitpunkt"`
	Von           string           `json:"von"`
	Zeilen        map[string]int64 `json:"zeilen"` // deleted rows per table
	DatenSHA256   string           `json:"datenSha256"`
	AuditEreignis int64            `json:"auditEreignisse"`
	AuditSHA256   string           `json:"auditSha256"`
	KetteGeprueft bool             `json:"ketteGeprueft"`
	Ausgefuehrt   bool             `json:"ausgefuehrt"`
	Hinweis       string           `json:"hinweis"`
}

// Tables handled separately at the end of an offboarding.
var auditTabellen = []string{"change_event", "audit_checkpoint", "audit_kopf"}

// Offboarding removes all data of a tenant (schema owner role required):
// in one transaction it verifies the audit chain, writes every tenant row as
// JSON lines to daten (table and row), deletes the rows in dependency order,
// writes the complete audit trail (including the deletions just recorded) to
// audit, records a checkpoint covering it and deletes the audit trail,
// checkpoints and anchor head. Without ausfuehren both exports are written
// and the transaction is rolled back. Users in the identity provider are not
// touched.
func Offboarding(ctx context.Context, url, mandant, von string, daten, audit io.Writer, ausfuehren bool) (*OffboardingErgebnis, error) {
	if mandant == "" {
		return nil, errors.New("offboarding: tenant required")
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	res := &OffboardingErgebnis{Mandant: mandant, Zeitpunkt: time.Now().UTC(), Von: von, Zeilen: map[string]int64{}, Ausgefuehrt: ausfuehren,
		Hinweis: "Benutzerkonten des Mandanten im Identity Provider (Keycloak) separat löschen."}
	errProbe := errors.New("probelauf")
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		for k, v := range map[string]string{"app.tenant_id": mandant, "app.actor_sub": "offboarding", "app.actor_name": von,
			"app.change_reason": "Mandanten-Offboarding", "app.verbund_alle": "on"} {
			if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, k, v); err != nil {
				return err
			}
		}
		if err := ketteOK(ctx, tx, mandant); err != nil {
			return err
		}
		res.KetteGeprueft = true

		// Tables with a tenant_id column (system catalog rows have NULL).
		rows, err := tx.Query(ctx, `SELECT c.table_name FROM information_schema.columns c
			JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
			WHERE c.table_schema = current_schema() AND c.column_name = 'tenant_id' AND t.table_type = 'BASE TABLE'
			ORDER BY c.table_name`)
		if err != nil {
			return err
		}
		tabellen, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		tabellen = slices.DeleteFunc(tabellen, func(t string) bool { return slices.Contains(auditTabellen, t) || t == "goose_db_version" })

		// 1. Export.
		h := sha256.New()
		out := io.MultiWriter(daten, h)
		for _, t := range tabellen {
			// Secrets (webhook signing keys, token checksums) are not exported.
			rs, err := tx.Query(ctx, fmt.Sprintf(`SELECT json_build_object('tabelle', $2::text, 'zeile', to_jsonb(x) - 'geheimnis' - 'token_sha256')::text FROM %s x WHERE tenant_id = $1`,
				pgx.Identifier{t}.Sanitize()), mandant, t)
			if err != nil {
				return err
			}
			for rs.Next() {
				var line string
				if err := rs.Scan(&line); err != nil {
					rs.Close()
					return err
				}
				if _, err := io.WriteString(out, line+"\n"); err != nil {
					rs.Close()
					return err
				}
			}
			rs.Close()
			if err := rs.Err(); err != nil {
				return err
			}
		}
		res.DatenSHA256 = hex.EncodeToString(h.Sum(nil))
		if sy, ok := daten.(interface{ Sync() error }); ok && ausfuehren {
			if err := sy.Sync(); err != nil {
				return fmt.Errorf("offboarding: export not written: %w", err)
			}
		}

		// 2. Delete in dependency order: retry tables blocked by foreign keys.
		offen := slices.Clone(tabellen)
		for len(offen) > 0 {
			naechste := offen[:0:0]
			for _, t := range offen {
				if _, err := tx.Exec(ctx, "SAVEPOINT offb"); err != nil {
					return err
				}
				tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = $1`, pgx.Identifier{t}.Sanitize()), mandant)
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23503" { // still referenced
					if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT offb"); err != nil {
						return err
					}
					naechste = append(naechste, t)
					continue
				}
				if err != nil {
					return fmt.Errorf("offboarding: %s: %w", t, err)
				}
				if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT offb"); err != nil {
					return err
				}
				res.Zeilen[t] += tag.RowsAffected()
			}
			if len(naechste) == len(offen) {
				return fmt.Errorf("offboarding: cannot delete %v (foreign keys from other tenants or system data)", naechste)
			}
			offen = naechste
		}

		// 3. Audit trail: export everything, checkpoint, delete.
		if err := ketteOK(ctx, tx, mandant); err != nil {
			return err
		}
		var bisID int64
		var hash []byte
		err = tx.QueryRow(ctx, `SELECT id, hash FROM change_event WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, mandant).Scan(&bisID, &hash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		ah := sha256.New()
		aout := io.MultiWriter(audit, ah)
		rs, err := tx.Query(ctx, `SELECT row_to_json(e)::text FROM change_event e WHERE tenant_id = $1 ORDER BY id`, mandant)
		if err != nil {
			return err
		}
		for rs.Next() {
			var line string
			if err := rs.Scan(&line); err != nil {
				rs.Close()
				return err
			}
			if _, err := io.WriteString(aout, line+"\n"); err != nil {
				rs.Close()
				return err
			}
			res.AuditEreignis++
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}
		res.AuditSHA256 = hex.EncodeToString(ah.Sum(nil))
		if !ausfuehren {
			return errProbe
		}
		if sy, ok := audit.(interface{ Sync() error }); ok {
			if err := sy.Sync(); err != nil {
				return fmt.Errorf("offboarding: audit export not written: %w", err)
			}
		}
		if res.AuditEreignis > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO audit_checkpoint (tenant_id, bis_id, hash, archiviert, archiv_sha256, stichtag, erstellt_von)
				VALUES ($1, $2, $3, $4, $5, now(), $6)`, mandant, bisID, hash, res.AuditEreignis, res.AuditSHA256, von); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_archiv', 'on', true)`); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `DELETE FROM change_event WHERE tenant_id = $1`, mandant)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != res.AuditEreignis {
				return fmt.Errorf("offboarding: exported %d audit events but deleted %d", res.AuditEreignis, tag.RowsAffected())
			}
			res.Zeilen["change_event"] = tag.RowsAffected()
		}
		for _, t := range []string{"audit_checkpoint", "audit_kopf"} {
			tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = $1`, pgx.Identifier{t}.Sanitize()), mandant)
			if err != nil {
				return err
			}
			res.Zeilen[t] = tag.RowsAffected()
		}
		// Nothing of the tenant may remain.
		for _, t := range append(tabellen, auditTabellen...) {
			var n int64
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE tenant_id = $1`, pgx.Identifier{t}.Sanitize()), mandant).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				return fmt.Errorf("offboarding: %d rows left in %s", n, t)
			}
		}
		return nil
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

// ketteOK verifies the tenant's audit chain (against the latest checkpoint).
func ketteOK(ctx context.Context, tx pgx.Tx, mandant string) error {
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
