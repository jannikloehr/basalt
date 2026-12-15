-- name: GetRisikoEinstellung :one
SELECT * FROM risiko_einstellung WHERE tenant_id = @tenant_id;

-- name: UpsertRisikoEinstellung :one
INSERT INTO risiko_einstellung (tenant_id, haeufigkeiten, auswirkungen, kategorien, matrix, akzeptanz_bis, created_by)
VALUES (@tenant_id, @haeufigkeiten, @auswirkungen, @kategorien, @matrix, @akzeptanz_bis, @created_by)
ON CONFLICT (tenant_id) DO UPDATE
SET haeufigkeiten = EXCLUDED.haeufigkeiten, auswirkungen = EXCLUDED.auswirkungen, kategorien = EXCLUDED.kategorien,
    matrix = EXCLUDED.matrix, akzeptanz_bis = EXCLUDED.akzeptanz_bis, created_by = EXCLUDED.created_by,
    version = risiko_einstellung.version + 1, updated_at = now()
WHERE risiko_einstellung.version = @version
RETURNING *;

-- name: ListRisiken :many
SELECT * FROM risiko WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id ORDER BY gefaehrdung;

-- name: GetRisiko :one
SELECT * FROM risiko WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertRisiko :one
INSERT INTO risiko (tenant_id, verbund_id, zielobjekt_id, gefaehrdung, titel, beschreibung, grundwerte,
                    haeufigkeit, auswirkung, behandlung, massnahmen, anforderung_ids, haeufigkeit_rest,
                    auswirkung_rest, begruendung, verantwortlich, termin, created_by, updated_by)
VALUES (@tenant_id, @verbund_id, sqlc.narg(zielobjekt_id), @gefaehrdung, @titel, @beschreibung, @grundwerte,
        sqlc.narg(haeufigkeit), sqlc.narg(auswirkung), @behandlung, @massnahmen, @anforderung_ids,
        sqlc.narg(haeufigkeit_rest), sqlc.narg(auswirkung_rest), @begruendung, @verantwortlich, sqlc.narg(termin), @created_by, @created_by)
RETURNING *;

-- name: UpdateRisiko :one
UPDATE risiko
SET titel = @titel, beschreibung = @beschreibung, grundwerte = @grundwerte,
    haeufigkeit = sqlc.narg(haeufigkeit), auswirkung = sqlc.narg(auswirkung), behandlung = @behandlung,
    massnahmen = @massnahmen, anforderung_ids = @anforderung_ids, haeufigkeit_rest = sqlc.narg(haeufigkeit_rest),
    auswirkung_rest = sqlc.narg(auswirkung_rest), begruendung = @begruendung, verantwortlich = @verantwortlich,
    termin = sqlc.narg(termin), version = version + 1, updated_at = now(), updated_by = @updated_by
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: FreigabeRisiko :one
-- Approval or rejection of an accepted risk (four-eyes check in the handler).
UPDATE risiko
SET freigabe = @freigabe, freigabe_von = @freigabe_von, freigabe_am = now(), freigabe_kommentar = @freigabe_kommentar,
    version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version AND behandlung = 'akzeptanz'
RETURNING *;

-- name: OffeneFreigaben :many
-- Accepted risks without a decision, for the cockpit.
SELECT r.id, r.verbund_id, v.name AS verbund, r.zielobjekt_id, r.gefaehrdung, r.titel,
       COALESCE(NULLIF(r.updated_by, ''), r.created_by)::text AS updated_by, r.updated_at
FROM risiko r JOIN informationsverbund v ON v.id = r.verbund_id AND v.tenant_id = r.tenant_id
WHERE r.tenant_id = @tenant_id AND r.behandlung = 'akzeptanz' AND r.freigabe = ''
ORDER BY r.updated_at
LIMIT 50;

-- name: DeleteRisiko :execrows
DELETE FROM risiko WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListRisikoObjekte :many
SELECT * FROM risiko_objekt WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: UpsertRisikoObjekt :one
INSERT INTO risiko_objekt (tenant_id, verbund_id, zielobjekt_id, erforderlich, begruendung, created_by)
VALUES (@tenant_id, @verbund_id, @zielobjekt_id, @erforderlich, @begruendung, @created_by)
ON CONFLICT (tenant_id, zielobjekt_id) DO UPDATE
SET erforderlich = EXCLUDED.erforderlich, begruendung = EXCLUDED.begruendung, created_by = EXCLUDED.created_by,
    version = risiko_objekt.version + 1, updated_at = now()
RETURNING *;

-- name: DeleteRisikoObjekt :execrows
DELETE FROM risiko_objekt WHERE tenant_id = @tenant_id AND zielobjekt_id = @zielobjekt_id;

-- name: ListAnforderungGefaehrdungen :many
-- Threats per requirement: stated in the catalog or, for Kompendium
-- requirements without own data, derived from mapped Grundschutz++ requirements.
SELECT a.id, a.gefaehrdungen AS gefaehrdungen, false AS abgeleitet
FROM anforderung a
WHERE a.id = ANY(@ids::uuid[]) AND cardinality(a.gefaehrdungen) > 0
UNION ALL
SELECT a.id, array_agg(DISTINCT g.g)::text[] AS gefaehrdungen, true AS abgeleitet
FROM anforderung a
JOIN katalog k ON k.id = a.katalog_id
JOIN katalog_mapping m ON m.quelle_katalog = k.kuerzel
     AND (m.quelle_kennung = a.kennung OR m.quelle_kennung LIKE a.kennung || '-UA.%')
JOIN katalog zk ON zk.kuerzel = m.ziel_katalog AND zk.tenant_id IS NULL AND zk.aktuell
JOIN anforderung za ON za.katalog_id = zk.id AND za.kennung = m.ziel_kennung
JOIN LATERAL unnest(za.gefaehrdungen) AS g(g) ON true
WHERE a.id = ANY(@ids::uuid[]) AND cardinality(a.gefaehrdungen) = 0
GROUP BY a.id;

-- name: ListGefaehrdungsTitel :many
-- Threat lists: the elementary threats (system) and own lists of the tenant
-- (RLS); own titles take precedence, newest import first.
SELECT DISTINCT ON (a.kennung) a.kennung, a.titel, a.text, (k.tenant_id IS NOT NULL)::bool AS eigen,
       COALESCE(p.titel, CASE WHEN k.tenant_id IS NOT NULL THEN k.titel END, '')::text AS quelle
FROM anforderung a JOIN katalog k ON k.id = a.katalog_id
LEFT JOIN katalog p ON p.id = k.zu_katalog_id
WHERE k.typ = 'gefaehrdungen' AND k.aktuell
ORDER BY a.kennung, (k.tenant_id IS NOT NULL) DESC, k.importiert_am DESC;

-- name: GefaehrdungsVerwendung :many
-- How many requirements (system and own catalogs, current versions) mitigate each threat.
SELECT g.kennung::text AS kennung, count(*)::int AS anforderungen
FROM anforderung a JOIN katalog k ON k.id = a.katalog_id
CROSS JOIN LATERAL unnest(a.gefaehrdungen) AS g(kennung)
WHERE k.aktuell AND k.typ <> 'gefaehrdungen'
GROUP BY g.kennung;

-- name: EigeneGefaehrdungenRisiko :many
-- Own threats assessed in risk analyses of the tenant.
SELECT gefaehrdung, max(titel)::text AS titel, count(*)::int AS risiken
FROM risiko WHERE tenant_id = @tenant_id AND gefaehrdung NOT LIKE 'G 0.%'
GROUP BY gefaehrdung;

-- name: RisikoFreigabeArchiv :exec
-- Approval from a Basalt archive with its original date and the person who
-- last changed the risk (four-eyes check in the importer). Only meta
-- columns change, so the trigger keeps the approval.
UPDATE risiko
SET updated_by = @updated_by, freigabe = @freigabe, freigabe_von = @freigabe_von, freigabe_am = @freigabe_am,
    freigabe_kommentar = @freigabe_kommentar
WHERE tenant_id = @tenant_id AND id = @id AND behandlung = 'akzeptanz';
