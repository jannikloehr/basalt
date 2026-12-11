-- +goose Up
-- Modellierung und IT-Grundschutz-Check (BSI 200-2 Kap. 8.3/8.4).
-- The modelling itself is computed from rules (internal/modellierung); only
-- user decisions are stored: exceptions and the implementation status.

-- Catalog types are open (C5, AIC4, DORA, TISAX, own catalogs, …).
ALTER TABLE katalog DROP CONSTRAINT katalog_typ_check;
ALTER TABLE katalog ADD CONSTRAINT katalog_typ_check CHECK (typ ~ '^[a-z0-9][a-z0-9+._-]{0,39}$');

-- Catalogs a Verbund is modelled against (several at once, e.g. GS++ + C5 + AIC4).
-- No row = current Grundschutz++ (default).
CREATE TABLE verbund_katalog (
    tenant_id  text        NOT NULL,
    verbund_id uuid        NOT NULL,
    katalog_id uuid        NOT NULL REFERENCES katalog (id) ON DELETE CASCADE,
    created_by text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    id         uuid        NOT NULL DEFAULT gen_random_uuid(),
    PRIMARY KEY (tenant_id, verbund_id, katalog_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);

CREATE TABLE modellierung_ausnahme (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid,                     -- NULL = Informationsverbund als Ganzes
    anforderung_id uuid        NOT NULL REFERENCES anforderung (id) ON DELETE CASCADE,
    art            text        NOT NULL CHECK (art IN ('ausgeschlossen', 'hinzugefuegt')),
    begruendung    text        NOT NULL CHECK (char_length(begruendung) BETWEEN 1 AND 4000),
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (tenant_id, verbund_id, zielobjekt_id, anforderung_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

CREATE TABLE umsetzung (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid,                     -- NULL = Informationsverbund als Ganzes
    anforderung_id uuid        NOT NULL REFERENCES anforderung (id) ON DELETE CASCADE,
    status         text        NOT NULL DEFAULT 'offen'
                               CHECK (status IN ('offen', 'ja', 'teilweise', 'nein', 'entbehrlich')),
    beschreibung   text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 10000),
    verantwortlich text        NOT NULL DEFAULT '' CHECK (char_length(verantwortlich) <= 200),
    termin         date,
    begruendung    text        NOT NULL DEFAULT '' CHECK (char_length(begruendung) <= 4000),
    geprueft_am    date,
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    -- BSI: "entbehrlich" requires a justification.
    CHECK (status <> 'entbehrlich' OR char_length(begruendung) > 0),
    UNIQUE NULLS NOT DISTINCT (tenant_id, verbund_id, zielobjekt_id, anforderung_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE RESTRICT,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);
CREATE INDEX umsetzung_verbund_idx ON umsetzung (tenant_id, verbund_id);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['verbund_katalog', 'modellierung_ausnahme', 'umsetzung'] LOOP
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
DROP TABLE umsetzung;
DROP TABLE modellierung_ausnahme;
DROP TABLE verbund_katalog;
