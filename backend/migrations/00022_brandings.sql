-- +goose Up
-- Data changes below are recorded in the audit trail as the migration.
SELECT set_config('app.actor_sub', 'migration:00022', true), set_config('app.actor_name', 'Migration 00022', true);
-- Several report brandings per tenant (e.g. one per client), one of them
-- the default. A Verbund may choose its branding. The logo lives in its own
-- table so that the audit trail records only its checksum.
CREATE TABLE branding (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    standard      boolean     NOT NULL DEFAULT false,
    organisation  text        NOT NULL DEFAULT '' CHECK (char_length(organisation) <= 200),
    primaerfarbe  text        NOT NULL DEFAULT '#3044AF' CHECK (primaerfarbe ~ '^#[0-9A-Fa-f]{6}$'),
    fusszeile     text        NOT NULL DEFAULT '' CHECK (char_length(fusszeile) <= 300),
    einstufung    text        NOT NULL DEFAULT 'Intern' CHECK (char_length(einstufung) <= 60),
    logo_sha256   text        NOT NULL DEFAULT '' CHECK (logo_sha256 = '' OR logo_sha256 ~ '^[0-9a-f]{64}$'),
    version       integer     NOT NULL DEFAULT 1,
    created_by    text        NOT NULL,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name),
    UNIQUE (id, tenant_id)
);
CREATE UNIQUE INDEX branding_ein_standard ON branding (tenant_id) WHERE standard;

CREATE TABLE branding_logo (
    branding_id uuid  PRIMARY KEY,
    tenant_id   text  NOT NULL,
    logo        bytea NOT NULL CHECK (octet_length(logo) <= 524288),
    logo_mime   text  NOT NULL CHECK (logo_mime IN ('image/png', 'image/jpeg')),
    FOREIGN KEY (branding_id, tenant_id) REFERENCES branding (id, tenant_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['branding', 'branding_logo'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER branding_audit AFTER INSERT OR UPDATE OR DELETE ON branding FOR EACH ROW EXECUTE FUNCTION record_change();

-- The existing tenant branding becomes the default branding. The schema
-- owner is subject to FORCE ROW LEVEL SECURITY, so the old table is opened
-- for reading and the rows are copied tenant by tenant (the audit trail
-- records each copy under that tenant).
ALTER TABLE mandant_branding NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT DISTINCT tenant_id FROM mandant_branding LOOP
        PERFORM set_config('app.tenant_id', t, true);
        INSERT INTO branding (id, tenant_id, name, standard, organisation, primaerfarbe, fusszeile, einstufung, logo_sha256, version, created_by, updated_at)
        SELECT id, tenant_id, 'Standard', true, organisation, primaerfarbe, fusszeile, einstufung,
               CASE WHEN logo IS NULL THEN '' ELSE encode(sha256(logo), 'hex') END, version, created_by, updated_at
        FROM mandant_branding WHERE tenant_id = t;
        INSERT INTO branding_logo (branding_id, tenant_id, logo, logo_mime)
        SELECT id, tenant_id, logo, logo_mime FROM mandant_branding
        WHERE tenant_id = t AND logo IS NOT NULL AND logo_mime IS NOT NULL;
        IF NOT EXISTS (SELECT 1 FROM branding WHERE tenant_id = t) THEN
            RAISE EXCEPTION 'branding migration lost the branding of a tenant';
        END IF;
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd
DROP TABLE mandant_branding;

ALTER TABLE informationsverbund ADD COLUMN branding_id uuid REFERENCES branding (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE informationsverbund DROP COLUMN branding_id;
CREATE TABLE mandant_branding (
    tenant_id text PRIMARY KEY, id uuid NOT NULL DEFAULT gen_random_uuid(),
    organisation text NOT NULL DEFAULT '', primaerfarbe text NOT NULL DEFAULT '#3044AF', fusszeile text NOT NULL DEFAULT '',
    einstufung text NOT NULL DEFAULT 'Intern', logo bytea, logo_mime text, version integer NOT NULL DEFAULT 1,
    created_by text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now()
);
DROP TABLE branding_logo;
DROP TABLE branding;
