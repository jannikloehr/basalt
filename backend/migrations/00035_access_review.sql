-- +goose Up
-- Access Reviews (Rezertifizierung der Zugriffe; ISO/IEC 27001 Anhang A
-- "Zugangsrechte", BSI ORP.4): a snapshot of who may do what in a tenant,
-- each entry confirmed or revoked by a reviewer other than the person.
CREATE TABLE access_review (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        text        NOT NULL,
    titel            text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    quelle           text        NOT NULL CHECK (quelle IN ('keycloak', 'anmeldung')),
    status           text        NOT NULL DEFAULT 'offen' CHECK (status IN ('offen', 'abgeschlossen')),
    faellig_am       date,
    intervall_monate integer     NOT NULL DEFAULT 6 CHECK (intervall_monate BETWEEN 1 AND 24),
    version          integer     NOT NULL DEFAULT 1,
    created_by       text        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    abgeschlossen_von text       NOT NULL DEFAULT '',
    abgeschlossen_am timestamptz,
    UNIQUE (id, tenant_id)
);
CREATE INDEX access_review_tenant_idx ON access_review (tenant_id, created_at DESC);

CREATE TABLE access_review_eintrag (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text        NOT NULL,
    review_id     uuid        NOT NULL,
    username      text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 200),
    name          text        NOT NULL DEFAULT '' CHECK (char_length(name) <= 200),
    art           text        NOT NULL CHECK (art IN ('rolle', 'gruppe', 'verbund')),
    gegenstand    text        NOT NULL CHECK (char_length(gegenstand) <= 300),
    detail        text        NOT NULL DEFAULT '' CHECK (char_length(detail) <= 500),
    herkunft      text        NOT NULL DEFAULT '' CHECK (char_length(herkunft) <= 300),
    verwaltung    text        NOT NULL CHECK (verwaltung IN ('keycloak', 'basalt')),
    schluessel    text        NOT NULL CHECK (char_length(schluessel) <= 300),
    entscheidung  text        CHECK (entscheidung IN ('bestaetigt', 'entziehen')),
    kommentar     text        NOT NULL DEFAULT '' CHECK (char_length(kommentar) <= 2000),
    entzug        text        CHECK (entzug IN ('erledigt', 'angefordert')),
    entschieden_von text      NOT NULL DEFAULT '',
    entschieden_am timestamptz,
    version       integer     NOT NULL DEFAULT 1,
    UNIQUE (review_id, schluessel),
    FOREIGN KEY (review_id, tenant_id) REFERENCES access_review (id, tenant_id) ON DELETE CASCADE
);
CREATE INDEX access_review_eintrag_review_idx ON access_review_eintrag (tenant_id, review_id);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['access_review', 'access_review_eintrag'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE ON %I TO grc_runtime', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE access_review_eintrag;
DROP TABLE access_review;
