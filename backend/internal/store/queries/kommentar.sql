-- name: ListKommentare :many
-- Comments on one object (root comments and their replies).
SELECT * FROM kommentar
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND objekt = @objekt
  AND zielobjekt_id IS NOT DISTINCT FROM sqlc.narg(zielobjekt_id)
  AND anforderung_id IS NOT DISTINCT FROM sqlc.narg(anforderung_id)
  AND risiko_id IS NOT DISTINCT FROM sqlc.narg(risiko_id)
  AND pruefpunkt_id IS NOT DISTINCT FROM sqlc.narg(pruefpunkt_id)
ORDER BY created_at
LIMIT 500;

-- name: OffeneKommentare :many
-- Number of open (unresolved) root comments per object of a Verbund.
SELECT objekt, zielobjekt_id, anforderung_id, risiko_id, pruefpunkt_id, count(*)::int AS anzahl
FROM kommentar
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND antwort_auf IS NULL AND NOT erledigt
GROUP BY objekt, zielobjekt_id, anforderung_id, risiko_id, pruefpunkt_id;

-- name: GetKommentar :one
SELECT * FROM kommentar WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertKommentar :one
INSERT INTO kommentar (tenant_id, verbund_id, objekt, zielobjekt_id, anforderung_id, risiko_id, pruefpunkt_id,
                       antwort_auf, text, erwaehnt, autor, autor_name)
VALUES (@tenant_id, @verbund_id, @objekt, sqlc.narg(zielobjekt_id), sqlc.narg(anforderung_id), sqlc.narg(risiko_id),
        sqlc.narg(pruefpunkt_id), sqlc.narg(antwort_auf), @text, @erwaehnt, @autor, @autor_name)
RETURNING *;

-- name: SetKommentarErledigt :one
UPDATE kommentar
SET erledigt = @erledigt, erledigt_von = CASE WHEN @erledigt::bool THEN @von::text ELSE '' END,
    erledigt_am = CASE WHEN @erledigt::bool THEN now() END, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND antwort_auf IS NULL
RETURNING *;

-- name: DeleteKommentar :execrows
DELETE FROM kommentar WHERE tenant_id = @tenant_id AND id = @id;

-- name: BekannteBenutzer :many
SELECT username FROM benutzer WHERE tenant_id = @tenant_id AND username = ANY(@usernames::text[]);

-- name: MeineRueckfragen :many
-- Open questions that mention a person (in the root comment or a reply).
SELECT k.id, k.verbund_id, v.name AS verbund, k.objekt, k.zielobjekt_id, k.anforderung_id, k.risiko_id, k.pruefpunkt_id,
       k.text, k.autor_name, k.created_at,
       COALESCE(a.kennung, '')::text AS kennung, COALESCE(a.titel, r.titel, '')::text AS titel,
       COALESCE(z.name, '')::text AS zielobjekt, COALESCE(p.audit_id::text, '')::text AS audit_id
FROM kommentar k
JOIN informationsverbund v ON v.id = k.verbund_id AND v.tenant_id = k.tenant_id
LEFT JOIN anforderung a ON a.id = k.anforderung_id
LEFT JOIN zielobjekt z ON z.id = k.zielobjekt_id
LEFT JOIN risiko r ON r.id = k.risiko_id
LEFT JOIN audit_pruefpunkt p ON p.id = k.pruefpunkt_id
WHERE k.tenant_id = @tenant_id AND k.antwort_auf IS NULL AND NOT k.erledigt
  AND (@username::text = ANY(k.erwaehnt)
       OR EXISTS (SELECT 1 FROM kommentar x WHERE x.antwort_auf = k.id AND @username::text = ANY(x.erwaehnt)))
ORDER BY k.created_at DESC
LIMIT 200;

-- name: UpdateKommentarKatalog :execrows
-- Catalogue update: comments follow their requirement to the new version.
UPDATE kommentar u SET anforderung_id = n.id, version = u.version + 1, updated_at = now()
FROM anforderung a JOIN anforderung n ON n.kennung = a.kennung AND n.katalog_id = @neu_katalog
WHERE a.id = u.anforderung_id AND a.katalog_id = @alt_katalog AND u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id;

-- name: ListKommentareVerbund :many
-- All comments of a Verbund for the Basalt archive, roots before replies.
SELECT * FROM kommentar WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
ORDER BY (antwort_auf IS NOT NULL), created_at, id;

-- name: InsertKommentarArchiv :one
-- Comment from a Basalt archive: author name and dates as recorded; no
-- author username and no mentions (another instance has other people, a
-- mention would put it on someone's task list).
INSERT INTO kommentar (tenant_id, verbund_id, objekt, zielobjekt_id, anforderung_id, risiko_id, pruefpunkt_id,
                       antwort_auf, text, erwaehnt, erledigt, erledigt_von, erledigt_am, autor, autor_name, created_at, updated_at)
VALUES (@tenant_id, @verbund_id, @objekt, sqlc.narg(zielobjekt_id), sqlc.narg(anforderung_id), sqlc.narg(risiko_id),
        sqlc.narg(pruefpunkt_id), sqlc.narg(antwort_auf), @text, '{}', @erledigt, @erledigt_von, sqlc.narg(erledigt_am), '', @autor_name,
        @created_at, @created_at)
RETURNING id;
