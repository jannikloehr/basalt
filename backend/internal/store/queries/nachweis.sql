-- name: ListNachweise :many
SELECT id, zielobjekt_id, anforderung_id, dateiname, mime, groesse, sha256, beschreibung, created_by, created_at
FROM nachweis
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
  AND (sqlc.narg(anforderung_id)::uuid IS NULL OR anforderung_id = sqlc.narg(anforderung_id))
ORDER BY created_at DESC
LIMIT 2000;

-- name: InsertNachweis :one
INSERT INTO nachweis (tenant_id, verbund_id, zielobjekt_id, anforderung_id, dateiname, mime, groesse, sha256, beschreibung, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @dateiname, @mime, @groesse, @sha256, @beschreibung, @created_by)
RETURNING id, created_at;

-- name: InsertNachweisDatei :exec
INSERT INTO nachweis_datei (nachweis_id, tenant_id, inhalt) VALUES (@nachweis_id, @tenant_id, @inhalt);

-- name: GetNachweisDatei :one
SELECT n.dateiname, n.mime, n.sha256, d.inhalt
FROM nachweis n JOIN nachweis_datei d ON d.nachweis_id = n.id
WHERE n.tenant_id = @tenant_id AND n.id = @id;

-- name: DeleteNachweis :execrows
DELETE FROM nachweis WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteVerbundNachweise :exec
DELETE FROM nachweis WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: NachweisAnzahl :many
SELECT zielobjekt_id, anforderung_id, count(*)::int AS anzahl
FROM nachweis WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
GROUP BY zielobjekt_id, anforderung_id;

-- name: ListNachweiseMitInhalt :many
-- Full export of a Verbund (Grisma archive) including the file contents.
SELECT n.zielobjekt_id, n.anforderung_id, n.dateiname, n.sha256, n.beschreibung, n.created_by, n.created_at, d.inhalt
FROM nachweis n JOIN nachweis_datei d ON d.nachweis_id = n.id
WHERE n.tenant_id = @tenant_id AND n.verbund_id = @verbund_id
ORDER BY n.created_at;
