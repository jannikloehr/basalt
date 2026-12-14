-- name: ListVerbundBerechtigungen :many
SELECT b.username, b.zugriff, b.regelwerke, COALESCE(u.name, '')::text AS name
FROM verbund_berechtigung b
LEFT JOIN benutzer u ON u.tenant_id = b.tenant_id AND u.username = b.username
WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id
ORDER BY lower(COALESCE(u.name, b.username));

-- name: DeleteVerbundBerechtigungen :exec
DELETE FROM verbund_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertVerbundBerechtigung :exec
INSERT INTO verbund_berechtigung (tenant_id, verbund_id, username, zugriff, regelwerke, created_by)
VALUES (@tenant_id, @verbund_id, @username, @zugriff, @regelwerke::text[], @created_by)
ON CONFLICT (tenant_id, verbund_id, username) DO UPDATE SET zugriff = excluded.zugriff, regelwerke = excluded.regelwerke,
    version = verbund_berechtigung.version + 1;

-- name: SetVerbundBeschraenkt :execrows
UPDATE informationsverbund SET zugriff_beschraenkt = @beschraenkt, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- name: VerbundRechteVon :many
-- Access entries of one person for a Verbund: direct and through groups.
SELECT b.zugriff, b.regelwerke FROM verbund_berechtigung b
WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id AND b.username = @username
UNION ALL
SELECT g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND g.verbund_id = @verbund_id AND m.username = @username;

-- name: ListVerbundGruppenBerechtigungen :many
SELECT g.gruppe_id, gr.name, g.zugriff, g.regelwerke
FROM verbund_gruppe_berechtigung g JOIN gruppe gr ON gr.tenant_id = g.tenant_id AND gr.id = g.gruppe_id
WHERE g.tenant_id = @tenant_id AND g.verbund_id = @verbund_id
ORDER BY lower(gr.name);

-- name: DeleteVerbundGruppenBerechtigungen :exec
DELETE FROM verbund_gruppe_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertVerbundGruppenBerechtigung :exec
INSERT INTO verbund_gruppe_berechtigung (tenant_id, verbund_id, gruppe_id, zugriff, regelwerke, created_by)
VALUES (@tenant_id, @verbund_id, @gruppe_id, @zugriff, @regelwerke::text[], @created_by);

-- name: CreateVerbundWeitergabe :exec
INSERT INTO verbund_weitergabe (tenant_id, verbund_id, verbund_name, art, anderer_mandant, umfang, created_by)
VALUES (@tenant_id, @verbund_id, @verbund_name, @art, @anderer_mandant, @umfang, @created_by);

