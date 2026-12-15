-- name: CreateVerbundStand :one
INSERT INTO verbund_stand (tenant_id, verbund_id, titel, anlass, audit_id, format_version, inhalt_sha256, inhalt_groesse,
                           kette_letzte_id, kette_hash, kennzahlen, erstellt_von)
VALUES (@tenant_id, @verbund_id, @titel, @anlass, sqlc.narg(audit_id), @format_version, @inhalt_sha256, @inhalt_groesse,
        sqlc.narg(kette_letzte_id), sqlc.narg(kette_hash), @kennzahlen, @erstellt_von)
RETURNING *;

-- name: CreateVerbundStandInhalt :exec
INSERT INTO verbund_stand_inhalt (stand_id, tenant_id, archiv) VALUES (@stand_id, @tenant_id, @archiv);

-- name: ListVerbundStaende :many
SELECT * FROM verbund_stand WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
ORDER BY erstellt_am DESC LIMIT 200;

-- name: GetVerbundStand :one
SELECT * FROM verbund_stand WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND id = @id;

-- name: GetVerbundStandInhalt :one
SELECT archiv FROM verbund_stand_inhalt WHERE tenant_id = @tenant_id AND stand_id = @stand_id;

-- name: LetzterVerbundStand :one
-- Latest Stand before now, for the trend in the management summary.
SELECT * FROM verbund_stand WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
ORDER BY erstellt_am DESC LIMIT 1;

-- name: OffeneFeststellungenImVerbund :one
SELECT count(*)::int FROM audit_pruefpunkt p
WHERE p.tenant_id = @tenant_id AND p.verbund_id = @verbund_id AND p.verfolgung <> 'geschlossen'
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''));
