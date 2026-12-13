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

-- name: LockVerbund :one
SELECT * FROM informationsverbund
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: RestoreVerbundUpdate :one
-- Restores the content fields of an older version as a new version.
UPDATE informationsverbund
SET name = @name,
    beschreibung = @beschreibung,
    vorgehensweise = @vorgehensweise,
    version = @new_version,
    updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: RestoreVerbundInsert :one
-- Re-creates a deleted Informationsverbund with its original id.
INSERT INTO informationsverbund (id, tenant_id, name, beschreibung, vorgehensweise,
                                 version, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @beschreibung, @vorgehensweise,
        @new_version, @created_by, @created_at, now())
RETURNING *;

-- name: SetVorgehensweise :exec
-- Keeps the approach consistent with the catalogs: "keine" exactly when no
-- IT-Grundschutz catalog is assigned.
UPDATE informationsverbund SET vorgehensweise = @vorgehensweise, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND vorgehensweise <> @vorgehensweise;
