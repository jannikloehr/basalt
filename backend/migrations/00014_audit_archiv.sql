-- +goose Up
-- Aufbewahrung des Änderungsprotokolls (Checkpoint-Verfahren): Ereignisse
-- vor einem Stichtag werden vollständig archiviert (Datei mit SHA-256),
-- der Kettenstand als Checkpoint festgehalten und erst dann gelöscht. Die
-- Kettenprüfung beginnt danach beim Checkpoint.
CREATE TABLE audit_checkpoint (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id      text        NOT NULL,
    bis_id         bigint      NOT NULL,
    hash           bytea       NOT NULL,
    archiviert     bigint      NOT NULL,          -- events removed with this checkpoint
    archiv_sha256  text        NOT NULL CHECK (archiv_sha256 ~ '^[0-9a-f]{64}$'),
    stichtag       timestamptz NOT NULL,
    erstellt_am    timestamptz NOT NULL DEFAULT now(),
    erstellt_von   text        NOT NULL,
    UNIQUE (tenant_id, bis_id)
);
ALTER TABLE audit_checkpoint ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_checkpoint FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_checkpoint
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT ON audit_checkpoint TO grc_runtime;

-- Deleting archived events is possible only for the schema owner (the
-- runtime role has no DELETE privilege anyway) and only when the archiving
-- procedure has set app.audit_archiv and the event is covered by a checkpoint.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION change_event_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE'
       AND NEW.actor_name = '[anonymisiert]'
       AND (to_jsonb(NEW) - 'actor_name') = (to_jsonb(OLD) - 'actor_name') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE'
       AND current_setting('app.audit_archiv', true) = 'on'
       AND EXISTS (SELECT 1 FROM audit_checkpoint c WHERE c.tenant_id = OLD.tenant_id AND c.bis_id >= OLD.id) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit: change_event is append-only' USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION change_event_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE'
       AND NEW.actor_name = '[anonymisiert]'
       AND (to_jsonb(NEW) - 'actor_name') = (to_jsonb(OLD) - 'actor_name') THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'audit: change_event is append-only' USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd
DROP TABLE audit_checkpoint;
