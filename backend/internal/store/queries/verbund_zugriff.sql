-- name: ListVerbundBerechtigungen :many
SELECT b.username, b.zugriff, b.regelwerke, COALESCE(u.name, '')::text AS name, b.gueltig_bis,
       (b.gueltig_bis IS NOT NULL AND b.gueltig_bis < current_date)::bool AS abgelaufen
FROM verbund_berechtigung b
LEFT JOIN benutzer u ON u.tenant_id = b.tenant_id AND u.username = b.username
WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id
ORDER BY lower(COALESCE(u.name, b.username));

-- name: DeleteVerbundBerechtigungen :exec
DELETE FROM verbund_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertVerbundBerechtigung :exec
INSERT INTO verbund_berechtigung (tenant_id, verbund_id, username, zugriff, regelwerke, gueltig_bis, created_by)
VALUES (@tenant_id, @verbund_id, @username, @zugriff, @regelwerke::text[], sqlc.narg(gueltig_bis), @created_by)
ON CONFLICT (tenant_id, verbund_id, username) DO UPDATE SET zugriff = excluded.zugriff, regelwerke = excluded.regelwerke,
    gueltig_bis = excluded.gueltig_bis,
    version = verbund_berechtigung.version + 1;

-- name: SetVerbundBeschraenkt :execrows
UPDATE informationsverbund SET zugriff_beschraenkt = @beschraenkt, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- name: VerbundRechteVon :many
-- Access entries of one person for a Verbund: direct and through groups.
SELECT b.zugriff, b.regelwerke FROM verbund_berechtigung b
WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id AND b.username = @username
  AND (b.gueltig_bis IS NULL OR b.gueltig_bis >= current_date)
UNION ALL
SELECT g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND g.verbund_id = @verbund_id AND m.username = @username
  AND (g.gueltig_bis IS NULL OR g.gueltig_bis >= current_date);

-- name: ListVerbundGruppenBerechtigungen :many
SELECT g.gruppe_id, gr.name, g.zugriff, g.regelwerke, g.gueltig_bis,
       (g.gueltig_bis IS NOT NULL AND g.gueltig_bis < current_date)::bool AS abgelaufen
FROM verbund_gruppe_berechtigung g JOIN gruppe gr ON gr.tenant_id = g.tenant_id AND gr.id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND g.verbund_id = @verbund_id
ORDER BY lower(gr.name);

-- name: DeleteVerbundGruppenBerechtigungen :exec
DELETE FROM verbund_gruppe_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertVerbundGruppenBerechtigung :exec
INSERT INTO verbund_gruppe_berechtigung (tenant_id, verbund_id, gruppe_id, zugriff, regelwerke, gueltig_bis, created_by)
VALUES (@tenant_id, @verbund_id, @gruppe_id, @zugriff, @regelwerke::text[], sqlc.narg(gueltig_bis), @created_by);

-- name: CreateVerbundWeitergabe :exec
INSERT INTO verbund_weitergabe (tenant_id, verbund_id, verbund_name, art, anderer_mandant, umfang, created_by)
VALUES (@tenant_id, @verbund_id, @verbund_name, @art, @anderer_mandant, @umfang, @created_by);


-- name: GetVerbundVorlage :one
SELECT * FROM verbund_vorlage WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: ListVerbundVorlagen :many
SELECT * FROM verbund_vorlage WHERE tenant_id = @tenant_id;

-- name: UpsertVerbundVorlage :one
INSERT INTO verbund_vorlage (tenant_id, verbund_id, titel, herausgeber, profil_version, quelle, hinweis, branche, created_by)
VALUES (@tenant_id, @verbund_id, @titel, @herausgeber, @profil_version, @quelle, @hinweis, @branche, @created_by)
ON CONFLICT (tenant_id, verbund_id) DO UPDATE
SET titel = excluded.titel, herausgeber = excluded.herausgeber, profil_version = excluded.profil_version,
    quelle = excluded.quelle, hinweis = excluded.hinweis, branche = excluded.branche
RETURNING *;

-- name: DeleteVerbundVorlage :execrows
DELETE FROM verbund_vorlage WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: GetVerbundHerkunft :one
SELECT * FROM verbund_herkunft WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: CreateVerbundHerkunft :exec
INSERT INTO verbund_herkunft (tenant_id, verbund_id, art, titel, herausgeber, profil_version, quelle, quelle_verbund_id, created_by)
VALUES (@tenant_id, @verbund_id, @art, @titel, @herausgeber, @profil_version, @quelle, sqlc.narg(quelle_verbund_id), @created_by)
ON CONFLICT (tenant_id, verbund_id) DO NOTHING;

-- name: AlleVerbundRechteVon :many
-- Access entries of one person for all Verbünde of a tenant (lists).
SELECT b.verbund_id, b.zugriff, b.regelwerke FROM verbund_berechtigung b
WHERE b.tenant_id = @tenant_id AND b.username = @username
  AND (b.gueltig_bis IS NULL OR b.gueltig_bis >= current_date)
UNION ALL
SELECT g.verbund_id, g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND m.username = @username
  AND (g.gueltig_bis IS NULL OR g.gueltig_bis >= current_date);

-- name: BefristungenBald :many
-- Time-limited entries that end within the next @tage days (still valid
-- today). For the reminder job; run with AlleVerbuende so restricted
-- Verbünde are included.
SELECT b.verbund_id, v.name AS verbund, false AS gruppe, b.username AS wer,
       COALESCE(u.name, b.username)::text AS anzeige, b.gueltig_bis::date AS gueltig_bis
FROM verbund_berechtigung b
JOIN informationsverbund v ON v.id = b.verbund_id
LEFT JOIN benutzer u ON u.tenant_id = b.tenant_id AND u.username = b.username
WHERE b.tenant_id = @tenant_id AND b.gueltig_bis IS NOT NULL
  AND b.gueltig_bis BETWEEN current_date AND current_date + @tage::int
UNION ALL
SELECT g.verbund_id, v.name, true, g.gruppe_id::text, gr.name, g.gueltig_bis::date
FROM verbund_gruppe_berechtigung g
JOIN informationsverbund v ON v.id = g.verbund_id
JOIN gruppe gr ON gr.tenant_id = g.tenant_id AND gr.id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND g.gueltig_bis IS NOT NULL
  AND g.gueltig_bis BETWEEN current_date AND current_date + @tage::int
ORDER BY gueltig_bis, verbund, anzeige;

-- name: UpdateVerbundHerkunftVersion :exec
-- After taking over the contents of a newer template version.
UPDATE verbund_herkunft SET profil_version = @profil_version
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: SperreVerbundHerkunft :one
-- Taking over a template version: one at a time per Verbund.
SELECT profil_version FROM verbund_herkunft
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
FOR UPDATE;

-- name: CreateVerbundHerkunftFremd :exec
-- Template of another tenant: its details outside the change log.
INSERT INTO verbund_herkunft_fremd (tenant_id, verbund_id, quelle_mandant, quelle_verbund_id, profil_version)
VALUES (@tenant_id, @verbund_id, @quelle_mandant, @quelle_verbund_id, @profil_version)
ON CONFLICT (tenant_id, verbund_id) DO NOTHING;

-- name: GetVerbundHerkunftFremd :one
SELECT * FROM verbund_herkunft_fremd WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: SperreVerbundHerkunftFremd :one
SELECT profil_version FROM verbund_herkunft_fremd
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
FOR UPDATE;

-- name: UpdateVerbundHerkunftFremdVersion :exec
UPDATE verbund_herkunft_fremd SET profil_version = @profil_version
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
