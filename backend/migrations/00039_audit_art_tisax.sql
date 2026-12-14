-- +goose Up
-- TISAX assessment as a kind of audit: its date then appears in the
-- portfolio, the calendar export and the reminders like any audit.
ALTER TABLE audit_vorhaben DROP CONSTRAINT audit_vorhaben_art_check;
ALTER TABLE audit_vorhaben ADD CONSTRAINT audit_vorhaben_art_check
    CHECK (art IN ('intern', 'zertifizierung', 'ueberwachung', 'rezertifizierung', 'extern', 'lieferant', 'tisax'));

-- +goose Down
UPDATE audit_vorhaben SET art = 'extern' WHERE art = 'tisax';
ALTER TABLE audit_vorhaben DROP CONSTRAINT audit_vorhaben_art_check;
ALTER TABLE audit_vorhaben ADD CONSTRAINT audit_vorhaben_art_check
    CHECK (art IN ('intern', 'zertifizierung', 'ueberwachung', 'rezertifizierung', 'extern', 'lieferant'));
