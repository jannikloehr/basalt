-- name: ListSoa :many
SELECT * FROM soa_eintrag WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertSoa :one
INSERT INTO soa_eintrag (tenant_id, verbund_id, control, anwendbar, gruende, begruendung, status, bemerkung, created_by)
VALUES (@tenant_id, @verbund_id, @control, @anwendbar, @gruende, @begruendung, sqlc.narg(status), @bemerkung, @created_by)
RETURNING *;

-- name: UpdateSoa :one
UPDATE soa_eintrag
SET anwendbar = @anwendbar, gruende = @gruende, begruendung = @begruendung, status = sqlc.narg(status), bemerkung = @bemerkung,
    created_by = @created_by, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND control = @control AND version = @version
RETURNING *;

-- name: ListSystemMappingsNach :many
-- System mappings onto a target catalog (e.g. ISO27001 → GSPP, ITGS2023 → GSPP).
SELECT quelle_katalog, quelle_kennung, ziel_kennung, beziehung FROM katalog_mapping
WHERE tenant_id IS NULL AND ziel_katalog = @ziel_katalog AND quelle_katalog = ANY(@quellen::text[]);
