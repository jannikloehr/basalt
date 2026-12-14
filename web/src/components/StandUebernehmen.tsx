import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Alert, Button, Group, List, Modal, Stack, Text } from "@mantine/core";
import { IconTransfer } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { StandUebernahme } from "../api";
import { useApi } from "../lib/context";

/**
 * After a catalogue change (e.g. Kompendium → Grundschutz++): offers the
 * assessments of the old catalogue as proposals for the new one, via the
 * published mappings. Only open requirements are filled.
 */
export function StandUebernehmenHinweis({
  vid,
  writable,
}: {
  vid: string;
  writable: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ["verbuende", vid, "stand-quellen"],
    queryFn: () => api.standQuellen(vid),
    enabled: writable,
  });
  const [quelle, setQuelle] = useState<string | null>(null);
  const [vorschau, setVorschau] = useState<StandUebernahme | null>(null);
  const pruefen = useMutation({
    mutationFn: (k: string) => api.standUebernehmen(vid, k, true),
    onSuccess: setVorschau,
  });
  const uebernehmen = useMutation({
    mutationFn: () => api.standUebernehmen(vid, quelle!, false),
    onSuccess: () => {
      setQuelle(null);
      setVorschau(null);
      qc.invalidateQueries({ queryKey: ["verbuende", vid] });
    },
  });
  if (!writable || !data || data.length === 0) return null;
  return (
    <>
      {data.map((q) => (
        <Alert
          key={q.kuerzel}
          color="blue"
          icon={<IconTransfer />}
          title={t("Bewertungen aus dem bisherigen Katalog")}
        >
          <Group justify="space-between" align="flex-end">
            <Text size="sm" maw={720}>
              {t(
                "Aus {{kuerzel}} liegen {{bewertet}} Bewertungen vor. Über die BSI-Zuordnung lassen sich {{vorschlaege}} offene Anforderungen vorbelegen – als Vorschlag mit Quellenangabe, den du prüfst.",
                { ...q },
              )}
            </Text>
            <Button
              size="xs"
              variant="light"
              loading={pruefen.isPending && quelle === q.kuerzel}
              onClick={() => (setQuelle(q.kuerzel), pruefen.mutate(q.kuerzel))}
            >
              {t("Vorschau")}
            </Button>
          </Group>
        </Alert>
      ))}
      <Modal
        opened={!!vorschau}
        onClose={() => setVorschau(null)}
        title={t("Umsetzungsstand übernehmen")}
        size="lg"
      >
        {vorschau && (
          <Stack>
            <Text size="sm">
              {t(
                "Vorbelegt werden: {{ja}} „ja“, {{teilweise}} „teilweise“, {{nein}} „nein“.",
                {
                  ja: vorschau.je.ja ?? 0,
                  teilweise: vorschau.je.teilweise ?? 0,
                  nein: vorschau.je.nein ?? 0,
                },
              )}
            </Text>
            <Text size="sm" c="dimmed">
              {t(
                "„ja“ nur bei gleichwertiger Zuordnung; bei Teilüberdeckung höchstens „teilweise“. Vorhandene Bewertungen bleiben unverändert. Jeder Wert trägt die Quelle in der Begründung.",
              )}
            </Text>
            {vorschau.beispiele.length > 0 && (
              <List size="sm">
                {vorschau.beispiele.map((b) => (
                  <List.Item key={b}>{b}</List.Item>
                ))}
              </List>
            )}
            {uebernehmen.error && (
              <Alert color="red">{uebernehmen.error.message}</Alert>
            )}
            <Group justify="flex-end">
              <Button
                loading={uebernehmen.isPending}
                onClick={() => uebernehmen.mutate()}
              >
                {t("Übernehmen")}
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </>
  );
}
