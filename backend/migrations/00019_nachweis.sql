-- +goose Up
-- Evidence (files) for the implementation of a requirement on a target
-- object or the Verbund as a whole. Metadata is audited; the content lives
-- in a separate table so that the audit trail does not carry file bodies.
CREATE TABLE nachweis (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid,                     -- NULL = Informationsverbund als Ganzes
    anforderung_id uuid        NOT NULL REFERENCES anforderung (id) ON DELETE CASCADE,
    dateiname      text        NOT NULL CHECK (char_length(dateiname) BETWEEN 1 AND 255),
    mime           text        NOT NULL,
    groesse        integer     NOT NULL CHECK (groesse > 0 AND groesse <= 10485760),
    sha256         text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    beschreibung   text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 2000),
    created_by     text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE,
    UNIQUE (id, tenant_id)
);
CREATE INDEX nachweis_umsetzung_idx ON nachweis (tenant_id, verbund_id, anforderung_id);

CREATE TABLE nachweis_datei (
    nachweis_id uuid  PRIMARY KEY,
    tenant_id   text  NOT NULL,
    inhalt      bytea NOT NULL,
    FOREIGN KEY (nachweis_id, tenant_id) REFERENCES nachweis (id, tenant_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['nachweis', 'nachweis_datei'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
    END LOOP;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER nachweis_audit AFTER INSERT OR UPDATE OR DELETE ON nachweis FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON nachweis TO grc_runtime;
GRANT SELECT, INSERT, DELETE ON nachweis_datei TO grc_runtime;

-- +goose Down
DROP TABLE nachweis_datei;
DROP TABLE nachweis;
