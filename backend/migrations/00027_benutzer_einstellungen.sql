-- +goose Up
-- Personal settings (e.g. cockpit layout), stored per person and tenant so
-- they follow the person across devices. Not audited (no ISMS content).
ALTER TABLE benutzer ADD COLUMN einstellungen jsonb NOT NULL DEFAULT '{}'
    CHECK (jsonb_typeof(einstellungen) = 'object' AND octet_length(einstellungen::text) <= 16384);

-- +goose Down
ALTER TABLE benutzer DROP COLUMN einstellungen;
