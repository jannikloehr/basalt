-- name: ListTisax :many
SELECT * FROM tisax_bewertung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertTisax :one
INSERT INTO tisax_bewertung (tenant_id, verbund_id, anforderung_id, reifegrad, bemerkung, created_by)
VALUES (@tenant_id, @verbund_id, @anforderung_id, sqlc.narg(reifegrad), @bemerkung, @created_by)
RETURNING *;

-- name: UpdateTisax :one
UPDATE tisax_bewertung SET reifegrad = sqlc.narg(reifegrad), bemerkung = @bemerkung, created_by = @created_by,
    version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND anforderung_id = @anforderung_id AND version = @version
RETURNING *;

-- name: InsertEigeneMapping :exec
INSERT INTO katalog_mapping (tenant_id, quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung, beziehung, herkunft)
VALUES (@tenant_id::text, @quelle_katalog, @quelle_kennung, @ziel_katalog, @ziel_kennung, 'intersects-with', @herkunft)
ON CONFLICT DO NOTHING;

-- name: ListMappingsVon :many
SELECT quelle_katalog, quelle_kennung, ziel_kennung FROM katalog_mapping
WHERE quelle_katalog = ANY(@quellen::text[]) AND ziel_katalog = @ziel_katalog;
