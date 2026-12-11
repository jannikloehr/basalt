-- +goose Up
-- Schutzbedarfsfeststellung (BSI 200-2): one row per Zielobjekt and Grundwert.
-- Effective values are computed by the propagation engine (internal/propagation),
-- only the user's decisions are stored here.
CREATE TABLE schutzbedarf (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    verbund_id    uuid        NOT NULL,
    zielobjekt_id uuid        NOT NULL,
    grundwert     text        NOT NULL CHECK (grundwert IN ('vertraulichkeit', 'integritaet', 'verfuegbarkeit')),
    methode       text        NOT NULL CHECK (methode IN ('maximum', 'manuell', 'kumulation', 'verteilung')),
    -- 1 unkritisch, 2 normal, 3 hoch, 4 sehr hoch; NULL = noch nicht bewertet
    wert          smallint    CHECK (wert BETWEEN 1 AND 4),
    begruendung   text        NOT NULL DEFAULT '' CHECK (char_length(begruendung) <= 4000),
    version       integer     NOT NULL DEFAULT 1,
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, zielobjekt_id, grundwert),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);
CREATE INDEX schutzbedarf_verbund_idx ON schutzbedarf (tenant_id, verbund_id);

ALTER TABLE schutzbedarf ENABLE ROW LEVEL SECURITY;
ALTER TABLE schutzbedarf FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON schutzbedarf
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));

CREATE TRIGGER schutzbedarf_audit AFTER INSERT OR UPDATE OR DELETE ON schutzbedarf
    FOR EACH ROW EXECUTE FUNCTION record_change();

-- Default privileges cover new tables; grant explicitly for clarity.
GRANT SELECT, INSERT, UPDATE, DELETE ON schutzbedarf TO grc_runtime;

-- +goose Down
DROP TABLE schutzbedarf;
