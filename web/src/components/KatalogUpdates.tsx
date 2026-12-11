import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Anchor,
  Badge,
  Button,
  Card,
  Group,
  List,
  Modal,
  SimpleGrid,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import type { KatalogUpdate, KatalogUpdateEintrag } from "../api";
import { useApi } from "../lib/context";
import { Fehler } from "./Fehler";

const ARTEN: Record<string, string> = {
  umsetzung: "Umsetzung",
  nachweis: "Nachweise",
  ausnahme: "Ausnahme",
  tisax: "TISAX-Bewertung",
  audit: "Audit-Prüfpunkt",
  risiko: "Risiko",
};

function useKatalogUpdates(vid: string) {
  const api = useApi();
  return useQuery({
    queryKey: ["verbuende", vid, "katalog-updates"],
    queryFn: () => api.katalogUpdates(vid),
    staleTime: 5 * 60_000,
  });
}

/** Short notice (e.g. above the Check) when a newer catalogue version exists. */
export function KatalogUpdateHinweis({ vid }: { vid: string }) {
  const { t } = useTranslation();
  const q = useKatalogUpdates(vid);
  if (!q.data?.length) return null;
  return (
    <Alert
      color="blue"
      icon={<IconRefresh size={18} />}
      title={t("Neue Katalogversion verfügbar")}
    >
      {q.data.map((u) => (
        <Text size="sm" key={u.alt.id}>
          {t("{{titel}}: Version {{alt}} → {{neu}}", {
            titel: u.neu.titel,
            alt: u.alt.version,
            neu: u.neu.version,
          })}
        </Text>
      ))}
      <Anchor
        component={Link}
        to="/verbuende/$id/stammdaten"
        params={{ id: vid } as never}
        size="sm"
      >
        {t("Änderungen ansehen und umstellen")}
      </Anchor>
    </Alert>
  );
}

/** Catalogue updates of a Verbund with preview and confirmation. */
export function KatalogUpdates({
  vid,
  editable,
}: {
  vid: string;
  editable: boolean;
}) {
  const { t } = useTranslation();
  const q = useKatalogUpdates(vid);
  const [offen, setOffen] = useState<KatalogUpdate | null>(null);
  if (q.error) return <Fehler kompakt error={q.error} />;
  if (!q.data?.length) return null;
  return (
    <Card mt="lg" style={{ borderColor: "var(--mantine-color-blue-4)" }}>
      <Stack gap="sm">
        <Title order={2} size="h4">
          {t("Katalog-Updates")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Für diese Kataloge gibt es eine neuere Version. Beim Umstellen werden Umsetzung, Nachweise, Ausnahmen, Bewertungen, Audit-Prüfpunkte und Risikobezüge über die Kennung übernommen.",
          )}
        </Text>
        {q.data.map((u) => (
          <Group key={u.alt.id} justify="space-between" wrap="wrap" gap="sm">
            <div>
              <Text fw={600}>{u.neu.titel}</Text>
              <Text size="sm" c="dimmed">
                {t("Version {{alt}} → {{neu}}", {
                  alt: u.alt.version,
                  neu: u.neu.version,
                })}
                {" · "}
                {t("{{g}} geändert, {{h}} neu, {{e}} entfallen", {
                  g: u.geaendert,
                  h: u.hinzu,
                  e: u.entfallen,
                })}
              </Text>
            </div>
            <Button variant="light" onClick={() => setOffen(u)}>
              {editable ? t("Ansehen und umstellen") : t("Änderungen ansehen")}
            </Button>
          </Group>
        ))}
      </Stack>
      {offen && (
        <UpdateDialog
          vid={vid}
          u={offen}
          editable={editable}
          onClose={() => setOffen(null)}
        />
      )}
    </Card>
  );
}

function UpdateDialog({
  vid,
  u,
  editable,
  onClose,
}: {
  vid: string;
  u: KatalogUpdate;
  editable: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const anwenden = useMutation({
    mutationFn: () => api.katalogUpdateAnwenden(vid, u.alt.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid] });
      notifications.show({
        color: "green",
        message: t("Auf Version {{v}} umgestellt", { v: u.neu.version }),
      });
      onClose();
    },
  });
  return (
    <Modal
      opened
      onClose={onClose}
      size="lg"
      title={t("{{titel}}: Version {{alt}} → {{neu}}", {
        titel: u.neu.titel,
        alt: u.alt.version,
        neu: u.neu.version,
      })}
    >
      <Stack>
        <SimpleGrid cols={{ base: 2, sm: 4 }}>
          <Zahl titel={t("unverändert")} wert={u.unveraendert} />
          <Zahl titel={t("geändert")} wert={u.geaendert} farbe="orange" />
          <Zahl titel={t("neu")} wert={u.hinzu} farbe="blue" />
          <Zahl titel={t("entfallen")} wert={u.entfallen} farbe="red" />
        </SimpleGrid>
        <Text size="sm">
          {t(
            "{{n}} dokumentierte Anforderungen werden übernommen. Neue Anforderungen erscheinen im Check als offen.",
            { n: u.uebernommen },
          )}
        </Text>
        <Liste
          titel={t("Geändert – Umsetzung wird zur Prüfung markiert")}
          farbe="orange"
          eintraege={u.zuPruefen}
        />
        <Liste
          titel={t(
            "Entfallen – Dokumentation bleibt gespeichert, erscheint aber nicht mehr im Check",
          )}
          farbe="red"
          eintraege={u.ohneNachfolger}
        />
        <Text size="xs" c="dimmed">
          {t(
            "Die Umstellung geschieht in einem Schritt und steht im Änderungsprotokoll. Erteilte Risikofreigaben bleiben bestehen.",
          )}
        </Text>
        {anwenden.error && <Fehler kompakt error={anwenden.error} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          {editable && (
            <Button
              loading={anwenden.isPending}
              onClick={() => anwenden.mutate()}
            >
              {t("Auf Version {{v}} umstellen", { v: u.neu.version })}
            </Button>
          )}
        </Group>
      </Stack>
    </Modal>
  );
}

function Zahl({
  titel,
  wert,
  farbe,
}: {
  titel: string;
  wert: number;
  farbe?: string;
}) {
  return (
    <Card withBorder p="sm">
      <Text size="xs" c="dimmed">
        {titel}
      </Text>
      <Text fz={22} fw={700} c={farbe && wert > 0 ? `${farbe}.8` : undefined}>
        {wert}
      </Text>
    </Card>
  );
}

function Liste({
  titel,
  farbe,
  eintraege,
}: {
  titel: string;
  farbe: string;
  eintraege: KatalogUpdateEintrag[];
}) {
  const { t } = useTranslation();
  if (eintraege.length === 0) return null;
  return (
    <div>
      <Text size="sm" fw={600} mb={4}>
        {titel} ({eintraege.length})
      </Text>
      <List
        size="sm"
        spacing={4}
        style={{ maxHeight: 220, overflowY: "auto" }}
        tabIndex={0}
      >
        {eintraege.map((e) => (
          <List.Item key={e.kennung}>
            <Badge color={farbe} variant="light" mr={6}>
              {e.kennung}
            </Badge>
            {e.titel}
            <Text span size="xs" c="dimmed">
              {" – "}
              {e.arten.map((a) => t(ARTEN[a] ?? a)).join(", ")}
            </Text>
          </List.Item>
        ))}
      </List>
    </div>
  );
}
