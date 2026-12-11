-- +goose Up
-- Reifegradbewertung (TISAX/VDA ISA, Reifegrad 0–5) je Informationsverbund und Kontrolle.
CREATE TABLE tisax_bewertung (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    anforderung_id uuid        NOT NULL REFERENCES anforderung (id) ON DELETE CASCADE,
    reifegrad      smallint    CHECK (reifegrad BETWEEN 0 AND 5),
    bemerkung      text        NOT NULL DEFAULT '' CHECK (char_length(bemerkung) <= 4000),
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, verbund_id, anforderung_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT
);
ALTER TABLE tisax_bewertung ENABLE ROW LEVEL SECURITY;
ALTER TABLE tisax_bewertung FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tisax_bewertung
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE TRIGGER tisax_bewertung_audit AFTER INSERT OR UPDATE OR DELETE ON tisax_bewertung
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON tisax_bewertung TO grc_runtime;

-- +goose Down
DROP TABLE tisax_bewertung;
