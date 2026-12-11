-- +goose Up
-- Risikoanalyse nach BSI-Standard 200-3.

-- Risk matrix per tenant: 4 frequency x 4 impact levels mapped to 4 risk
-- categories (1 gering .. 4 sehr hoch). NULL row = BSI default.
CREATE TABLE risiko_einstellung (
    tenant_id          text        PRIMARY KEY,
    id                 uuid        NOT NULL DEFAULT gen_random_uuid(),
    haeufigkeiten      text[]      NOT NULL CHECK (cardinality(haeufigkeiten) = 4),
    auswirkungen       text[]      NOT NULL CHECK (cardinality(auswirkungen) = 4),
    kategorien         text[]      NOT NULL CHECK (cardinality(kategorien) = 4),
    matrix             smallint[]  NOT NULL CHECK (cardinality(matrix) = 16 AND 1 <= ALL(matrix) AND 4 >= ALL(matrix)),
    akzeptanz_bis      smallint    NOT NULL DEFAULT 1 CHECK (akzeptanz_bis BETWEEN 1 AND 4),
    version            integer     NOT NULL DEFAULT 1,
    created_by         text        NOT NULL,
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- One assessed threat per target object (NULL = Informationsverbund).
CREATE TABLE risiko (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          text        NOT NULL,
    verbund_id         uuid        NOT NULL,
    zielobjekt_id      uuid,
    gefaehrdung        text        NOT NULL CHECK (char_length(gefaehrdung) BETWEEN 1 AND 200),
    titel              text        NOT NULL DEFAULT '' CHECK (char_length(titel) <= 300),
    beschreibung       text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 10000),
    grundwerte         text[]      NOT NULL DEFAULT '{}'
                       CHECK (grundwerte <@ ARRAY['vertraulichkeit', 'integritaet', 'verfuegbarkeit']::text[]),
    haeufigkeit        smallint    CHECK (haeufigkeit BETWEEN 1 AND 4),
    auswirkung         smallint    CHECK (auswirkung BETWEEN 1 AND 4),
    behandlung         text        NOT NULL DEFAULT 'offen'
                       CHECK (behandlung IN ('offen', 'vermeidung', 'reduktion', 'transfer', 'akzeptanz')),
    massnahmen         text        NOT NULL DEFAULT '' CHECK (char_length(massnahmen) <= 10000),
    anforderung_ids    uuid[]      NOT NULL DEFAULT '{}' CHECK (cardinality(anforderung_ids) <= 200),
    haeufigkeit_rest   smallint    CHECK (haeufigkeit_rest BETWEEN 1 AND 4),
    auswirkung_rest    smallint    CHECK (auswirkung_rest BETWEEN 1 AND 4),
    begruendung        text        NOT NULL DEFAULT '' CHECK (char_length(begruendung) <= 4000),
    verantwortlich     text        NOT NULL DEFAULT '' CHECK (char_length(verantwortlich) <= 200),
    termin             date,
    version            integer     NOT NULL DEFAULT 1,
    created_by         text        NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (tenant_id, verbund_id, zielobjekt_id, gefaehrdung),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE,
    -- Accepting or transferring a risk must be justified (200-3, Kap. 7).
    CHECK (behandlung NOT IN ('akzeptanz', 'transfer') OR char_length(begruendung) > 0)
);
CREATE INDEX risiko_verbund_idx ON risiko (tenant_id, verbund_id);

-- Target objects included in the risk analysis manually ("besondere
-- Einsatzbedingungen", 200-3 Kap. 3) or explicitly excluded.
CREATE TABLE risiko_objekt (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          text        NOT NULL,
    verbund_id         uuid        NOT NULL,
    zielobjekt_id      uuid        NOT NULL,
    erforderlich       boolean     NOT NULL,
    begruendung        text        NOT NULL CHECK (char_length(begruendung) BETWEEN 1 AND 4000),
    version            integer     NOT NULL DEFAULT 1,
    created_by         text        NOT NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, zielobjekt_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['risiko_einstellung', 'risiko', 'risiko_objekt'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE risiko_objekt;
DROP TABLE risiko;
DROP TABLE risiko_einstellung;
