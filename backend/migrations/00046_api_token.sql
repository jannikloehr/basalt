-- +goose Up
-- API tokens for integrations (CMDB, ticket system, SIEM, scripts): a
-- secret bound to one tenant and one role (reader or editor). Only the
-- SHA-256 of the token is stored. Tokens expire (at most one year) and are
-- revoked, never deleted, so the change log can always name them.
--
-- Requests with a token arrive without a tenant, so the token is resolved
-- by a SECURITY DEFINER function first (like kalender_abo).
CREATE TABLE api_token (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         text        NOT NULL,
    name              text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    token_sha256      bytea       NOT NULL UNIQUE CHECK (length(token_sha256) = 32),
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
    CHECK ((widerrufen_am IS NULL) = (widerrufen_von = ''))
);
CREATE INDEX api_token_tenant_idx ON api_token (tenant_id, created_at DESC);

-- RLS without FORCE: the runtime role is bound to its tenant, the owner
-- (and with it the resolving function) is not.
ALTER TABLE api_token ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_token
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
-- Creating and revoking go into the change log; the last use does not.
CREATE TRIGGER api_token_audit AFTER INSERT OR UPDATE OF name, rolle, gueltig_bis, widerrufen_am OR DELETE ON api_token
    FOR EACH ROW EXECUTE FUNCTION record_change();
-- Default privileges (00004) grant everything; revoked tokens stay.
REVOKE ALL ON api_token FROM grc_runtime;
GRANT SELECT, INSERT ON api_token TO grc_runtime;
GRANT UPDATE (widerrufen_am, widerrufen_von, version) ON api_token TO grc_runtime;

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

-- +goose StatementBegin
CREATE FUNCTION api_token_aufloesen(h bytea)
RETURNS TABLE (id uuid, tenant_id text, name text, rolle text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    WITH t AS (
        SELECT a.id, a.tenant_id, a.name, a.rolle, a.zuletzt FROM api_token a
        WHERE a.token_sha256 = h AND a.widerrufen_am IS NULL AND a.gueltig_bis > now()
    ), genutzt AS (
        -- at most once a minute, so busy integrations do not write per request
        UPDATE api_token a SET zuletzt = now() FROM t
        WHERE a.id = t.id AND (t.zuletzt IS NULL OR t.zuletzt < now() - interval '1 minute')
    )
    SELECT t.id, t.tenant_id, t.name, t.rolle FROM t;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION api_token_aufloesen(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION api_token_aufloesen(bytea) TO grc_runtime;

-- +goose Down
DROP FUNCTION api_token_aufloesen(bytea);
DROP TABLE api_token;
DROP FUNCTION api_token_widerruf_endgueltig();
