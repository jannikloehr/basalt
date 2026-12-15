-- +goose Up
-- The default privileges of 00004 give the runtime role SELECT, INSERT,
-- UPDATE, DELETE on every new table; a later "GRANT SELECT" does not take
-- the rest back. These tables are written by triggers, the owner role or
-- SECURITY DEFINER functions only, or are append-only: restore that.
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON audit_kopf FROM grc_runtime;       -- chain heads (trigger)
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON audit_checkpoint FROM grc_runtime; -- archiving (owner role)
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON audit_zeitstempel FROM grc_runtime; -- time stamps (definer function)
REVOKE UPDATE, DELETE, TRUNCATE ON verbund_weitergabe FROM grc_runtime;       -- append-only record of handovers
REVOKE UPDATE, TRUNCATE ON nachweis_datei FROM grc_runtime;                   -- file contents are replaced, not changed

-- +goose Down
GRANT INSERT, UPDATE, DELETE ON audit_kopf, audit_checkpoint, audit_zeitstempel TO grc_runtime;
GRANT UPDATE, DELETE ON verbund_weitergabe TO grc_runtime;
GRANT UPDATE ON nachweis_datei TO grc_runtime;
