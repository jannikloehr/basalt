-- name: ListAuditVorhaben :many
SELECT a.*,
       (SELECT count(*) FROM audit_pruefpunkt p WHERE p.audit_id = a.id)::int AS pruefpunkte,
       (SELECT count(*) FROM audit_pruefpunkt p WHERE p.audit_id = a.id AND p.ergebnis IN ('nebenabweichung', 'hauptabweichung'))::int AS abweichungen
FROM audit_vorhaben a
WHERE a.tenant_id = @tenant_id AND a.verbund_id = @verbund_id
ORDER BY a.beginn DESC NULLS FIRST, a.created_at DESC;

-- name: GetAuditVorhaben :one
SELECT * FROM audit_vorhaben WHERE tenant_id = @tenant_id AND id = @id;

-- name: CreateAuditVorhaben :one
INSERT INTO audit_vorhaben (tenant_id, verbund_id, titel, art, katalog_id, beginn, ende, auditor, umfang, status, created_by)
VALUES (@tenant_id, @verbund_id, @titel, @art, sqlc.narg(katalog_id), sqlc.narg(beginn), sqlc.narg(ende), @auditor, @umfang, @status, @created_by)
RETURNING *;

-- name: UpdateAuditVorhaben :one
UPDATE audit_vorhaben
SET titel = @titel, art = @art, katalog_id = sqlc.narg(katalog_id), beginn = sqlc.narg(beginn), ende = sqlc.narg(ende),
    auditor = @auditor, umfang = @umfang, status = @status, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteAuditVorhaben :execrows
DELETE FROM audit_vorhaben WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListAuditPruefpunkte :many
SELECT * FROM audit_pruefpunkt WHERE tenant_id = @tenant_id AND audit_id = @audit_id;

-- name: InsertAuditPruefpunkt :exec
INSERT INTO audit_pruefpunkt (tenant_id, audit_id, verbund_id, zielobjekt_id, anforderung_id, stichprobe, updated_by)
VALUES (@tenant_id, @audit_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @stichprobe, @updated_by)
ON CONFLICT DO NOTHING;

-- name: UpdateAuditPruefpunkt :one
UPDATE audit_pruefpunkt
SET ergebnis = @ergebnis, feststellung = @feststellung, massnahme = @massnahme, verantwortlich = @verantwortlich,
    termin = sqlc.narg(termin), version = version + 1, updated_by = @updated_by, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: GetAuditPruefpunkt :one
SELECT * FROM audit_pruefpunkt WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteAuditPruefpunkt :execrows
DELETE FROM audit_pruefpunkt WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListAnforderungenByIDs :many
SELECT a.id, a.katalog_id, a.kennung, a.titel, a.modalverb FROM anforderung a WHERE a.id = ANY(@ids::uuid[]);

-- name: KommendeAudits :many
-- Audits of the tenant that are not finished, for the portfolio and the
-- calendar export (visible Verbünde only, row level security).
SELECT a.id, a.verbund_id, v.name AS verbund, a.titel, a.art, a.beginn, a.ende, a.auditor, a.status
FROM audit_vorhaben a
JOIN informationsverbund v ON v.id = a.verbund_id AND v.tenant_id = a.tenant_id
WHERE a.tenant_id = @tenant_id AND a.status <> 'abgeschlossen'
ORDER BY a.beginn NULLS LAST, a.titel
LIMIT @grenze;
