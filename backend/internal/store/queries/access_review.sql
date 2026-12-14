-- name: CreateAccessReview :one
INSERT INTO access_review (tenant_id, titel, quelle, faellig_am, intervall_monate, created_by)
VALUES (@tenant_id, @titel, @quelle, sqlc.narg(faellig_am), @intervall_monate, @created_by)
RETURNING *;

-- name: CreateAccessReviewEintrag :exec
INSERT INTO access_review_eintrag (tenant_id, review_id, username, name, art, gegenstand, detail, herkunft, verwaltung, schluessel)
VALUES (@tenant_id, @review_id, @username, @name, @art, @gegenstand, @detail, @herkunft, @verwaltung, @schluessel)
ON CONFLICT (review_id, schluessel) DO NOTHING;

-- name: ListAccessReviews :many
SELECT r.*,
       (SELECT count(*) FROM access_review_eintrag e WHERE e.tenant_id = r.tenant_id AND e.review_id = r.id)::int AS eintraege,
       (SELECT count(*) FROM access_review_eintrag e WHERE e.tenant_id = r.tenant_id AND e.review_id = r.id AND e.entscheidung IS NOT NULL)::int AS entschieden,
       (SELECT count(*) FROM access_review_eintrag e WHERE e.tenant_id = r.tenant_id AND e.review_id = r.id AND e.entscheidung = 'entziehen')::int AS entzogen
FROM access_review r WHERE r.tenant_id = @tenant_id ORDER BY r.created_at DESC LIMIT 100;

-- name: GetAccessReview :one
SELECT * FROM access_review WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListAccessReviewEintraege :many
SELECT * FROM access_review_eintrag WHERE tenant_id = @tenant_id AND review_id = @review_id
ORDER BY lower(COALESCE(NULLIF(name, ''), username)), art, gegenstand;

-- name: GetAccessReviewEintrag :one
SELECT * FROM access_review_eintrag WHERE tenant_id = @tenant_id AND review_id = @review_id AND id = @id;

-- name: EntscheideAccessReviewEintrag :one
UPDATE access_review_eintrag AS x
SET entscheidung = @entscheidung, kommentar = @kommentar, entzug = sqlc.narg(entzug),
    entschieden_von = @entschieden_von, entschieden_am = now(), version = x.version + 1
WHERE x.tenant_id = @tenant_id AND x.review_id = @review_id AND x.id = @id
  -- an executed revocation is final, also against a concurrent decision
  AND (x.entzug IS NULL OR x.entzug <> 'erledigt')
  AND EXISTS (SELECT 1 FROM access_review r WHERE r.tenant_id = x.tenant_id AND r.id = x.review_id AND r.status = 'offen')
RETURNING *;

-- name: AbschliessenAccessReview :one
UPDATE access_review AS r SET status = 'abgeschlossen', abgeschlossen_von = @abgeschlossen_von, abgeschlossen_am = now(), version = r.version + 1
WHERE r.tenant_id = @tenant_id AND r.id = @id AND r.status = 'offen'
  AND NOT EXISTS (SELECT 1 FROM access_review_eintrag e
                  WHERE e.tenant_id = r.tenant_id AND e.review_id = r.id AND e.entscheidung IS NULL)
RETURNING *;

-- name: DeleteVerbundBerechtigungPerson :execrows
DELETE FROM verbund_berechtigung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND username = @username;

-- name: DeleteGruppenMitgliedManuell :execrows
DELETE FROM gruppe_mitglied WHERE tenant_id = @tenant_id AND gruppe_id = @gruppe_id AND username = @username AND quelle = 'manuell';

-- name: LockAccessReview :one
SELECT * FROM access_review WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;
