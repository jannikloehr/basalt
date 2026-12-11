import { tServer } from "../../i18n";
import { useTranslation } from "react-i18next";
import {
  Accordion,
  Badge,
  Button,
  Card,
  Group,
  Loader,
  SimpleGrid,
  Stack,
  Table,
  Text,
  ThemeIcon,
  Title,
} from "@mantine/core";
import {
  IconAlertTriangle,
  IconCircleCheck,
  IconInfoCircle,
  IconRefresh,
  IconX,
} from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import type { Ampel } from "../../api";
import { useApi } from "../../lib/context";
import { useVerbundId } from "./VerbundLayout";
import { Fehler } from "../../components/Fehler";

export const AMPEL: Record<
  Ampel,
  { color: string; label: string; icon: typeof IconX }
> = {
  gruen: { color: "green", label: "erfüllt", icon: IconCircleCheck },
  info: { color: "blue", label: "Hinweis", icon: IconInfoCircle },
  gelb: { color: "yellow", label: "prüfen", icon: IconAlertTriangle },
  rot: { color: "red", label: "Mangel", icon: IconX },
};

// Page in which findings of a step are resolved.
const ZIEL: Record<string, string> = {
  struktur: "/verbuende/$id/struktur",
  schutzbedarf: "/verbuende/$id/schutzbedarf",
  modellierung: "/verbuende/$id/check",
  check: "/verbuende/$id/check",
  risikoanalyse: "/verbuende/$id/risiko",
  realisierung: "/verbuende/$id/check",
};

export function MethodikPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const navigate = useNavigate();
  const q = useQuery({
    queryKey: ["verbuende", vid, "methodik"],
    queryFn: () => api.methodik(vid),
  });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const m = q.data!;
  const gesamt = AMPEL[m.ampel];

  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2} size="h3">
            Methodik-Check
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Prüft, ob die Vorgehensweise nach BSI-Standard 200-2 und 200-3 vollständig und schlüssig angewendet wurde – von der Strukturanalyse bis zum Realisierungsplan. Er ersetzt keine fachliche Prüfung, zeigt aber Lücken vor einem Audit.",
            )}
          </Text>
        </div>
        <Group>
          <Badge
            size="xl"
            color={gesamt.color}
            leftSection={<gesamt.icon size={16} />}
          >
            {t(gesamt.label)}
          </Badge>
          <Button
            variant="light"
            size="xs"
            leftSection={<IconRefresh size={14} />}
            loading={q.isFetching}
            onClick={() => q.refetch()}
          >
            {t("Neu prüfen")}
          </Button>
        </Group>
      </Group>
      <SimpleGrid cols={{ base: 2, md: 3, xl: 6 }} spacing="xs">
        {m.schritte.map((s, i) => {
          const a = AMPEL[s.ampel];
          return (
            <Card key={s.key} p="xs" withBorder>
              <Group gap="xs" wrap="nowrap">
                <ThemeIcon color={a.color} variant="light" radius="xl">
                  <a.icon size={16} />
                </ThemeIcon>
                <div style={{ minWidth: 0 }}>
                  <Text size="xs" c="dimmed" truncate>
                    {i + 1}. {s.standard}
                  </Text>
                  <Text size="sm" fw={600} truncate title={tServer(s.titel)}>
                    {tServer(s.titel)}
                  </Text>
                </div>
              </Group>
            </Card>
          );
        })}
      </SimpleGrid>
      <Accordion
        multiple
        variant="separated"
        defaultValue={m.schritte
          .filter((s) => s.ampel === "rot")
          .map((s) => s.key)}
      >
        {m.schritte.map((s) => (
          <Accordion.Item key={s.key} value={s.key}>
            <Accordion.Control>
              <Group justify="space-between" pr="md">
                <Text fw={600}>{tServer(s.titel)}</Text>
                <Badge color={AMPEL[s.ampel].color}>
                  {t(AMPEL[s.ampel].label)}
                </Badge>
              </Group>
            </Accordion.Control>
            <Accordion.Panel>
              <Stack gap="sm">
                {s.pruefungen.map((p) => {
                  const a = AMPEL[p.ampel];
                  return (
                    <Card key={p.key} withBorder p="sm">
                      <Group
                        justify="space-between"
                        wrap="nowrap"
                        align="flex-start"
                      >
                        <Group gap="xs" wrap="nowrap" align="flex-start">
                          <ThemeIcon
                            color={a.color}
                            variant="light"
                            size="sm"
                            radius="xl"
                            mt={2}
                          >
                            <a.icon size={12} />
                          </ThemeIcon>
                          <div>
                            <Text size="sm" fw={600}>
                              {tServer(p.titel)}
                            </Text>
                            <Text size="xs" c="dimmed">
                              {tServer(p.beschreibung)}
                            </Text>
                          </div>
                        </Group>
                        <Badge
                          variant={p.anzahl ? "filled" : "light"}
                          color={a.color}
                        >
                          {p.anzahl}
                        </Badge>
                      </Group>
                      {p.anzahl > 0 && (
                        <>
                          <Table fz="xs" mt="xs" verticalSpacing={2}>
                            <Table.Tbody>
                              {p.fundstellen.slice(0, 25).map((f, i) => (
                                <Table.Tr
                                  key={i}
                                  style={
                                    f.zielobjektId
                                      ? { cursor: "pointer" }
                                      : undefined
                                  }
                                  onClick={() =>
                                    f.zielobjektId &&
                                    navigate({
                                      to: "/verbuende/$id/struktur",
                                      params: { id: vid },
                                      search: {
                                        objekt: f.zielobjektId,
                                      } as never,
                                    })
                                  }
                                >
                                  <Table.Td
                                    c={f.zielobjektId ? "blue" : undefined}
                                  >
                                    {f.text}
                                  </Table.Td>
                                </Table.Tr>
                              ))}
                            </Table.Tbody>
                          </Table>
                          <Group justify="space-between" mt={4}>
                            <Text size="xs" c="dimmed">
                              {p.anzahl > 25
                                ? t(
                                    "… und {{count}} weitere (vollständig im Report „Methodik-Check“)",
                                    { count: p.anzahl - 25 },
                                  )
                                : ""}
                            </Text>
                            <Button
                              size="compact-xs"
                              variant="subtle"
                              onClick={() =>
                                navigate({
                                  to: ZIEL[s.key] as never,
                                  params: { id: vid } as never,
                                })
                              }
                            >
                              {t("Bearbeiten")}
                            </Button>
                          </Group>
                        </>
                      )}
                    </Card>
                  );
                })}
              </Stack>
            </Accordion.Panel>
          </Accordion.Item>
        ))}
      </Accordion>
    </Stack>
  );
}
