-- +goose Up
-- Vorlagen: a Verbund marked as template (e.g. transferred from an
-- IT-Grundschutz-Profil), with where it comes from. Shown first under
-- "Aus Vorlage".
CREATE TABLE verbund_vorlage (
    tenant_id   text        NOT NULL,
    verbund_id  uuid        NOT NULL,
    titel       text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    herausgeber text        NOT NULL DEFAULT '' CHECK (char_length(herausgeber) <= 200),
    profil_version text     NOT NULL DEFAULT '' CHECK (char_length(profil_version) <= 60),
    quelle      text        NOT NULL DEFAULT '' CHECK (char_length(quelle) <= 500),
    hinweis     text        NOT NULL DEFAULT '' CHECK (char_length(hinweis) <= 2000),
    id          uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    created_by  text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, verbund_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);

-- (No column "version": record_change reads it as row version.)

-- Herkunft: the template a Verbund was built from (BSI 200-2: an adapted
-- profile has to name its basis). Kept as text: the template may be in
-- another tenant or shipped with Basalt.
CREATE TABLE verbund_herkunft (
    tenant_id   text        NOT NULL,
    verbund_id  uuid        NOT NULL,
    art         text        NOT NULL CHECK (art IN ('mitgeliefert', 'mandant', 'anderer_mandant')),
    titel       text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    herausgeber text        NOT NULL DEFAULT '' CHECK (char_length(herausgeber) <= 200),
    profil_version text     NOT NULL DEFAULT '' CHECK (char_length(profil_version) <= 60),
    quelle      text        NOT NULL DEFAULT '' CHECK (char_length(quelle) <= 500),
    id          uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    created_by  text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, verbund_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['verbund_vorlage', 'verbund_herkunft'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('CREATE POLICY verbund_lesen ON %I AS RESTRICTIVE FOR SELECT USING (verbund_sichtbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_einfuegen ON %I AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_schreibbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_aendern ON %I AS RESTRICTIVE FOR UPDATE USING (verbund_schreibbar(verbund_id)) WITH CHECK (verbund_schreibbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_loeschen ON %I AS RESTRICTIVE FOR DELETE USING (verbund_schreibbar(verbund_id))', t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE verbund_herkunft;
DROP TABLE verbund_vorlage;
