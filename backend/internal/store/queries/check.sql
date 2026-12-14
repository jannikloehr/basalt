-- name: AktuellerSystemKatalog :one
SELECT * FROM katalog WHERE tenant_id IS NULL AND kuerzel = @kuerzel AND aktuell LIMIT 1;

-- name: ListModellierungsAnforderungen :many
-- Requirements of the given catalogs with the data the modelling rules need.
SELECT a.id, a.katalog_id, a.gruppe_id, a.kennung, a.titel, a.modalverb, a.sicherheitsniveau, a.relevanz,
       a.zielobjekt_kategorien, a.parent_id, a.sort
FROM anforderung a
WHERE a.katalog_id = ANY(@katalog_ids::uuid[])
ORDER BY a.katalog_id, a.sort;

-- name: ListVerbundKataloge :many
SELECT k.* FROM verbund_katalog vk JOIN katalog k ON k.id = vk.katalog_id
WHERE vk.tenant_id = @tenant_id AND vk.verbund_id = @verbund_id
ORDER BY k.kuerzel;

-- name: AddVerbundKatalog :exec
INSERT INTO verbund_katalog (tenant_id, verbund_id, katalog_id, created_by)
VALUES (@tenant_id, @verbund_id, @katalog_id, @created_by)
ON CONFLICT DO NOTHING;

-- name: RemoveVerbundKatalog :execrows
DELETE FROM verbund_katalog WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND katalog_id = @katalog_id;

-- name: ListGruppenFuerKataloge :many
SELECT * FROM katalog_gruppe WHERE katalog_id = ANY(@katalog_ids::uuid[]);

-- name: ListAusnahmen :many
SELECT * FROM modellierung_ausnahme WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: CreateAusnahme :one
INSERT INTO modellierung_ausnahme (tenant_id, verbund_id, zielobjekt_id, anforderung_id, art, begruendung, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @art, @begruendung, @created_by)
RETURNING *;

-- name: DeleteAusnahme :execrows
DELETE FROM modellierung_ausnahme WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListUmsetzung :many
SELECT * FROM umsetzung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertUmsetzung :one
INSERT INTO umsetzung (tenant_id, verbund_id, zielobjekt_id, anforderung_id, status, beschreibung,
                       verantwortlich, termin, begruendung, geprueft_am, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @status, @beschreibung,
        @verantwortlich, sqlc.narg(termin), @begruendung, sqlc.narg(geprueft_am), @created_by)
ON CONFLICT (tenant_id, verbund_id, zielobjekt_id, anforderung_id) DO NOTHING
RETURNING *;

-- name: UpdateUmsetzung :one
UPDATE umsetzung
SET status = @status, beschreibung = @beschreibung, verantwortlich = @verantwortlich,
    termin = sqlc.narg(termin), begruendung = @begruendung, geprueft_am = sqlc.narg(geprueft_am),
    update_hinweis = '', version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
  AND zielobjekt_id IS NOT DISTINCT FROM sqlc.narg(zielobjekt_id)
  AND anforderung_id = @anforderung_id AND version = @version
RETURNING *;

-- name: BulkStatusUmsetzung :one
-- Bulk change of status (last write wins; every row is audited).
INSERT INTO umsetzung (tenant_id, verbund_id, zielobjekt_id, anforderung_id, status, begruendung, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @status, @begruendung, @created_by)
ON CONFLICT (tenant_id, verbund_id, zielobjekt_id, anforderung_id) DO UPDATE
SET status = excluded.status,
    begruendung = CASE WHEN excluded.begruendung <> '' THEN excluded.begruendung ELSE umsetzung.begruendung END,
    update_hinweis = '', version = umsetzung.version + 1, updated_at = now()
RETURNING *;

-- name: AnforderungInKatalogen :one
SELECT EXISTS (SELECT 1 FROM anforderung WHERE id = @id AND katalog_id = ANY(@katalog_ids::uuid[]));

-- name: AktuellerKatalogNachTyp :one
SELECT * FROM katalog WHERE tenant_id IS NULL AND typ = @typ AND aktuell
ORDER BY importiert_am DESC LIMIT 1;

-- name: ListBausteinAusschluesse :many
SELECT * FROM baustein_ausschluss WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: CreateBausteinAusschluss :one
INSERT INTO baustein_ausschluss (tenant_id, verbund_id, zielobjekt_id, baustein, begruendung, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @baustein, @begruendung, @created_by)
RETURNING *;

-- name: DeleteBausteinAusschluss :execrows
DELETE FROM baustein_ausschluss
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND zielobjekt_id IS NOT DISTINCT FROM sqlc.narg(zielobjekt_id) AND baustein = @baustein;

-- name: BewertungenNachKatalog :many
-- Assessed requirements of the Verbund per catalogue (also catalogues no
-- longer assigned: their assessment stays when the catalogue is replaced).
SELECT u.zielobjekt_id, u.status, a.kennung, k.kuerzel
FROM umsetzung u
JOIN anforderung a ON a.id = u.anforderung_id
JOIN katalog k ON k.id = a.katalog_id
WHERE u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id AND u.status <> 'offen';

-- name: MappingsZwischen :many
SELECT quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung, beziehung FROM katalog_mapping
WHERE quelle_katalog = ANY(@quellen::text[]) AND ziel_katalog = ANY(@ziele::text[]);

-- name: UmsetzungVorschlagen :execrows
-- Proposal from another catalogue: only for requirements not assessed yet;
-- the hint marks it as unreviewed until someone saves the requirement.
-- Notes and hints already on an open row are kept (proposal appended).
INSERT INTO umsetzung (tenant_id, verbund_id, zielobjekt_id, anforderung_id, status, begruendung, update_hinweis, created_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @anforderung_id, @status, @begruendung, @hinweis, @created_by)
ON CONFLICT (tenant_id, verbund_id, zielobjekt_id, anforderung_id) DO UPDATE
SET status = excluded.status,
    begruendung = CASE WHEN umsetzung.begruendung = '' THEN excluded.begruendung
                       ELSE left(umsetzung.begruendung || E'\n' || excluded.begruendung, 4000) END,
    update_hinweis = CASE WHEN umsetzung.update_hinweis = '' THEN excluded.update_hinweis
                          ELSE left(umsetzung.update_hinweis || ' · ' || excluded.update_hinweis, 500) END,
    version = umsetzung.version + 1, updated_at = now()
WHERE umsetzung.status = 'offen';
