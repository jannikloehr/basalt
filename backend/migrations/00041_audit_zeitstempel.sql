-- +goose Up
-- RFC 3161 time stamps of the audit chain heads: a time stamp authority
-- (TSA) signs the hash of a head together with the time. A chain recomputed
-- later (even by a database superuser) no longer matches the signed hash.
-- Append-only: no UPDATE or DELETE for the runtime role.
CREATE TABLE audit_zeitstempel (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  text        NOT NULL,
    letzte_id  bigint      NOT NULL,          -- change_event.id of the stamped head
    hash       bytea       NOT NULL CHECK (length(hash) = 32),
    anzahl     bigint      NOT NULL,
    gen_time   timestamptz NOT NULL,          -- time signed by the TSA
    tsa_url    text        NOT NULL,
    antwort    bytea       NOT NULL,          -- DER TimeStampResp, as received
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, letzte_id)
);
-- RLS without FORCE: the runtime role reads its own tenant; the stamping
-- run works across tenants through the SECURITY DEFINER functions below.
ALTER TABLE audit_zeitstempel ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_zeitstempel
    USING (tenant_id = current_setting('app.tenant_id', true));
REVOKE ALL ON audit_zeitstempel FROM PUBLIC;
GRANT SELECT ON audit_zeitstempel TO grc_runtime;

-- +goose StatementBegin
-- Chain heads that moved since their last time stamp.
CREATE FUNCTION audit_zeitstempel_offen() RETURNS TABLE (tenant_id text, letzte_id bigint, hash bytea, anzahl bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT k.tenant_id, k.letzte_id, k.hash, k.anzahl
    FROM audit_kopf k
    WHERE NOT EXISTS (SELECT 1 FROM audit_zeitstempel z WHERE z.tenant_id = k.tenant_id AND z.letzte_id = k.letzte_id)
    ORDER BY k.tenant_id;
$$;

-- Stores a time stamp, only for the head currently recorded in audit_kopf
-- (written by trigger), so the runtime role cannot store arbitrary hashes.
-- If the head moved meanwhile, nothing is stored; the next run stamps it.
CREATE FUNCTION audit_zeitstempel_speichern(t text, lid bigint, h bytea, n bigint, gt timestamptz, url text, a bytea)
RETURNS bigint
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    INSERT INTO audit_zeitstempel (tenant_id, letzte_id, hash, anzahl, gen_time, tsa_url, antwort)
    SELECT t, lid, h, n, gt, url, a
    WHERE EXISTS (SELECT 1 FROM audit_kopf k WHERE k.tenant_id = t AND k.letzte_id = lid AND k.hash = h)
    ON CONFLICT (tenant_id, letzte_id) DO NOTHING
    RETURNING id;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION audit_zeitstempel_offen() FROM PUBLIC;
REVOKE ALL ON FUNCTION audit_zeitstempel_speichern(text, bigint, bytea, bigint, timestamptz, text, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_zeitstempel_offen() TO grc_runtime;
GRANT EXECUTE ON FUNCTION audit_zeitstempel_speichern(text, bigint, bytea, bigint, timestamptz, text, bytea) TO grc_runtime;

-- +goose Down
DROP FUNCTION audit_zeitstempel_speichern(text, bigint, bytea, bigint, timestamptz, text, bytea);
DROP FUNCTION audit_zeitstempel_offen();
DROP TABLE audit_zeitstempel;
