-- +goose Up
-- People of a tenant, refreshed at every sign-in (the identity provider is
-- the source). Only what assignment needs: no e-mail address.
CREATE TABLE benutzer (
    tenant_id      text        NOT NULL,
    username       text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 200),
    name           text        NOT NULL DEFAULT '' CHECK (char_length(name) <= 200),
    rollen         text[]      NOT NULL DEFAULT '{}',
    zuletzt_aktiv  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, username)
);
ALTER TABLE benutzer ENABLE ROW LEVEL SECURITY;
ALTER TABLE benutzer FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON benutzer
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT, INSERT, UPDATE, DELETE ON benutzer TO grc_runtime;

-- Who documents the implementation of a requirement (username, '' = nobody).
ALTER TABLE umsetzung ADD COLUMN zugewiesen_an text NOT NULL DEFAULT '' CHECK (char_length(zugewiesen_an) <= 200);
CREATE INDEX umsetzung_zugewiesen_idx ON umsetzung (tenant_id, zugewiesen_an) WHERE zugewiesen_an <> '';

-- +goose Down
DROP INDEX umsetzung_zugewiesen_idx;
ALTER TABLE umsetzung DROP COLUMN zugewiesen_an;
DROP TABLE benutzer;
