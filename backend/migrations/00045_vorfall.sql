-- +goose Up
-- Security incidents of the organisation (tenant), with the reporting
-- obligations of NIS2 Art. 23 / § 32 BSIG for wichtige and besonders
-- wichtige Einrichtungen: frühe Erstmeldung (24 h) and Meldung (72 h)
-- after becoming aware of a significant incident, Abschlussmeldung one
-- month after the Meldung (or a Fortschrittsmeldung while ongoing).
-- Optionally the GDPR Art. 33 notification (72 h).
CREATE TABLE vorfall (
    id                    uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             text        NOT NULL,
    titel                 text        NOT NULL CHECK (char_length(titel) BETWEEN 1 AND 200),
    beschreibung          text        NOT NULL DEFAULT '' CHECK (char_length(beschreibung) <= 10000),
    kategorie             text        NOT NULL DEFAULT 'sonstiges'
                          CHECK (kategorie IN ('schadsoftware', 'angriff', 'datenabfluss', 'ausfall', 'fehlbedienung', 'physisch', 'dienstleister', 'sonstiges')),
    grundwerte            text[]      NOT NULL DEFAULT '{}'
                          CHECK (grundwerte <@ ARRAY['vertraulichkeit', 'integritaet', 'verfuegbarkeit']),
    entdeckt_am           timestamptz NOT NULL,
    -- Significance (§ 2 Nr. 11 BSIG / Art. 23(3) NIS2): a reasoned decision.
    -- NULL = not decided yet. kenntnis_am: becoming aware of the
    -- significant incident, start of the 24/72 h periods.
    erheblich             boolean,
    erheblich_begruendung text        NOT NULL DEFAULT '' CHECK (char_length(erheblich_begruendung) <= 4000),
    erheblich_von         text        NOT NULL DEFAULT '',
    kenntnis_am           timestamptz,
    rechtswidrig_verdacht boolean     NOT NULL DEFAULT false,  -- for the frühe Erstmeldung
    grenzueberschreitend  boolean     NOT NULL DEFAULT false,
    personenbezogen       boolean     NOT NULL DEFAULT false,  -- GDPR Art. 33 may apply
    schweregrad           text        NOT NULL DEFAULT '' CHECK (schweregrad IN ('', 'gering', 'mittel', 'hoch', 'kritisch')),
    auswirkungen          text        NOT NULL DEFAULT '' CHECK (char_length(auswirkungen) <= 4000),
    indikatoren           text        NOT NULL DEFAULT '' CHECK (char_length(indikatoren) <= 4000), -- indicators of compromise
    ursache               text        NOT NULL DEFAULT '' CHECK (char_length(ursache) <= 4000),
    massnahmen            text        NOT NULL DEFAULT '' CHECK (char_length(massnahmen) <= 4000),
    lessons_learned       text        NOT NULL DEFAULT '' CHECK (char_length(lessons_learned) <= 4000),
    status                text        NOT NULL DEFAULT 'offen' CHECK (status IN ('offen', 'in_bearbeitung', 'abgeschlossen')),
    abgeschlossen_am      timestamptz,
    zustaendig            text        NOT NULL DEFAULT '' CHECK (char_length(zustaendig) <= 200),
    version               integer     NOT NULL DEFAULT 1,
    created_by            text        NOT NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CHECK (erheblich IS NOT TRUE OR (kenntnis_am IS NOT NULL AND char_length(erheblich_begruendung) > 0 AND erheblich_von <> '')),
    CHECK (status <> 'abgeschlossen' OR abgeschlossen_am IS NOT NULL),
    UNIQUE (id, tenant_id)
);
CREATE INDEX vorfall_tenant_idx ON vorfall (tenant_id, created_at DESC);

-- Affected Informationsverbünde and target objects; visible only with
-- access to the Verbund (restricted Verbünde keep their names).
CREATE TABLE vorfall_bezug (
    id            uuid  PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     text  NOT NULL,
    vorfall_id    uuid  NOT NULL,
    verbund_id    uuid  NOT NULL,
    zielobjekt_id uuid,
    FOREIGN KEY (vorfall_id, tenant_id) REFERENCES vorfall (id, tenant_id) ON DELETE CASCADE,
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE,
    UNIQUE NULLS NOT DISTINCT (vorfall_id, verbund_id, zielobjekt_id)
);

-- Reports sent to the authority (or the data protection authority):
-- what was reported when, append-only.
CREATE TABLE vorfall_meldung (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       text        NOT NULL,
    vorfall_id      uuid        NOT NULL,
    art             text        NOT NULL CHECK (art IN ('fruehe_erstmeldung', 'meldung', 'zwischenmeldung', 'fortschrittsmeldung', 'abschlussmeldung', 'dsgvo')),
    uebermittelt_am timestamptz NOT NULL,
    uebermittelt_von text       NOT NULL,
    empfaenger      text        NOT NULL DEFAULT '' CHECK (char_length(empfaenger) <= 200),
    aktenzeichen    text        NOT NULL DEFAULT '' CHECK (char_length(aktenzeichen) <= 200),
    inhalt          text        NOT NULL DEFAULT '' CHECK (char_length(inhalt) <= 20000),
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (vorfall_id, tenant_id) REFERENCES vorfall (id, tenant_id) ON DELETE RESTRICT
);
CREATE INDEX vorfall_meldung_vorfall_idx ON vorfall_meldung (tenant_id, vorfall_id, uebermittelt_am);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['vorfall', 'vorfall_bezug', 'vorfall_meldung'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true))
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true))$p$, t);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_change()', t || '_audit', t);
        -- Default privileges (00004) grant everything; set them explicitly.
        EXECUTE format('REVOKE ALL ON %I FROM grc_runtime', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
GRANT SELECT, INSERT, UPDATE ON vorfall TO grc_runtime;           -- incidents are documented, not deleted
GRANT SELECT, INSERT, DELETE ON vorfall_bezug TO grc_runtime;
GRANT SELECT, INSERT ON vorfall_meldung TO grc_runtime;           -- sent reports stay as sent
CREATE POLICY verbund_lesen ON vorfall_bezug AS RESTRICTIVE FOR SELECT USING (verbund_sichtbar(verbund_id));
CREATE POLICY verbund_einfuegen ON vorfall_bezug AS RESTRICTIVE FOR INSERT WITH CHECK (verbund_schreibbar(verbund_id));
CREATE POLICY verbund_loeschen ON vorfall_bezug AS RESTRICTIVE FOR DELETE USING (verbund_schreibbar(verbund_id));

-- +goose Down
DROP TABLE vorfall_meldung;
DROP TABLE vorfall_bezug;
DROP TABLE vorfall;
