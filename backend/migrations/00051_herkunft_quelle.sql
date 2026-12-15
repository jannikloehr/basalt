-- +goose Up
-- The template Verbund a Verbund was built from (same tenant): updates from
-- a newer version follow exactly this template, not any of the same title.
-- No foreign key: the template may be deleted later.
ALTER TABLE verbund_herkunft ADD COLUMN quelle_verbund_id uuid;

-- +goose Down
ALTER TABLE verbund_herkunft DROP COLUMN quelle_verbund_id;
