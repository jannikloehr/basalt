-- +goose Up
-- Audit preparation: an audit (internal, certification, surveillance ...)
-- of a Verbund with its checkpoints (requirement on a target object or the
-- Verbund), the result per checkpoint, finding and corrective action.
CREATE TABLE audit_vorhaben (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   text        NOT NULL,
    verbund_id  uuid        NOT NULL,
    titel       text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    art         text        NOT NULL DEFAULT 'intern'
                            CHECK (art IN ('intern', 'zertifizierung', 'ueberwachung', 'rezertifizierung', 'extern', 'lieferant')),
    katalog_id  uuid        REFERENCES katalog (id) ON DELETE SET NULL,
    beginn      date,
    ende        date,
    auditor     text        NOT NULL DEFAULT '' CHECK (char_length(auditor) <= 200),
    umfang      text        NOT NULL DEFAULT '' CHECK (char_length(umfang) <= 4000),
    status      text        NOT NULL DEFAULT 'planung'
                            CHECK (status IN ('planung', 'vorbereitung', 'durchfuehrung', 'abgeschlossen')),
    version     integer     NOT NULL DEFAULT 1,
    created_by  text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (ende IS NULL OR beginn IS NULL OR ende >= beginn),
    UNIQUE (id, tenant_id),
    UNIQUE (id, verbund_id),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE
);
CREATE INDEX audit_vorhaben_verbund_idx ON audit_vorhaben (tenant_id, verbund_id);

CREATE TABLE audit_pruefpunkt (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    audit_id       uuid        NOT NULL,
    verbund_id     uuid        NOT NULL,
    zielobjekt_id  uuid,                     -- NULL = Informationsverbund als Ganzes
    anforderung_id uuid        NOT NULL REFERENCES anforderung (id) ON DELETE CASCADE,
    stichprobe     boolean     NOT NULL DEFAULT false,
    ergebnis       text        NOT NULL DEFAULT 'offen'
                               CHECK (ergebnis IN ('offen', 'konform', 'hinweis', 'nebenabweichung', 'hauptabweichung', 'nicht_anwendbar')),
    feststellung   text        NOT NULL DEFAULT '' CHECK (char_length(feststellung) <= 10000),
    massnahme      text        NOT NULL DEFAULT '' CHECK (char_length(massnahme) <= 4000),
    verantwortlich text        NOT NULL DEFAULT '' CHECK (char_length(verantwortlich) <= 200),
    termin         date,
    version        integer     NOT NULL DEFAULT 1,
    updated_by     text        NOT NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    -- A deviation must be described.
    CHECK (ergebnis NOT IN ('nebenabweichung', 'hauptabweichung') OR char_length(feststellung) > 0),
    UNIQUE NULLS NOT DISTINCT (audit_id, zielobjekt_id, anforderung_id),
    FOREIGN KEY (audit_id, verbund_id) REFERENCES audit_vorhaben (id, verbund_id) ON DELETE CASCADE,
    FOREIGN KEY (audit_id, tenant_id) REFERENCES audit_vorhaben (id, tenant_id) ON DELETE CASCADE,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['audit_vorhaben', 'audit_pruefpunkt'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO grc_runtime', t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE audit_pruefpunkt;
DROP TABLE audit_vorhaben;
