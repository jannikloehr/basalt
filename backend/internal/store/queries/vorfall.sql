-- Incidents are sensitive: the audit side (ISB, administration, auditors)
-- sees all, everyone else only the incidents they are in charge of or
-- recorded (@alle).

-- name: ListVorfaelle :many
SELECT * FROM vorfall
WHERE tenant_id = @tenant_id AND (@alle::boolean OR zustaendig = @username OR created_by = @username)
ORDER BY (status = 'abgeschlossen'), entdeckt_am DESC
LIMIT 500;

-- name: GetVorfall :one
SELECT * FROM vorfall
WHERE tenant_id = @tenant_id AND id = @id AND (@alle::boolean OR zustaendig = @username OR created_by = @username);

-- name: CreateVorfall :one
INSERT INTO vorfall (tenant_id, titel, beschreibung, kategorie, grundwerte, entdeckt_am, personenbezogen, zustaendig, created_by)
VALUES (@tenant_id, @titel, @beschreibung, @kategorie, @grundwerte, @entdeckt_am, @personenbezogen, @zustaendig, @created_by)
RETURNING *;

-- name: UpdateVorfall :one
UPDATE vorfall
SET titel = @titel, beschreibung = @beschreibung, kategorie = @kategorie, grundwerte = @grundwerte, entdeckt_am = @entdeckt_am,
    rechtswidrig_verdacht = @rechtswidrig_verdacht, grenzueberschreitend = @grenzueberschreitend, personenbezogen = @personenbezogen,
    schweregrad = @schweregrad, auswirkungen = @auswirkungen, indikatoren = @indikatoren, ursache = @ursache,
    massnahmen = @massnahmen, lessons_learned = @lessons_learned, status = @status, abgeschlossen_am = sqlc.narg(abgeschlossen_am),
    zustaendig = @zustaendig, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: SetVorfallErheblichkeit :one
UPDATE vorfall
SET erheblich = sqlc.narg(erheblich), erheblich_begruendung = @erheblich_begruendung, erheblich_von = @erheblich_von,
    kenntnis_am = sqlc.narg(kenntnis_am), version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: ListVorfallMeldungen :many
SELECT * FROM vorfall_meldung WHERE tenant_id = @tenant_id AND vorfall_id = @vorfall_id ORDER BY uebermittelt_am, created_at;

-- name: ListMeldungenFuerVorfaelle :many
SELECT vorfall_id, art, min(uebermittelt_am)::timestamptz AS uebermittelt_am FROM vorfall_meldung
WHERE tenant_id = @tenant_id AND vorfall_id = ANY(@ids::uuid[]) GROUP BY vorfall_id, art;

-- name: CreateVorfallMeldung :one
INSERT INTO vorfall_meldung (tenant_id, vorfall_id, art, uebermittelt_am, uebermittelt_von, empfaenger, aktenzeichen, inhalt)
VALUES (@tenant_id, @vorfall_id, @art, @uebermittelt_am, @uebermittelt_von, @empfaenger, @aktenzeichen, @inhalt)
RETURNING *;

-- name: ListVorfallBezuege :many
-- Only Verbünde the caller may see (row level security).
SELECT b.id, b.verbund_id, v.name AS verbund, b.zielobjekt_id, COALESCE(z.kuerzel, '')::text AS zielobjekt_kuerzel, COALESCE(z.name, '')::text AS zielobjekt
FROM vorfall_bezug b
JOIN informationsverbund v ON v.id = b.verbund_id AND v.tenant_id = b.tenant_id
LEFT JOIN zielobjekt z ON z.id = b.zielobjekt_id
WHERE b.tenant_id = @tenant_id AND b.vorfall_id = @vorfall_id
ORDER BY v.name, z.name NULLS FIRST;

-- name: AddVorfallBezug :exec
INSERT INTO vorfall_bezug (tenant_id, vorfall_id, verbund_id, zielobjekt_id)
VALUES (@tenant_id, @vorfall_id, @verbund_id, sqlc.narg(zielobjekt_id))
ON CONFLICT DO NOTHING;

-- name: DeleteVorfallBezug :execrows
DELETE FROM vorfall_bezug WHERE tenant_id = @tenant_id AND vorfall_id = @vorfall_id AND id = @id;

-- name: GetNis2Kategorie :one
SELECT kategorie FROM nis2_betroffenheit WHERE tenant_id = @tenant_id;
