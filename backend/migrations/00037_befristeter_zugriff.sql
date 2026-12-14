-- +goose Up
-- Time-limited access per Verbund (e.g. an external auditor until a
-- date). Expired entries stay for the record but grant nothing – enforced
-- in the row-level security of every Verbund table, not only in the UI.
ALTER TABLE verbund_berechtigung ADD COLUMN gueltig_bis date;
ALTER TABLE verbund_gruppe_berechtigung ADD COLUMN gueltig_bis date;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION meine_verbund_rechte() RETURNS TABLE (verbund_id uuid, zugriff text, regelwerke text[])
LANGUAGE sql STABLE AS $$
    SELECT b.verbund_id, b.zugriff, b.regelwerke FROM verbund_berechtigung b
    WHERE b.username = coalesce(current_setting('app.username', true), '')
      AND (b.gueltig_bis IS NULL OR b.gueltig_bis >= current_date)
    UNION ALL
    SELECT g.verbund_id, g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
    JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
    WHERE m.username = coalesce(current_setting('app.username', true), '')
      AND (g.gueltig_bis IS NULL OR g.gueltig_bis >= current_date)
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION meine_verbund_rechte() RETURNS TABLE (verbund_id uuid, zugriff text, regelwerke text[])
LANGUAGE sql STABLE AS $$
    SELECT b.verbund_id, b.zugriff, b.regelwerke FROM verbund_berechtigung b
    WHERE b.username = coalesce(current_setting('app.username', true), '')
    UNION ALL
    SELECT g.verbund_id, g.zugriff, g.regelwerke FROM verbund_gruppe_berechtigung g
    JOIN gruppe_mitglied m ON m.tenant_id = g.tenant_id AND m.gruppe_id = g.gruppe_id
    WHERE m.username = coalesce(current_setting('app.username', true), '')
$$;
-- +goose StatementEnd
ALTER TABLE verbund_gruppe_berechtigung DROP COLUMN gueltig_bis;
ALTER TABLE verbund_berechtigung DROP COLUMN gueltig_bis;
