-- +goose Up
-- Webhooks: Basalt notifies another system (CMDB, ticket system, SIEM) of
-- changes. The notification is thin – which object of which type changed
-- how, in which Verbund – without contents or the person who changed it:
-- the change log is restricted to ISB, administration and auditors (works
-- council, GDPR), and a webhook must not bypass that. The receiver fetches
-- details with an API token, subject to its rights.
CREATE TABLE webhook (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   text        NOT NULL,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    url         text        NOT NULL CHECK (char_length(url) <= 2000 AND url ~ '^https?://'),
    -- ereignisse: object types to report (empty = all).
    ereignisse  text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(ereignisse) <= 50),
    aktiv       boolean     NOT NULL DEFAULT true,
    version     integer     NOT NULL DEFAULT 1,
    created_by  text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, tenant_id)
);
CREATE INDEX webhook_tenant_idx ON webhook (tenant_id, created_at);

-- Delivery state and signing secret, outside the change log (the secret
-- must not appear there; the cursor moves with every delivery).
-- cursor: the last change_event id handled. Within a tenant, change events
-- commit in id order (record_change holds a transaction lock per tenant),
-- so nothing committed later can get a smaller id.
CREATE TABLE webhook_zustellung (
    webhook_id        uuid        PRIMARY KEY,
    tenant_id         text        NOT NULL,
    geheimnis         text        NOT NULL CHECK (char_length(geheimnis) BETWEEN 32 AND 100),
    cursor            bigint      NOT NULL,
    fehler            integer     NOT NULL DEFAULT 0, -- consecutive failures
    letzter_fehler    text        NOT NULL DEFAULT '' CHECK (char_length(letzter_fehler) <= 500),
    letzter_versuch   timestamptz,
    letzte_zustellung timestamptz,
    FOREIGN KEY (webhook_id, tenant_id) REFERENCES webhook (id, tenant_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['webhook', 'webhook_zustellung'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        -- Default privileges (00004) grant everything; set them explicitly.
        EXECUTE format('REVOKE ALL ON %I FROM grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
-- FORCE only for the delivery state: the owner (and with it the resolving
-- function webhook_mandanten) must see the webhooks of all tenants; the
-- runtime role stays bound to its tenant either way.
ALTER TABLE webhook_zustellung FORCE ROW LEVEL SECURITY;
CREATE TRIGGER webhook_audit AFTER INSERT OR UPDATE OR DELETE ON webhook
    FOR EACH ROW EXECUTE FUNCTION record_change();
GRANT SELECT, INSERT, UPDATE, DELETE ON webhook TO grc_runtime;
GRANT SELECT, INSERT, UPDATE ON webhook_zustellung TO grc_runtime; -- deleted with the webhook

-- The delivery job finds the tenants with active webhooks before it knows
-- a tenant (FORCE RLS hides them otherwise).
-- +goose StatementBegin
CREATE FUNCTION webhook_mandanten() RETURNS SETOF text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT DISTINCT tenant_id FROM public.webhook WHERE aktiv;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION webhook_mandanten() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION webhook_mandanten() TO grc_runtime;

-- +goose Down
DROP FUNCTION webhook_mandanten();
DROP TABLE webhook_zustellung;
DROP TABLE webhook;
