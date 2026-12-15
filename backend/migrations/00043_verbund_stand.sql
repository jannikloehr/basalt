-- +goose Up
-- Stände (snapshots) of an Informationsverbund, e.g. "Stand
-- Zertifizierungsaudit 2027": the complete Basalt archive at that moment
-- (without evidence contents) plus key figures for trends. Immutable: the
-- runtime role may only read and add; a Stand goes with its Verbund.
-- Metadata is audited (hash-chained change log, including the SHA-256 of
-- the content); the content lives in its own table so that the change log
-- does not carry it.
CREATE TABLE verbund_stand (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       text        NOT NULL,
    verbund_id      uuid        NOT NULL,
    titel           text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    anlass          text        NOT NULL DEFAULT '' CHECK (char_length(anlass) <= 2000),
    audit_id        uuid,                    -- optional: the audit this Stand documents
    format_version  integer     NOT NULL,
    inhalt_sha256   text        NOT NULL CHECK (inhalt_sha256 ~ '^[0-9a-f]{64}$'),
    inhalt_groesse  integer     NOT NULL CHECK (inhalt_groesse > 0),
    -- Position of the tenant's audit chain when the Stand was taken.
    kette_letzte_id bigint,
    kette_hash      text        CHECK (kette_hash ~ '^[0-9a-f]{64}$'),
    kennzahlen      jsonb       NOT NULL,
    erstellt_von    text        NOT NULL,
    erstellt_am     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE,
    UNIQUE (id, tenant_id)
);
CREATE INDEX verbund_stand_verbund_idx ON verbund_stand (tenant_id, verbund_id, erstellt_am DESC);

CREATE TABLE verbund_stand_inhalt (
    stand_id  uuid  PRIMARY KEY,
    tenant_id text  NOT NULL,
    archiv    bytea NOT NULL,                -- gzip-compressed Basalt archive (JSON)
    FOREIGN KEY (stand_id, tenant_id) REFERENCES verbund_stand (id, tenant_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['verbund_stand', 'verbund_stand_inhalt'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        -- Default privileges (00004) grant everything: take UPDATE/DELETE back.
        EXECUTE format('REVOKE ALL ON %I FROM grc_runtime', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
-- Access per Verbund (00028): restricted Verbünde keep their Stände.
CREATE POLICY verbund_lesen ON verbund_stand AS RESTRICTIVE FOR SELECT USING (verbund_sichtbar(verbund_id));
CREATE POLICY verbund_einfuegen ON verbund_stand AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_schreibbar(verbund_id));
CREATE POLICY verbund_lesen ON verbund_stand_inhalt AS RESTRICTIVE FOR SELECT
    USING (EXISTS (SELECT 1 FROM verbund_stand s WHERE s.id = stand_id));
CREATE POLICY verbund_einfuegen ON verbund_stand_inhalt AS RESTRICTIVE FOR INSERT
    WITH CHECK (EXISTS (SELECT 1 FROM verbund_stand s WHERE s.id = stand_id));
CREATE TRIGGER verbund_stand_audit AFTER INSERT OR UPDATE OR DELETE ON verbund_stand FOR EACH ROW EXECUTE FUNCTION record_change();

-- +goose Down
DROP TABLE verbund_stand_inhalt;
DROP TABLE verbund_stand;
