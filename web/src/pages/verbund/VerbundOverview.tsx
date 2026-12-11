import { useTranslation } from "react-i18next";
import { Card, Group, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useApi } from "../../lib/context";
import { KATEGORIEN, useRegistry } from "../../lib/registry";
import { useVerbundId } from "./VerbundLayout";

// BSI 200-2 Vorgehensweise; steps become available milestone by milestone.
const SCHRITTE = [
  { label: "Strukturanalyse", description: "Zielobjekte und Abhängigkeiten" },
  {
    label: "Schutzbedarf",
    description: "Vertraulichkeit, Integrität, Verfügbarkeit",
  },
  { label: "Modellierung", description: "Bausteine zuordnen" },
  { label: "IT-Grundschutz-Check", description: "Umsetzungsstand erheben" },
  { label: "Risikoanalyse", description: "nach BSI 200-3" },
  { label: "Realisierungsplan", description: "Maßnahmen planen" },
];

export function VerbundOverview() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const { data: ov } = useQuery({
    queryKey: ["verbuende", id, "uebersicht"],
    queryFn: () => api.uebersicht(id),
  });
  const { data: sb } = useQuery({
    queryKey: ["verbuende", id, "schutzbedarf"],
    queryFn: () => api.schutzbedarf(id),
  });
  const { data: mod } = useQuery({
    queryKey: ["verbuende", id, "modellierung"],
    queryFn: () => api.modellierung(id),
  });
  const { data: regel } = useQuery({
    queryKey: ["verbuende", id, "module"],
    queryFn: () => api.module(id),
  });
  const checkBegonnen = !!mod && mod.statistik.gesamt > mod.statistik.offen;
  const sbBegonnen = (sb ?? []).some((s) => s.gesamt !== null);
  const sbFertig =
    (sb ?? []).length > 0 &&
    (sb ?? []).every((s) =>
      Object.values(s.werte).every((w) => w.effektiv !== null),
    );

  const byKat = KATEGORIEN.map((k) => {
    const typen = reg.objekttypen
      .filter((t) => t.kategorie === k.key)
      .map((t) => t.key);
    const rows = ov?.typen.filter((t) => typen.includes(t.typ)) ?? [];
    return {
      ...k,
      objekte: rows.reduce((a, r) => a + r.objekte, 0),
      gesamt: rows.reduce((a, r) => a + r.gesamt, 0),
    };
  });
  const total = byKat.reduce((a, k) => a + k.objekte, 0);

  const aktiv = checkBegonnen
    ? 3
    : sbFertig
      ? 2
      : sbBegonnen
        ? 1
        : total > 0
          ? 0
          : -1;
  const ziele = [
    "struktur",
    "schutzbedarf",
    "check",
    "check",
    "risiko",
    "reports",
  ] as const;

  return (
    <Stack gap="lg">
      {regel && !regel.grundschutz && (
        <Card component="section" aria-labelledby="regelwerke">
          <Title order={2} size="h4" id="regelwerke" mb={4}>
            {t("Regelwerke")}
          </Title>
          <Text size="sm" c="dimmed">
            {regel.typen.length > 0
              ? `Dieser Verbund folgt ${[regel.nis2 && "NIS2", regel.dora && "DORA", regel.iso27001 && "ISO/IEC 27001", regel.tisax && "TISAX"].filter(Boolean).join(", ") || "eigenen Katalogen"} – ohne IT-Grundschutz-Vorgehen. Den Umsetzungsstand erfasst du unter „Modellierung & Check“.`
              : "Noch kein Katalog zugeordnet. Wähle unter „Modellierung & Check“ → „Kataloge wählen“ die Regelwerke dieses Verbunds."}
          </Text>
        </Card>
      )}
      {(!regel || regel.grundschutz) && (
        <section aria-labelledby="vorgehen">
          <Title order={2} size="h4" id="vorgehen" mb="sm">
            {t("Vorgehen nach BSI-Standard 200-2")}
          </Title>
          <ol className="saeulen">
            {SCHRITTE.map((s, i) => {
              const stand =
                i < aktiv ? "fertig" : i === aktiv ? "aktiv" : "offen";
              return (
                <li key={t(s.label)} className="saeule" data-stand={stand}>
                  <Link
                    to={`/verbuende/$id/${ziele[i]}`}
                    params={{ id }}
                    className="saeule-link"
                  >
                    <span className="saeule-koerper" aria-hidden="true" />
                    <span className="saeule-text">
                      <Text span fw={700} size="sm" display="block">
                        {i + 1}. {t(s.label)}
                      </Text>
                      <Text span size="xs" c="dimmed" display="block">
                        {t(s.description)}
                      </Text>
                      <span className="sr-only">
                        {stand === "fertig"
                          ? " – erledigt"
                          : stand === "aktiv"
                            ? " – in Arbeit"
                            : " – offen"}
                      </span>
                    </span>
                  </Link>
                </li>
              );
            })}
          </ol>
        </section>
      )}

      <Card
        padding={0}
        component="section"
        aria-labelledby="bestand"
        style={{ overflow: "hidden" }}
      >
        <Group justify="space-between" px="lg" pt="md" pb="xs">
          <Title order={2} size="h4" id="bestand">
            {t("Bestand")}
          </Title>
          <Text size="sm" c="dimmed">
            {total} {t("Zielobjekte,")} {ov?.beziehungen ?? 0}{" "}
            {t("Beziehungen")}
          </Text>
        </Group>
        <SimpleGrid
          cols={{ base: 1, sm: 2, lg: 4 }}
          spacing={0}
          className="bestand"
        >
          {byKat.map((k) => (
            <Link
              key={k.key}
              to="/verbuende/$id/struktur"
              params={{ id }}
              search={{ kategorie: k.key } as never}
              className="bestand-zelle"
            >
              <Text fz={28} fw={700} lh={1.1}>
                {k.objekte}
              </Text>
              <Text size="sm">{t(k.label)}</Text>
              {k.gesamt > k.objekte && (
                <Text size="xs" c="dimmed">
                  {k.gesamt} {t("Einheiten in Gruppen")}
                </Text>
              )}
            </Link>
          ))}
          <Link
            to="/verbuende/$id/graph"
            params={{ id }}
            className="bestand-zelle"
          >
            <Text fz={28} fw={700} lh={1.1}>
              {ov?.beziehungen ?? 0}
            </Text>
            <Text size="sm">{t("Beziehungen")}</Text>
            <Text size="xs" c="dimmed">
              {t("Grundlage der Schutzbedarfsvererbung")}
            </Text>
          </Link>
        </SimpleGrid>
      </Card>
    </Stack>
  );
}
