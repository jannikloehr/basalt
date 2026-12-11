import { locale } from "../i18n";
import { Trans, useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Badge,
  Button,
  Group,
  Modal,
  Stack,
  Table,
  Text,
  Textarea,
  Timeline,
} from "@mantine/core";
import { IconArrowBackUp } from "@tabler/icons-react";
import {
  ACTION_LABELS,
  FIELD_LABELS,
  type ChangeEvent,
  type FieldChange,
} from "../api";

export function formatValue(v: unknown): string {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "string") return v;
  return JSON.stringify(v);
}

export function ActionBadge({ action }: { action: ChangeEvent["action"] }) {
  const { t } = useTranslation();
  const a = ACTION_LABELS[action];
  return (
    <Badge color={a.color} variant="light">
      {t(a.label)}
    </Badge>
  );
}

export function ChangesTable({ changes }: { changes: FieldChange[] }) {
  const { t } = useTranslation();
  if (changes.length === 0) return null;
  return (
    <Table withTableBorder fz="sm" mt={4}>
      <Table.Thead>
        <Table.Tr>
          <Table.Th w={160}>{t("Feld")}</Table.Th>
          <Table.Th>{t("Vorher")}</Table.Th>
          <Table.Th>{t("Nachher")}</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {changes.map((c) => (
          <Table.Tr key={c.field}>
            <Table.Td>{FIELD_LABELS[c.field] ?? c.field}</Table.Td>
            <Table.Td className="diff-alt" style={{ whiteSpace: "pre-wrap" }}>
              {formatValue(c.before)}
            </Table.Td>
            <Table.Td className="diff-neu" style={{ whiteSpace: "pre-wrap" }}>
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
  const { t } = useTranslation();
  const [reason, setReason] = useState("");
  return (
    <Modal
      opened={!!event}
      onClose={onClose}
      title={t("Stand wiederherstellen")}
    >
      {event && (
        <Stack>
          <Text size="sm">
            {event.action === "delete" ? (
              <>
                <Trans
                  i18nKey="Das am <b>{{zeit}}</b> von {{name}} gelöschte Objekt wird mit seinem letzten Stand und seiner ursprünglichen ID wiederhergestellt."
                  values={{
                    zeit: new Date(event.at).toLocaleString(locale()),
                    name: event.actor.name,
                  }}
                  components={{ b: <b /> }}
                />
              </>
            ) : (
              <>
                <Trans
                  i18nKey="Der Stand vom <b>{{zeit}}</b> ({{name}}) wird als neue Version wiederhergestellt."
                  values={{
                    zeit: new Date(event.at).toLocaleString(locale()),
                    name: event.actor.name,
                  }}
                  components={{ b: <b /> }}
                />
              </>
            )}{" "}
            {t("Die bisherige Historie bleibt vollständig erhalten.")}
          </Text>
          <Textarea
            label={t("Begründung")}
            description={t("Wird im Änderungsprotokoll gespeichert")}
            value={reason}
            onChange={(e) => setReason(e.currentTarget.value)}
            maxLength={1000}
            autosize
            minRows={2}
            data-autofocus
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              {t("Abbrechen")}
            </Button>
            <Button
              leftSection={<IconArrowBackUp size={16} />}
              loading={pending}
              onClick={() => onConfirm(reason)}
            >
              {t("Wiederherstellen")}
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
  const { t } = useTranslation();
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
                  {t("Version")} {e.entityVersion}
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
            {e.actor.name} · {new Date(e.at).toLocaleString(locale())}
          </Text>
          {e.reason && (
            <Text size="sm" fs="italic">
              {t("Begründung:")} {e.reason}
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
              {t("Diesen Stand wiederherstellen")}
            </Button>
          )}
        </Timeline.Item>
      ))}
    </Timeline>
  );
}
