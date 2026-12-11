-- +goose Up
-- NIS2-Betroffenheit je Mandant (Organisation).
CREATE TABLE nis2_betroffenheit (
    tenant_id   text        PRIMARY KEY,
    id          uuid        NOT NULL DEFAULT gen_random_uuid(),
    angaben     jsonb       NOT NULL CHECK (jsonb_typeof(angaben) = 'object' AND octet_length(angaben::text) <= 4096),
    kategorie   text        NOT NULL CHECK (kategorie IN ('besonders_wichtig', 'wichtig', 'nicht_betroffen')),
    notiz       text        NOT NULL DEFAULT '' CHECK (char_length(notiz) <= 4000),
    version     integer     NOT NULL DEFAULT 1,
    created_by  text        NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE nis2_betroffenheit ENABLE ROW LEVEL SECURITY;
ALTER TABLE nis2_betroffenheit FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON nis2_betroffenheit
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE TRIGGER nis2_betroffenheit_audit AFTER INSERT OR UPDATE OR DELETE ON nis2_betroffenheit
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON nis2_betroffenheit TO grc_runtime;

-- +goose Down
DROP TABLE nis2_betroffenheit;
