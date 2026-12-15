-- +goose Up
-- Template from another tenant: which one (internal only, never shown in
-- this tenant). Updates are offered only to people who may read the
-- template there.
ALTER TABLE verbund_herkunft ADD COLUMN quelle_mandant text CHECK (char_length(quelle_mandant) <= 100);

-- +goose Down
ALTER TABLE verbund_herkunft DROP COLUMN quelle_mandant;
