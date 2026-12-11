-- +goose Up
-- Strukturanalyse (BSI 200-2): Zielobjekte und ihre Beziehungen.

-- Group change events of one transaction, e.g. to undo a deletion together
-- with the relationships that were removed by ON DELETE CASCADE.
ALTER TABLE change_event ADD COLUMN txid bigint NOT NULL DEFAULT txid_current();
CREATE INDEX change_event_tx_idx ON change_event (tenant_id, txid);

-- Composite keys make cross-tenant / cross-Verbund references impossible at
-- the database level. (Foreign-key checks bypass row-level security, so RLS
-- alone would not prevent pointing at another tenant's row by UUID.)
ALTER TABLE informationsverbund ADD CONSTRAINT informationsverbund_id_tenant_uq UNIQUE (id, tenant_id);

CREATE TABLE zielobjekt (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    verbund_id    uuid        NOT NULL,
    typ           text        NOT NULL CHECK (typ ~ '^[a-z][a-z0-9_]{1,40}$'),
    kuerzel       text        NOT NULL DEFAULT '' CHECK (char_length(kuerzel) <= 30),
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    beschreibung  text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 10000),
    -- Gruppierung gleichartiger Objekte (z. B. 45 Clients): Anzahl > 1.
    anzahl        integer     NOT NULL DEFAULT 1 CHECK (anzahl BETWEEN 1 AND 1000000),
    verantwortlich text       NOT NULL DEFAULT '' CHECK (char_length(verantwortlich) <= 200),
    -- Typspezifische Felder und Custom Fields; Schema kommt aus der Objekttyp-Registry.
    attribute     jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(attribute) = 'object'),
    external_id   text,
    version       integer     NOT NULL DEFAULT 1,
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    UNIQUE (id, verbund_id)
);

CREATE INDEX zielobjekt_verbund_idx ON zielobjekt (tenant_id, verbund_id, typ, name);
-- Unique constraints include tenant_id: they are checked before foreign keys
-- and would otherwise reveal other tenants' data (existence oracle).
CREATE UNIQUE INDEX zielobjekt_kuerzel_uq ON zielobjekt (tenant_id, verbund_id, kuerzel) WHERE kuerzel <> '';
CREATE UNIQUE INDEX zielobjekt_external_uq ON zielobjekt (tenant_id, verbund_id, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE beziehung (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    verbund_id    uuid        NOT NULL,
    quelle_id     uuid        NOT NULL,
    ziel_id       uuid        NOT NULL,
    typ           text        NOT NULL CHECK (typ ~ '^[a-z][a-z0-9_]{1,40}$'),
    beschreibung  text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 2000),
    -- z. B. Kommunikationsverbindung: Protokoll, verschlüsselt, extern
    attribute     jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(attribute) = 'object'),
    version       integer     NOT NULL DEFAULT 1,
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (quelle_id <> ziel_id),
    UNIQUE (tenant_id, quelle_id, ziel_id, typ),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (quelle_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE,
    FOREIGN KEY (ziel_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

CREATE INDEX beziehung_verbund_idx ON beziehung (tenant_id, verbund_id);
CREATE INDEX beziehung_ziel_idx ON beziehung (ziel_id);

ALTER TABLE zielobjekt ENABLE ROW LEVEL SECURITY;
ALTER TABLE zielobjekt FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON zielobjekt
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));

ALTER TABLE beziehung ENABLE ROW LEVEL SECURITY;
ALTER TABLE beziehung FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON beziehung
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));

CREATE TRIGGER zielobjekt_audit AFTER INSERT OR UPDATE OR DELETE ON zielobjekt
    FOR EACH ROW EXECUTE FUNCTION record_change();
CREATE TRIGGER beziehung_audit AFTER INSERT OR UPDATE OR DELETE ON beziehung
    FOR EACH ROW EXECUTE FUNCTION record_change();

-- +goose Down
DROP TABLE beziehung;
DROP TABLE zielobjekt;
ALTER TABLE informationsverbund DROP CONSTRAINT informationsverbund_id_tenant_uq;
DROP INDEX change_event_tx_idx;
ALTER TABLE change_event DROP COLUMN txid;
