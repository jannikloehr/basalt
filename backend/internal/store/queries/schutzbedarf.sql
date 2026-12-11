-- name: ListSchutzbedarf :many
SELECT * FROM schutzbedarf
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: UpsertSchutzbedarf :one
-- Optimistic locking: a new row needs version 0, an existing one its current version.
INSERT INTO schutzbedarf (tenant_id, verbund_id, zielobjekt_id, grundwert, methode, wert, begruendung, created_by)
SELECT @tenant_id::text, z.verbund_id, z.id, @grundwert::text, @methode::text, sqlc.narg(wert)::smallint, @begruendung::text, @created_by::text
FROM zielobjekt z
WHERE z.tenant_id = @tenant_id AND z.id = @zielobjekt_id AND @version::int = 0
ON CONFLICT (tenant_id, zielobjekt_id, grundwert) DO NOTHING
RETURNING *;

-- name: UpdateSchutzbedarf :one
UPDATE schutzbedarf
SET methode = @methode, wert = @wert, begruendung = @begruendung,
    version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND zielobjekt_id = @zielobjekt_id AND grundwert = @grundwert
  AND version = @version
RETURNING *;
