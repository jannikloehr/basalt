-- +goose Up
-- Follow-up of audit findings (ISO/IEC 27001 10.2, BSI 200-2 Kap. 10):
-- a deviation gets a person in charge, its cause, the corrective action
-- with an implementation note, and is closed only after the audit side
-- has checked its effectiveness (not by the person who implemented it).
-- Columns on the checkpoint, so row level security (tenant, Verbund
-- access), change log and optimistic locking apply as before.
ALTER TABLE audit_pruefpunkt
    ADD COLUMN zugewiesen_an   text        NOT NULL DEFAULT '' CHECK (char_length(zugewiesen_an) <= 200),
    ADD COLUMN verfolgung      text        NOT NULL DEFAULT 'offen'
                               CHECK (verfolgung IN ('offen', 'in_umsetzung', 'umgesetzt', 'geschlossen')),
    ADD COLUMN ursache         text        NOT NULL DEFAULT '' CHECK (char_length(ursache) <= 4000),
    ADD COLUMN umsetzung_vermerk text      NOT NULL DEFAULT '' CHECK (char_length(umsetzung_vermerk) <= 4000),
    ADD COLUMN umgesetzt_von   text        NOT NULL DEFAULT '',
    ADD COLUMN umgesetzt_am    timestamptz,
    ADD COLUMN wirksamkeit     text        NOT NULL DEFAULT '' CHECK (char_length(wirksamkeit) <= 4000),
    ADD COLUMN geprueft_von    text        NOT NULL DEFAULT '',
    ADD COLUMN geprueft_am     timestamptz,
    -- Implemented means described; closed means checked by someone else.
    ADD CONSTRAINT verfolgung_umgesetzt CHECK (verfolgung NOT IN ('umgesetzt', 'geschlossen')
        OR (char_length(umsetzung_vermerk) > 0 AND umgesetzt_von <> '' AND umgesetzt_am IS NOT NULL)),
    ADD CONSTRAINT verfolgung_geschlossen CHECK (verfolgung <> 'geschlossen'
        OR (char_length(wirksamkeit) > 0 AND geprueft_von <> '' AND geprueft_am IS NOT NULL AND geprueft_von <> umgesetzt_von));

-- Open findings per person (tasks, reminders, calendar).
CREATE INDEX audit_pruefpunkt_zugewiesen ON audit_pruefpunkt (tenant_id, zugewiesen_an)
    WHERE zugewiesen_an <> '' AND verfolgung <> 'geschlossen';

-- +goose Down
DROP INDEX audit_pruefpunkt_zugewiesen;
ALTER TABLE audit_pruefpunkt
    DROP CONSTRAINT verfolgung_geschlossen,
    DROP CONSTRAINT verfolgung_umgesetzt,
    DROP COLUMN geprueft_am, DROP COLUMN geprueft_von, DROP COLUMN wirksamkeit,
    DROP COLUMN umgesetzt_am, DROP COLUMN umgesetzt_von, DROP COLUMN umsetzung_vermerk,
    DROP COLUMN ursache, DROP COLUMN verfolgung, DROP COLUMN zugewiesen_an;
