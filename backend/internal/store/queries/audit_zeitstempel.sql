-- name: AuditZeitstempelSpeichern :one
-- 0 when nothing was stored (head moved meanwhile or already stamped).
SELECT coalesce(audit_zeitstempel_speichern(@tenant_id::text, @letzte_id::bigint, @hash::bytea, @anzahl::bigint,
    @gen_time::timestamptz, @tsa_url::text, @antwort::bytea), 0)::bigint AS id;

-- name: ListAuditZeitstempel :many
-- Time stamps with the hash the chain holds today at the stamped position
-- (event, or the archiving checkpoint that replaced it).
SELECT z.id, z.letzte_id, z.hash, z.anzahl, z.gen_time, z.tsa_url, z.antwort,
       e.hash AS ereignis_hash, c.hash AS checkpoint_hash
FROM audit_zeitstempel z
LEFT JOIN change_event e ON e.tenant_id = z.tenant_id AND e.id = z.letzte_id
LEFT JOIN audit_checkpoint c ON c.tenant_id = z.tenant_id AND c.bis_id = z.letzte_id
WHERE z.tenant_id = @tenant_id
ORDER BY z.id DESC
LIMIT @grenze;

-- name: GetAuditZeitstempel :one
SELECT * FROM audit_zeitstempel WHERE tenant_id = @tenant_id AND id = @id;
