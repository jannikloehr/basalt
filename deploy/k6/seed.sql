-- Load test data (k6, .github/workflows/last.yml): deployment model
-- Eigenbetrieb with tenant "last" and API tokens (role Bearbeiten), so k6
-- needs no identity provider. Run as superuser on an empty, migrated
-- database. Never on a real instance: the tokens are public.
--
-- One token per virtual user: Grisma limits each token to 300 requests
-- per minute.
\set ON_ERROR_STOP on
SELECT set_config('app.actor_sub', 'k6', false), set_config('app.tenant_id', 'last', false);

INSERT INTO mandant (id, name, angelegt_von) VALUES ('last', 'Lasttest', 'k6');
INSERT INTO instanz (betriebsmodus, organisation, mandant_id, eingerichtet_von)
VALUES ('eigenbetrieb', 'Lasttest', 'last', 'k6');

-- Token i: "bas_k6" + i padded to 41 digits (47 characters like real ones).
WITH t AS (
    INSERT INTO api_token (tenant_id, name, anzeige, rolle, gueltig_bis, created_by, created_by_name)
    SELECT 'last', 'k6 ' || i, 'bas_k6', 'editor', now() + interval '1 day', 'k6', 'k6'
    FROM generate_series(1, :tokens) i
    RETURNING id, name
)
INSERT INTO api_token_pruefsumme (token_id, tenant_id, token_sha256)
SELECT id, 'last', sha256(convert_to('bas_k6' || lpad(substr(name, 4), 41, '0'), 'UTF8'))
FROM t;
