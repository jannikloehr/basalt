import { useState } from "react";
import { Badge, Button, Group, Modal, Stack, Table, Text, Textarea, Timeline } from "@mantine/core";
import { IconArrowBackUp } from "@tabler/icons-react";
import { ACTION_LABELS, FIELD_LABELS, type ChangeEvent, type FieldChange } from "../api";

export function formatValue(v: unknown): string {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "string") return v;
  return JSON.stringify(v);
}

export function ActionBadge({ action }: { action: ChangeEvent["action"] }) {
  const a = ACTION_LABELS[action];
  return (
    <Badge color={a.color} variant="light">
      {a.label}
    </Badge>
  );
}

export function ChangesTable({ changes }: { changes: FieldChange[] }) {
  if (changes.length === 0) return null;
  return (
    <Table withTableBorder fz="sm" mt={4}>
      <Table.Thead>
        <Table.Tr>
          <Table.Th w={160}>Feld</Table.Th>
          <Table.Th>Vorher</Table.Th>
          <Table.Th>Nachher</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {changes.map((c) => (
          <Table.Tr key={c.field}>
            <Table.Td>{FIELD_LABELS[c.field] ?? c.field}</Table.Td>
            <Table.Td c="red.7" style={{ whiteSpace: "pre-wrap" }}>
              {formatValue(c.before)}
            </Table.Td>
            <Table.Td c="green.8" style={{ whiteSpace: "pre-wrap" }}>
              {formatValue(c.after)}
            </Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}

/** Asks for an optional justification before restoring a state. */
export function RestoreDialog({
  event,
  pending,
  onClose,
  onConfirm,
}: {
  event: ChangeEvent | null;
  pending: boolean;
  onClose: () => void;
  onConfirm: (reason: string) => void;
}) {
  const [reason, setReason] = useState("");
  return (
    <Modal opened={!!event} onClose={onClose} title="Stand wiederherstellen">
      {event && (
        <Stack>
          <Text size="sm">
            {event.action === "delete" ? (
              <>
                Das am <b>{new Date(event.at).toLocaleString("de-DE")}</b> von {event.actor.name} gelöschte Objekt wird
                mit seinem letzten Stand und seiner ursprünglichen ID wiederhergestellt.
              </>
            ) : (
              <>
                Der Stand vom <b>{new Date(event.at).toLocaleString("de-DE")}</b> ({event.actor.name}) wird als neue
                Version wiederhergestellt.
              </>
            )}{" "}
            Die bisherige Historie bleibt vollständig erhalten.
          </Text>
          <Textarea
            label="Begründung"
            description="Wird im Änderungsprotokoll gespeichert"
            value={reason}
            onChange={(e) => setReason(e.currentTarget.value)}
            maxLength={1000}
            autosize
            minRows={2}
            data-autofocus
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              Abbrechen
            </Button>
            <Button leftSection={<IconArrowBackUp size={16} />} loading={pending} onClick={() => onConfirm(reason)}>
              Wiederherstellen
            </Button>
          </Group>
        </Stack>
      )}
    </Modal>
  );
}

/** Version history of one object, newest first. */
export function HistoryTimeline({
  events,
  canRestore,
  onRestore,
}: {
  events: ChangeEvent[];
  canRestore: boolean;
  onRestore: (e: ChangeEvent) => void;
}) {
  return (
    <Timeline bulletSize={14} lineWidth={2} active={events.length}>
      {events.map((e, i) => (
        <Timeline.Item
          key={e.id}
          title={
            <Group gap="xs">
              <ActionBadge action={e.action} />
              {e.entityVersion !== null && e.action !== "delete" && (
                <Text size="sm" c="dimmed">
                  Version {e.entityVersion}
                </Text>
              )}
              {i === 0 && e.action !== "delete" && (
                <Badge size="xs" variant="outline">
                  aktuell
                </Badge>
              )}
            </Group>
          }
        >
          <Text size="sm">
            {e.actor.name} · {new Date(e.at).toLocaleString("de-DE")}
          </Text>
          {e.reason && (
            <Text size="sm" fs="italic">
              Begründung: {e.reason}
            </Text>
          )}
          {e.action !== "create" && <ChangesTable changes={e.changes} />}
          {canRestore && e.restorable && i > 0 && (
            <Button
              size="xs"
              variant="subtle"
              mt={4}
              leftSection={<IconArrowBackUp size={14} />}
              onClick={() => onRestore(e)}
            >
              Diesen Stand wiederherstellen
            </Button>
          )}
        </Timeline.Item>
      ))}
    </Timeline>
  );
}
