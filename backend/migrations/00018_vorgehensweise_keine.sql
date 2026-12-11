-- +goose Up
-- A Verbund may follow other frameworks only (NIS2, DORA, ISO 27001, TISAX):
-- then there is no IT-Grundschutz approach ("keine").
ALTER TABLE informationsverbund DROP CONSTRAINT informationsverbund_vorgehensweise_check;
ALTER TABLE informationsverbund ADD CONSTRAINT informationsverbund_vorgehensweise_check
    CHECK (vorgehensweise IN ('basis', 'standard', 'kern', 'keine'));

-- +goose Down
UPDATE informationsverbund SET vorgehensweise = 'standard' WHERE vorgehensweise = 'keine';
ALTER TABLE informationsverbund DROP CONSTRAINT informationsverbund_vorgehensweise_check;
ALTER TABLE informationsverbund ADD CONSTRAINT informationsverbund_vorgehensweise_check
    CHECK (vorgehensweise IN ('basis', 'standard', 'kern'));
