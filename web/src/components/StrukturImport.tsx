import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Button,
  Code,
  FileInput,
  Group,
  List,
  Modal,
  SimpleGrid,
  Stack,
  Text,
} from "@mantine/core";
import { IconFileImport } from "@tabler/icons-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { StrukturImportErgebnis } from "../api";
import { useApi } from "../lib/context";
import { tServer } from "../i18n";

/** Import of target objects from a CMDB export, inventory or network scan
 * (CSV/XLSX) into this Verbund: dry run first, then apply. */
export function StrukturImport({
  vid,
  opened,
  onClose,
}: {
  vid: string;
  opened: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [datei, setDatei] = useState<File | null>(null);
  const [vorschau, setVorschau] = useState<StrukturImportErgebnis | null>(null);
  const lauf = useMutation({
    mutationFn: (probelauf: boolean) =>
      api.importStruktur(vid, datei!, probelauf),
    onSuccess: (r) => {
      if (r.probelauf) {
        setVorschau(r);
        return;
      }
      qc.invalidateQueries({ queryKey: ["verbuende", vid] });
      notifications.show({
        color: "green",
        message: t(
          "Import übernommen: {{neu}} neu, {{akt}} aktualisiert, {{bez}} Beziehungen",
          { neu: r.neu, akt: r.aktualisiert, bez: r.beziehungen },
        ),
      });
      schliessen();
    },
    onError: (e) =>
      notifications.show({ color: "red", message: tServer(e.message) }),
  });
  const schliessen = () => {
    setDatei(null);
    setVorschau(null);
    onClose();
  };
  const zahlen: [string, number][] = vorschau
    ? [
        [t("neu"), vorschau.neu],
        [t("aktualisiert"), vorschau.aktualisiert],
        [t("unverändert"), vorschau.unveraendert],
        [t("Beziehungen"), vorschau.beziehungen],
      ]
    : [];
  return (
    <Modal
      opened={opened}
      onClose={schliessen}
      title={t("Zielobjekte importieren")}
      size="lg"
    >
      <Stack>
        <Text size="sm">
          {t(
            "CSV oder Excel, z. B. ein Export aus der CMDB, dem Inventar oder einem Netzwerkscan. Pflichtspalten: Name und Typ. Optional: CMDB-ID, Kürzel, Beschreibung, Anzahl, Verantwortlich sowie Netz, Raum, Läuft auf, Hängt ab von und Kommuniziert mit (legen Beziehungen an). Auch ein Netzplan aus draw.io oder Visio (.vsdx): Formen werden Zielobjekte, Container Netze, Linien Verbindungen.",
          )}
        </Text>
        <Code block>
          CMDB-ID;Name;Typ;Anzahl;Netz;Raum{"\n"}
          CI-17;srv-db01;Server;;Server-LAN;RZ 1{"\n"}CI-42;Clients
          Büro;Client;40;Büro-LAN;
        </Code>
        <Text size="xs" c="dimmed">
          {t(
            "Vorhandene Zielobjekte werden über CMDB-ID, Kürzel oder Name und Typ erkannt und aktualisiert; leere Zellen ändern nichts. Basalt löscht nichts: Was in der Datei fehlt, wird nur aufgeführt.",
          )}
        </Text>
        <FileInput
          label={t("Datei")}
          accept=".csv,.xlsx,.drawio,.xml,.vsdx"
          leftSection={<IconFileImport size={16} />}
          value={datei}
          onChange={(f) => {
            setDatei(f);
            setVorschau(null);
          }}
        />
        {vorschau && (
          <Stack gap="xs">
            <SimpleGrid cols={4}>
              {zahlen.map(([l, n]) => (
                <div key={l}>
                  <Text size="xs" c="dimmed">
                    {l}
                  </Text>
                  <Text fw={700} fz={22}>
                    {n}
                  </Text>
                </div>
              ))}
            </SimpleGrid>
            {vorschau.warnungen.length > 0 && (
              <Alert color="yellow" title={t("Hinweise")}>
                <List size="sm">
                  {vorschau.warnungen.map((w, i) => (
                    <List.Item key={i}>{w}</List.Item>
                  ))}
                </List>
              </Alert>
            )}
            {vorschau.nichtInDatei.length > 0 && (
              <Alert color="gray" title={t("Nicht mehr in der Datei")}>
                <Text size="sm" mb={4}>
                  {t(
                    "Diese Zielobjekte stammen aus einem früheren Import, fehlen aber jetzt. Basalt löscht sie nicht – bitte prüfen.",
                  )}
                </Text>
                <Text size="sm">{vorschau.nichtInDatei.join(", ")}</Text>
              </Alert>
            )}
          </Stack>
        )}
        <Group justify="flex-end">
          <Button variant="default" onClick={schliessen}>
            {t("Abbrechen")}
          </Button>
          {vorschau ? (
            <Button loading={lauf.isPending} onClick={() => lauf.mutate(false)}>
              {t("Übernehmen")}
            </Button>
          ) : (
            <Button
              disabled={!datei}
              loading={lauf.isPending}
              onClick={() => lauf.mutate(true)}
            >
              {t("Vorschau")}
            </Button>
          )}
        </Group>
      </Stack>
    </Modal>
  );
}
