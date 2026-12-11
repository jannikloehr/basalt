-- +goose Up
-- Kataloge (OSCAL-nah): Grundschutz++, später Kompendium, ISO 27001, NIS2,
-- BCM und eigene Kataloge. tenant_id NULL = mitgelieferter Systemkatalog:
-- für alle Mandanten lesbar, nur von der Migrationsrolle importierbar.

CREATE TABLE katalog (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            text,
    kuerzel              text        NOT NULL CHECK (kuerzel ~ '^[A-Za-z0-9_+.-]{1,40}$'),
    titel                text        NOT NULL,
    version              text        NOT NULL,
    typ                  text        NOT NULL CHECK (typ IN ('grundschutz++', 'kompendium', 'iso27001', 'nis2', 'bcm', 'eigen')),
    quelle               text        NOT NULL DEFAULT '',
    lizenz               text        NOT NULL DEFAULT '',
    oscal_uuid           uuid,
    aktuell              boolean     NOT NULL DEFAULT true,
    anzahl_anforderungen integer     NOT NULL DEFAULT 0,
    metadata             jsonb       NOT NULL DEFAULT '{}',
    importiert_am        timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (tenant_id, kuerzel, version)
);

CREATE TABLE katalog_gruppe (
    id         uuid    PRIMARY KEY DEFAULT gen_random_uuid(),
    katalog_id uuid    NOT NULL REFERENCES katalog (id) ON DELETE CASCADE,
    tenant_id  text,
    parent_id  uuid    REFERENCES katalog_gruppe (id) ON DELETE CASCADE,
    kennung    text    NOT NULL,
    titel      text    NOT NULL,
    sort       integer NOT NULL,
    UNIQUE (katalog_id, kennung)
);

CREATE TABLE anforderung (
    id                    uuid     PRIMARY KEY DEFAULT gen_random_uuid(),
    katalog_id            uuid     NOT NULL REFERENCES katalog (id) ON DELETE CASCADE,
    tenant_id             text,
    gruppe_id             uuid     REFERENCES katalog_gruppe (id) ON DELETE CASCADE,
    parent_id             uuid     REFERENCES anforderung (id) ON DELETE CASCADE,
    kennung               text     NOT NULL,
    titel                 text     NOT NULL,
    text                  text     NOT NULL DEFAULT '',
    erlaeuterung          text     NOT NULL DEFAULT '',
    modalverb             text     NOT NULL DEFAULT '',      -- MUSS / SOLLTE / KANN
    sicherheitsniveau     text     NOT NULL DEFAULT '',      -- GS++: normal-SdT / erhöht
    aufwand               smallint,                          -- GS++ effort_level 0..5
    -- Relevanz je Grundwert (GS++: 0 nicht, 1 relevant, 2 besonders relevant)
    relevanz              jsonb    NOT NULL DEFAULT '{}',
    gefaehrdungen         text[]   NOT NULL DEFAULT '{}',
    zielobjekt_kategorien text[]   NOT NULL DEFAULT '{}',
    dokumentation         text     NOT NULL DEFAULT '',
    tags                  text[]   NOT NULL DEFAULT '{}',
    params                jsonb    NOT NULL DEFAULT '[]',
    props                 jsonb    NOT NULL DEFAULT '{}',
    sort                  integer  NOT NULL,
    UNIQUE (katalog_id, kennung)
);
CREATE INDEX anforderung_gruppe_idx ON anforderung (katalog_id, gruppe_id, sort);
CREATE INDEX anforderung_suche_idx ON anforderung
    USING gin (to_tsvector('german', kennung || ' ' || titel || ' ' || text));

-- Zuordnungen zwischen Katalogen (OSCAL mapping-collection), per Kennung,
-- damit auch Kataloge ohne mitgelieferte Texte (ISO 27001) abbildbar sind.
CREATE TABLE katalog_mapping (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text,
    quelle_katalog text NOT NULL,   -- Kürzel, z. B. ITGS2023, ISO27001
    quelle_kennung text NOT NULL,
    ziel_katalog   text NOT NULL,   -- z. B. GSPP
    ziel_kennung   text NOT NULL,
    beziehung      text NOT NULL CHECK (beziehung IN ('equivalent-to', 'equal-to', 'subset-of', 'superset-of', 'intersects-with')),
    herkunft       text NOT NULL DEFAULT '',
    UNIQUE NULLS NOT DISTINCT (tenant_id, quelle_katalog, quelle_kennung, ziel_katalog, ziel_kennung)
);
CREATE INDEX katalog_mapping_ziel_idx ON katalog_mapping (ziel_katalog, ziel_kennung);
CREATE INDEX katalog_mapping_quelle_idx ON katalog_mapping (quelle_katalog, quelle_kennung);

-- RLS without FORCE: the owner (migration role) imports system catalogs;
-- the runtime role reads system rows and only writes its own tenant's rows.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['katalog', 'katalog_gruppe', 'anforderung', 'katalog_mapping'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY lesen ON %I FOR SELECT
            USING (tenant_id IS NULL OR tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format($p$CREATE POLICY schreiben ON %I FOR ALL
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE katalog_mapping;
DROP TABLE anforderung;
DROP TABLE katalog_gruppe;
DROP TABLE katalog;
