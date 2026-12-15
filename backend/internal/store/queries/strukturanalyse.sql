-- name: ListZielobjekte :many
SELECT * FROM zielobjekt
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
ORDER BY typ, kuerzel, name;

-- name: GetZielobjekt :one
SELECT * FROM zielobjekt WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockZielobjekt :one
SELECT * FROM zielobjekt WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: CreateZielobjekt :one
INSERT INTO zielobjekt (tenant_id, verbund_id, typ, kuerzel, name, beschreibung, anzahl,
                        verantwortlich, attribute, created_by)
VALUES (@tenant_id, @verbund_id, @typ, @kuerzel, @name, @beschreibung, @anzahl,
        @verantwortlich, @attribute, @created_by)
RETURNING *;

-- name: UpdateZielobjekt :one
UPDATE zielobjekt
SET kuerzel = @kuerzel, name = @name, beschreibung = @beschreibung, anzahl = @anzahl,
    verantwortlich = @verantwortlich, attribute = @attribute,
    version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteZielobjekt :execrows
DELETE FROM zielobjekt WHERE tenant_id = @tenant_id AND id = @id;

-- name: RestoreZielobjektUpdate :one
UPDATE zielobjekt
SET kuerzel = @kuerzel, name = @name, beschreibung = @beschreibung, anzahl = @anzahl,
    verantwortlich = @verantwortlich, attribute = @attribute,
    version = @new_version, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: RestoreZielobjektInsert :one
INSERT INTO zielobjekt (id, tenant_id, verbund_id, typ, kuerzel, name, beschreibung, anzahl,
                        verantwortlich, attribute, external_id, version, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @verbund_id, @typ, @kuerzel, @name, @beschreibung, @anzahl,
        @verantwortlich, @attribute, @external_id, @new_version, @created_by, @created_at, now())
RETURNING *;

-- name: NextKuerzelNumber :one
-- Highest numeric suffix used for a prefix in a Verbund (e.g. A-007 → 7).
SELECT coalesce(max(substring(kuerzel FROM '^' || @prefix::text || '-(\d+)$')::int), 0)::int
FROM zielobjekt
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: CountZielobjekteByTyp :many
SELECT typ, count(*)::int AS anzahl_objekte, coalesce(sum(anzahl), 0)::int AS anzahl_gesamt
FROM zielobjekt
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
GROUP BY typ;

-- name: ListBeziehungen :many
SELECT * FROM beziehung
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id
ORDER BY created_at;

-- name: GetBeziehung :one
SELECT * FROM beziehung WHERE tenant_id = @tenant_id AND id = @id;

-- name: CreateBeziehung :one
INSERT INTO beziehung (tenant_id, verbund_id, quelle_id, ziel_id, typ, beschreibung, attribute, created_by)
VALUES (@tenant_id, @verbund_id, @quelle_id, @ziel_id, @typ, @beschreibung, @attribute, @created_by)
RETURNING *;

-- name: DeleteBeziehung :execrows
DELETE FROM beziehung WHERE tenant_id = @tenant_id AND id = @id;

-- name: WouldCreateCycle :one
-- True if adding quelle → ziel to the inheritance graph closes a cycle,
-- i.e. quelle is already reachable from ziel.
WITH RECURSIVE reach(id) AS (
    SELECT @ziel_id::uuid
    UNION
    SELECT b.ziel_id FROM beziehung b JOIN reach r ON b.quelle_id = r.id
    WHERE b.tenant_id = @tenant_id AND b.typ = ANY(@typen::text[])
)
SELECT EXISTS (SELECT 1 FROM reach WHERE id = @quelle_id::uuid);

-- name: ListTxDeletions :many
-- All rows deleted in the same transaction as a given event (cascade undo).
SELECT * FROM change_event
WHERE tenant_id = @tenant_id AND txid = @txid AND action = 'delete'
ORDER BY id;

-- name: RestoreBeziehung :one
INSERT INTO beziehung (id, tenant_id, verbund_id, quelle_id, ziel_id, typ, beschreibung, attribute,
                       version, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @verbund_id, @quelle_id, @ziel_id, @typ, @beschreibung, @attribute,
        @new_version, @created_by, @created_at, now())
ON CONFLICT DO NOTHING
RETURNING *;

-- name: CreateZielobjektImport :one
INSERT INTO zielobjekt (tenant_id, verbund_id, typ, kuerzel, name, beschreibung, anzahl,
                        verantwortlich, attribute, external_id, created_by)
VALUES (@tenant_id, @verbund_id, @typ, @kuerzel, @name, @beschreibung, @anzahl,
        @verantwortlich, @attribute, @external_id, @created_by)
RETURNING *;

-- name: UpdateBeziehung :one
UPDATE beziehung SET beschreibung = @beschreibung, attribute = @attribute, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: UpdateZielobjektImport :one
-- Structure import (CMDB, scans): fields from the file; the external id
-- links the object to the source for the next import.
UPDATE zielobjekt
SET kuerzel = @kuerzel, name = @name, beschreibung = @beschreibung, anzahl = @anzahl,
    verantwortlich = @verantwortlich, external_id = sqlc.narg(external_id), version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;
