-- name: KalenderAboSetzen :exec
INSERT INTO kalender_abo (tenant_id, username, token_sha256) VALUES (@tenant_id, @username, @token_sha256)
ON CONFLICT (tenant_id, username) DO UPDATE SET token_sha256 = excluded.token_sha256, created_at = now(), zuletzt = NULL;

-- name: KalenderAboLoeschen :execrows
DELETE FROM kalender_abo WHERE tenant_id = @tenant_id AND username = @username;

-- name: KalenderAboStatus :one
SELECT created_at, zuletzt FROM kalender_abo WHERE tenant_id = @tenant_id AND username = @username;

-- name: KalenderAboAufloesen :one
SELECT tenant_id::text, username::text FROM kalender_abo_aufloesen(@token_sha256::bytea);

-- name: BenutzerFuerKalender :one
SELECT rollen, zuletzt_aktiv FROM benutzer WHERE tenant_id = @tenant_id AND username = @username;
