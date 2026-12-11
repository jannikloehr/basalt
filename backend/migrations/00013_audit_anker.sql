-- +goose Up
-- Kettenkopf des Änderungsprotokolls je Mandant für die externe Verankerung:
-- wird bei jedem neuen Ereignis per Trigger fortgeschrieben und regelmäßig
-- als Sicherheitsereignis ins Log (SIEM) gemeldet. Eine nachträglich neu
-- berechnete Kette weicht dann von den protokollierten Köpfen ab.
CREATE TABLE audit_kopf (
    tenant_id   text        PRIMARY KEY,
    letzte_id   bigint      NOT NULL,
    hash        bytea       NOT NULL,
    anzahl      bigint      NOT NULL,
    aktualisiert timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON audit_kopf FROM PUBLIC;
GRANT SELECT ON audit_kopf TO grc_runtime;

-- +goose StatementBegin
CREATE FUNCTION audit_kopf_fortschreiben() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    INSERT INTO audit_kopf (tenant_id, letzte_id, hash, anzahl)
    VALUES (NEW.tenant_id, NEW.id, NEW.hash, 1)
    ON CONFLICT (tenant_id) DO UPDATE
    SET letzte_id = EXCLUDED.letzte_id, hash = EXCLUDED.hash, anzahl = audit_kopf.anzahl + 1, aktualisiert = now()
    WHERE audit_kopf.letzte_id < EXCLUDED.letzte_id;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION audit_kopf_fortschreiben() FROM PUBLIC;
CREATE TRIGGER change_event_kopf AFTER INSERT ON change_event FOR EACH ROW EXECUTE FUNCTION audit_kopf_fortschreiben();

-- Bestand übernehmen (FORCE RLS ausnahmsweise aufheben, wie in 00004).
ALTER TABLE change_event NO FORCE ROW LEVEL SECURITY;
INSERT INTO audit_kopf (tenant_id, letzte_id, hash, anzahl)
SELECT DISTINCT ON (tenant_id) tenant_id, id, hash, count(*) OVER (PARTITION BY tenant_id)
FROM change_event ORDER BY tenant_id, id DESC;
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER change_event_kopf ON change_event;
DROP FUNCTION audit_kopf_fortschreiben();
DROP TABLE audit_kopf;
