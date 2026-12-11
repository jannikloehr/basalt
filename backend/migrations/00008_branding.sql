-- +goose Up
-- Corporate design per tenant for reports (logo, colors, footer, classification).
CREATE TABLE mandant_branding (
    tenant_id         text        PRIMARY KEY,
    id                uuid        NOT NULL DEFAULT gen_random_uuid(),
    organisation      text        NOT NULL DEFAULT '' CHECK (char_length(organisation) <= 200),
    primaerfarbe      text        NOT NULL DEFAULT '#3044AF' CHECK (primaerfarbe ~ '^#[0-9A-Fa-f]{6}$'),
    fusszeile         text        NOT NULL DEFAULT '' CHECK (char_length(fusszeile) <= 300),
    einstufung        text        NOT NULL DEFAULT 'Intern' CHECK (char_length(einstufung) <= 60),
    logo              bytea       CHECK (logo IS NULL OR octet_length(logo) <= 524288),
    logo_mime         text        CHECK (logo_mime IS NULL OR logo_mime IN ('image/png', 'image/jpeg')),
    version           integer     NOT NULL DEFAULT 1,
    created_by        text        NOT NULL,
    updated_at        timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE mandant_branding ENABLE ROW LEVEL SECURITY;
ALTER TABLE mandant_branding FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mandant_branding
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE TRIGGER mandant_branding_audit AFTER INSERT OR UPDATE OR DELETE ON mandant_branding
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON mandant_branding TO grc_runtime;

-- +goose Down
DROP TABLE mandant_branding;
