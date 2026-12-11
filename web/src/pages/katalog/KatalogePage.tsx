import { locale } from "../../i18n";
import { useTranslation } from "react-i18next";
import {
  Badge,
  Button,
  Card,
  Group,
  SimpleGrid,
  Stack,
  Text,
  ThemeIcon,
  Title,
} from "@mantine/core";
import { IconBooks, IconLock, IconUpload } from "@tabler/icons-react";
import { canVerwalten } from "../../api";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { useApi, useMe } from "../../lib/context";
import { BEZIEHUNG_LABEL, KATALOG_NAMEN } from "../../lib/katalog";

export function KatalogePage() {
  const { t } = useTranslation();
  const api = useApi();
  const navigate = useNavigate();
  const { data: me } = useMe();
  const { data } = useQuery({
    queryKey: ["kataloge"],
    queryFn: api.kataloge,
    staleTime: 5 * 60_000,
  });

  const mappingSummary = new Map<string, number>();
  for (const m of data?.mappings ?? []) {
    const k = `${m.quelleKatalog} → ${m.zielKatalog}`;
    mappingSummary.set(k, (mappingSummary.get(k) ?? 0) + m.anzahl);
  }

  return (
    <Stack maw={1200}>
      <Group justify="space-between" align="flex-start">
        <div style={{ flex: 1 }}>
          <Title order={1} size="h2">
            {t("Kataloge")}
          </Title>
          <Text c="dimmed" size="sm">
            {t(
              "Anforderungskataloge für Modellierung und IT-Grundschutz-Check. Mitgelieferte Kataloge sind schreibgeschützt; eigene Bausteine und Kataloge (z. B. AIC4, C5, Maßnahmen aus der Risikoanalyse) gehören dem Mandanten.",
            )}
          </Text>
        </div>
        {canVerwalten(me) && (
          <Button
            variant="light"
            leftSection={<IconUpload size={16} />}
            onClick={() => {
              window.location.hash = "katalog";
              navigate({ to: "/import", hash: "katalog" });
            }}
          >
            {t("Eigene Bausteine importieren")}
          </Button>
        )}
      </Group>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        {(data?.kataloge ?? [])
          .filter((k) => k.typ !== "gefaehrdungen")
          .map((k) => (
            <Card
              key={k.id}
              component={Link}
              to="/kataloge/$id"
              params={{ id: k.id } as never}
              style={{ textDecoration: "none", color: "inherit" }}
            >
              <Group justify="space-between" align="flex-start" wrap="nowrap">
                <Group align="flex-start" wrap="nowrap">
                  <ThemeIcon size={44} radius="md" variant="light">
                    <IconBooks size={24} />
                  </ThemeIcon>
                  <div>
                    <Text fw={700}>{k.titel}</Text>
                    <Text size="xs" c="dimmed">
                      {k.kuerzel} {t("· Stand")} {k.version.slice(0, 10)}
                    </Text>
                  </div>
                </Group>
                <Group
                  gap={4}
                  justify="flex-end"
                  style={{ flexShrink: 0, maxWidth: "45%" }}
                >
                  {k.aktuell && <Badge color="green">{t("aktuell")}</Badge>}
                  {k.system ? (
                    <Badge
                      variant="outline"
                      leftSection={<IconLock size={10} />}
                    >
                      {t("System")}
                    </Badge>
                  ) : (
                    <Badge variant="light" color="grape">
                      {t("eigen ·")} {k.typ}
                    </Badge>
                  )}
                </Group>
              </Group>
              <Text fz={28} fw={700} mt="md">
                {k.anzahlAnforderungen.toLocaleString(locale())}
              </Text>
              <Text size="sm" c="dimmed">
                {t("Anforderungen")}
              </Text>
              <Text size="xs" c="dimmed" mt="md">
                {k.quelle}
                <br />
                Lizenz: {k.lizenz}
              </Text>
            </Card>
          ))}
      </SimpleGrid>
      {mappingSummary.size > 0 && (
        <Card>
          <Title order={2} size="h5" mb="xs">
            {t("Zuordnungen zwischen Frameworks")}
          </Title>
          <Stack gap={4}>
            {[...mappingSummary].map(([k, n]) => {
              const [q, z] = k.split(" → ");
              return (
                <Text key={k} size="sm">
                  <b>{t(KATALOG_NAMEN[q] ?? q)}</b> →{" "}
                  <b>{t(KATALOG_NAMEN[z] ?? z)}</b>:{" "}
                  {n.toLocaleString(locale())} {t("Zuordnungen")}
                </Text>
              );
            })}
            <Text size="xs" c="dimmed">
              {t("Beziehungsarten:")}{" "}
              {Object.values(BEZIEHUNG_LABEL)
                .map((x) => t(x))
                .join(", ")}
              {t(
                ". Grundlage für die frameworkübergreifende Abdeckung (Umsetzung einmal, Nachweis mehrfach).",
              )}
            </Text>
          </Stack>
        </Card>
      )}
    </Stack>
  );
}
