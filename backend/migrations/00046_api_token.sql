-- +goose Up
-- API tokens for integrations (CMDB, ticket system, SIEM, scripts): a
-- secret bound to one tenant and one role (reader or editor). Only the
-- SHA-256 of the token is stored, in its own table outside the change log.
-- Tokens expire (at most one year) and are revoked, never deleted, so the
-- change log can always name them.
--
-- Requests with a token arrive without a tenant, so the token is resolved
-- by a SECURITY DEFINER function first (like kalender_abo).
CREATE TABLE api_token (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         text        NOT NULL,
    name              text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    -- anzeige: the first characters of the token, to recognise it.
    anzeige           text        NOT NULL CHECK (char_length(anzeige) <= 20),
    rolle             text        NOT NULL CHECK (rolle IN ('reader', 'editor')),
    gueltig_bis       timestamptz NOT NULL,
    created_by        text        NOT NULL,
    created_by_name   text        NOT NULL DEFAULT '',
    created_at        timestamptz NOT NULL DEFAULT now(),
    widerrufen_am     timestamptz,
    widerrufen_von    text        NOT NULL DEFAULT '',
    zuletzt           timestamptz,
    version           integer     NOT NULL DEFAULT 1,
    CHECK (gueltig_bis <= created_at + interval '366 days'),
    CHECK ((widerrufen_am IS NULL) = (widerrufen_von = '')),
    UNIQUE (id, tenant_id)
);
CREATE INDEX api_token_tenant_idx ON api_token (tenant_id, created_at DESC);

CREATE TABLE api_token_pruefsumme (
    token_id     uuid  PRIMARY KEY,
    tenant_id    text  NOT NULL,
    token_sha256 bytea NOT NULL UNIQUE CHECK (length(token_sha256) = 32),
    FOREIGN KEY (token_id, tenant_id) REFERENCES api_token (id, tenant_id) ON DELETE CASCADE
);

-- RLS without FORCE: the runtime role is bound to its tenant, the owner
-- (and with it the resolving function) is not.
ALTER TABLE api_token ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_token
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE api_token_pruefsumme ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_token_pruefsumme
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
-- Creating and revoking go into the change log; the last use does not.
CREATE TRIGGER api_token_audit AFTER INSERT OR UPDATE OF name, rolle, gueltig_bis, widerrufen_am OR DELETE ON api_token
    FOR EACH ROW EXECUTE FUNCTION record_change();
-- Default privileges (00004) grant everything. The runtime role inserts
-- only the columns it decides (created_at, zuletzt and the revocation come
-- from the database, so the one-year limit holds) and may only revoke.
REVOKE ALL ON api_token, api_token_pruefsumme FROM grc_runtime;
GRANT SELECT ON api_token TO grc_runtime;
GRANT INSERT (tenant_id, name, anzeige, rolle, gueltig_bis, created_by, created_by_name) ON api_token TO grc_runtime;
GRANT UPDATE (widerrufen_am, widerrufen_von, version) ON api_token TO grc_runtime;
GRANT INSERT ON api_token_pruefsumme TO grc_runtime;

-- A revocation is final; it cannot be taken back.
-- +goose StatementBegin
CREATE FUNCTION api_token_widerruf_endgueltig() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.widerrufen_am IS NOT NULL THEN
        RAISE EXCEPTION 'api_token: revoked tokens cannot be changed' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER api_token_widerruf BEFORE UPDATE OF widerrufen_am, widerrufen_von ON api_token
    FOR EACH ROW EXECUTE FUNCTION api_token_widerruf_endgueltig();

-- pg_temp last and tables qualified: a temporary table of the caller
-- cannot stand in for api_token.
-- +goose StatementBegin
CREATE FUNCTION api_token_aufloesen(h bytea)
RETURNS TABLE (id uuid, tenant_id text, name text, rolle text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
    WITH t AS (
        SELECT a.id, a.tenant_id, a.name, a.rolle, a.zuletzt
        FROM public.api_token_pruefsumme p JOIN public.api_token a ON a.id = p.token_id AND a.tenant_id = p.tenant_id
        WHERE p.token_sha256 = h AND a.widerrufen_am IS NULL AND a.gueltig_bis > now()
    ), genutzt AS (
        -- at most once a minute, so busy integrations do not write per request
        UPDATE public.api_token a SET zuletzt = now() FROM t
        WHERE a.id = t.id AND (t.zuletzt IS NULL OR t.zuletzt < now() - interval '1 minute')
    )
    SELECT t.id, t.tenant_id, t.name, t.rolle FROM t;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION api_token_aufloesen(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION api_token_aufloesen(bytea) TO grc_runtime;

-- Integrations are named "#…" (API tokens, webhook delivery); the
-- identity provider's names never start with "#" (rejected at sign-in).
-- Access lists and group memberships are for people only.
ALTER TABLE verbund_berechtigung ADD CONSTRAINT verbund_berechtigung_person CHECK (username NOT LIKE '#%');
ALTER TABLE gruppe_mitglied ADD CONSTRAINT gruppe_mitglied_person CHECK (username NOT LIKE '#%');

-- The same protection for the calendar resolver (00040).
ALTER FUNCTION kalender_abo_aufloesen(bytea) SET search_path = pg_catalog, public, pg_temp;

-- +goose Down
ALTER FUNCTION kalender_abo_aufloesen(bytea) SET search_path = pg_catalog, public;
ALTER TABLE gruppe_mitglied DROP CONSTRAINT gruppe_mitglied_person;
ALTER TABLE verbund_berechtigung DROP CONSTRAINT verbund_berechtigung_person;
DROP FUNCTION api_token_aufloesen(bytea);
DROP TABLE api_token_pruefsumme;
DROP TABLE api_token;
DROP FUNCTION api_token_widerruf_endgueltig();
