-- name: ListEntityHistory :many
SELECT * FROM change_event
WHERE tenant_id = @tenant_id AND entity_type = @entity_type AND entity_id = @entity_id
ORDER BY id DESC;

-- name: GetChangeEvent :one
SELECT * FROM change_event
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListChangeEvents :many
-- Tenant-wide audit log, newest first, keyset-paginated via before_id.
SELECT * FROM change_event
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(entity_type)::text IS NULL OR entity_type = sqlc.narg(entity_type))
  AND (sqlc.narg(entity_id)::uuid IS NULL OR entity_id = sqlc.narg(entity_id))
  AND (sqlc.narg(actor_sub)::text IS NULL OR actor_sub = sqlc.narg(actor_sub))
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action))
  AND (sqlc.narg(before_id)::bigint IS NULL OR id < sqlc.narg(before_id))
ORDER BY id DESC
LIMIT @max_rows;

-- name: MaxEntityVersion :one
SELECT coalesce(max(entity_version), 0)::int
FROM change_event
WHERE tenant_id = @tenant_id AND entity_type = @entity_type AND entity_id = @entity_id;

-- name: VerifyChangeChain :one
-- Recomputes every hash and checks the link to its predecessor.
WITH chain AS (
    SELECT id, prev_hash, hash,
           -- the first event after an archiving checkpoint links to its hash
           lag(hash, 1, (SELECT c.hash FROM audit_checkpoint c WHERE c.tenant_id = @tenant_id ORDER BY c.bis_id DESC LIMIT 1))
               OVER (ORDER BY id) AS expected_prev,
           change_event_hash_v2(prev_hash, tenant_id, entity_type, entity_id, entity_version, action,
                                actor_sub, reason, occurred_at, before, after) AS recomputed
    FROM change_event
    WHERE tenant_id = @tenant_id
)
SELECT count(*)::bigint AS events,
       coalesce(min(id) FILTER (WHERE hash <> recomputed
                                   OR prev_hash IS DISTINCT FROM expected_prev), 0)::bigint AS first_broken_id
FROM chain;

-- name: AnonymizeActor :execrows
-- Erasure request: replace the display name; the chain hashes only actor_sub.
UPDATE change_event SET actor_name = '[anonymisiert]'
WHERE tenant_id = @tenant_id AND actor_sub = @actor_sub AND actor_name <> '[anonymisiert]';


-- name: GetAuditKopf :one
SELECT * FROM audit_kopf WHERE tenant_id = @tenant_id;

-- name: ListAuditKoepfe :many
SELECT * FROM audit_kopf ORDER BY tenant_id;

-- name: LatestAuditCheckpoint :one
SELECT * FROM audit_checkpoint WHERE tenant_id = @tenant_id ORDER BY bis_id DESC LIMIT 1;

-- name: SetzeAenderungsgrund :exec
-- Sets the change reason for the rest of the transaction, when it is only
-- known after reading the old state.
SELECT set_config('app.change_reason', @grund::text, true);
