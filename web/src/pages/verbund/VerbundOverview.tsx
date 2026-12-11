import { Badge, Card, Group, SimpleGrid, Stack, Stepper, Text, ThemeIcon, Title } from "@mantine/core";
import { IconArrowsJoin2 } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useApi } from "../../lib/context";
import { KATEGORIEN, useRegistry } from "../../lib/registry";
import { useVerbundId } from "./VerbundLayout";

// BSI 200-2 Vorgehensweise; steps become available milestone by milestone.
const SCHRITTE = [
  { label: "Strukturanalyse", description: "Zielobjekte und Abhängigkeiten" },
  { label: "Schutzbedarf", description: "Vertraulichkeit, Integrität, Verfügbarkeit" },
  { label: "Modellierung", description: "Bausteine zuordnen" },
  { label: "IT-Grundschutz-Check", description: "Umsetzungsstand erheben" },
  { label: "Risikoanalyse", description: "nach BSI 200-3" },
  { label: "Realisierungsplan", description: "Maßnahmen planen" },
];

export function VerbundOverview() {
  const id = useVerbundId();
  const api = useApi();
  const navigate = useNavigate();
  const reg = useRegistry();
  const { data: ov } = useQuery({ queryKey: ["verbuende", id, "uebersicht"], queryFn: () => api.uebersicht(id) });
  const { data: sb } = useQuery({ queryKey: ["verbuende", id, "schutzbedarf"], queryFn: () => api.schutzbedarf(id) });
  const { data: mod } = useQuery({ queryKey: ["verbuende", id, "modellierung"], queryFn: () => api.modellierung(id) });
  const checkBegonnen = !!mod && mod.statistik.gesamt > mod.statistik.offen;
  const sbBegonnen = (sb ?? []).some((s) => s.gesamt !== null);
  const sbFertig =
    (sb ?? []).length > 0 &&
    (sb ?? []).every((s) => Object.values(s.werte).every((w) => w.effektiv !== null));

  const byKat = KATEGORIEN.map((k) => {
    const typen = reg.objekttypen.filter((t) => t.kategorie === k.key).map((t) => t.key);
    const rows = ov?.typen.filter((t) => typen.includes(t.typ)) ?? [];
    return {
      ...k,
      objekte: rows.reduce((a, r) => a + r.objekte, 0),
      gesamt: rows.reduce((a, r) => a + r.gesamt, 0),
    };
  });
  const total = byKat.reduce((a, k) => a + k.objekte, 0);

  return (
    <Stack gap="lg">
      <Card>
        <Title order={4} mb="md">
          Vorgehen nach BSI-Standard 200-2
        </Title>
        <Stepper active={checkBegonnen ? 3 : sbFertig ? 2 : sbBegonnen ? 1 : total > 0 ? 0 : -1} size="sm" allowNextStepsSelect={false}>
          {SCHRITTE.map((s, i) => (
            <Stepper.Step
              key={s.label}
              label={s.label}
              description={s.description}
              onClick={
                i === 0
                  ? () => navigate({ to: "/verbuende/$id/struktur", params: { id } })
                  : i === 1
                    ? () => navigate({ to: "/verbuende/$id/schutzbedarf", params: { id } })
                    : i === 2 || i === 3
                      ? () => navigate({ to: "/verbuende/$id/check", params: { id } })
                      : undefined
              }
            />
          ))}
        </Stepper>
      </Card>

      <SimpleGrid cols={{ base: 1, xs: 2, md: 3 }}>
        {byKat.map((k) => (
          <Card
            key={k.key}
            className="stat-card"
            onClick={() => navigate({ to: "/verbuende/$id/struktur", params: { id }, search: { kategorie: k.key } })}
            style={{ cursor: "pointer" }}
          >
            <Group justify="space-between" align="flex-start">
              <Stack gap={2}>
                <Text size="sm" c="dimmed" fw={500}>
                  {k.label}
                </Text>
                <Text fz={32} fw={700} lh={1.1}>
                  {k.objekte}
                </Text>
                {k.gesamt > k.objekte && (
                  <Text size="xs" c="dimmed">
                    {k.gesamt} Einheiten in Gruppen
                  </Text>
                )}
              </Stack>
              <Badge color={k.color} variant="light" size="lg" circle>
                {k.objekte}
              </Badge>
            </Group>
          </Card>
        ))}
        <Card className="stat-card" onClick={() => navigate({ to: "/verbuende/$id/graph", params: { id } })} style={{ cursor: "pointer" }}>
          <Group justify="space-between" align="flex-start">
            <Stack gap={2}>
              <Text size="sm" c="dimmed" fw={500}>
                Beziehungen
              </Text>
              <Text fz={32} fw={700} lh={1.1}>
                {ov?.beziehungen ?? 0}
              </Text>
              <Text size="xs" c="dimmed">
                Grundlage der Schutzbedarfsvererbung
              </Text>
            </Stack>
            <ThemeIcon variant="light" size="lg" radius="xl">
              <IconArrowsJoin2 size={18} />
            </ThemeIcon>
          </Group>
        </Card>
      </SimpleGrid>
    </Stack>
  );
}
