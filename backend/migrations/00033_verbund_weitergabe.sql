-- +goose Up
-- Weitergaben: a Verbund left the tenant's control as a copy (template for
-- another Verbund, possibly in another tenant) or as an export file. The
-- record stays in the owning tenant – also after the Verbund is deleted –
-- and is part of the hash-chained change log. Append-only.
CREATE TABLE verbund_weitergabe (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    verbund_id    uuid        NOT NULL,             -- no FK: the record outlives the Verbund
    verbund_name  text        NOT NULL CHECK (char_length(verbund_name) BETWEEN 1 AND 200),
    art           text        NOT NULL CHECK (art IN ('vorlage', 'export')),
    -- vorlage: copy into another tenant (true) or within the tenant (false);
    -- the target tenant is not named here (it is another client), only in
    -- the operator's security log.
    anderer_mandant boolean   NOT NULL DEFAULT false,
    -- export: basalt, oscal-ssp, oscal-poam; vorlage: struktur,
    -- +schutzbedarf, +details
    umfang        text        NOT NULL DEFAULT '' CHECK (char_length(umfang) <= 100),
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verbund_weitergabe_verbund_idx ON verbund_weitergabe (tenant_id, verbund_id, created_at DESC);

ALTER TABLE verbund_weitergabe ENABLE ROW LEVEL SECURITY;
ALTER TABLE verbund_weitergabe FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON verbund_weitergabe
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
-- Whoever may read a Verbund may export it, so reading is enough to record it.
CREATE POLICY verbund_einfuegen ON verbund_weitergabe AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_sichtbar(verbund_id));
CREATE TRIGGER verbund_weitergabe_audit AFTER INSERT OR UPDATE OR DELETE ON verbund_weitergabe
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT ON verbund_weitergabe TO grc_runtime;

-- +goose Down
DROP TABLE verbund_weitergabe;
