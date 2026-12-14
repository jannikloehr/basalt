-- +goose Up
-- Subscribable calendar: one secret address per person and tenant. Only the
-- SHA-256 of the token is stored. Calendar apps call without a session, so
-- the token is resolved by a SECURITY DEFINER function before any tenant is
-- known; everything else goes through row level security as usual.
CREATE TABLE kalender_abo (
    tenant_id    text        NOT NULL,
    username     text        NOT NULL,
    token_sha256 bytea       NOT NULL UNIQUE CHECK (length(token_sha256) = 32),
    created_at   timestamptz NOT NULL DEFAULT now(),
    zuletzt      timestamptz,
    PRIMARY KEY (tenant_id, username)
);
-- RLS without FORCE: the runtime role is bound to its tenant, the owner
-- (and with it the resolving function) is not.
ALTER TABLE kalender_abo ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON kalender_abo
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT, INSERT, UPDATE, DELETE ON kalender_abo TO grc_runtime;

-- +goose StatementBegin
CREATE FUNCTION kalender_abo_aufloesen(h bytea) RETURNS TABLE (tenant_id text, username text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE kalender_abo k SET zuletzt = now() WHERE k.token_sha256 = h
    RETURNING k.tenant_id, k.username;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION kalender_abo_aufloesen(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION kalender_abo_aufloesen(bytea) TO grc_runtime;

-- +goose Down
DROP FUNCTION kalender_abo_aufloesen(bytea);
DROP TABLE kalender_abo;
