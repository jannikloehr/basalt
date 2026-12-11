-- +goose Up
-- Comments and questions on an object of a Verbund: the implementation of a
-- requirement (on a target object or the Verbund), a target object, a risk,
-- an audit checkpoint or the Verbund itself. Root comments can be resolved;
-- replies refer to their root. @username mentions are stored for the
-- "my tasks" list. Each target has its own foreign key, so comments go
-- with their object.
ALTER TABLE risiko ADD CONSTRAINT risiko_id_verbund UNIQUE (id, verbund_id);

CREATE TABLE kommentar (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      text        NOT NULL,
    verbund_id     uuid        NOT NULL,
    objekt         text        NOT NULL CHECK (objekt IN ('umsetzung', 'zielobjekt', 'risiko', 'pruefpunkt', 'verbund')),
    zielobjekt_id  uuid,
    anforderung_id uuid        REFERENCES anforderung (id) ON DELETE CASCADE,
    risiko_id      uuid,
    pruefpunkt_id  uuid        REFERENCES audit_pruefpunkt (id) ON DELETE CASCADE,
    antwort_auf    uuid        REFERENCES kommentar (id) ON DELETE CASCADE,
    text           text        NOT NULL CHECK (char_length(text) BETWEEN 1 AND 4000),
    erwaehnt       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(erwaehnt) <= 20),
    erledigt       boolean     NOT NULL DEFAULT false,
    erledigt_von   text        NOT NULL DEFAULT '',
    erledigt_am    timestamptz,
    autor          text        NOT NULL,
    autor_name     text        NOT NULL DEFAULT '',
    version        integer     NOT NULL DEFAULT 1,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (objekt <> 'umsetzung' OR anforderung_id IS NOT NULL),
    CHECK (objekt <> 'zielobjekt' OR zielobjekt_id IS NOT NULL),
    CHECK (objekt <> 'risiko' OR risiko_id IS NOT NULL),
    CHECK (objekt <> 'pruefpunkt' OR pruefpunkt_id IS NOT NULL),
    CHECK (antwort_auf IS NULL OR NOT erledigt),
    FOREIGN KEY (verbund_id, tenant_id) REFERENCES informationsverbund (id, tenant_id) ON DELETE CASCADE,
    FOREIGN KEY (zielobjekt_id, verbund_id) REFERENCES zielobjekt (id, verbund_id) ON DELETE CASCADE,
    FOREIGN KEY (risiko_id, verbund_id) REFERENCES risiko (id, verbund_id) ON DELETE CASCADE
);
CREATE INDEX kommentar_objekt_idx ON kommentar (tenant_id, verbund_id, objekt);
CREATE INDEX kommentar_erwaehnt_idx ON kommentar USING gin (erwaehnt);

ALTER TABLE kommentar ENABLE ROW LEVEL SECURITY;
ALTER TABLE kommentar FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON kommentar
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
GRANT SELECT, INSERT, UPDATE, DELETE ON kommentar TO grc_runtime;
CREATE TRIGGER kommentar_audit AFTER INSERT OR UPDATE OR DELETE ON kommentar FOR EACH ROW EXECUTE FUNCTION record_change();

-- +goose Down
DROP TABLE kommentar;
ALTER TABLE risiko DROP CONSTRAINT risiko_id_verbund;
