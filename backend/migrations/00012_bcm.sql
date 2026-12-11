-- +goose Up
-- Business Continuity Management nach BSI-Standard 200-4.

-- Business-Impact-Analyse je (zeitkritischem) Geschäftsprozess.
CREATE TABLE bia (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid        NOT NULL,
    -- Schadensmatrix: {kategorie: [Stufe 0..4 je Zeitfenster]}
    schaden        jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(schaden) = 'object' AND octet_length(schaden::text) <= 8192),
    mta_stunden    integer     CHECK (mta_stunden BETWEEN 1 AND 100000),  -- manual override
    rto_stunden    integer     CHECK (rto_stunden BETWEEN 0 AND 100000),
    rpo_stunden    integer     CHECK (rpo_stunden BETWEEN 0 AND 100000),
    notbetrieb     text        NOT NULL DEFAULT '' CHECK (char_length(notbetrieb) <= 4000),
    begruendung    text        NOT NULL DEFAULT '' CHECK (char_length(begruendung) <= 4000),
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, zielobjekt_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

-- Tatsächliche Wiederanlaufzeit (WAZ) und Datenstand je Ressource.
CREATE TABLE bcm_ressource (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid        NOT NULL,
    waz_stunden    integer     CHECK (waz_stunden BETWEEN 0 AND 100000),
    rpo_stunden    integer     CHECK (rpo_stunden BETWEEN 0 AND 100000),
    bemerkung      text        NOT NULL DEFAULT '' CHECK (char_length(bemerkung) <= 4000),
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, zielobjekt_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['bia', 'bcm_ressource'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE bcm_ressource;
DROP TABLE bia;
