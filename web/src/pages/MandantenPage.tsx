import { useTranslation } from "react-i18next";
import {
  Badge,
  Button,
  Card,
  Group,
  SimpleGrid,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { IconBuilding, IconCheck } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { wechsleMandant } from "../api";
import { useApi } from "../lib/context";
import { Fehler } from "../components/Fehler";
import { ROLLEN_NAMEN } from "../components/rollen";

/** Portfolio of a consultant: every tenant (client) with roles and open
 * work. Also the start page while no tenant is selected. */
export function MandantenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const q = useQuery({ queryKey: ["mandanten"], queryFn: api.mandanten });
  if (q.error) return <Fehler error={q.error} />;
  const ms = q.data ?? [];
  const keinerAktiv = ms.length > 0 && !ms.some((m) => m.aktiv);
  return (
    <Stack>
      <div>
        <Title order={1}>{t("Mandanten")}</Title>
        <Text c="dimmed" size="sm">
          {keinerAktiv
            ? t("Wähle den Mandanten, in dem du arbeiten möchtest.")
            : t(
                "Alle Mandanten, für die du freigeschaltet bist, mit deinen Rollen und offenen Aufgaben.",
              )}
        </Text>
      </div>
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
        {ms.map((m) => (
          <Card key={m.id} withBorder>
            <Stack gap="xs">
              <Group justify="space-between" wrap="nowrap">
                <Group gap="xs" wrap="nowrap">
                  <IconBuilding size={20} aria-hidden />
                  <Title order={2} size="h4">
                    {m.organisation || m.id}
                  </Title>
                </Group>
                {m.aktiv && (
                  <Badge color="green" leftSection={<IconCheck size={12} />}>
                    {t("aktiv")}
                  </Badge>
                )}
              </Group>
              {m.organisation && (
                <Text size="xs" c="dimmed">
                  {t("Kennung")}: {m.id}
                </Text>
              )}
              <Group gap={4}>
                {m.rollen.map((r) => (
                  <Badge key={r} variant="light" size="sm">
                    {t(ROLLEN_NAMEN[r] ?? r)}
                  </Badge>
                ))}
              </Group>
              <Group gap="lg">
                <Text size="sm">
                  <b>{m.verbuende}</b> {t("Informationsverbünde")}
                </Text>
                <Text size="sm">
                  <b>{m.aufgaben}</b> {t("offene Aufgaben")}
                </Text>
                {m.ueberfaellig > 0 && (
                  <Text size="sm" c="red">
                    <b>{m.ueberfaellig}</b> {t("überfällig")}
                  </Text>
                )}
              </Group>
              <Group justify="flex-end">
                <Button
                  variant={m.aktiv ? "default" : "filled"}
                  disabled={m.aktiv}
                  onClick={() => wechsleMandant(m.id)}
                  aria-label={t("In Mandant {{m}} wechseln", {
                    m: m.organisation || m.id,
                  })}
                >
                  {m.aktiv ? t("Aktueller Mandant") : t("Wechseln")}
                </Button>
              </Group>
            </Stack>
          </Card>
        ))}
      </SimpleGrid>
    </Stack>
  );
}
