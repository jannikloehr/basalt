-- +goose Up
-- Threat lists that come with a catalog (e.g. own threats of A5): the list
-- belongs to its catalog and is deleted with it.
ALTER TABLE katalog ADD COLUMN zu_katalog_id uuid REFERENCES katalog (id) ON DELETE CASCADE;
CREATE INDEX katalog_zu_katalog_idx ON katalog (zu_katalog_id) WHERE zu_katalog_id IS NOT NULL;

-- +goose Down
ALTER TABLE katalog DROP COLUMN zu_katalog_id;
