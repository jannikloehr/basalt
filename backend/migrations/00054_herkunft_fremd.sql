-- +goose Up
-- Template from another tenant: which one and its version are details of
-- the other client. verbund_herkunft is in the change log (visible to ISB,
-- administration and auditors of this tenant); these details move to a
-- table without audit trigger, read only for template updates.
CREATE TABLE verbund_herkunft_fremd (
    tenant_id         text        NOT NULL,
    verbund_id        uuid        NOT NULL,
    quelle_mandant    text        NOT NULL CHECK (char_length(quelle_mandant) BETWEEN 1 AND 100),
    quelle_verbund_id uuid        NOT NULL,
    profil_version    text        NOT NULL DEFAULT '' CHECK (char_length(profil_version) <= 60),
    PRIMARY KEY (tenant_id, verbund_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);
ALTER TABLE verbund_herkunft_fremd ENABLE ROW LEVEL SECURITY;
ALTER TABLE verbund_herkunft_fremd FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON verbund_herkunft_fremd
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
CREATE POLICY verbund_lesen ON verbund_herkunft_fremd AS RESTRICTIVE FOR SELECT
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i));
CREATE POLICY verbund_einfuegen ON verbund_herkunft_fremd AS RESTRICTIVE FOR INSERT
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
CREATE POLICY verbund_aendern ON verbund_herkunft_fremd AS RESTRICTIVE FOR UPDATE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)))
    WITH CHECK (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
CREATE POLICY verbund_loeschen ON verbund_herkunft_fremd AS RESTRICTIVE FOR DELETE
    USING (verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)));
GRANT SELECT, INSERT, UPDATE, DELETE ON verbund_herkunft_fremd TO grc_runtime;

INSERT INTO verbund_herkunft_fremd (tenant_id, verbund_id, quelle_mandant, quelle_verbund_id, profil_version)
SELECT tenant_id, verbund_id, quelle_mandant, quelle_verbund_id, profil_version FROM verbund_herkunft
WHERE art = 'anderer_mandant' AND quelle_mandant IS NOT NULL AND quelle_verbund_id IS NOT NULL;
UPDATE verbund_herkunft SET quelle_verbund_id = NULL, profil_version = '' WHERE art = 'anderer_mandant';
ALTER TABLE verbund_herkunft DROP COLUMN quelle_mandant;

-- +goose Down
ALTER TABLE verbund_herkunft ADD COLUMN quelle_mandant text CHECK (char_length(quelle_mandant) <= 100);
UPDATE verbund_herkunft h SET quelle_mandant = f.quelle_mandant, quelle_verbund_id = f.quelle_verbund_id, profil_version = f.profil_version
FROM verbund_herkunft_fremd f WHERE f.tenant_id = h.tenant_id AND f.verbund_id = h.verbund_id;
DROP TABLE verbund_herkunft_fremd;
