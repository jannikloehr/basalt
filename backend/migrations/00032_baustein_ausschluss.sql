-- +goose Up
-- Modelling decision on Baustein level (BSI 200-2 Kap. 8.3): "Baustein X
-- does not apply to target Y, because …". It applies to every requirement
-- of the Baustein, including ones that come into scope later (higher
-- protection need, other approach, catalog update).
CREATE TABLE baustein_ausschluss (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    verbund_id    uuid        NOT NULL,
    zielobjekt_id uuid,                     -- NULL = Informationsverbund als Ganzes
    baustein      text        NOT NULL CHECK (baustein ~ '^[A-Z][A-Za-z0-9.]{1,39}$'),
    begruendung   text        NOT NULL CHECK (char_length(begruendung) BETWEEN 1 AND 4000),
    version       integer     NOT NULL DEFAULT 1,
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (tenant_id, verbund_id, zielobjekt_id, baustein),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);
CREATE INDEX baustein_ausschluss_verbund_idx ON baustein_ausschluss (tenant_id, verbund_id);

ALTER TABLE baustein_ausschluss ENABLE ROW LEVEL SECURITY;
ALTER TABLE baustein_ausschluss FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON baustein_ausschluss
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE POLICY verbund_lesen ON baustein_ausschluss AS RESTRICTIVE FOR SELECT USING (verbund_sichtbar(verbund_id));
CREATE POLICY verbund_einfuegen ON baustein_ausschluss AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_schreibbar(verbund_id));
CREATE POLICY verbund_aendern ON baustein_ausschluss AS RESTRICTIVE FOR UPDATE USING (verbund_schreibbar(verbund_id)) WITH CHECK (verbund_schreibbar(verbund_id));
CREATE POLICY verbund_loeschen ON baustein_ausschluss AS RESTRICTIVE FOR DELETE USING (verbund_schreibbar(verbund_id));
CREATE TRIGGER baustein_ausschluss_audit AFTER INSERT OR UPDATE OR DELETE ON baustein_ausschluss
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON baustein_ausschluss TO grc_runtime;

-- Exclusions written per requirement by the first version of this feature
-- ("Baustein X nicht relevant: …") become one decision each. Only valid
-- Baustein ids (same pattern as the CHECK above) are converted, so free
-- text that merely looks similar cannot abort the migration. With several
-- texts for the same Baustein, the earliest one is kept.
SELECT set_config('app.actor_sub', 'system:migration', true),
       set_config('app.actor_name', 'Migration: Baustein-Entscheidungen', true),
       set_config('app.change_reason', 'Baustein-Ausschluss als eigene Entscheidung gespeichert', true);
ALTER TABLE modellierung_ausnahme NO FORCE ROW LEVEL SECURITY;
ALTER TABLE baustein_ausschluss NO FORCE ROW LEVEL SECURITY;
ALTER TABLE change_event NO FORCE ROW LEVEL SECURITY;
INSERT INTO baustein_ausschluss (tenant_id, verbund_id, zielobjekt_id, baustein, begruendung, created_by, created_at)
SELECT DISTINCT ON (tenant_id, verbund_id, zielobjekt_id, substring(begruendung FROM '^Baustein ([A-Z][A-Za-z0-9.]{1,39}) nicht relevant: '))
       tenant_id, verbund_id, zielobjekt_id,
       substring(begruendung FROM '^Baustein ([A-Z][A-Za-z0-9.]{1,39}) nicht relevant: '),
       substring(begruendung FROM '^Baustein [A-Z][A-Za-z0-9.]{1,39} nicht relevant: (.*)$'),
       created_by, created_at
FROM modellierung_ausnahme
WHERE art = 'ausgeschlossen' AND begruendung ~ '^Baustein [A-Z][A-Za-z0-9.]{1,39} nicht relevant: .+'
ORDER BY tenant_id, verbund_id, zielobjekt_id, substring(begruendung FROM '^Baustein ([A-Z][A-Za-z0-9.]{1,39}) nicht relevant: '), created_at;
DELETE FROM modellierung_ausnahme WHERE art = 'ausgeschlossen' AND begruendung ~ '^Baustein [A-Z][A-Za-z0-9.]{1,39} nicht relevant: .+';
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;
ALTER TABLE baustein_ausschluss FORCE ROW LEVEL SECURITY;
ALTER TABLE modellierung_ausnahme FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE baustein_ausschluss;
