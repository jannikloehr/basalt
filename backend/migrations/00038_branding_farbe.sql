-- +goose Up
-- New default colour of reports (redesign 2026-12): petrol instead of royal
-- blue. Brandings still on the old default move along; chosen colours stay.
ALTER TABLE branding ALTER COLUMN primaerfarbe SET DEFAULT '#1F4E5F';
SELECT set_config('app.actor_sub', 'system:migration', true),
       set_config('app.actor_name', 'Migration: Standardfarbe', true),
       set_config('app.change_reason', 'Neue Standardfarbe der Reports', true);
ALTER TABLE branding NO FORCE ROW LEVEL SECURITY;
ALTER TABLE change_event NO FORCE ROW LEVEL SECURITY;
UPDATE branding SET primaerfarbe = '#1F4E5F' WHERE upper(primaerfarbe) = '#3044AF';
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;
ALTER TABLE branding FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE branding ALTER COLUMN primaerfarbe SET DEFAULT '#3044AF';
