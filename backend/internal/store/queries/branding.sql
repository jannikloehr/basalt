-- name: ListBrandings :many
SELECT * FROM branding WHERE tenant_id = @tenant_id ORDER BY standard DESC, lower(name);

-- name: GetBrandingByID :one
SELECT * FROM branding WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetStandardBranding :one
SELECT * FROM branding WHERE tenant_id = @tenant_id AND standard;

-- name: GetBrandingLogo :one
SELECT logo, logo_mime FROM branding_logo WHERE tenant_id = @tenant_id AND branding_id = @branding_id;

-- name: VerbundBranding :one
-- Branding chosen by the Verbund, otherwise the default branding.
SELECT b.* FROM branding b
WHERE b.tenant_id = @tenant_id
  AND b.id = COALESCE((SELECT v.branding_id FROM informationsverbund v WHERE v.tenant_id = @tenant_id AND v.id = @verbund_id),
                      (SELECT s.id FROM branding s WHERE s.tenant_id = @tenant_id AND s.standard));

-- name: CreateBranding :one
INSERT INTO branding (tenant_id, name, standard, organisation, primaerfarbe, fusszeile, einstufung, logo_sha256, created_by)
VALUES (@tenant_id, @name, NOT EXISTS (SELECT 1 FROM branding x WHERE x.tenant_id = @tenant_id AND x.standard),
        @organisation, @primaerfarbe, @fusszeile, @einstufung, @logo_sha256, @created_by)
RETURNING *;

-- name: UpdateBranding :one
UPDATE branding
SET name = @name, organisation = @organisation, primaerfarbe = @primaerfarbe, fusszeile = @fusszeile,
    einstufung = @einstufung, logo_sha256 = @logo_sha256, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: SetBrandingLogo :exec
INSERT INTO branding_logo (branding_id, tenant_id, logo, logo_mime) VALUES (@branding_id, @tenant_id, @logo, @logo_mime)
ON CONFLICT (branding_id) DO UPDATE SET logo = excluded.logo, logo_mime = excluded.logo_mime;

-- name: DeleteBrandingLogo :exec
DELETE FROM branding_logo WHERE tenant_id = @tenant_id AND branding_id = @branding_id;

-- name: DeleteBranding :execrows
-- The default branding cannot be deleted (choose another default first).
DELETE FROM branding WHERE tenant_id = @tenant_id AND id = @id AND NOT standard;

-- name: StandardBrandingAus :exec
UPDATE branding SET standard = false, version = version + 1, updated_at = now() WHERE tenant_id = @tenant_id AND standard;

-- name: StandardBrandingSetzen :execrows
UPDATE branding SET standard = true, version = version + 1, updated_at = now() WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetVerbundBranding :execrows
UPDATE informationsverbund SET branding_id = sqlc.narg(branding_id), version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;
