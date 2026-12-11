-- name: ListBia :many
SELECT * FROM bia WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertBia :one
INSERT INTO bia (tenant_id, verbund_id, zielobjekt_id, schaden, mta_stunden, rto_stunden, rpo_stunden, notbetrieb, begruendung, created_by)
VALUES (@tenant_id, @verbund_id, @zielobjekt_id, @schaden, sqlc.narg(mta_stunden), sqlc.narg(rto_stunden), sqlc.narg(rpo_stunden), @notbetrieb, @begruendung, @created_by)
RETURNING *;

-- name: UpdateBia :one
UPDATE bia SET schaden = @schaden, mta_stunden = sqlc.narg(mta_stunden), rto_stunden = sqlc.narg(rto_stunden), rpo_stunden = sqlc.narg(rpo_stunden),
    notbetrieb = @notbetrieb, begruendung = @begruendung, created_by = @created_by, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND zielobjekt_id = @zielobjekt_id AND version = @version
RETURNING *;

-- name: ListBcmRessourcen :many
SELECT * FROM bcm_ressource WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertBcmRessource :one
INSERT INTO bcm_ressource (tenant_id, verbund_id, zielobjekt_id, waz_stunden, rpo_stunden, bemerkung, created_by)
VALUES (@tenant_id, @verbund_id, @zielobjekt_id, sqlc.narg(waz_stunden), sqlc.narg(rpo_stunden), @bemerkung, @created_by)
RETURNING *;

-- name: UpdateBcmRessource :one
UPDATE bcm_ressource SET waz_stunden = sqlc.narg(waz_stunden), rpo_stunden = sqlc.narg(rpo_stunden), bemerkung = @bemerkung,
    created_by = @created_by, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND zielobjekt_id = @zielobjekt_id AND version = @version
RETURNING *;
