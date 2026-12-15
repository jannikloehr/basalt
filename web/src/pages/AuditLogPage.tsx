import { locale } from "../i18n";
import { useTranslation } from "react-i18next";
import { Fragment, useMemo, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Group,
  ScrollArea,
  Select,
  Stack,
  Table,
  Text,
  Title,
  Tooltip,
} from "@mantine/core";
import {
  IconArrowBackUp,
  IconShieldCheck,
  IconShieldX,
} from "@tabler/icons-react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import {
  ACTION_LABELS,
  ENTITY_LABELS,
  FIELD_LABELS,
  canWrite,
  type ChainVerification,
  type ChangeEvent,
} from "../api";
import { useApi, useMe } from "../lib/context";
import {
  ActionBadge,
  ChangesTable,
  RestoreDialog,
} from "../components/History";
import { Fehler } from "../components/Fehler";
import { AuditZeitstempelAbschnitt } from "../components/AuditZeitstempel";

const PAGE = 50;

/** Calendar day of a timestamp (local time), to group the log by day. */
const tag = (at: string) => new Date(at).toDateString();

function objectName(e: ChangeEvent, all: ChangeEvent[]): string {
  const name = (e.snapshot?.name as string | undefined) ?? undefined;
  if (name) return name;
  if (e.bezeichnung) return e.bezeichnung;
  // Deleted objects have no snapshot; take the name from the "before" value.
  const fromChange = e.changes.find((c) => c.field === "name")?.before;
  if (typeof fromChange === "string") return fromChange;
  const other = all.find((x) => x.entityId === e.entityId && x.snapshot?.name);
  return (other?.snapshot?.name as string) ?? e.entityId.slice(0, 8);
}

export function AuditLogPage() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const [action, setAction] = useState<string | null>(null);
  const [actor, setActor] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<number | null>(null);
  const [verification, setVerification] = useState<ChainVerification | null>(
    null,
  );
  const [restoring, setRestoring] = useState<ChangeEvent | null>(null);

  const q = useInfiniteQuery({
    queryKey: ["audit", action, actor],
    queryFn: ({ pageParam }) =>
      api.audit({
        action: action ?? undefined,
        actor: actor ?? undefined,
        beforeId: pageParam,
        limit: PAGE,
      }),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) =>
      last.length === PAGE ? last[last.length - 1].id : undefined,
  });
  const events = useMemo(() => q.data?.pages.flat() ?? [], [q.data]);

  // Actor filter options from what has been loaded so far (plus current selection).
  const actors = useMemo(() => {
    const m = new Map(events.map((e) => [e.actor.sub, e.actor.name]));
    return [...m].map(([value, label]) => ({ value, label }));
  }, [events]);

  const verify = useMutation({
    mutationFn: api.verifyAudit,
    onSuccess: setVerification,
  });

  // Undelete: restore the last state before the deletion.
  const restore = useMutation({
    mutationFn: async ({ ev, reason }: { ev: ChangeEvent; reason: string }) => {
      const history = await api.verbundHistory(ev.entityId);
      const target = history.find((h) => h.restorable);
      if (!target) throw new Error("Kein wiederherstellbarer Stand gefunden");
      return api.restoreVerbund(ev.entityId, target.id, reason);
    },
    onSuccess: (v) => {
      setRestoring(null);
      qc.invalidateQueries({ queryKey: ["audit"] });
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      notifications.show({
        color: "green",
        message: `„${v.name}“ wiederhergestellt`,
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  return (
    <Stack>
      <Group justify="space-between">
        <Title order={1} size="h2">
          {t("Änderungsprotokoll")}
        </Title>
        <Group>
          {verification && (
            <Tooltip
              label={
                verification.valid
                  ? `${verification.events} Einträge, Hash-Kette lückenlos`
                  : `Manipulation ab Eintrag #${verification.firstBrokenId} erkannt`
              }
            >
              <Badge
                size="lg"
                color={verification.valid ? "green" : "red"}
                leftSection={
                  verification.valid ? (
                    <IconShieldCheck size={14} />
                  ) : (
                    <IconShieldX size={14} />
                  )
                }
              >
                {verification.valid
                  ? "Integrität bestätigt"
                  : "Integrität verletzt"}
              </Badge>
            </Tooltip>
          )}
          <Button
            variant="light"
            loading={verify.isPending}
            onClick={() => verify.mutate()}
          >
            {t("Integrität prüfen")}
          </Button>
        </Group>
      </Group>
      <Text size="sm" c="dimmed">
        {t(
          "Jede Änderung wird mit Benutzer, Zeitpunkt sowie Stand vorher und nachher protokolliert. Einträge können nicht geändert oder gelöscht werden.",
        )}
      </Text>
      <AuditZeitstempelAbschnitt />

      <Group>
        <Select
          placeholder={t("Alle Aktionen")}
          clearable
          data={Object.entries(ACTION_LABELS).map(([value, a]) => ({
            value,
            label: a.label,
          }))}
          value={action}
          onChange={setAction}
          w={200}
        />
        <Select
          placeholder={t("Alle Benutzer")}
          clearable
          searchable
          data={actors}
          value={actor}
          onChange={setActor}
          w={240}
        />
      </Group>

      {q.error && <Fehler error={q.error} />}

      <Card p={0} withBorder>
        <ScrollArea.Autosize mah="calc(100vh - 290px)" type="auto">
          <Table highlightOnHover stickyHeader fz="sm" verticalSpacing={4}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th w={90}>{t("Zeit")}</Table.Th>
                <Table.Th>{t("Benutzer")}</Table.Th>
                <Table.Th>{t("Aktion")}</Table.Th>
                <Table.Th>{t("Objekt")}</Table.Th>
                <Table.Th>{t("Felder")}</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {events.map((e, i) => (
                <Fragment key={e.id}>
                  {(i === 0 || tag(events[i - 1].at) !== tag(e.at)) && (
                    <Table.Tr>
                      <Table.Td
                        colSpan={6}
                        bg="var(--mantine-color-default-hover)"
                      >
                        <Text size="xs" fw={700}>
                          {new Date(e.at).toLocaleDateString(locale(), {
                            weekday: "long",
                            day: "numeric",
                            month: "long",
                            year: "numeric",
                          })}
                        </Text>
                      </Table.Td>
                    </Table.Tr>
                  )}
                  <Table.Tr
                    style={{ cursor: "pointer" }}
                    tabIndex={0}
                    aria-expanded={expanded === e.id}
                    onClick={() => setExpanded(expanded === e.id ? null : e.id)}
                    onKeyDown={(ev) => {
                      if (ev.key === "Enter" || ev.key === " ") {
                        ev.preventDefault();
                        setExpanded(expanded === e.id ? null : e.id);
                      }
                    }}
                  >
                    <Table.Td>
                      {new Date(e.at).toLocaleTimeString(locale(), {
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </Table.Td>
                    <Table.Td>{e.actor.name}</Table.Td>
                    <Table.Td>
                      <ActionBadge action={e.action} />
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{objectName(e, events)}</Text>
                      <Text size="xs" c="dimmed">
                        {ENTITY_LABELS[e.entityType] ?? e.entityType}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm" c="dimmed">
                        {e.action === "update" || e.action === "restore"
                          ? e.changes
                              .map((c) => FIELD_LABELS[c.field] ?? c.field)
                              .join(", ")
                          : ""}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      {e.action === "delete" && canWrite(me) && (
                        <Button
                          size="xs"
                          variant="subtle"
                          leftSection={<IconArrowBackUp size={14} />}
                          onClick={(ev) => {
                            ev.stopPropagation();
                            setRestoring(e);
                          }}
                        >
                          {t("Wiederherstellen")}
                        </Button>
                      )}
                    </Table.Td>
                  </Table.Tr>
                  {expanded === e.id && (
                    <Table.Tr>
                      <Table.Td colSpan={6}>
                        {e.reason && (
                          <Text size="sm">
                            {t("Begründung:")} {e.reason}
                          </Text>
                        )}
                        <ChangesTable changes={e.changes} />
                      </Table.Td>
                    </Table.Tr>
                  )}
                </Fragment>
              ))}
            </Table.Tbody>
          </Table>
          {!q.isLoading && events.length === 0 && (
            <Text c="dimmed" p="md">
              {t("Keine Einträge.")}
            </Text>
          )}
          {q.hasNextPage && (
            <Group justify="center" p="sm">
              <Button
                variant="default"
                size="xs"
                loading={q.isFetchingNextPage}
                onClick={() => q.fetchNextPage()}
              >
                {t("Ältere Einträge laden")}
              </Button>
            </Group>
          )}
        </ScrollArea.Autosize>
      </Card>

      <RestoreDialog
        event={restoring}
        pending={restore.isPending}
        onClose={() => setRestoring(null)}
        onConfirm={(reason) =>
          restoring && restore.mutate({ ev: restoring, reason })
        }
      />
    </Stack>
  );
}
