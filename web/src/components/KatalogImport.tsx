import { useState } from "react";
import { Alert, Badge, Button, Card, FileInput, Group, List, SegmentedControl, SimpleGrid, Stack, Text, TextInput, Title } from "@mantine/core";
import { IconAlertTriangle, IconCheck, IconDownload, IconTable, IconUpload } from "@tabler/icons-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import type { KatalogImportErgebnis } from "../api";
import { useApi } from "../lib/context";

const FORMAT: Record<string, string> = { xlsx: "Excel", csv: "CSV", oscal: "OSCAL-Katalog" };

/** Import of user-defined Bausteine/catalogs (AIC4, C5, own measures). */
export function KatalogImport() {
  const api = useApi();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [datei, setDatei] = useState<File | null>(null);
  const [felder, setFelder] = useState({ titel: "", kuerzel: "", version: "", typ: window.location.hash === "#gefaehrdungen" ? "gefaehrdungen" : "", modellierung: "" });
  const [vorschau, setVorschau] = useState<KatalogImportErgebnis | null>(null);
  const [ergebnis, setErgebnis] = useState<KatalogImportErgebnis | null>(null);
  const reset = () => {
    setVorschau(null);
    setErgebnis(null);
  };
  const pruefen = useMutation({
    mutationFn: () => api.importKatalog(datei!, felder, true),
    onSuccess: (r) => {
      setVorschau(r);
      setErgebnis(null);
    },
  });
  const importieren = useMutation({
    mutationFn: () => api.importKatalog(datei!, felder, false),
    onSuccess: (r) => {
      setErgebnis(r);
      qc.invalidateQueries({ queryKey: ["kataloge"] });
    },
  });
  const set = (k: keyof typeof felder) => (e: React.ChangeEvent<HTMLInputElement>) => {
    setFelder({ ...felder, [k]: e.currentTarget.value });
    reset();
  };
  const d = ergebnis ?? vorschau;

  return (
    <Stack>
      <Card>
        <Group justify="space-between" align="flex-start" mb="sm">
          <div style={{ flex: 1 }}>
            <Title order={4}>Eigene Bausteine und Kataloge</Title>
            <Text size="sm" c="dimmed">
              Benutzerdefinierte Bausteine – z. B. AIC4, C5 oder Maßnahmen als Ergebnis einer Risikoanalyse – als Excel/CSV
              nach Vorlage oder als OSCAL-Katalog. Die Spalte „Gefährdungen“ verknüpft jede Anforderung mit den Gefährdungen,
              die sie mindert; die Risikoanalyse nutzt sie als Maßnahmen.
            </Text>
          </div>
          <Button variant="light" leftSection={<IconDownload size={16} />} onClick={() => api.downloadVorlage()}>
            Excel-Vorlage
          </Button>
        </Group>
        <SimpleGrid cols={{ base: 1, md: 4 }} mb="sm">
          <TextInput label="Titel" placeholder="aus Datei/Dateiname" value={felder.titel} onChange={set("titel")} maxLength={200} />
          <TextInput label="Kürzel" placeholder="automatisch" value={felder.kuerzel} onChange={set("kuerzel")} maxLength={40} />
          <TextInput label="Version" placeholder="heutiges Datum" value={felder.version} onChange={set("version")} maxLength={60} />
          <TextInput label="Typ" placeholder="eigen (z. B. aic4, c5, gefaehrdungen)" value={felder.typ} onChange={set("typ")} maxLength={40}
            description={felder.typ === "gefaehrdungen" ? "Gefährdungsliste: Spalten Kennung, Titel, Text" : undefined} />
        </SimpleGrid>
        <Stack gap={4} mb="sm">
          <Text size="sm" fw={500}>
            Modellierung
          </Text>
          <SegmentedControl
            value={felder.modellierung}
            onChange={(v) => {
              setFelder({ ...felder, modellierung: v });
              reset();
            }}
            data={[
              { value: "", label: "automatisch" },
              { value: "baustein", label: "als Bausteine (Zielobjekten zuordnen)" },
              { value: "zielobjekte", label: "über Zielobjekt-Angaben der Quelle" },
            ]}
          />
          <Text size="xs" c="dimmed">
            „Als Bausteine“ entspricht benutzerdefinierten Bausteinen in verinice: jeder Baustein wird im Check bewusst
            einem Zielobjekt zugeordnet. Automatisch: OSCAL-Kataloge mit Zielobjekten (z. B. A5) über die Zielobjekte,
            Tabellen als Bausteine.
          </Text>
        </Stack>
        <Group align="flex-end">
          <FileInput
            label="Datei"
            placeholder="XLSX, CSV oder OSCAL-JSON …"
            accept=".xlsx,.csv,.json,application/json,text/csv"
            leftSection={<IconTable size={16} />}
            value={datei}
            onChange={(f) => {
              setDatei(f);
              reset();
            }}
            style={{ flex: 1 }}
            clearable
          />
          <Button leftSection={<IconUpload size={16} />} disabled={!datei} loading={pruefen.isPending} onClick={() => pruefen.mutate()}>
            Vorschau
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
            <Alert color="green" icon={<IconCheck />} title="Katalog importiert">
              <Group justify="space-between">
                <Text size="sm">
                  „{ergebnis.katalog.titel}“ steht jetzt unter Kataloge bereit und kann je Informationsverbund unter
                  „Kataloge wählen“ aktiviert werden.
                </Text>
                <Button size="xs" variant="light" onClick={() => navigate({ to: "/kataloge/$id", params: { id: ergebnis.katalog.id } })}>
                  Katalog öffnen
                </Button>
              </Group>
            </Alert>
          )}
          <Card>
            <Group justify="space-between" mb="md">
              <div>
                <Title order={4}>{d.katalog.titel}</Title>
                <Text size="xs" c="dimmed">
                  {d.katalog.kuerzel} · Version {d.katalog.version} · Typ {d.katalog.typ} · {FORMAT[d.format] ?? d.format} ·{" "}
                  {d.modellierung === "baustein" ? "Modellierung als Bausteine" : "Modellierung über Zielobjekte"}
                </Text>
              </div>
            </Group>
            <SimpleGrid cols={{ base: 2, md: 4 }}>
              <Zahl titel="Bausteine" wert={d.bausteine} />
              <Zahl titel="Anforderungen" wert={d.anforderungen} />
              <Zahl titel="mindern Gefährdungen" wert={d.mitGefaehrdung} />
              {d.eigeneGefaehrdungen > 0 && <Zahl titel="eigene Gefährdungen (Liste zum Katalog)" wert={d.eigeneGefaehrdungen} />}
              <Zahl titel="Gefährdungen" wert={d.gefaehrdungen.length} />
            </SimpleGrid>
            {d.gefaehrdungen.length > 0 && (
              <Group gap={4} mt="md">
                {d.gefaehrdungen.slice(0, 40).map((g) => (
                  <Badge key={g} variant="light" color={g.startsWith("G 0.") ? "orange" : "grape"}>
                    {g}
                  </Badge>
                ))}
                {d.gefaehrdungen.length > 40 && <Text size="xs">+{d.gefaehrdungen.length - 40} weitere</Text>}
              </Group>
            )}
          </Card>
          {d.warnungen.length > 0 && (
            <Alert color="yellow" icon={<IconAlertTriangle />} title="Hinweise">
              <List size="sm">
                {d.warnungen.slice(0, 50).map((w) => (
                  <List.Item key={w}>{w}</List.Item>
                ))}
              </List>
            </Alert>
          )}
          {vorschau && !ergebnis && (
            <Group justify="flex-end">
              <Button size="md" loading={importieren.isPending} onClick={() => importieren.mutate()}>
                Katalog anlegen
              </Button>
            </Group>
          )}
          {importieren.error && <Alert color="red">{importieren.error.message}</Alert>}
        </>
      )}
    </Stack>
  );
}

function Zahl({ titel, wert }: { titel: string; wert: number }) {
  return (
    <Card withBorder p="sm" radius="md">
      <Text size="xs" c="dimmed" tt="uppercase">
        {titel}
      </Text>
      <Text fz={26} fw={700}>
        {wert}
      </Text>
    </Card>
  );
}
