-- +goose Up
-- Groups of people per tenant and access per Verbund for groups, both with
-- a scope of frameworks (Regelwerke). A group is maintained in the app or
-- follows a group of the identity provider (idp_gruppe, e.g. an AD group
-- synchronised by Keycloak): its members are then refreshed at sign-in.
--
-- Regelwerke of an access entry: empty = everything in the Verbund;
-- otherwise only the listed frameworks (catalogues of that type, module
-- pages, reports). Several entries of one person add up.
CREATE TABLE gruppe (
    tenant_id    text        NOT NULL,
    id           uuid        NOT NULL DEFAULT gen_random_uuid(),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    beschreibung text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 1000),
    idp_gruppe   text        NOT NULL DEFAULT '' CHECK (char_length(idp_gruppe) <= 300),
    created_by   text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    version      integer     NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, id),
    UNIQUE (id),
    UNIQUE (tenant_id, name)
);
CREATE UNIQUE INDEX gruppe_idp_uq ON gruppe (tenant_id, idp_gruppe) WHERE idp_gruppe <> '';

CREATE TABLE gruppe_mitglied (
    tenant_id  text        NOT NULL,
    gruppe_id  uuid        NOT NULL,
    username   text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 200),
    quelle     text        NOT NULL DEFAULT 'manuell' CHECK (quelle IN ('manuell', 'idp')),
    id         uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    created_by text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    version    integer     NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, gruppe_id, username),
    FOREIGN KEY (tenant_id, gruppe_id) REFERENCES gruppe (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX gruppe_mitglied_user_idx ON gruppe_mitglied (tenant_id, username);

CREATE TABLE verbund_gruppe_berechtigung (
    tenant_id  text        NOT NULL,
    verbund_id uuid        NOT NULL,
    gruppe_id  uuid        NOT NULL,
    zugriff    text        NOT NULL CHECK (zugriff IN ('lesen', 'bearbeiten')),
    regelwerke text[]      NOT NULL DEFAULT '{}',
    id         uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    created_by text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    version    integer     NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, verbund_id, gruppe_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, gruppe_id) REFERENCES gruppe (tenant_id, id) ON DELETE CASCADE,
    CHECK (regelwerke <@ ARRAY['grundschutz', 'iso27001', 'tisax', 'nis2', 'dora', 'bcm', 'sonstige'])
);

ALTER TABLE verbund_berechtigung ADD COLUMN regelwerke text[] NOT NULL DEFAULT '{}'
    CHECK (regelwerke <@ ARRAY['grundschutz', 'iso27001', 'tisax', 'nis2', 'dora', 'bcm', 'sonstige']);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['gruppe', 'gruppe_mitglied', 'verbund_gruppe_berechtigung'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Access entries of the current person: direct and through groups.
CREATE FUNCTION meine_verbund_rechte() RETURNS TABLE (verbund_id uuid, zugriff text, regelwerke text[])
LANGUAGE sql STABLE AS $$
    SELECT b.verbund_id, b.zugriff, b.regelwerke FROM verbund_berechtigung b
    WHERE b.username = coalesce(current_setting('app.username', true), '')
    UNION ALL
    SELECT g.verbund_id, g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
    JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
    WHERE m.username = coalesce(current_setting('app.username', true), '')
$$;

CREATE OR REPLACE FUNCTION verbund_zugriff(v uuid, beschraenkt boolean, schreiben boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR NOT beschraenkt OR EXISTS (
        SELECT 1 FROM meine_verbund_rechte() r
        WHERE r.verbund_id = v AND (NOT schreiben OR r.zugriff = 'bearbeiten'))
$$;

-- Access to one framework of a Verbund (module tables: SoA, TISAX, BCM).
CREATE FUNCTION verbund_regelwerk(v uuid, rw text, schreiben boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR EXISTS (
        SELECT 1 FROM informationsverbund i WHERE i.id = v AND (NOT i.zugriff_beschraenkt OR EXISTS (
            SELECT 1 FROM meine_verbund_rechte() r
            WHERE r.verbund_id = v AND (NOT schreiben OR r.zugriff = 'bearbeiten')
              AND (r.regelwerke = '{}' OR rw = ANY (r.regelwerke)))))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE t text; rw text;
BEGIN
    FOR t, rw IN VALUES ('soa_eintrag', 'iso27001'), ('tisax_bewertung', 'tisax'), ('bia', 'bcm'), ('bcm_ressource', 'bcm') LOOP
        EXECUTE format('CREATE POLICY regelwerk_lesen ON %I AS RESTRICTIVE FOR SELECT USING (verbund_regelwerk(verbund_id, %L, false))', t, rw);
        EXECUTE format('CREATE POLICY regelwerk_einfuegen ON %I AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_regelwerk(verbund_id, %L, true))', t, rw);
        EXECUTE format('CREATE POLICY regelwerk_aendern ON %I AS RESTRICTIVE FOR UPDATE USING (verbund_regelwerk(verbund_id, %L, true)) WITH CHECK (verbund_regelwerk(verbund_id, %L, true))', t, rw, rw);
        EXECUTE format('CREATE POLICY regelwerk_loeschen ON %I AS RESTRICTIVE FOR DELETE USING (verbund_regelwerk(verbund_id, %L, true))', t, rw);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['soa_eintrag', 'tisax_bewertung', 'bia', 'bcm_ressource'] LOOP
        EXECUTE format('DROP POLICY regelwerk_lesen ON %I', t);
        EXECUTE format('DROP POLICY regelwerk_einfuegen ON %I', t);
        EXECUTE format('DROP POLICY regelwerk_aendern ON %I', t);
        EXECUTE format('DROP POLICY regelwerk_loeschen ON %I', t);
    END LOOP;
END
$$;
CREATE OR REPLACE FUNCTION verbund_zugriff(v uuid, beschraenkt boolean, schreiben boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR NOT beschraenkt OR EXISTS (
        SELECT 1 FROM verbund_berechtigung b
        WHERE b.verbund_id = v AND b.username = coalesce(current_setting('app.username', true), '')
          AND (NOT schreiben OR b.zugriff = 'bearbeiten'))
$$;
-- +goose StatementEnd
DROP FUNCTION verbund_regelwerk(uuid, text, boolean);
DROP FUNCTION meine_verbund_rechte();
ALTER TABLE verbund_berechtigung DROP COLUMN regelwerke;
DROP TABLE verbund_gruppe_berechtigung;
DROP TABLE gruppe_mitglied;
DROP TABLE gruppe;
