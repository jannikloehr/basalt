import { tServer } from "../../i18n";
import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Accordion,
  Anchor,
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
  UnstyledButton,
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
import type { Ampel, Methodik } from "../../api";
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
  const [offenWahl, setOffen] = useState<string[] | null>(null);
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const m = q.data!;
  const gesamt = AMPEL[m.ampel];
  // At first only the first step with a deficiency is open.
  const offen =
    offenWahl ??
    m.schritte
      .filter((s) => s.ampel === "rot")
      .slice(0, 1)
      .map((s) => s.key);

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
          const auf = offen.includes(s.key);
          return (
            <UnstyledButton
              key={s.key}
              onClick={() =>
                setOffen(
                  auf ? offen.filter((k) => k !== s.key) : [...offen, s.key],
                )
              }
              aria-expanded={auf}
              aria-controls={`methodik-${s.key}`}
            >
              <Card
                p="xs"
                withBorder
                style={
                  auf
                    ? { borderColor: `var(--mantine-color-${a.color}-6)` }
                    : undefined
                }
              >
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
            </UnstyledButton>
          );
        })}
      </SimpleGrid>
      <Accordion multiple variant="contained" value={offen} onChange={setOffen}>
        {m.schritte.map((s) => {
          const mitBefund = s.pruefungen
            .filter(
              (p) => p.anzahl > 0 || p.ampel === "rot" || p.ampel === "gelb",
            )
            .sort((x, y) => RANG[x.ampel] - RANG[y.ampel]);
          const ohne = s.pruefungen.filter((p) => !mitBefund.includes(p));
          return (
            <Accordion.Item key={s.key} value={s.key} id={`methodik-${s.key}`}>
              <Accordion.Control>
                <Group justify="space-between" pr="md">
                  <Text fw={600}>{tServer(s.titel)}</Text>
                  <Group gap="xs">
                    {mitBefund.length > 0 && (
                      <Text size="xs" c="dimmed">
                        {t("{{n}} mit Befund", { n: mitBefund.length })}
                      </Text>
                    )}
                    <Badge color={AMPEL[s.ampel].color}>
                      {t(AMPEL[s.ampel].label)}
                    </Badge>
                  </Group>
                </Group>
              </Accordion.Control>
              <Accordion.Panel>
                <Stack gap="xs">
                  {mitBefund.map((p) => (
                    <Pruefung
                      key={p.key}
                      p={p}
                      onBearbeiten={() =>
                        navigate({
                          to: ZIEL[s.key] as never,
                          params: { id: vid } as never,
                        })
                      }
                      onObjekt={(id) =>
                        navigate({
                          to: "/verbuende/$id/struktur",
                          params: { id: vid },
                          search: { objekt: id } as never,
                        })
                      }
                    />
                  ))}
                  {ohne.length > 0 && (
                    <Group gap={6} wrap="wrap">
                      <IconCircleCheck
                        size={16}
                        color="var(--mantine-color-green-7)"
                        aria-hidden
                      />
                      <Text size="xs" c="dimmed">
                        {t("Ohne Befund:")}{" "}
                        {ohne.map((p) => tServer(p.titel)).join(" · ")}
                      </Text>
                    </Group>
                  )}
                </Stack>
              </Accordion.Panel>
            </Accordion.Item>
          );
        })}
      </Accordion>
    </Stack>
  );
}

const RANG: Record<Ampel, number> = { rot: 0, gelb: 1, info: 2, gruen: 3 };

type PruefungDaten = Methodik["schritte"][number]["pruefungen"][number];

/** One check with its findings: 5 at first, up to 25 on request. */
function Pruefung({
  p,
  onBearbeiten,
  onObjekt,
}: {
  p: PruefungDaten;
  onBearbeiten: () => void;
  onObjekt: (id: string) => void;
}) {
  const { t } = useTranslation();
  const [alle, setAlle] = useState(false);
  const a = AMPEL[p.ampel];
  const sichtbar = p.fundstellen.slice(0, alle ? 25 : 5);
  return (
    <Card withBorder p="sm">
      <Group justify="space-between" wrap="nowrap" align="flex-start">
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
        <Group gap="xs" wrap="nowrap">
          <Badge variant={p.anzahl ? "filled" : "light"} color={a.color}>
            {p.anzahl}
          </Badge>
          <Button size="compact-xs" variant="subtle" onClick={onBearbeiten}>
            {t("Bearbeiten")}
          </Button>
        </Group>
      </Group>
      {p.anzahl > 0 && (
        <>
          <Table fz="xs" mt="xs" verticalSpacing={2}>
            <Table.Tbody>
              {sichtbar.map((f, i) => (
                <Table.Tr key={i}>
                  <Table.Td>
                    {f.zielobjektId ? (
                      <Anchor
                        component="button"
                        size="xs"
                        ta="left"
                        onClick={() => onObjekt(f.zielobjektId!)}
                      >
                        {f.text}
                      </Anchor>
                    ) : (
                      f.text
                    )}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
          {p.anzahl > sichtbar.length && (
            <Group gap="xs" mt={4}>
              {!alle && p.fundstellen.length > 5 && (
                <Button
                  size="compact-xs"
                  variant="subtle"
                  onClick={() => setAlle(true)}
                >
                  {t("{{n}} weitere anzeigen", {
                    n: Math.min(p.fundstellen.length, 25) - 5,
                  })}
                </Button>
              )}
              {p.anzahl > 25 && (alle || p.fundstellen.length <= 5) && (
                <Text size="xs" c="dimmed">
                  {t(
                    "… und {{count}} weitere (vollständig im Report „Methodik-Check“)",
                    {
                      count: p.anzahl - 25,
                    },
                  )}
                </Text>
              )}
            </Group>
          )}
        </>
      )}
    </Card>
  );
}
