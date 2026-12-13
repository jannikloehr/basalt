
-- name: AnforderungsNamen :many
-- Labels for the change log (requirements are visible per RLS).
SELECT a.id, a.kennung, a.titel FROM anforderung a WHERE a.id = ANY(@ids::uuid[]);

-- name: ZielobjektNamen :many
SELECT z.id, z.kuerzel, z.name FROM zielobjekt z WHERE z.tenant_id = @tenant_id AND z.id = ANY(@ids::uuid[]);

-- name: KatalogNamen :many
SELECT k.id, k.titel FROM katalog k WHERE k.id = ANY(@ids::uuid[]);
