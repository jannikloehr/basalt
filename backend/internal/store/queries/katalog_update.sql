-- Catalogue updates: move a Verbund from an older catalogue version to the
-- current one. Requirements are matched by their identifier (kennung).

-- name: KatalogUpdates :many
-- Catalogues of the Verbund with a newer current version of the same
-- catalogue (same short name, same owner: system or tenant).
SELECT a.id AS alt_id, n.id AS neu_id
FROM verbund_katalog vk
JOIN katalog a ON a.id = vk.katalog_id
JOIN katalog n ON n.kuerzel = a.kuerzel AND n.tenant_id IS NOT DISTINCT FROM a.tenant_id AND n.aktuell AND n.id <> a.id
WHERE vk.tenant_id = @tenant_id AND vk.verbund_id = @verbund_id AND NOT a.aktuell;

-- name: KatalogDiff :many
-- Requirement pairs of two versions: both ids set = kept (changed when
-- title or text differ); only alt = dropped; only neu = new.
SELECT COALESCE(a.id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS alt_id,
       COALESCE(n.id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS neu_id, COALESCE(n.kennung, a.kennung)::text AS kennung,
       COALESCE(n.titel, a.titel)::text AS titel,
       (a.id IS NOT NULL AND n.id IS NOT NULL AND (a.titel <> n.titel OR a.text <> n.text OR a.modalverb <> n.modalverb))::bool AS geaendert
FROM (SELECT aa.* FROM anforderung aa WHERE aa.katalog_id = @alt_katalog) a
FULL JOIN (SELECT nn.* FROM anforderung nn WHERE nn.katalog_id = @neu_katalog) n ON n.kennung = a.kennung;

-- name: VerbundDatenJeAnforderung :many
-- What the Verbund documented per requirement of a catalogue version.
SELECT x.anforderung_id, sum(x.n)::int AS anzahl, string_agg(DISTINCT x.art, ',')::text AS arten
FROM (
    SELECT u1.anforderung_id, count(*) AS n, 'umsetzung' AS art FROM umsetzung u1 WHERE u1.tenant_id = @tenant_id AND u1.verbund_id = @verbund_id AND (u1.status <> 'offen' OR u1.beschreibung <> '' OR u1.zugewiesen_an <> '') GROUP BY u1.anforderung_id
    UNION ALL SELECT n1.anforderung_id, count(*), 'nachweis' FROM nachweis n1 WHERE n1.tenant_id = @tenant_id AND n1.verbund_id = @verbund_id GROUP BY n1.anforderung_id
    UNION ALL SELECT m1.anforderung_id, count(*), 'ausnahme' FROM modellierung_ausnahme m1 WHERE m1.tenant_id = @tenant_id AND m1.verbund_id = @verbund_id GROUP BY m1.anforderung_id
    UNION ALL SELECT t1.anforderung_id, count(*), 'tisax' FROM tisax_bewertung t1 WHERE t1.tenant_id = @tenant_id AND t1.verbund_id = @verbund_id GROUP BY t1.anforderung_id
    UNION ALL SELECT p1.anforderung_id, count(*), 'audit' FROM audit_pruefpunkt p1 WHERE p1.tenant_id = @tenant_id AND p1.verbund_id = @verbund_id GROUP BY p1.anforderung_id
    UNION ALL SELECT r.x, count(*), 'risiko' FROM (SELECT unnest(rk.anforderung_ids) AS x FROM risiko rk WHERE rk.tenant_id = @tenant_id AND rk.verbund_id = @verbund_id) r GROUP BY r.x
) x
JOIN anforderung a ON a.id = x.anforderung_id AND a.katalog_id = @katalog_id
GROUP BY x.anforderung_id;

-- name: UpdateUmsetzungKatalog :execrows
UPDATE umsetzung u
SET anforderung_id = n.id,
    update_hinweis = CASE WHEN a.titel <> n.titel OR a.text <> n.text OR a.modalverb <> n.modalverb
                          THEN @hinweis::text ELSE u.update_hinweis END,
    version = u.version + 1, updated_at = now()
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog
  AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id
  AND NOT EXISTS (SELECT 1 FROM umsetzung x WHERE x.tenant_id = u.tenant_id AND x.verbund_id = u.verbund_id
                  AND x.zielobjekt_id IS NOT DISTINCT FROM u.zielobjekt_id AND x.anforderung_id = n.id);

-- name: UpdateAusnahmeKatalog :execrows
UPDATE modellierung_ausnahme u SET anforderung_id = n.id, version = u.version + 1, updated_at = now()
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog
  AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id
  AND NOT EXISTS (SELECT 1 FROM modellierung_ausnahme x WHERE x.tenant_id = u.tenant_id AND x.verbund_id = u.verbund_id
                  AND x.zielobjekt_id IS NOT DISTINCT FROM u.zielobjekt_id AND x.anforderung_id = n.id);

-- name: UpdateNachweisKatalog :execrows
UPDATE nachweis u SET anforderung_id = n.id
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id;

-- name: UpdateTisaxKatalog :execrows
UPDATE tisax_bewertung u SET anforderung_id = n.id, version = u.version + 1, updated_at = now()
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id
  AND NOT EXISTS (SELECT 1 FROM tisax_bewertung x WHERE x.tenant_id = u.tenant_id AND x.verbund_id = u.verbund_id AND x.anforderung_id = n.id);

-- name: UpdatePruefpunktKatalog :execrows
UPDATE audit_pruefpunkt u SET anforderung_id = n.id, version = u.version + 1, updated_at = now()
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id
  AND NOT EXISTS (SELECT 1 FROM audit_pruefpunkt x WHERE x.audit_id = u.audit_id
                  AND x.zielobjekt_id IS NOT DISTINCT FROM u.zielobjekt_id AND x.anforderung_id = n.id);

-- name: UpdateRisikoKatalog :execrows
UPDATE risiko r
SET anforderung_ids = ARRAY(
        SELECT DISTINCT COALESCE(n.id, x)
        FROM unnest(r.anforderung_ids) AS x
        LEFT JOIN anforderung a ON a.id = x AND a.katalog_id = @alt_katalog
        LEFT JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog),
    version = r.version + 1, updated_at = now()
WHERE r.tenant_id = @tenant_id AND r.verbund_id = @verbund_id
  AND r.anforderung_ids && ARRAY(SELECT ak.id FROM anforderung ak WHERE ak.katalog_id = @alt_katalog);

-- name: EntferneVerbundKatalog :exec
DELETE FROM verbund_katalog WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND katalog_id = @katalog_id;

-- name: FuegeVerbundKatalogHinzu :exec
INSERT INTO verbund_katalog (tenant_id, verbund_id, katalog_id, created_by)
VALUES (@tenant_id, @verbund_id, @katalog_id, @created_by)
ON CONFLICT DO NOTHING;

-- name: KatalogUpdateModus :exec
-- Marks the transaction as a catalogue update: re-linking the measures of
-- a risk to the new catalogue version does not withdraw its approval.
SELECT set_config('app.katalog_update', 'on', true);
