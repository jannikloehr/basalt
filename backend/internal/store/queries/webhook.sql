-- name: ListWebhooks :many
SELECT w.id, w.name, w.url, w.ereignisse, w.aktiv, w.version, w.created_by, w.created_at, w.updated_at, w.format,
       z.fehler, z.letzter_fehler, z.letzter_versuch, z.letzte_zustellung
FROM webhook w JOIN webhook_zustellung z ON z.webhook_id = w.id
WHERE w.tenant_id = @tenant_id ORDER BY w.created_at;

-- name: GetWebhook :one
SELECT w.id, w.name, w.url, w.ereignisse, w.aktiv, w.version, w.created_by, w.created_at, w.updated_at, w.format,
       z.fehler, z.letzter_fehler, z.letzter_versuch, z.letzte_zustellung
FROM webhook w JOIN webhook_zustellung z ON z.webhook_id = w.id
WHERE w.tenant_id = @tenant_id AND w.id = @id;

-- name: CreateWebhook :one
INSERT INTO webhook (tenant_id, name, url, ereignisse, format, created_by)
VALUES (@tenant_id, @name, @url, @ereignisse, @format, @created_by)
RETURNING id;

-- name: CreateWebhookZustellung :exec
-- The cursor starts at the current end of the change log: no history.
INSERT INTO webhook_zustellung (webhook_id, tenant_id, geheimnis, cursor)
VALUES (@webhook_id, @tenant_id, @geheimnis,
        coalesce((SELECT max(id) FROM change_event WHERE tenant_id = @tenant_id), 0));

-- name: UpdateWebhook :execrows
UPDATE webhook SET name = @name, url = @url, ereignisse = @ereignisse, aktiv = @aktiv, format = @format,
       version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND version = @version;

-- name: WebhookFehlerZuruecksetzen :exec
UPDATE webhook_zustellung SET fehler = 0, letzter_fehler = '' WHERE tenant_id = @tenant_id AND webhook_id = @webhook_id;

-- name: DeleteWebhook :execrows
DELETE FROM webhook WHERE tenant_id = @tenant_id AND id = @id;

-- name: WebhookMandanten :many
SELECT webhook_mandanten()::text AS tenant_id;

-- name: AktiveWebhooks :many
SELECT w.id, w.url, w.ereignisse, w.format, z.geheimnis, z.cursor, z.fehler, z.letzter_versuch
FROM webhook w JOIN webhook_zustellung z ON z.webhook_id = w.id
WHERE w.tenant_id = @tenant_id AND w.aktiv;

-- name: WebhookGeheimnis :one
SELECT z.geheimnis FROM webhook_zustellung z WHERE z.tenant_id = @tenant_id AND z.webhook_id = @webhook_id;

-- name: WebhookEreignisse :many
-- Thin events after the cursor, with the Verbund they belong to.
SELECT e.id, e.entity_type, e.entity_id, e.action, e.occurred_at,
       (CASE WHEN e.entity_type = 'informationsverbund' THEN e.entity_id::text
             ELSE coalesce(e.after->>'verbund_id', e.before->>'verbund_id') END)::uuid AS verbund_id,
       (CASE WHEN e.entity_type = 'informationsverbund' AND e.action = 'delete'
             THEN coalesce((e.before->>'zugriff_beschraenkt')::boolean, true)
             WHEN e.entity_type = 'informationsverbund' OR e.after ? 'verbund_id' OR e.before ? 'verbund_id'
             THEN NOT verbund_sichtbar((CASE WHEN e.entity_type = 'informationsverbund' THEN e.entity_id::text
                                             ELSE coalesce(e.after->>'verbund_id', e.before->>'verbund_id') END)::uuid)
             ELSE true END)::boolean AS verborgen
FROM change_event e
WHERE e.tenant_id = @tenant_id AND e.id > @cursor
ORDER BY e.id LIMIT @anzahl;

-- name: WebhookZugestellt :exec
-- Only forward: a run that read an older cursor cannot move it back.
UPDATE webhook_zustellung SET cursor = greatest(cursor, @cursor), fehler = 0, letzter_fehler = '',
       letzter_versuch = now(), letzte_zustellung = CASE WHEN @gesendet::boolean THEN now() ELSE letzte_zustellung END
WHERE tenant_id = @tenant_id AND webhook_id = @webhook_id;

-- name: WebhookFehlgeschlagen :one
UPDATE webhook_zustellung SET fehler = fehler + 1, letzter_fehler = @letzter_fehler, letzter_versuch = now()
WHERE tenant_id = @tenant_id AND webhook_id = @webhook_id
RETURNING fehler;

-- name: WebhookAbschalten :exec
UPDATE webhook SET aktiv = false, version = version + 1, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- name: AnzahlWebhooks :one
SELECT count(*) FROM webhook WHERE tenant_id = @tenant_id;

-- name: ChangeEventSperre :exec
-- The same lock record_change takes: no change event of the tenant is
-- pending while the start cursor is read.
SELECT pg_advisory_xact_lock(hashtextextended('change_event:' || @tenant_id::text, 0));
