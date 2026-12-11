-- name: ListVerbuende :many
SELECT * FROM informationsverbund
WHERE tenant_id = @tenant_id
ORDER BY name;

-- name: GetVerbund :one
SELECT * FROM informationsverbund
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CreateVerbund :one
INSERT INTO informationsverbund (tenant_id, name, beschreibung, vorgehensweise, created_by)
VALUES (@tenant_id, @name, @beschreibung, @vorgehensweise, @created_by)
RETURNING *;

-- name: UpdateVerbund :one
-- Optimistic locking: only succeeds when the client sent the current version.
UPDATE informationsverbund
SET name = @name,
    beschreibung = @beschreibung,
    vorgehensweise = @vorgehensweise,
    version = version + 1,
    updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteVerbund :execrows
DELETE FROM informationsverbund
WHERE tenant_id = @tenant_id AND id = @id;
