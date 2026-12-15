-- name: ListKataloge :many
SELECT * FROM katalog ORDER BY aktuell DESC, kuerzel, importiert_am DESC;

-- name: GetKatalog :one
SELECT * FROM katalog WHERE id = @id;

-- name: ListKatalogGruppen :many
SELECT g.*, (SELECT count(*) FROM anforderung a WHERE a.gruppe_id = g.id)::int AS anzahl
FROM katalog_gruppe g WHERE g.katalog_id = @katalog_id ORDER BY g.sort;

-- name: ListAnforderungen :many
-- Lean list for the catalog browser; full text via GetAnforderung.
WITH RECURSIVE sub(id) AS (
    SELECT g.id FROM katalog_gruppe g WHERE g.id = sqlc.narg(gruppe_id)::uuid
    UNION
    SELECT g.id FROM katalog_gruppe g JOIN sub ON g.parent_id = sub.id
)
SELECT a.id, a.gruppe_id, a.parent_id, a.kennung, a.titel, a.modalverb, a.sicherheitsniveau, a.aufwand,
       a.relevanz, a.zielobjekt_kategorien, a.tags, a.sort
FROM anforderung a
WHERE a.katalog_id = @katalog_id
  AND (sqlc.narg(gruppe_id)::uuid IS NULL OR a.gruppe_id IN (SELECT id FROM sub))
  AND (sqlc.narg(suche)::text IS NULL
       OR a.kennung ILIKE '%' || sqlc.narg(suche)::text || '%'
       OR to_tsvector('german', a.kennung || ' ' || a.titel || ' ' || a.text) @@ websearch_to_tsquery('german', sqlc.narg(suche)::text))
  AND (sqlc.narg(modalverb)::text IS NULL OR a.modalverb = sqlc.narg(modalverb)::text)
  AND (sqlc.narg(niveau)::text IS NULL OR a.sicherheitsniveau = sqlc.narg(niveau)::text)
  AND (sqlc.narg(zielobjekt)::text IS NULL OR sqlc.narg(zielobjekt)::text = ANY(a.zielobjekt_kategorien))
ORDER BY a.sort
LIMIT 6000;

-- name: GetAnforderung :one
SELECT a.*, k.kuerzel AS katalog_kuerzel
FROM anforderung a JOIN katalog k ON k.id = a.katalog_id
WHERE a.id = @id;

-- name: ListMappingsFuer :many
-- Mappings where this requirement is source or target. The BSI Kompendium
-- mapping refers to implementation statements of a requirement
-- ("SYS.1.1.A16-UA.3"), which belong to the requirement as well.
SELECT * FROM katalog_mapping
WHERE (ziel_katalog = @katalog AND (ziel_kennung = @kennung OR ziel_kennung LIKE @kennung || '-UA.%'))
   OR (quelle_katalog = @katalog AND (quelle_kennung = @kennung OR quelle_kennung LIKE @kennung || '-UA.%'))
ORDER BY quelle_katalog, quelle_kennung;

-- name: ZielobjektKategorien :many
SELECT DISTINCT unnest(zielobjekt_kategorien)::text AS kategorie
FROM anforderung WHERE katalog_id = @katalog_id ORDER BY 1;

-- name: MappingStatistik :many
SELECT quelle_katalog, ziel_katalog, beziehung, count(*)::int AS anzahl
FROM katalog_mapping GROUP BY 1, 2, 3 ORDER BY 1, 2, 3;

-- name: CreateEigenerKatalog :one
INSERT INTO katalog (tenant_id, kuerzel, titel, version, typ, quelle, lizenz, metadata)
VALUES (@tenant_id, @kuerzel, @titel, @version, @typ, @quelle, '', @metadata)
RETURNING *;

-- name: CreateEigeneGruppe :one
INSERT INTO katalog_gruppe (katalog_id, tenant_id, parent_id, kennung, titel, sort)
VALUES (@katalog_id, @tenant_id, sqlc.narg(parent_id), @kennung, @titel, @sort)
RETURNING id;

-- name: CreateEigeneAnforderung :one
INSERT INTO anforderung (katalog_id, tenant_id, gruppe_id, parent_id, kennung, titel, text, erlaeuterung,
                         modalverb, sicherheitsniveau, aufwand, relevanz, gefaehrdungen, zielobjekt_kategorien,
                         dokumentation, tags, params, props, sort)
VALUES (@katalog_id, @tenant_id, @gruppe_id, sqlc.narg(parent_id), @kennung, @titel, @text, @erlaeuterung,
        @modalverb, @sicherheitsniveau, sqlc.narg(aufwand), @relevanz, @gefaehrdungen, @zielobjekt_kategorien,
        @dokumentation, @tags, @params, @props, @sort)
RETURNING id;

-- name: ListAnforderungenVoll :many
SELECT * FROM anforderung WHERE katalog_id = ANY(@katalog_ids::uuid[]) ORDER BY katalog_id, sort;

-- name: EigenerKatalogExistiert :one
SELECT EXISTS (SELECT 1 FROM katalog WHERE tenant_id = @tenant_id::text AND kuerzel = @kuerzel AND version = @version);

-- name: EigeneKatalogeNichtAktuell :exec
UPDATE katalog SET aktuell = false WHERE tenant_id = @tenant_id::text AND kuerzel = @kuerzel;

-- name: GefaehrdungsKennungen :many
-- Kennungen of the elementary threats (system catalog from the Kompendium).
SELECT DISTINCT a.kennung FROM anforderung a JOIN katalog k ON k.id = a.katalog_id
WHERE k.tenant_id IS NULL AND k.typ = 'gefaehrdungen';

-- name: SetKatalogAnzahl :exec
UPDATE katalog k SET anzahl_anforderungen = (SELECT count(*) FROM anforderung a WHERE a.katalog_id = k.id)
WHERE k.id = @id AND k.tenant_id = @tenant_id::text;

-- name: KatalogVerbuende :many
SELECT v.name FROM verbund_katalog vk JOIN informationsverbund v ON v.id = vk.verbund_id AND v.tenant_id = vk.tenant_id
WHERE vk.tenant_id = @tenant_id AND vk.katalog_id = @katalog_id ORDER BY v.name;

-- name: KatalogUmsetzungen :one
SELECT count(*)::int FROM umsetzung u JOIN anforderung a ON a.id = u.anforderung_id
WHERE u.tenant_id = @tenant_id AND a.katalog_id = @katalog_id;

-- name: DeleteEigenerKatalog :execrows
DELETE FROM katalog WHERE id = @id AND tenant_id = @tenant_id::text;

-- name: SetZuKatalog :exec
UPDATE katalog SET zu_katalog_id = @zu_katalog_id WHERE id = @id AND tenant_id = @tenant_id::text;

-- name: EigeneMappingsFuer :many
-- Own mappings of a catalog (as source or target), for the Berater-Bibliothek.
SELECT * FROM katalog_mapping
WHERE tenant_id = @tenant_id::text AND (quelle_katalog = @kuerzel OR ziel_katalog = @kuerzel);

-- name: KopiereMapping :exec
INSERT INTO katalog_mapping (tenant_id, quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung, beziehung, herkunft)
VALUES (@tenant_id::text, @quelle_katalog, @quelle_kennung, @ziel_katalog, @ziel_kennung, @beziehung, @herkunft)
ON CONFLICT DO NOTHING;
