-- name: ListVerbundBerechtigungen :many
SELECT b.username, b.zugriff, COALESCE(u.name, '')::text AS name
FROM verbund_berechtigung b
LEFT JOIN benutzer u ON u.tenant_id = b.tenant_id AND u.username = b.username
WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id
ORDER BY lower(COALESCE(u.name, b.username));

-- name: DeleteVerbundBerechtigungen :exec
DELETE FROM verbund_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertVerbundBerechtigung :exec
INSERT INTO verbund_berechtigung (tenant_id, verbund_id, username, zugriff, created_by)
VALUES (@tenant_id, @verbund_id, @username, @zugriff, @created_by)
ON CONFLICT (tenant_id, verbund_id, username) DO UPDATE SET zugriff = excluded.zugriff, version = verbund_berechtigung.version + 1;

-- name: SetVerbundBeschraenkt :execrows
UPDATE informationsverbund SET zugriff_beschraenkt = @beschraenkt, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- name: MeinVerbundZugriff :one
SELECT zugriff FROM verbund_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND username = @username;
