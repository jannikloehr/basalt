-- name: ApiTokenAufloesen :one
SELECT id::uuid, tenant_id::text, name::text, rolle::text FROM api_token_aufloesen(@token_sha256::bytea);

-- name: ListApiToken :many
SELECT id, name, anzeige, rolle, gueltig_bis, created_by, created_by_name, created_at, widerrufen_am, widerrufen_von, zuletzt, version
FROM api_token WHERE tenant_id = @tenant_id ORDER BY widerrufen_am IS NOT NULL, created_at DESC;

-- name: CreateApiToken :one
INSERT INTO api_token (tenant_id, name, anzeige, rolle, gueltig_bis, created_by, created_by_name)
VALUES (@tenant_id, @name, @anzeige, @rolle, @gueltig_bis, @created_by, @created_by_name)
RETURNING id, name, anzeige, rolle, gueltig_bis, created_by, created_by_name, created_at, widerrufen_am, widerrufen_von, zuletzt, version;

-- name: WiderrufeApiToken :execrows
UPDATE api_token SET widerrufen_am = now(), widerrufen_von = @widerrufen_von, version = version + 1
WHERE tenant_id = @tenant_id AND id = @id AND widerrufen_am IS NULL;

-- name: CreateApiTokenPruefsumme :exec
INSERT INTO api_token_pruefsumme (token_id, tenant_id, token_sha256) VALUES (@token_id, @tenant_id, @token_sha256);
