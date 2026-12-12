-- +goose Up
-- Deployment model of the instance and register of tenants. Both are
-- instance-wide (no tenant_id, no row level security): only the operator
-- (realm role grc-admin) reaches them through the API.
--   eigenbetrieb   the organisation runs Basalt for itself: one tenant
--   dienstleister  a consultancy runs Basalt for several clients
CREATE TABLE mandant (
    id           text        PRIMARY KEY CHECK (id ~ '^[a-z0-9][a-z0-9_-]{0,62}$'),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    aktiv        boolean     NOT NULL DEFAULT true,
    version      integer     NOT NULL DEFAULT 1,
    angelegt_von text        NOT NULL,
    angelegt_am  timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE instanz (
    id               boolean     PRIMARY KEY DEFAULT true CHECK (id),
    betriebsmodus    text        NOT NULL CHECK (betriebsmodus IN ('eigenbetrieb', 'dienstleister')),
    organisation     text        NOT NULL CHECK (char_length(organisation) BETWEEN 1 AND 200),
    -- Eigenbetrieb: the one tenant.
    mandant_id       text        REFERENCES mandant (id),
    version          integer     NOT NULL DEFAULT 1,
    eingerichtet_von text        NOT NULL,
    eingerichtet_am  timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((betriebsmodus = 'eigenbetrieb') = (mandant_id IS NOT NULL))
);

GRANT SELECT, INSERT, UPDATE ON mandant, instanz TO grc_runtime;

-- Existing installations keep working: their tenants are registered and the
-- instance counts as set up (one tenant: own operation, several: service
-- provider). Row level security hides tenant rows from the schema owner, so
-- it is lifted for the scan.
ALTER TABLE informationsverbund NO FORCE ROW LEVEL SECURITY;
ALTER TABLE branding NO FORCE ROW LEVEL SECURITY;
INSERT INTO mandant (id, name, angelegt_von)
SELECT t.tenant_id, COALESCE(NULLIF(max(b.organisation), ''), t.tenant_id), 'migration:00030'
FROM (SELECT tenant_id FROM informationsverbund UNION SELECT tenant_id FROM branding) t
LEFT JOIN branding b ON b.tenant_id = t.tenant_id AND b.standard
WHERE t.tenant_id ~ '^[a-z0-9][a-z0-9_-]{0,62}$'
GROUP BY t.tenant_id;
ALTER TABLE informationsverbund FORCE ROW LEVEL SECURITY;
ALTER TABLE branding FORCE ROW LEVEL SECURITY;

INSERT INTO instanz (betriebsmodus, organisation, mandant_id, eingerichtet_von)
SELECT CASE WHEN count(*) = 1 THEN 'eigenbetrieb' ELSE 'dienstleister' END,
       CASE WHEN count(*) = 1 THEN min(name) ELSE 'Basalt' END,
       CASE WHEN count(*) = 1 THEN min(id) END,
       'migration:00030'
FROM mandant
HAVING count(*) > 0;

-- +goose Down
DROP TABLE instanz;
DROP TABLE mandant;
