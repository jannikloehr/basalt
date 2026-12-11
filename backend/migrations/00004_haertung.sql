-- +goose Up
-- Härtung (Rollentrennung, Löschkonzept):
--
-- 1. Least privilege: the migration role owns all objects; the application
--    connects with a login role that is a member of grc_runtime and may only
--    read/write rows. It cannot disable RLS, drop triggers or rewrite the audit log.
-- 2. The audit hash chain covers only the pseudonymous actor_sub (Keycloak id),
--    not the display name. Names can be anonymized on erasure requests without
--    breaking the chain.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'grc_runtime') THEN
        CREATE ROLE grc_runtime NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
EXCEPTION WHEN insufficient_privilege THEN
    RAISE EXCEPTION 'role grc_runtime does not exist and the migration role may not create it; '
        'create it once as admin: CREATE ROLE grc_runtime NOLOGIN; (see docs/betrieb.md)';
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO grc_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON informationsverbund, zielobjekt, beziehung TO grc_runtime;
-- Audit log: append and read only (UPDATE of actor_name is checked by trigger).
GRANT SELECT, INSERT ON change_event TO grc_runtime;
GRANT UPDATE (actor_name) ON change_event TO grc_runtime;
-- Future tables created by the migration role get the same row-level privileges.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO grc_runtime;
-- Nobody else gets implicit rights on new objects in our schema.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- Hash v2 without actor_name.
-- +goose StatementBegin
CREATE FUNCTION change_event_hash_v2(
    prev bytea, tenant text, etype text, eid uuid, ever integer, action text,
    actor_sub text, reason text, at timestamptz, before jsonb, after jsonb
) RETURNS bytea LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(coalesce(prev, '\x'::bytea) || convert_to(concat_ws(E'\x1f',
        'v2', tenant, etype, eid::text, coalesce(ever::text, ''), action, actor_sub, reason,
        (extract(epoch FROM at) * 1000000)::bigint::text,
        coalesce(before::text, ''), coalesce(after::text, '')), 'UTF8'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION record_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    v_actor_sub  text := coalesce(current_setting('app.actor_sub', true), '');
    v_actor_name text := coalesce(current_setting('app.actor_name', true), '');
    v_request    text := coalesce(current_setting('app.request_id', true), '');
    v_reason     text := coalesce(current_setting('app.change_reason', true), '');
    v_at         timestamptz := clock_timestamp();
    v_before     jsonb;
    v_after      jsonb;
    v_row        jsonb;
    v_action     text;
    v_prev       bytea;
BEGIN
    IF v_actor_sub = '' THEN
        RAISE EXCEPTION 'audit: app.actor_sub is not set; unattributed changes are not allowed'
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    IF TG_OP = 'INSERT' THEN
        v_after := to_jsonb(NEW); v_row := v_after; v_action := 'create';
    ELSIF TG_OP = 'UPDATE' THEN
        v_before := to_jsonb(OLD); v_after := to_jsonb(NEW); v_row := v_after; v_action := 'update';
    ELSE
        v_before := to_jsonb(OLD); v_row := v_before; v_action := 'delete';
    END IF;
    IF current_setting('app.change_action', true) = 'restore' AND TG_OP <> 'DELETE' THEN
        v_action := 'restore';
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended('change_event:' || (v_row->>'tenant_id'), 0));
    SELECT hash INTO v_prev FROM change_event
        WHERE tenant_id = v_row->>'tenant_id' ORDER BY id DESC LIMIT 1;

    INSERT INTO change_event (tenant_id, entity_type, entity_id, entity_version, action,
                              actor_sub, actor_name, request_id, reason, occurred_at,
                              before, after, prev_hash, hash)
    VALUES (v_row->>'tenant_id', TG_TABLE_NAME, (v_row->>'id')::uuid, (v_row->>'version')::int, v_action,
            v_actor_sub, v_actor_name, v_request, v_reason, v_at,
            v_before, v_after, v_prev,
            change_event_hash_v2(v_prev, v_row->>'tenant_id', TG_TABLE_NAME, (v_row->>'id')::uuid,
                                 (v_row->>'version')::int, v_action, v_actor_sub, v_reason,
                                 v_at, v_before, v_after));
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- Append-only, except anonymizing the display name (erasure request).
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

DROP TRIGGER change_event_no_update ON change_event;
CREATE TRIGGER change_event_no_update BEFORE UPDATE OR DELETE ON change_event
    FOR EACH ROW EXECUTE FUNCTION change_event_immutable();

-- Re-hash existing events with v2 (pre-release data; one chain per tenant).
-- FORCE RLS would hide all rows from the owner here; lift it for this step only.
ALTER TABLE change_event NO FORCE ROW LEVEL SECURITY;
ALTER TABLE change_event DISABLE TRIGGER change_event_no_update;
-- +goose StatementBegin
DO $$
DECLARE
    r    record;
    prev bytea;
    cur  text := NULL;
    h    bytea;
BEGIN
    FOR r IN SELECT * FROM change_event ORDER BY tenant_id, id LOOP
        IF cur IS DISTINCT FROM r.tenant_id THEN
            prev := NULL; cur := r.tenant_id;
        END IF;
        h := change_event_hash_v2(prev, r.tenant_id, r.entity_type, r.entity_id, r.entity_version, r.action,
                                  r.actor_sub, r.reason, r.occurred_at, r.before, r.after);
        UPDATE change_event SET prev_hash = prev, hash = h WHERE id = r.id;
        prev := h;
    END LOOP;
END
$$;
-- +goose StatementEnd
ALTER TABLE change_event ENABLE TRIGGER change_event_no_update;
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;

DROP FUNCTION change_event_hash(bytea, text, text, uuid, integer, text, text, text, text, timestamptz, jsonb, jsonb);

-- +goose Down
SELECT 'down migration of 00004 is not supported (hash chain was re-computed)';
