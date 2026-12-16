-- +goose Up
-- Accounts a tenant created in Keycloak (Personen → Benutzer verwalten).
-- Account-wide actions (password, second factor, blocking) are allowed to
-- the tenant only on its own accounts; everything else is the operator's.
CREATE TABLE keycloak_konto (
    tenant_id   text        NOT NULL,
    keycloak_id text        NOT NULL CHECK (char_length(keycloak_id) BETWEEN 1 AND 100),
    username    text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 255),
    angelegt_von text       NOT NULL,
    angelegt_am timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, keycloak_id)
);
ALTER TABLE keycloak_konto ENABLE ROW LEVEL SECURITY;
ALTER TABLE keycloak_konto FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON keycloak_konto
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
REVOKE ALL ON keycloak_konto FROM grc_runtime;
GRANT SELECT, INSERT ON keycloak_konto TO grc_runtime;

-- +goose Down
DROP TABLE keycloak_konto;
