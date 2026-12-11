import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  ActionIcon,
  Button,
  Card,
  Group,
  SegmentedControl,
  Select,
  Stack,
  Switch,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { useApi } from "../lib/context";
import { useBenutzer } from "./Zuweisung";
import { Fehler } from "./Fehler";

type Person = { username: string; zugriff: "lesen" | "bearbeiten" };

/** Who may see and edit this Verbund (ISB/administration maintain it). */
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
  const { liste, name } = useBenutzer();
  const [beschraenkt, setBeschraenkt] = useState(false);
  const [personen, setPersonen] = useState<Person[]>([]);
  const [neu, setNeu] = useState<string | null>(null);
  useEffect(() => {
    if (!q.data) return;
    setBeschraenkt(q.data.beschraenkt);
    setPersonen(
      q.data.personen.map(({ username, zugriff }) => ({ username, zugriff })),
    );
  }, [q.data]);
  const speichern = useMutation({
    mutationFn: () => api.setVerbundZugriff(vid, { beschraenkt, personen }),
    onSuccess: (z) => {
      qc.setQueryData(["verbuende", vid, "zugriff"], z);
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      notifications.show({ color: "green", message: t("Zugriff gespeichert") });
    },
  });
  if (q.error) return <Fehler kompakt error={q.error} />;
  if (!q.data) return null;
  const geaendert =
    beschraenkt !== q.data.beschraenkt ||
    JSON.stringify(personen) !==
      JSON.stringify(
        q.data.personen.map(({ username, zugriff }) => ({ username, zugriff })),
      );
  const auswahl = liste
    .filter((b) => !personen.some((p) => p.username === b.username))
    .filter((b) => !b.alleVerbuende)
    .map((b) => ({
      value: b.username,
      label: `${b.name || b.username} (${b.username})`,
    }));

  return (
    <Card mt="lg">
      <Stack gap="sm">
        <Title order={2} size="h4">
          {t("Zugriff")}
        </Title>
        <Switch
          label={t("Zugriff beschränken")}
          description={t(
            "Aus: alle Personen des Mandanten sehen den Verbund (nach ihrer Rolle). An: nur die hier eingetragenen Personen sowie ISB, Administration und Auditoren.",
          )}
          checked={beschraenkt}
          disabled={!editable}
          onChange={(e) => setBeschraenkt(e.currentTarget.checked)}
        />
        {beschraenkt && (
          <>
            <Table.ScrollContainer minWidth={420}>
              <Table verticalSpacing={6}>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t("Person")}</Table.Th>
                    <Table.Th>{t("Zugriff")}</Table.Th>
                    <Table.Th w={40} />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {personen.map((p) => (
                    <Table.Tr key={p.username}>
                      <Table.Td>
                        <Text size="sm">{name(p.username)}</Text>
                        <Text size="xs" c="dimmed">
                          {p.username}
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <SegmentedControl
                          size="xs"
                          disabled={!editable}
                          value={p.zugriff}
                          onChange={(v) =>
                            setPersonen((l) =>
                              l.map((x) =>
                                x.username === p.username
                                  ? { ...x, zugriff: v as Person["zugriff"] }
                                  : x,
                              ),
                            )
                          }
                          data={[
                            { value: "lesen", label: t("lesen") },
                            { value: "bearbeiten", label: t("bearbeiten") },
                          ]}
                          aria-label={t("Zugriff von {{p}}", {
                            p: name(p.username),
                          })}
                        />
                      </Table.Td>
                      <Table.Td>
                        {editable && (
                          <ActionIcon
                            variant="subtle"
                            color="red"
                            aria-label={t("{{p}} entfernen", {
                              p: name(p.username),
                            })}
                            onClick={() =>
                              setPersonen((l) =>
                                l.filter((x) => x.username !== p.username),
                              )
                            }
                          >
                            <IconTrash size={16} />
                          </ActionIcon>
                        )}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                  {personen.length === 0 && (
                    <Table.Tr>
                      <Table.Td colSpan={3}>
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
            {editable && (
              <Group align="flex-end" gap="xs">
                <Select
                  label={t("Person hinzufügen")}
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
                    setPersonen((l) => [
                      ...l,
                      { username: neu, zugriff: "bearbeiten" },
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
