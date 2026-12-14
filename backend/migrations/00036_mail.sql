-- +goose Up
-- E-mail notifications: the address comes from the identity provider at
-- every sign-in (only used for notifications the person can switch off).
ALTER TABLE benutzer ADD COLUMN email text NOT NULL DEFAULT '' CHECK (char_length(email) <= 320);

-- Reminders sent, so each reminder goes out at most once per period.
CREATE TABLE mail_versand (
    tenant_id  text        NOT NULL,
    username   text        NOT NULL,
    art        text        NOT NULL CHECK (art IN ('erinnerung')),
    periode    text        NOT NULL CHECK (char_length(periode) <= 20), -- e.g. 2026-12-14 or 2026-W51
    gesendet_am timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, username, art, periode)
);
ALTER TABLE mail_versand ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_versand FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mail_versand
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT, INSERT, DELETE ON mail_versand TO grc_runtime;

-- +goose Down
DROP TABLE mail_versand;
ALTER TABLE benutzer DROP COLUMN email;
