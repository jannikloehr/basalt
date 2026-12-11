-- +goose Up
-- Access per information domain (Verbund). A restricted Verbund is visible
-- only to the people listed for it (read or edit) and to roles that see all
-- Verbünde of the tenant (ISB, administration, auditors: app.verbund_alle).
-- Enforced by RESTRICTIVE row level security policies, i.e. in addition to
-- the tenant isolation, for every table that belongs to a Verbund.
ALTER TABLE informationsverbund ADD COLUMN zugriff_beschraenkt boolean NOT NULL DEFAULT false;

CREATE TABLE verbund_berechtigung (
    tenant_id  text        NOT NULL,
    verbund_id uuid        NOT NULL,
    username   text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 200),
    zugriff    text        NOT NULL CHECK (zugriff IN ('lesen', 'bearbeiten')),
    id         uuid        NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    created_by text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    version    integer     NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, verbund_id, username),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);
ALTER TABLE verbund_berechtigung ENABLE ROW LEVEL SECURITY;
ALTER TABLE verbund_berechtigung FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON verbund_berechtigung
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT, INSERT, UPDATE, DELETE ON verbund_berechtigung TO grc_runtime;
-- No visibility policy here: the policies of informationsverbund read this
-- table (a policy on it that reads informationsverbund would recurse). The
-- API reads entries only for Verbünde the caller can see.
CREATE TRIGGER verbund_berechtigung_audit AFTER INSERT OR UPDATE OR DELETE ON verbund_berechtigung
    FOR EACH ROW EXECUTE FUNCTION record_change();

-- +goose StatementBegin
CREATE FUNCTION verbund_alle() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('app.verbund_alle', true), '') = 'on'
$$;

-- Access of the current person to a Verbund row (no lookup of the row itself).
CREATE FUNCTION verbund_zugriff(v uuid, beschraenkt boolean, schreiben boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR NOT beschraenkt OR EXISTS (
        SELECT 1 FROM verbund_berechtigung b
        WHERE b.verbund_id = v AND b.username = coalesce(current_setting('app.username', true), '')
          AND (NOT schreiben OR b.zugriff = 'bearbeiten'))
$$;

-- Child rows: visible / writable when their Verbund is (the lookup applies
-- the policies of informationsverbund).
CREATE FUNCTION verbund_sichtbar(v uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR EXISTS (SELECT 1 FROM informationsverbund i WHERE i.id = v)
$$;
CREATE FUNCTION verbund_schreibbar(v uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT verbund_alle() OR EXISTS (
        SELECT 1 FROM informationsverbund i WHERE i.id = v AND verbund_zugriff(i.id, i.zugriff_beschraenkt, true))
$$;
-- +goose StatementEnd

CREATE POLICY verbund_lesen ON informationsverbund AS RESTRICTIVE FOR SELECT
    USING (verbund_zugriff(id, zugriff_beschraenkt, false));
CREATE POLICY verbund_aendern ON informationsverbund AS RESTRICTIVE FOR UPDATE
    USING (verbund_zugriff(id, zugriff_beschraenkt, true));
CREATE POLICY verbund_loeschen ON informationsverbund AS RESTRICTIVE FOR DELETE
    USING (verbund_zugriff(id, zugriff_beschraenkt, true));

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['audit_pruefpunkt', 'audit_vorhaben', 'bcm_ressource', 'beziehung', 'bia', 'kommentar',
        'modellierung_ausnahme', 'nachweis', 'netzplan_layout', 'risiko', 'risiko_objekt', 'schutzbedarf', 'soa_eintrag',
        'tisax_bewertung', 'umsetzung', 'verbund_katalog', 'zielobjekt'] LOOP
        EXECUTE format('CREATE POLICY verbund_lesen ON %I AS RESTRICTIVE FOR SELECT USING (verbund_sichtbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_einfuegen ON %I AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_schreibbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_aendern ON %I AS RESTRICTIVE FOR UPDATE USING (verbund_schreibbar(verbund_id)) WITH CHECK (verbund_schreibbar(verbund_id))', t);
        EXECUTE format('CREATE POLICY verbund_loeschen ON %I AS RESTRICTIVE FOR DELETE USING (verbund_schreibbar(verbund_id))', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
-- File contents follow their evidence record.
CREATE POLICY verbund_lesen ON nachweis_datei AS RESTRICTIVE FOR SELECT
    USING (EXISTS (SELECT 1 FROM nachweis n WHERE n.id = nachweis_id));

-- +goose Down
DROP POLICY verbund_lesen ON nachweis_datei;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['audit_pruefpunkt', 'audit_vorhaben', 'bcm_ressource', 'beziehung', 'bia', 'kommentar',
        'modellierung_ausnahme', 'nachweis', 'netzplan_layout', 'risiko', 'risiko_objekt', 'schutzbedarf', 'soa_eintrag',
        'tisax_bewertung', 'umsetzung', 'verbund_katalog', 'zielobjekt'] LOOP
        EXECUTE format('DROP POLICY verbund_lesen ON %I', t);
        EXECUTE format('DROP POLICY verbund_einfuegen ON %I', t);
        EXECUTE format('DROP POLICY verbund_aendern ON %I', t);
        EXECUTE format('DROP POLICY verbund_loeschen ON %I', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
DROP POLICY verbund_lesen ON informationsverbund;
DROP POLICY verbund_aendern ON informationsverbund;
DROP POLICY verbund_loeschen ON informationsverbund;
DROP TABLE verbund_berechtigung;
DROP FUNCTION verbund_schreibbar(uuid);
DROP FUNCTION verbund_sichtbar(uuid);
DROP FUNCTION verbund_zugriff(uuid, boolean, boolean);
DROP FUNCTION verbund_alle();
ALTER TABLE informationsverbund DROP COLUMN zugriff_beschraenkt;
