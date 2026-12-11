-- +goose Up
-- Catalogue updates: when a Verbund is moved to a newer catalogue version,
-- implementations of requirements whose text changed are marked for review.
-- The mark is cleared when the implementation is saved again.
ALTER TABLE umsetzung ADD COLUMN update_hinweis text NOT NULL DEFAULT '' CHECK (char_length(update_hinweis) <= 500);

-- Re-linking the measures of a risk to the new catalogue version (same
-- requirement identifiers) is not a content change: the approval stays.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION risiko_freigabe_zuruecksetzen() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    meta text[] := ARRAY['version', 'updated_at', 'updated_by', 'freigabe', 'freigabe_von', 'freigabe_am', 'freigabe_kommentar'];
BEGIN
    IF coalesce(current_setting('app.katalog_update', true), '') = 'on' THEN
        meta := array_append(meta, 'anforderung_ids');
    END IF;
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

-- +goose Down
ALTER TABLE umsetzung DROP COLUMN update_hinweis;
