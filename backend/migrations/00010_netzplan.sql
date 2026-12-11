-- +goose Up
-- Saved layout of the network plan per Verbund (positions of networks and
-- systems); the content itself comes from the Strukturanalyse.
CREATE TABLE netzplan_layout (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   text        NOT NULL,
    verbund_id  uuid        NOT NULL,
    positionen  jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(positionen) = 'object' AND octet_length(positionen::text) <= 1048576),
    version     integer     NOT NULL DEFAULT 1,
    created_by  text        NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, verbund_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);
ALTER TABLE netzplan_layout ENABLE ROW LEVEL SECURITY;
ALTER TABLE netzplan_layout FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON netzplan_layout
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE TRIGGER netzplan_layout_audit AFTER INSERT OR UPDATE OR DELETE ON netzplan_layout
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON netzplan_layout TO grc_runtime;

-- +goose Down
DROP TABLE netzplan_layout;
