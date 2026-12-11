-- name: GetBranding :one
SELECT * FROM mandant_branding WHERE tenant_id = @tenant_id;

-- name: UpsertBranding :one
INSERT INTO mandant_branding (tenant_id, organisation, primaerfarbe, fusszeile, einstufung, logo, logo_mime, created_by)
VALUES (@tenant_id, @organisation, @primaerfarbe, @fusszeile, @einstufung, @logo, sqlc.narg(logo_mime), @created_by)
ON CONFLICT (tenant_id) DO UPDATE
SET organisation = excluded.organisation, primaerfarbe = excluded.primaerfarbe, fusszeile = excluded.fusszeile,
    einstufung = excluded.einstufung, logo = excluded.logo, logo_mime = excluded.logo_mime,
    version = mandant_branding.version + 1, updated_at = now()
RETURNING *;
