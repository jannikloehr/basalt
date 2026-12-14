-- name: UpsertBenutzer :exec
INSERT INTO benutzer (tenant_id, username, name, rollen, email, zuletzt_aktiv)
VALUES (@tenant_id, @username, @name, @rollen, @email, now())
ON CONFLICT (tenant_id, username) DO UPDATE
SET name = excluded.name, rollen = excluded.rollen, email = excluded.email, zuletzt_aktiv = now();

-- name: ListBenutzer :many
SELECT username, name, rollen, zuletzt_aktiv FROM benutzer
WHERE tenant_id = @tenant_id ORDER BY lower(name), username LIMIT 2000;

-- name: GetBenutzer :one
SELECT username, name, rollen FROM benutzer WHERE tenant_id = @tenant_id AND username = @username;

-- name: ZuweisenUmsetzung :one
-- Creates the implementation record if needed and sets the assignee.
INSERT INTO umsetzung (tenant_id, verbund_id, zielobjekt_id, anforderung_id, status, zugewiesen_an, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, 'offen', @zugewiesen_an, @created_by)
ON CONFLICT (tenant_id, verbund_id, zielobjekt_id, anforderung_id) DO UPDATE
SET zugewiesen_an = excluded.zugewiesen_an, version = umsetzung.version + 1, updated_at = now()
WHERE umsetzung.zugewiesen_an IS DISTINCT FROM excluded.zugewiesen_an
RETURNING id;

-- name: MeineAufgaben :many
-- Open requirements assigned to a person, across all Verbünde of the tenant.
SELECT u.verbund_id, v.name AS verbund, u.zielobjekt_id, COALESCE(z.name, '')::text AS zielobjekt,
       COALESCE(z.kuerzel, '')::text AS zielobjekt_kuerzel, u.anforderung_id, a.kennung, a.titel, a.modalverb,
       u.status, u.termin, u.updated_at
FROM umsetzung u
JOIN informationsverbund v ON v.id = u.verbund_id AND v.tenant_id = u.tenant_id
JOIN anforderung a ON a.id = u.anforderung_id
LEFT JOIN zielobjekt z ON z.id = u.zielobjekt_id
WHERE u.tenant_id = @tenant_id AND u.zugewiesen_an = @username AND u.status NOT IN ('ja', 'entbehrlich')
ORDER BY u.termin NULLS LAST, a.kennung
LIMIT 500;

-- name: GetEinstellungen :one
SELECT einstellungen FROM benutzer WHERE tenant_id = @tenant_id AND username = @username;

-- name: SetEinstellungen :execrows
UPDATE benutzer SET einstellungen = @einstellungen WHERE tenant_id = @tenant_id AND username = @username;

-- name: MailEmpfaenger :one
SELECT username, name, email, rollen, einstellungen FROM benutzer WHERE tenant_id = @tenant_id AND username = @username;

-- name: ListMailEmpfaenger :many
SELECT username, name, email, rollen, einstellungen, zuletzt_aktiv FROM benutzer
WHERE tenant_id = @tenant_id AND email <> '' ORDER BY username LIMIT 5000;

-- name: MailVersandVermerken :execrows
INSERT INTO mail_versand (tenant_id, username, art, periode) VALUES (@tenant_id, @username, @art, @periode)
ON CONFLICT DO NOTHING;

-- name: MailVersandFreigeben :exec
-- Releases a claimed period when the mail could not be queued.
DELETE FROM mail_versand WHERE tenant_id = @tenant_id AND username = @username AND art = @art AND periode = @periode;
