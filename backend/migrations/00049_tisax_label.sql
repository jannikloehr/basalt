-- +goose Up
-- TISAX label of a Verbund (one assessment scope): assessment level,
-- assessment objectives, date of the assessment and validity of the label
-- (three years). Basalt reminds of the expiry, so the re-assessment is
-- planned in time.
CREATE TABLE tisax_label (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       text        NOT NULL,
    verbund_id      uuid        NOT NULL,
    scope_id        text        NOT NULL DEFAULT '' CHECK (char_length(scope_id) <= 50),
    assessment_level text       NOT NULL CHECK (assessment_level IN ('AL2', 'AL3')),
    ziele           text[]      NOT NULL DEFAULT '{}'
                    CHECK (ziele <@ ARRAY['info_hoch', 'info_sehr_hoch', 'verfuegbarkeit_hoch', 'verfuegbarkeit_sehr_hoch',
                                          'prototyp_bauteile', 'prototyp_fahrzeuge', 'prototyp_erprobung', 'prototyp_veranstaltungen',
                                          'datenschutz', 'datenschutz_besondere']::text[]),
    assessment_am   date,
    gueltig_bis     date,
    bemerkung       text        NOT NULL DEFAULT '' CHECK (char_length(bemerkung) <= 4000),
    version         integer     NOT NULL DEFAULT 1,
    created_by      text        NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, verbund_id),
    CHECK (gueltig_bis IS NULL OR assessment_am IS NULL OR gueltig_bis > assessment_am),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT
);
ALTER TABLE tisax_label ENABLE ROW LEVEL SECURITY;
ALTER TABLE tisax_label FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tisax_label
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
-- Verbund access and Regelwerk scope, written into the policy (00048).
CREATE POLICY verbund_lesen ON tisax_label AS RESTRICTIVE FOR SELECT
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i));
CREATE POLICY verbund_einfuegen ON tisax_label AS RESTRICTIVE FOR INSERT
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
CREATE POLICY verbund_aendern ON tisax_label AS RESTRICTIVE FOR UPDATE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)))
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
CREATE POLICY verbund_loeschen ON tisax_label AS RESTRICTIVE FOR DELETE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
CREATE POLICY regelwerk_lesen ON tisax_label AS RESTRICTIVE FOR SELECT
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (
        SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (r.regelwerke = '{}' OR 'tisax' = ANY (r.regelwerke)))));
CREATE POLICY regelwerk_einfuegen ON tisax_label AS RESTRICTIVE FOR INSERT
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (
        SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (NOT true OR r.zugriff = 'bearbeiten') AND (r.regelwerke = '{}' OR 'tisax' = ANY (r.regelwerke)))));
CREATE POLICY regelwerk_aendern ON tisax_label AS RESTRICTIVE FOR UPDATE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (
        SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (NOT true OR r.zugriff = 'bearbeiten') AND (r.regelwerke = '{}' OR 'tisax' = ANY (r.regelwerke)))))
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (
        SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (NOT true OR r.zugriff = 'bearbeiten') AND (r.regelwerke = '{}' OR 'tisax' = ANY (r.regelwerke)))));
CREATE POLICY regelwerk_loeschen ON tisax_label AS RESTRICTIVE FOR DELETE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (
        SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (NOT true OR r.zugriff = 'bearbeiten') AND (r.regelwerke = '{}' OR 'tisax' = ANY (r.regelwerke)))));
CREATE TRIGGER tisax_label_audit AFTER INSERT OR UPDATE OR DELETE ON tisax_label
    FOR EACH ROW EXECUTE FUNCTION record_change();
REVOKE ALL ON tisax_label FROM grc_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON tisax_label TO grc_runtime;

-- +goose Down
DROP TABLE tisax_label;
