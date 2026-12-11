-- +goose Up
-- Informationsverbund: scope of a Grundschutz modeling. Tenant-isolated via RLS.
CREATE TABLE informationsverbund (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       text        NOT NULL,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    beschreibung    text        NOT NULL DEFAULT '',
    vorgehensweise  text        NOT NULL DEFAULT 'standard'
                                CHECK (vorgehensweise IN ('basis', 'standard', 'kern')),
    version         integer     NOT NULL DEFAULT 1,
    created_by      text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX informationsverbund_tenant_idx ON informationsverbund (tenant_id, name);

-- Defense in depth: even if a query forgets the tenant filter, Postgres
-- only returns rows of the tenant set via set_config('app.tenant_id', ...).
-- FORCE makes the policy apply to the table owner (our app role) as well.
ALTER TABLE informationsverbund ENABLE ROW LEVEL SECURITY;
ALTER TABLE informationsverbund FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON informationsverbund
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));

-- +goose Down
DROP TABLE informationsverbund;
