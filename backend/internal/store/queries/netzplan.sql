-- name: GetNetzplanLayout :one
SELECT * FROM netzplan_layout WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: InsertNetzplanLayout :one
INSERT INTO netzplan_layout (tenant_id, verbund_id, positionen, created_by)
VALUES (@tenant_id, @verbund_id, @positionen, @created_by)
RETURNING *;

-- name: UpdateNetzplanLayout :one
UPDATE netzplan_layout SET positionen = @positionen, created_by = @created_by, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id AND version = @version
RETURNING *;

-- name: DeleteNetzplanLayout :execrows
DELETE FROM netzplan_layout WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
