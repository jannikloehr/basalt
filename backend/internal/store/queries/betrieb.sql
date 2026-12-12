-- name: GetInstanz :one
SELECT * FROM instanz WHERE id;

-- name: CreateInstanz :execrows
INSERT INTO instanz (betriebsmodus, organisation, mandant_id, eingerichtet_von)
VALUES (@betriebsmodus, @organisation, sqlc.narg(mandant_id), @eingerichtet_von)
ON CONFLICT (id) DO NOTHING;

-- name: UpdateInstanz :one
UPDATE instanz
SET betriebsmodus = @betriebsmodus, organisation = @organisation, mandant_id = sqlc.narg(mandant_id),
    version = version + 1, updated_at = now()
WHERE id AND version = @version
RETURNING *;

-- name: ListMandantRegister :many
SELECT * FROM mandant ORDER BY lower(name), id;

-- name: AktiveMandanten :many
SELECT id FROM mandant WHERE aktiv ORDER BY id;

-- name: GetMandant :one
SELECT * FROM mandant WHERE id = @id;

-- name: CreateMandant :one
INSERT INTO mandant (id, name, angelegt_von) VALUES (@id, @name, @angelegt_von)
RETURNING *;

-- name: UpdateMandant :one
UPDATE mandant SET name = @name, aktiv = @aktiv, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;
