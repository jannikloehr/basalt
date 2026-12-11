-- +goose Up
-- 00020 backfilled risiko.updated_by under FORCE ROW LEVEL SECURITY, which
-- hid every row from the migration: existing risks kept an empty value.
-- Fixed tenant by tenant so that the audit trail records the change.
SELECT set_config('app.actor_sub', 'migration:00023', true), set_config('app.actor_name', 'Migration 00023', true);
ALTER TABLE risiko NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT DISTINCT tenant_id FROM risiko WHERE updated_by = '' LOOP
        PERFORM set_config('app.tenant_id', t, true);
        UPDATE risiko SET updated_by = created_by WHERE tenant_id = t AND updated_by = '';
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd
ALTER TABLE risiko FORCE ROW LEVEL SECURITY;

-- +goose Down
SELECT 1;
