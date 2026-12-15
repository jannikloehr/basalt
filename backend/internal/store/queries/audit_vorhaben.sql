-- name: ListAuditVorhaben :many
SELECT a.*,
       (SELECT count(*) FROM audit_pruefpunkt p WHERE p.audit_id = a.id)::int AS pruefpunkte,
       (SELECT count(*) FROM audit_pruefpunkt p WHERE p.audit_id = a.id AND p.ergebnis IN ('nebenabweichung', 'hauptabweichung'))::int AS abweichungen,
       (SELECT count(*) FROM audit_pruefpunkt p WHERE p.audit_id = a.id AND p.verfolgung <> 'geschlossen'
            AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> '')))::int AS offene_feststellungen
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

-- Findings: deviations, and notes with a corrective action. The follow-up
-- (verfolgung) applies to these only.

-- name: UpdatePruefpunktVerfolgung :one
UPDATE audit_pruefpunkt
SET zugewiesen_an = @zugewiesen_an, verfolgung = @verfolgung, ursache = @ursache, umsetzung_vermerk = @umsetzung_vermerk,
    umgesetzt_von = @umgesetzt_von, umgesetzt_am = sqlc.narg(umgesetzt_am), wirksamkeit = @wirksamkeit,
    geprueft_von = @geprueft_von, geprueft_am = sqlc.narg(geprueft_am),
    version = version + 1, updated_by = @updated_by, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: ListFeststellungen :many
-- Findings of all audits of a Verbund, open ones first.
SELECT p.*, a.titel AS audit_titel, a.art AS audit_art, a.beginn AS audit_beginn,
       an.kennung, an.titel AS anforderung_titel,
       COALESCE(z.kuerzel, '')::text AS zielobjekt_kuerzel, COALESCE(z.name, '')::text AS zielobjekt
FROM audit_pruefpunkt p
JOIN audit_vorhaben a ON a.id = p.audit_id AND a.tenant_id = p.tenant_id
JOIN anforderung an ON an.id = p.anforderung_id
LEFT JOIN zielobjekt z ON z.id = p.zielobjekt_id
WHERE p.tenant_id = @tenant_id AND p.verbund_id = @verbund_id
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''))
ORDER BY (p.verfolgung = 'geschlossen'), p.termin NULLS LAST, a.beginn DESC NULLS LAST, an.kennung
LIMIT 2000;

-- name: MeineFeststellungen :many
-- Open findings assigned to a person, across the visible Verbünde.
SELECT p.id, p.audit_id, p.verbund_id, v.name AS verbund, a.titel AS audit_titel, p.zielobjekt_id,
       COALESCE(z.kuerzel, '')::text AS zielobjekt_kuerzel, COALESCE(z.name, '')::text AS zielobjekt,
       p.anforderung_id, an.kennung, an.titel, p.ergebnis, p.verfolgung, p.termin
FROM audit_pruefpunkt p
JOIN audit_vorhaben a ON a.id = p.audit_id AND a.tenant_id = p.tenant_id
JOIN informationsverbund v ON v.id = p.verbund_id AND v.tenant_id = p.tenant_id
JOIN anforderung an ON an.id = p.anforderung_id
LEFT JOIN zielobjekt z ON z.id = p.zielobjekt_id
WHERE p.tenant_id = @tenant_id AND p.zugewiesen_an = @username AND p.verfolgung IN ('offen', 'in_umsetzung')
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''))
ORDER BY p.termin NULLS LAST, an.kennung
LIMIT 500;

-- name: FeststellungenZurPruefung :many
-- Implemented findings waiting for the effectiveness check, for the audit
-- side; not those the person implemented (four eyes).
SELECT p.id, p.audit_id, p.verbund_id, v.name AS verbund, a.titel AS audit_titel, p.zielobjekt_id,
       COALESCE(z.kuerzel, '')::text AS zielobjekt_kuerzel, COALESCE(z.name, '')::text AS zielobjekt,
       p.anforderung_id, an.kennung, an.titel, p.ergebnis, p.verfolgung, p.termin
FROM audit_pruefpunkt p
JOIN audit_vorhaben a ON a.id = p.audit_id AND a.tenant_id = p.tenant_id
JOIN informationsverbund v ON v.id = p.verbund_id AND v.tenant_id = p.tenant_id
JOIN anforderung an ON an.id = p.anforderung_id
LEFT JOIN zielobjekt z ON z.id = p.zielobjekt_id
WHERE p.tenant_id = @tenant_id AND p.verfolgung = 'umgesetzt' AND p.umgesetzt_von <> @username
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''))
ORDER BY p.umgesetzt_am, an.kennung
LIMIT 500;

-- name: FeststellungenInVerfolgungAmZielobjekt :one
-- Findings in follow-up that deleting the target object would remove.
SELECT count(*)::int FROM audit_pruefpunkt p
WHERE p.tenant_id = @tenant_id AND p.zielobjekt_id = @zielobjekt_id AND p.verfolgung <> 'geschlossen'
  AND (p.verfolgung <> 'offen' OR p.zugewiesen_an <> '')
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''));

-- name: OffeneFeststellungenImAudit :one
SELECT count(*)::int FROM audit_pruefpunkt p
WHERE p.tenant_id = @tenant_id AND p.audit_id = @audit_id AND p.verfolgung <> 'geschlossen'
  AND (p.ergebnis IN ('nebenabweichung', 'hauptabweichung') OR (p.ergebnis = 'hinweis' AND p.massnahme <> ''));

-- name: InsertAuditPruefpunktArchiv :one
-- Checkpoint with result and follow-up from a Basalt archive: the table
-- constraints check the finding (text for deviations, four-eyes check of
-- effectiveness) exactly like the follow-up in the application.
INSERT INTO audit_pruefpunkt (tenant_id, audit_id, verbund_id, zielobjekt_id, anforderung_id, stichprobe, ergebnis, feststellung,
    massnahme, verantwortlich, termin, verfolgung, ursache, umsetzung_vermerk, umgesetzt_von, umgesetzt_am, wirksamkeit,
    geprueft_von, geprueft_am, updated_by)
VALUES (@tenant_id, @audit_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @stichprobe, @ergebnis, @feststellung,
    @massnahme, @verantwortlich, sqlc.narg(termin), @verfolgung, @ursache, @umsetzung_vermerk, @umgesetzt_von, sqlc.narg(umgesetzt_am),
    @wirksamkeit, @geprueft_von, sqlc.narg(geprueft_am), @updated_by)
RETURNING id;
