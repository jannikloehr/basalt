import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  ActionIcon,
  Button,
  Card,
  Group,
  MultiSelect,
  SegmentedControl,
  Select,
  Stack,
  Switch,
  Table,
  Badge,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconTrash, IconUser, IconUsersGroup } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { REGELWERKE, type Regelwerk } from "../api";
import { useApi } from "../lib/context";
import { useBenutzer } from "./Zuweisung";
import { Fehler } from "./Fehler";
import { REGELWERK_NAMEN } from "./rollen";

type Zugriff = "lesen" | "bearbeiten";
/** One access entry: a person (p:username) or a group (g:id). */
type Eintrag = {
  key: string;
  zugriff: Zugriff;
  regelwerke: Regelwerk[];
  /** Last day of access (YYYY-MM-DD); null = unlimited. */
  gueltigBis: string | null;
};

const heute = () => new Date().toLocaleDateString("sv-SE"); // local YYYY-MM-DD
const abgelaufen = (bis: string | null) => !!bis && bis < heute();

/** Who may see and edit this Verbund (ISB/administration maintain it):
 * people and groups, each optionally limited to frameworks. */
export function ZugriffKarte({
  vid,
  editable,
}: {
  vid: string;
  editable: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["verbuende", vid, "zugriff"],
    queryFn: () => api.verbundZugriff(vid),
  });
  const gq = useQuery({ queryKey: ["gruppen"], queryFn: api.gruppen });
  const { liste, name } = useBenutzer();
  const [beschraenkt, setBeschraenkt] = useState(false);
  const [eintraege, setEintraege] = useState<Eintrag[]>([]);
  const [neu, setNeu] = useState<string | null>(null);
  const ausServer = () =>
    q.data
      ? [
          ...q.data.personen.map((p) => ({
            key: `p:${p.username}`,
            zugriff: p.zugriff,
            regelwerke: p.regelwerke,
            gueltigBis: p.gueltigBis,
          })),
          ...q.data.gruppen.map((g) => ({
            key: `g:${g.gruppeId}`,
            zugriff: g.zugriff,
            regelwerke: g.regelwerke,
            gueltigBis: g.gueltigBis,
          })),
        ]
      : [];
  useEffect(() => {
    if (!q.data) return;
    setBeschraenkt(q.data.beschraenkt);
    setEintraege(ausServer());
  }, [q.data]); // eslint-disable-line react-hooks/exhaustive-deps
  const speichern = useMutation({
    mutationFn: () =>
      api.setVerbundZugriff(vid, {
        beschraenkt,
        personen: eintraege
          .filter((e) => e.key.startsWith("p:"))
          .map((e) => ({
            username: e.key.slice(2),
            zugriff: e.zugriff,
            regelwerke: e.regelwerke,
            gueltigBis: e.gueltigBis,
          })),
        gruppen: eintraege
          .filter((e) => e.key.startsWith("g:"))
          .map((e) => ({
            gruppeId: e.key.slice(2),
            zugriff: e.zugriff,
            regelwerke: e.regelwerke,
            gueltigBis: e.gueltigBis,
          })),
      }),
    onSuccess: (z) => {
      qc.setQueryData(["verbuende", vid, "zugriff"], z);
      void qc.invalidateQueries({ queryKey: ["verbuende"] });
      notifications.show({ color: "green", message: t("Zugriff gespeichert") });
    },
  });
  if (q.error) return <Fehler kompakt error={q.error} />;
  if (!q.data) return null;
  const geaendert =
    beschraenkt !== q.data.beschraenkt ||
    JSON.stringify(eintraege) !== JSON.stringify(ausServer());
  const gruppenName = (id: string) =>
    gq.data?.find((g) => g.id === id)?.name ??
    q.data.gruppen.find((g) => g.gruppeId === id)?.name ??
    id;
  const anzeige = (key: string) =>
    key.startsWith("g:") ? gruppenName(key.slice(2)) : name(key.slice(2));
  const vergeben = new Set(eintraege.map((e) => e.key));
  const auswahl = [
    {
      group: t("Gruppen"),
      items: (gq.data ?? [])
        .filter((g) => !vergeben.has(`g:${g.id}`))
        .map((g) => ({ value: `g:${g.id}`, label: g.name })),
    },
    {
      group: t("Personen"),
      items: liste
        .filter((b) => !vergeben.has(`p:${b.username}`))
        .filter((b) => !b.alleVerbuende)
        .map((b) => ({
          value: `p:${b.username}`,
          label: `${b.name || b.username} (${b.username})`,
        })),
    },
  ];
  const regelwerkDaten = REGELWERKE.map((r) => ({
    value: r,
    label: t(REGELWERK_NAMEN[r]),
  }));
  const aendern = (key: string, x: Partial<Eintrag>) =>
    setEintraege((l) => l.map((e) => (e.key === key ? { ...e, ...x } : e)));

  return (
    <Card mt="lg">
      <Stack gap="sm">
        <Title order={2} size="h4">
          {t("Zugriff")}
        </Title>
        <Switch
          label={t("Zugriff beschränken")}
          description={t(
            "Aus: alle Personen des Mandanten sehen den Verbund (nach ihrer Rolle). An: nur die hier eingetragenen Personen und Gruppen sowie ISB, Administration und Auditoren.",
          )}
          checked={beschraenkt}
          disabled={!editable}
          onChange={(e) => setBeschraenkt(e.currentTarget.checked)}
        />
        {beschraenkt && (
          <>
            <Table.ScrollContainer minWidth={520}>
              <Table verticalSpacing={6}>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t("Person oder Gruppe")}</Table.Th>
                    <Table.Th>{t("Zugriff")}</Table.Th>
                    <Table.Th>{t("Regelwerke")}</Table.Th>
                    <Table.Th>{t("Gültig bis")}</Table.Th>
                    <Table.Th w={40} />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {eintraege.map((e) => (
                    <Table.Tr key={e.key}>
                      <Table.Td>
                        <Group gap={6} wrap="nowrap">
                          {e.key.startsWith("g:") ? (
                            <IconUsersGroup
                              size={16}
                              aria-label={t("Gruppe")}
                            />
                          ) : (
                            <IconUser size={16} aria-label={t("Person")} />
                          )}
                          <div>
                            <Text size="sm">{anzeige(e.key)}</Text>
                            {e.key.startsWith("p:") && (
                              <Text size="xs" c="dimmed">
                                {e.key.slice(2)}
                              </Text>
                            )}
                          </div>
                        </Group>
                      </Table.Td>
                      <Table.Td>
                        <SegmentedControl
                          size="xs"
                          disabled={!editable}
                          value={e.zugriff}
                          onChange={(v) =>
                            aendern(e.key, { zugriff: v as Zugriff })
                          }
                          data={[
                            { value: "lesen", label: t("lesen") },
                            { value: "bearbeiten", label: t("bearbeiten") },
                          ]}
                          aria-label={t("Zugriff von {{p}}", {
                            p: anzeige(e.key),
                          })}
                        />
                      </Table.Td>
                      <Table.Td miw={180}>
                        <MultiSelect
                          size="xs"
                          disabled={!editable}
                          data={regelwerkDaten}
                          value={e.regelwerke}
                          placeholder={
                            e.regelwerke.length === 0 ? t("alle") : undefined
                          }
                          onChange={(v) =>
                            aendern(e.key, { regelwerke: v as Regelwerk[] })
                          }
                          aria-label={t("Regelwerke von {{p}}", {
                            p: anzeige(e.key),
                          })}
                          clearable
                        />
                      </Table.Td>
                      <Table.Td miw={150}>
                        <TextInput
                          size="xs"
                          type="date"
                          disabled={!editable}
                          value={e.gueltigBis ?? ""}
                          onChange={(ev) =>
                            aendern(e.key, {
                              gueltigBis: ev.currentTarget.value || null,
                            })
                          }
                          aria-label={t("Zugriff von {{p}} gültig bis", {
                            p: anzeige(e.key),
                          })}
                        />
                        {abgelaufen(e.gueltigBis) && (
                          <Badge size="xs" color="gray" mt={4}>
                            {t("abgelaufen")}
                          </Badge>
                        )}
                      </Table.Td>
                      <Table.Td>
                        {editable && (
                          <ActionIcon
                            variant="subtle"
                            color="red"
                            aria-label={t("{{p}} entfernen", {
                              p: anzeige(e.key),
                            })}
                            onClick={() =>
                              setEintraege((l) =>
                                l.filter((x) => x.key !== e.key),
                              )
                            }
                          >
                            <IconTrash size={16} />
                          </ActionIcon>
                        )}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                  {eintraege.length === 0 && (
                    <Table.Tr>
                      <Table.Td colSpan={5}>
                        <Text size="sm" c="dimmed">
                          {t(
                            "Noch niemand eingetragen – nur ISB, Administration und Auditoren sehen den Verbund.",
                          )}
                        </Text>
                      </Table.Td>
                    </Table.Tr>
                  )}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            <Text size="xs" c="dimmed">
              {t(
                "Regelwerke leer = alles im Verbund. Sonst sieht die Person nur Anforderungen, Seiten und Reports dieser Regelwerke (z. B. nur TISAX). Mehrere Einträge einer Person (direkt und über Gruppen) zählen zusammen; bearbeiten gilt nur für die Regelwerke des Eintrags mit „bearbeiten“. „Gültig bis“ befristet den Zugriff einschließlich dieses Tages (z. B. für externe Prüfer); danach gewährt der Eintrag nichts mehr.",
              )}
            </Text>
            {editable && (
              <Group align="flex-end" gap="xs">
                <Select
                  label={t("Person oder Gruppe hinzufügen")}
                  description={t(
                    "Personen erscheinen hier nach ihrer ersten Anmeldung.",
                  )}
                  data={auswahl}
                  value={neu}
                  onChange={setNeu}
                  searchable
                  clearable
                  style={{ flex: 1 }}
                />
                <Button
                  variant="light"
                  disabled={!neu}
                  onClick={() => {
                    if (!neu) return;
                    setEintraege((l) => [
                      ...l,
                      {
                        key: neu,
                        zugriff: "bearbeiten",
                        regelwerke: [],
                        gueltigBis: null,
                      },
                    ]);
                    setNeu(null);
                  }}
                >
                  {t("Hinzufügen")}
                </Button>
              </Group>
            )}
          </>
        )}
        {speichern.error && <Fehler kompakt error={speichern.error} />}
        {editable && (
          <Group justify="flex-end">
            <Button
              disabled={!geaendert}
              loading={speichern.isPending}
              onClick={() => speichern.mutate()}
            >
              {t("Zugriff speichern")}
            </Button>
          </Group>
        )}
        {!editable && (
          <Text size="xs" c="dimmed">
            {t("Den Zugriff legen ISB und Administration fest.")}
          </Text>
        )}
      </Stack>
    </Card>
  );
}
