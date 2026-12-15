import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  FileInput,
  Group,
  List,
  SimpleGrid,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import {
  IconAlertTriangle,
  IconArchive,
  IconCheck,
  IconUpload,
} from "@tabler/icons-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import type { ArchivImportErgebnis } from "../api";
import { useApi } from "../lib/context";

const ZAEHLER: [string, string][] = [
  ["objekte", "Zielobjekte"],
  ["beziehungen", "Beziehungen"],
  ["schutzbedarf", "Schutzbedarfe"],
  ["umsetzung", "Umsetzungsstände"],
  ["ausnahmen", "Modellierungsausnahmen"],
  ["bausteinAusschluesse", "Baustein-Entscheidungen"],
  ["risiken", "Risiken"],
];
/** Shown only when the archive contains them (archive version 2). */
const ZAEHLER_OPTIONAL: [string, string][] = [
  ["nachweise", "Nachweise"],
  ["freigaben", "Risikofreigaben"],
  ["bia", "Business-Impact-Analysen"],
  ["bcmRessourcen", "BCM-Ressourcen"],
  ["soa", "SoA-Einträge"],
  ["tisax", "TISAX-Bewertungen"],
  ["audits", "Audits"],
  ["pruefpunkte", "Prüfpunkte"],
  ["kommentare", "Kommentare"],
  ["netzplan", "Netzplan-Positionen"],
];

/** Import of a Basalt-Archiv (backup or migration from another instance). */
export function ArchivImport() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [datei, setDatei] = useState<File | null>(null);
  const [vorschau, setVorschau] = useState<ArchivImportErgebnis | null>(null);
  const [ergebnis, setErgebnis] = useState<ArchivImportErgebnis | null>(null);
  const pruefen = useMutation({
    mutationFn: () => api.importArchiv(datei!, true),
    onSuccess: (r) => (setVorschau(r), setErgebnis(null)),
  });
  const importieren = useMutation({
    mutationFn: () => api.importArchiv(datei!, false),
    onSuccess: (r) => {
      setErgebnis(r);
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      qc.invalidateQueries({ queryKey: ["kataloge"] });
    },
  });
  const d = ergebnis ?? vorschau;
  return (
    <Stack>
      <Card>
        <Title order={3} size="h4">
          Basalt-Archiv
        </Title>
        <Text size="sm" c="dimmed" mb="sm">
          {t(
            "Stellt einen exportierten Informationsverbund als neuen Verbund wieder her – auch aus einer anderen Basalt-Instanz. Vorhandene Kataloge werden wiederverwendet, fehlende eigene Kataloge aus dem Archiv angelegt.",
          )}
        </Text>
        <Group align="flex-end">
          <FileInput
            label={t("Archiv (.json)")}
            placeholder={t("Datei auswählen …")}
            accept=".json,application/json"
            leftSection={<IconArchive size={16} />}
            value={datei}
            onChange={(f) => (
              setDatei(f),
              setVorschau(null),
              setErgebnis(null)
            )}
            style={{ flex: 1 }}
            clearable
          />
          <Button
            leftSection={<IconUpload size={16} />}
            disabled={!datei}
            loading={pruefen.isPending}
            onClick={() => pruefen.mutate()}
          >
            {t("Vorschau")}
          </Button>
        </Group>
        {pruefen.error && (
          <Alert color="red" mt="md">
            {pruefen.error.message}
          </Alert>
        )}
      </Card>
      {d && (
        <>
          {ergebnis && (
            <Alert
              color="green"
              icon={<IconCheck />}
              title={t("Wiederhergestellt")}
            >
              <Group justify="space-between">
                <Text size="sm">
                  „{ergebnis.name}
                  {t("“ wurde als neuer Informationsverbund angelegt.")}
                </Text>
                {ergebnis.verbundId && (
                  <Button
                    size="xs"
                    variant="light"
                    onClick={() =>
                      navigate({
                        to: "/verbuende/$id",
                        params: { id: ergebnis.verbundId! },
                      })
                    }
                  >
                    {t("Öffnen")}
                  </Button>
                )}
              </Group>
            </Alert>
          )}
          <Card>
            <Title order={3} size="h4" mb="sm">
              {d.name}
            </Title>
            <SimpleGrid cols={{ base: 2, md: 3 }}>
              {[
                ...ZAEHLER,
                ...ZAEHLER_OPTIONAL.filter(([k]) => (d.zaehler[k] ?? 0) > 0),
              ].map(([k, l]) => (
                <Card key={k} withBorder p="sm">
                  <Text size="sm" c="dimmed">
                    {t(l)}
                  </Text>
                  <Text fz={24} fw={700}>
                    {d.zaehler[k] ?? 0}
                  </Text>
                </Card>
              ))}
            </SimpleGrid>
            <Group gap={4} mt="md">
              {d.kataloge.map((k) => (
                <Badge key={k} variant="light">
                  {k}
                </Badge>
              ))}
            </Group>
          </Card>
          {d.warnungen.length > 0 && (
            <Alert
              color="yellow"
              icon={<IconAlertTriangle />}
              title={t("Hinweise")}
            >
              <List size="sm">
                {d.warnungen.map((w) => (
                  <List.Item key={w}>{w}</List.Item>
                ))}
              </List>
            </Alert>
          )}
          {vorschau && !ergebnis && (
            <Group justify="flex-end">
              <Button
                size="md"
                loading={importieren.isPending}
                onClick={() => importieren.mutate()}
              >
                {t("Wiederherstellen")}
              </Button>
            </Group>
          )}
          {importieren.error && (
            <Alert color="red">{importieren.error.message}</Alert>
          )}
        </>
      )}
    </Stack>
  );
}
