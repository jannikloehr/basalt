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
  Stepper,
  Table,
  Tabs,
  Text,
  Title,
} from "@mantine/core";
import { KatalogImport } from "../components/KatalogImport";
import { BeraterBibliothek } from "../components/BeraterBibliothek";
import { ArchivImport } from "../components/ArchivImport";
import {
  IconAlertTriangle,
  IconCheck,
  IconFileImport,
  IconUpload,
} from "@tabler/icons-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { canVerwalten, type ImportErgebnis } from "../api";
import { useApi, useMe } from "../lib/context";
import { useRegistry } from "../lib/registry";
import { STATUS } from "../lib/check";
import { Fehler } from "../components/Fehler";

export function ImportPage() {
  const { t } = useTranslation();
  const { data: me } = useMe();
  if (!canVerwalten(me)) {
    return (
      <Alert color="gray">
        {t("Importe führen ISB, Berater und Administration durch.")}
      </Alert>
    );
  }
  return (
    <Stack maw={1100}>
      <div>
        <Title order={1} size="h2">
          {t("Import")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Daten aus anderen Werkzeugen übernehmen und eigene Bausteine einspielen. Jeder Import zeigt zuerst eine Vorschau und wird erst nach Bestätigung in einer Transaktion gespeichert und protokolliert.",
          )}
        </Text>
      </div>
      <Tabs
        defaultValue={
          (
            {
              "#katalog": "katalog",
              "#gefaehrdungen": "katalog",
              "#archiv": "archiv",
            } as Record<string, string>
          )[window.location.hash] ?? "vna"
        }
        keepMounted={false}
      >
        <Tabs.List mb="md">
          <Tabs.Tab value="vna">{t("verinice (VNA)")}</Tabs.Tab>
          <Tabs.Tab value="veo">verinice.veo</Tabs.Tab>
          <Tabs.Tab value="oscal-ssp">OSCAL SSP</Tabs.Tab>
          <Tabs.Tab value="katalog">
            {t("Eigene Bausteine / Kataloge")}
          </Tabs.Tab>
          <Tabs.Tab value="archiv">Basalt-Archiv</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="vna">
          <VnaImport quelle="vna" />
        </Tabs.Panel>
        <Tabs.Panel value="oscal-ssp">
          <VnaImport quelle="oscal-ssp" />
        </Tabs.Panel>
        <Tabs.Panel value="veo">
          <VnaImport quelle="veo" />
        </Tabs.Panel>
        <Tabs.Panel value="katalog">
          <BeraterBibliothek />
          <KatalogImport />
        </Tabs.Panel>
        <Tabs.Panel value="archiv">
          <ArchivImport />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}

const QUELLEN = {
  vna: {
    text: "Übernahme aus verinice (VNA-Archiv, modernisierter IT-Grundschutz): Zielobjekte, Abhängigkeiten, Schutzbedarf, modellierte Bausteine und Umsetzungsstand.",
    datei: "verinice-Export (.vna)",
    label: "verinice-Archiv",
    accept: ".vna,application/zip",
    name: "verinice",
  },
  veo: {
    text: "Übernahme aus verinice.veo (Unit-Export der Domäne IT-Grundschutz, JSON oder ZIP): je Informationsverbund die Zielobjekte, Links, Schutzbedarf, modellierte Bausteine, Umsetzungsstand und Risiken.",
    datei: "veo-Export (.json/.zip)",
    label: "veo-Unit-Export",
    accept: ".json,.zip,application/json,application/zip",
    name: "verinice.veo",
  },
  "oscal-ssp": {
    text: "Übernahme eines OSCAL System Security Plan (JSON, z. B. aus Basalt oder einem anderen GRC-Werkzeug): Komponenten als Zielobjekte mit Schutzbedarf, umgesetzte Anforderungen je Komponente. Control-IDs werden gegen alle Kataloge abgeglichen (auch Grundschutz++, NIS2, DORA).",
    datei: "OSCAL-SSP (.json)",
    label: "System Security Plan",
    accept: ".json,application/json",
    name: "OSCAL SSP",
  },
} as const;

function VnaImport({ quelle }: { quelle: keyof typeof QUELLEN }) {
  const { t } = useTranslation();
  const Q = QUELLEN[quelle];
  const api = useApi();
  const reg = useRegistry();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [datei, setDatei] = useState<File | null>(null);
  const [vorschau, setVorschau] = useState<ImportErgebnis | null>(null);
  const [ergebnis, setErgebnis] = useState<ImportErgebnis | null>(null);

  const pruefen = useMutation({
    mutationFn: () => api.importVNA(datei!, true, quelle),
    onSuccess: (r) => {
      setVorschau(r);
      setErgebnis(null);
    },
  });
  const importieren = useMutation({
    mutationFn: () => api.importVNA(datei!, false, quelle),
    onSuccess: (r) => {
      setErgebnis(r);
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      qc.invalidateQueries({ queryKey: ["audit"] });
    },
  });

  const aktiv = ergebnis ? 2 : vorschau ? 1 : 0;
  const daten = ergebnis ?? vorschau;

  return (
    <Stack>
      <Text size="sm" c="dimmed">
        {Q.text}{" "}
        {t(
          "Vorhandene Kataloge werden genutzt; eigene Bausteine landen in einem mandanteneigenen Katalog.",
        )}
      </Text>
      <Stepper active={aktiv} size="sm">
        <Stepper.Step label={t("Datei wählen")} description={Q.datei} />
        <Stepper.Step
          label={t("Vorschau prüfen")}
          description={t("es wird noch nichts gespeichert")}
        />
        <Stepper.Step
          label={t("Importieren")}
          description={t("in einer Transaktion, protokolliert")}
        />
      </Stepper>
      <Card>
        <Group align="flex-end">
          <FileInput
            label={t(Q.label)}
            placeholder={t("Datei auswählen …")}
            accept={Q.accept}
            leftSection={<IconFileImport size={16} />}
            value={datei}
            onChange={(f) => {
              setDatei(f);
              setVorschau(null);
              setErgebnis(null);
            }}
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

      {daten && (
        <>
          {ergebnis && (
            <Alert
              color="green"
              icon={<IconCheck />}
              title={t("Import abgeschlossen")}
            >
              {t(
                "Alle Daten wurden übernommen und im Änderungsprotokoll mit dem Vermerk „Import aus",
              )}{" "}
              {Q.name}
              {t("“ erfasst.")}
            </Alert>
          )}
          {daten.katalog && (
            <Text size="sm">
              {t("Abgleich gegen:")}{" "}
              <Badge variant="light">{daten.katalog.titel}</Badge>
            </Text>
          )}
          {daten.verbuende.map((v, i) => (
            <Card key={i}>
              <Group justify="space-between" mb="md">
                <Title order={3} size="h4">
                  {v.name}
                </Title>
                {v.id && (
                  <Button
                    variant="light"
                    onClick={() =>
                      navigate({ to: "/verbuende/$id", params: { id: v.id! } })
                    }
                  >
                    {t("Informationsverbund öffnen")}
                  </Button>
                )}
              </Group>
              <SimpleGrid cols={{ base: 2, md: 4 }} mb="md">
                <Kennzahl
                  titel={t("Zielobjekte")}
                  wert={Object.values(v.objekte).reduce((a, b) => a + b, 0)}
                />
                <Kennzahl
                  titel={t("Beziehungen")}
                  wert={v.beziehungen}
                  hinweis={
                    v.beziehungenVerworfen
                      ? `${v.beziehungenVerworfen} verworfen`
                      : undefined
                  }
                />
                <Kennzahl
                  titel={t("Bausteine")}
                  wert={v.bausteine}
                  hinweis={
                    v.eigeneBausteine
                      ? `${v.eigeneBausteine} eigene`
                      : undefined
                  }
                />
                <Kennzahl
                  titel={t("Anforderungen")}
                  wert={v.anforderungenZugeordnet}
                  hinweis={`von ${v.anforderungen} zugeordnet`}
                />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, md: 2 }}>
                <Table withTableBorder fz="sm">
                  <Table.Tbody>
                    {Object.entries(v.objekte).map(([typ, n]) => (
                      <Table.Tr key={typ}>
                        <Table.Td>{reg.typ(typ)?.plural ?? typ}</Table.Td>
                        <Table.Td ta="right">{n}</Table.Td>
                      </Table.Tr>
                    ))}
                    <Table.Tr>
                      <Table.Td>{t("Schutzbedarfsentscheidungen")}</Table.Td>
                      <Table.Td ta="right">{v.schutzbedarfe}</Table.Td>
                    </Table.Tr>
                  </Table.Tbody>
                </Table>
                <Table withTableBorder fz="sm">
                  <Table.Tbody>
                    {STATUS.map((s) => (
                      <Table.Tr key={s.value}>
                        <Table.Td>
                          <Badge color={s.color} variant="dot">
                            {t(s.label)}
                          </Badge>
                        </Table.Td>
                        <Table.Td ta="right">{v.status[s.value] ?? 0}</Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </SimpleGrid>
              {v.eigenerKatalog && (
                <Text size="xs" c="dimmed" mt="sm">
                  {v.eigeneAnforderungen}{" "}
                  {t(
                    "Anforderungen außerhalb des Kompendiums werden im Katalog „",
                  )}
                  {v.eigenerKatalog}
                  {t("“ angelegt und wie Kompendium-Bausteine modelliert.")}
                </Text>
              )}
              {v.genutzteKataloge.length > 0 && (
                <Text size="xs" c="dimmed" mt={4}>
                  {t("Vorhandene eigene Kataloge werden wiederverwendet:")}{" "}
                  {v.genutzteKataloge.join(", ")}.
                </Text>
              )}
              {v.risiken > 0 && (
                <Text size="xs" c="dimmed" mt={4}>
                  {v.risiken}{" "}
                  {t("Risiken werden in die Risikoanalyse übernommen.")}
                </Text>
              )}
              {v.gefaehrdungen > 0 && (
                <Text size="xs" c="dimmed" mt={4}>
                  {t(
                    "{{n}} eigene Gefährdungen (z. B. KI-Gefährdungen) werden als Gefährdungsliste angelegt; Objekte mit eigenen Gefährdungen werden für die Risikoanalyse vorgemerkt.",
                    { n: v.gefaehrdungen },
                  )}
                </Text>
              )}
              {v.hinzugefuegt > 0 && (
                <Text size="xs" c="dimmed" mt={4}>
                  {v.hinzugefuegt}{" "}
                  {t(
                    "in der Quelle modellierte Zuordnungen, die die Modellierungsregeln nicht automatisch treffen, werden als begründete Ergänzung übernommen.",
                  )}
                </Text>
              )}
            </Card>
          ))}
          {daten.warnungen.length > 0 && (
            <Alert
              color="yellow"
              icon={<IconAlertTriangle />}
              title={t("Hinweise")}
            >
              <List size="sm">
                {daten.warnungen.map((w) => (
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
                {t("Jetzt importieren")}
              </Button>
            </Group>
          )}
          {importieren.error && <Fehler kompakt error={importieren.error} />}
        </>
      )}
    </Stack>
  );
}

function Kennzahl({
  titel,
  wert,
  hinweis,
}: {
  titel: string;
  wert: number;
  hinweis?: string;
}) {
  return (
    <Card withBorder p="sm" radius="md">
      <Text size="sm" c="dimmed">
        {titel}
      </Text>
      <Text fz={26} fw={700}>
        {wert}
      </Text>
      {hinweis && (
        <Text size="xs" c="dimmed">
          {hinweis}
        </Text>
      )}
    </Card>
  );
}
