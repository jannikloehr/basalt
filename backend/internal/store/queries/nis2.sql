-- name: GetNis2 :one
SELECT * FROM nis2_betroffenheit WHERE tenant_id = @tenant_id;

-- name: UpsertNis2 :one
INSERT INTO nis2_betroffenheit (tenant_id, angaben, kategorie, notiz, created_by)
VALUES (@tenant_id, @angaben, @kategorie, @notiz, @created_by)
ON CONFLICT (tenant_id) DO UPDATE
SET angaben = EXCLUDED.angaben, kategorie = EXCLUDED.kategorie, notiz = EXCLUDED.notiz, created_by = EXCLUDED.created_by,
    version = nis2_betroffenheit.version + 1, updated_at = now()
WHERE nis2_betroffenheit.version = @version
RETURNING *;
