-- +goose Up
-- Industry of a template (e.g. "Handwerk", "Logistik"): consultants with
-- many templates find them by industry.
ALTER TABLE verbund_vorlage ADD COLUMN branche text NOT NULL DEFAULT '' CHECK (char_length(branche) <= 100);

-- +goose Down
ALTER TABLE verbund_vorlage DROP COLUMN branche;
