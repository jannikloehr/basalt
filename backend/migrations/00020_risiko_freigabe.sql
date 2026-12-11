-- +goose Up
-- Approval of accepted risks (BSI 200-3, Kap. 7: the management carries
-- the residual risk consciously). Four-eyes principle: the approver must
-- not be the person who last changed the risk. Any change to the content
-- of the risk withdraws a given approval.
ALTER TABLE risiko
    ADD COLUMN updated_by         text        NOT NULL DEFAULT '',
    ADD COLUMN freigabe           text        NOT NULL DEFAULT '' CHECK (freigabe IN ('', 'erteilt', 'abgelehnt')),
    ADD COLUMN freigabe_von       text        NOT NULL DEFAULT '',
    ADD COLUMN freigabe_am        timestamptz,
    ADD COLUMN freigabe_kommentar text        NOT NULL DEFAULT '' CHECK (char_length(freigabe_kommentar) <= 2000);
UPDATE risiko SET updated_by = created_by;

-- +goose StatementBegin
CREATE FUNCTION risiko_freigabe_zuruecksetzen() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    meta text[] := ARRAY['version', 'updated_at', 'updated_by', 'freigabe', 'freigabe_von', 'freigabe_am', 'freigabe_kommentar'];
BEGIN
    IF (to_jsonb(NEW) - meta) IS DISTINCT FROM (to_jsonb(OLD) - meta) THEN
        NEW.freigabe := '';
        NEW.freigabe_von := '';
        NEW.freigabe_am := NULL;
        NEW.freigabe_kommentar := '';
    END IF;
    IF NEW.freigabe <> '' AND NEW.behandlung <> 'akzeptanz' THEN
        RAISE EXCEPTION 'risiko: only accepted risks need an approval' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER risiko_freigabe BEFORE UPDATE ON risiko FOR EACH ROW EXECUTE FUNCTION risiko_freigabe_zuruecksetzen();

-- +goose Down
DROP TRIGGER risiko_freigabe ON risiko;
DROP FUNCTION risiko_freigabe_zuruecksetzen();
ALTER TABLE risiko DROP COLUMN updated_by, DROP COLUMN freigabe, DROP COLUMN freigabe_von, DROP COLUMN freigabe_am, DROP COLUMN freigabe_kommentar;
