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

-- name: GetTisaxLabel :one
SELECT * FROM tisax_label WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertTisaxLabel :one
INSERT INTO tisax_label (tenant_id, verbund_id, scope_id, assessment_level, ziele, assessment_am, gueltig_bis, bemerkung, created_by)
VALUES (@tenant_id, @verbund_id, @scope_id, @assessment_level, @ziele, sqlc.narg(assessment_am), sqlc.narg(gueltig_bis), @bemerkung, @created_by)
RETURNING *;

-- name: UpdateTisaxLabel :one
UPDATE tisax_label
SET scope_id = @scope_id, assessment_level = @assessment_level, ziele = @ziele, assessment_am = sqlc.narg(assessment_am),
    gueltig_bis = sqlc.narg(gueltig_bis), bemerkung = @bemerkung, created_by = @created_by, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND version = @version
RETURNING *;

-- name: DeleteTisaxLabel :execrows
DELETE FROM tisax_label WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: TisaxLabelsAblaufend :many
-- Labels of the tenant expiring up to @bis (or already expired), for
-- reminders, the calendar and the portfolio (visible Verbünde only).
SELECT l.verbund_id, v.name AS verbund, l.scope_id, l.assessment_level, l.gueltig_bis
FROM tisax_label l
JOIN informationsverbund v ON v.id = l.verbund_id AND v.tenant_id = l.tenant_id
WHERE l.tenant_id = @tenant_id AND l.gueltig_bis IS NOT NULL AND l.gueltig_bis <= @bis::date
ORDER BY l.gueltig_bis, v.name
LIMIT 100;
