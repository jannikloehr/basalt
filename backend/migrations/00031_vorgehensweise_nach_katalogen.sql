-- +goose Up
-- The approach after BSI 200-2 follows the assigned catalogs: "keine"
-- exactly when no IT-Grundschutz catalog (Kompendium, Grundschutz++,
-- Bausteine from verinice) is assigned. Earlier versions allowed both to
-- contradict each other (e.g. "Standard-Absicherung" for an ISO-only Verbund).
SELECT set_config('app.actor_sub', 'system:migration', true),
       set_config('app.actor_name', 'Migration: Vorgehensweise nach Katalogen', true),
       set_config('app.change_reason', 'Vorgehensweise an zugeordnete Kataloge angeglichen', true);
ALTER TABLE informationsverbund NO FORCE ROW LEVEL SECURITY;
ALTER TABLE verbund_katalog NO FORCE ROW LEVEL SECURITY;
ALTER TABLE change_event NO FORCE ROW LEVEL SECURITY;
UPDATE informationsverbund v
SET version = v.version + 1,
    vorgehensweise = CASE
        WHEN EXISTS (SELECT 1 FROM verbund_katalog vk JOIN katalog k ON k.id = vk.katalog_id
                     WHERE vk.verbund_id = v.id AND k.typ IN ('kompendium', 'grundschutz++', 'verinice'))
        THEN CASE WHEN v.vorgehensweise = 'keine' THEN 'standard' ELSE v.vorgehensweise END
        WHEN EXISTS (SELECT 1 FROM verbund_katalog vk WHERE vk.verbund_id = v.id)
        THEN 'keine'
        ELSE v.vorgehensweise
    END
WHERE v.vorgehensweise IS DISTINCT FROM CASE
        WHEN EXISTS (SELECT 1 FROM verbund_katalog vk JOIN katalog k ON k.id = vk.katalog_id
                     WHERE vk.verbund_id = v.id AND k.typ IN ('kompendium', 'grundschutz++', 'verinice'))
        THEN CASE WHEN v.vorgehensweise = 'keine' THEN 'standard' ELSE v.vorgehensweise END
        WHEN EXISTS (SELECT 1 FROM verbund_katalog vk WHERE vk.verbund_id = v.id)
        THEN 'keine'
        ELSE v.vorgehensweise
    END;
ALTER TABLE verbund_katalog FORCE ROW LEVEL SECURITY;
ALTER TABLE change_event FORCE ROW LEVEL SECURITY;
ALTER TABLE informationsverbund FORCE ROW LEVEL SECURITY;

-- +goose Down
SELECT 1;
