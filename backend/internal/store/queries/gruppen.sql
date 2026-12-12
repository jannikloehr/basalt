-- name: ListGruppen :many
SELECT g.id, g.name, g.beschreibung, g.idp_gruppe, g.version,
       (SELECT count(*) FROM gruppe_mitglied m WHERE m.tenant_id = g.tenant_id AND m.gruppe_id = g.id)::int AS mitglieder
FROM gruppe g WHERE g.tenant_id = @tenant_id ORDER BY lower(g.name);

-- name: GetGruppe :one
SELECT * FROM gruppe WHERE tenant_id = @tenant_id AND id = @id;

-- name: CreateGruppe :one
INSERT INTO gruppe (tenant_id, name, beschreibung, idp_gruppe, created_by)
VALUES (@tenant_id, @name, @beschreibung, @idp_gruppe, @created_by) RETURNING *;

-- name: UpdateGruppe :one
UPDATE gruppe SET name = @name, beschreibung = @beschreibung, idp_gruppe = @idp_gruppe, version = version + 1
WHERE tenant_id = @tenant_id AND id = @id AND version = @version RETURNING *;

-- name: DeleteGruppe :execrows
DELETE FROM gruppe WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListGruppenMitglieder :many
SELECT m.username, m.quelle, COALESCE(u.name, '')::text AS name
FROM gruppe_mitglied m LEFT JOIN benutzer u ON u.tenant_id = m.tenant_id AND u.username = m.username
WHERE m.tenant_id = @tenant_id AND m.gruppe_id = @gruppe_id
ORDER BY lower(COALESCE(u.name, m.username));

-- name: DeleteManuelleMitglieder :exec
DELETE FROM gruppe_mitglied WHERE tenant_id = @tenant_id AND gruppe_id = @gruppe_id AND quelle = 'manuell';

-- name: InsertGruppenMitglied :exec
INSERT INTO gruppe_mitglied (tenant_id, gruppe_id, username, quelle, created_by)
VALUES (@tenant_id, @gruppe_id, @username, @quelle, @created_by)
ON CONFLICT (tenant_id, gruppe_id, username) DO NOTHING;

-- name: IdpGruppen :many
-- Groups that follow the identity provider, with the person's membership.
SELECT g.id, g.idp_gruppe,
       EXISTS (SELECT 1 FROM gruppe_mitglied m WHERE m.tenant_id = g.tenant_id AND m.gruppe_id = g.id
               AND m.username = @username AND m.quelle = 'idp') AS mitglied
FROM gruppe g WHERE g.tenant_id = @tenant_id AND g.idp_gruppe <> '';

-- name: DeleteIdpMitglied :exec
DELETE FROM gruppe_mitglied WHERE tenant_id = @tenant_id AND gruppe_id = @gruppe_id AND username = @username AND quelle = 'idp';

-- name: MeineGruppen :many
SELECT g.id, g.name FROM gruppe g JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.id
WHERE g.tenant_id = @tenant_id AND m.username = @username ORDER BY lower(g.name);

-- name: MandantUebersicht :one
-- Key figures of a tenant for the consultant's overview (visible rows only).
SELECT
    (SELECT count(*) FROM informationsverbund v WHERE v.tenant_id = @tenant_id)::int AS verbuende,
    (SELECT count(*) FROM umsetzung u WHERE u.tenant_id = @tenant_id AND u.zugewiesen_an = @username
        AND u.status NOT IN ('ja', 'entbehrlich'))::int AS aufgaben,
    (SELECT count(*) FROM umsetzung u WHERE u.tenant_id = @tenant_id AND u.zugewiesen_an = @username
        AND u.status NOT IN ('ja', 'entbehrlich') AND u.termin < current_date)::int AS ueberfaellig,
    COALESCE((SELECT b.organisation FROM branding b WHERE b.tenant_id = @tenant_id AND b.standard LIMIT 1), '')::text AS organisation;
