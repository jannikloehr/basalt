-- +goose Up
-- Audit trail: every change to an audited table is recorded by a trigger in
-- the same transaction. Events are append-only and hash-chained per tenant,
-- so later tampering is detectable (see VerifyAuditChain).
--
-- Conventions for audited tables: columns id (uuid), tenant_id (text) and
-- optionally version (int). The acting user must be set per transaction via
-- set_config('app.actor_sub', ...) / ('app.actor_name', ...); otherwise the
-- change is rejected. Optional: app.request_id, app.change_reason and
-- app.change_action = 'restore'.

CREATE TABLE change_event (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id      text        NOT NULL,
    entity_type    text        NOT NULL,
    entity_id      uuid        NOT NULL,
    entity_version integer,
    action         text        NOT NULL CHECK (action IN ('create', 'update', 'delete', 'restore')),
    actor_sub      text        NOT NULL,
    actor_name     text        NOT NULL,
    request_id     text        NOT NULL DEFAULT '',
    reason         text        NOT NULL DEFAULT '',
    occurred_at    timestamptz NOT NULL,
    before         jsonb,
    after          jsonb,
    prev_hash      bytea,
    hash           bytea       NOT NULL
);

CREATE INDEX change_event_entity_idx ON change_event (tenant_id, entity_type, entity_id, id);
CREATE INDEX change_event_time_idx   ON change_event (tenant_id, occurred_at DESC);
CREATE INDEX change_event_actor_idx  ON change_event (tenant_id, actor_sub, occurred_at DESC);

ALTER TABLE change_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON change_event
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));

-- Deterministic hash over all event fields. jsonb::text is canonical
-- (sorted keys, normalized whitespace); timestamps are hashed as epoch µs
-- so the TimeZone setting cannot change the result.
-- +goose StatementBegin
CREATE FUNCTION change_event_hash(
    prev bytea, tenant text, etype text, eid uuid, ever integer, action text,
    actor_sub text, actor_name text, reason text, at timestamptz, before jsonb, after jsonb
) RETURNS bytea LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(coalesce(prev, '\x'::bytea) || convert_to(concat_ws(E'\x1f',
        tenant, etype, eid::text, coalesce(ever::text, ''), action, actor_sub, actor_name, reason,
        (extract(epoch FROM at) * 1000000)::bigint::text,
        coalesce(before::text, ''), coalesce(after::text, '')), 'UTF8'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION record_change() RETURNS trigger LANGUAGE plpgsql AS $$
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

    -- Serialize writers per tenant so the chain has a single, gap-free order.
    PERFORM pg_advisory_xact_lock(hashtextextended('change_event:' || (v_row->>'tenant_id'), 0));
    SELECT hash INTO v_prev FROM change_event
        WHERE tenant_id = v_row->>'tenant_id' ORDER BY id DESC LIMIT 1;

    INSERT INTO change_event (tenant_id, entity_type, entity_id, entity_version, action,
                              actor_sub, actor_name, request_id, reason, occurred_at,
                              before, after, prev_hash, hash)
    VALUES (v_row->>'tenant_id', TG_TABLE_NAME, (v_row->>'id')::uuid, (v_row->>'version')::int, v_action,
            v_actor_sub, v_actor_name, v_request, v_reason, v_at,
            v_before, v_after, v_prev,
            change_event_hash(v_prev, v_row->>'tenant_id', TG_TABLE_NAME, (v_row->>'id')::uuid,
                              (v_row->>'version')::int, v_action, v_actor_sub, v_actor_name, v_reason,
                              v_at, v_before, v_after));
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION change_event_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit: change_event is append-only' USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

CREATE TRIGGER change_event_no_update BEFORE UPDATE OR DELETE ON change_event
    FOR EACH ROW EXECUTE FUNCTION change_event_immutable();
CREATE TRIGGER change_event_no_truncate BEFORE TRUNCATE ON change_event
    FOR EACH STATEMENT EXECUTE FUNCTION change_event_immutable();

CREATE TRIGGER informationsverbund_audit AFTER INSERT OR UPDATE OR DELETE ON informationsverbund
    FOR EACH ROW EXECUTE FUNCTION record_change();

-- +goose Down
DROP TRIGGER informationsverbund_audit ON informationsverbund;
DROP TABLE change_event;
DROP FUNCTION change_event_immutable();
DROP FUNCTION record_change();
DROP FUNCTION change_event_hash(bytea, text, text, uuid, integer, text, text, text, text, timestamptz, jsonb, jsonb);
