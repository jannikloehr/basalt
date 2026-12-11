-- +goose Up
-- Erklärung zur Anwendbarkeit (ISO/IEC 27001, Anhang A) je Informationsverbund.
CREATE TABLE soa_eintrag (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    text        NOT NULL,
    verbund_id   uuid        NOT NULL,
    control      text        NOT NULL CHECK (control ~ '^[5-8]\.[0-9]{1,2}$'),
    anwendbar    boolean     NOT NULL DEFAULT true,
    gruende      text[]      NOT NULL DEFAULT '{}'
                 CHECK (gruende <@ ARRAY['gesetzlich', 'vertraglich', 'risiko', 'geschaeft', 'best-practice']::text[]),
    begruendung  text        NOT NULL DEFAULT '' CHECK (char_length(begruendung) <= 4000),
    status       text        CHECK (status IN ('umgesetzt', 'teilweise', 'geplant', 'nicht_umgesetzt')),
    bemerkung    text        NOT NULL DEFAULT '' CHECK (char_length(bemerkung) <= 4000),
    version      integer     NOT NULL DEFAULT 1,
    created_by   text        NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, verbund_id, control),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    -- Excluding a control must be justified (ISO/IEC 27001, 6.1.3 d).
    CHECK (anwendbar OR char_length(begruendung) > 0)
);
ALTER TABLE soa_eintrag ENABLE ROW LEVEL SECURITY;
ALTER TABLE soa_eintrag FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON soa_eintrag
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE TRIGGER soa_eintrag_audit AFTER INSERT OR UPDATE OR DELETE ON soa_eintrag
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON soa_eintrag TO grc_runtime;

-- +goose Down
DROP TABLE soa_eintrag;
