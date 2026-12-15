import { tServer } from "../../i18n";
import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Badge,
  Button,
  Card,
  Group,
  Select,
  SimpleGrid,
  Stack,
  Text,
  ThemeIcon,
  Title,
} from "@mantine/core";
import {
  IconFileExport,
  IconFileSpreadsheet,
  IconFileText,
  IconFileTypeCsv,
  IconFileTypeDocx,
  IconFileTypePdf,
  IconReportAnalytics,
} from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { useApi } from "../../lib/context";
import { useVerbundId } from "./VerbundLayout";

const FORMAT = {
  pdf: { label: "PDF", icon: IconFileTypePdf, color: "red" },
  docx: { label: "Word", icon: IconFileTypeDocx, color: "blue" },
  xlsx: { label: "Excel", icon: IconFileSpreadsheet, color: "green" },
  csv: { label: "CSV", icon: IconFileTypeCsv, color: "gray" },
} as const;

const EINSTUFUNGEN = [
  "Öffentlich",
  "Intern",
  "Vertraulich",
  "Streng vertraulich",
  "VS-NfD",
];

export function ReportsPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  // Only reports whose catalogs are assigned to this Verbund.
  const { data: typen } = useQuery({
    queryKey: ["verbuende", vid, "reports"],
    queryFn: () => api.reportsFuer(vid),
  });
  const { data: branding } = useQuery({
    queryKey: ["branding"],
    queryFn: api.branding,
  });
  const [einstufung, setEinstufung] = useState<string | null>(null);
  const [laeuft, setLaeuft] = useState<string | null>(null);

  const download = async (typ: string, format: string) => {
    setLaeuft(`${typ}.${format}`);
    try {
      const name = await api.downloadReport(vid, typ, format, einstufung ?? "");
      notifications.show({ color: "green", message: `${name} erstellt` });
    } catch (e) {
      notifications.show({ color: "red", message: (e as Error).message });
    } finally {
      setLaeuft(null);
    }
  };

  return (
    <Stack>
      <Group justify="space-between" align="flex-end">
        <div>
          <Title order={2} size="h3">
            {t("Reports")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Referenzdokumente nach BSI-Zertifizierungsschema und Management Summary – immer mit dem aktuellen Stand und im Corporate Design deiner Organisation (Einstellungen → Branding).",
            )}
          </Text>
        </div>
        <Select
          label={t("Einstufung")}
          placeholder={
            branding?.einstufung
              ? `Standard: ${branding.einstufung}`
              : "Standard"
          }
          data={EINSTUFUNGEN}
          value={einstufung}
          onChange={setEinstufung}
          clearable
          w={220}
        />
      </Group>
      <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }}>
        {(typen ?? []).map((t) => (
          <Card key={t.key}>
            <Group align="flex-start" wrap="nowrap" mb="md">
              <ThemeIcon size={42} radius="md" variant="light">
                {t.kennung ? (
                  <IconFileText size={22} />
                ) : (
                  <IconReportAnalytics size={22} />
                )}
              </ThemeIcon>
              <div>
                <Group gap={6}>
                  {t.kennung && <Badge variant="outline">{t.kennung}</Badge>}
                  <Text fw={700}>{tServer(t.titel)}</Text>
                </Group>
                <Text size="sm" c="dimmed">
                  {tServer(t.beschreibung)}
                </Text>
              </div>
            </Group>
            <Group gap={6}>
              {t.formate.map((f) => {
                const info = FORMAT[f as keyof typeof FORMAT];
                return (
                  <Button
                    key={f}
                    size="xs"
                    variant="light"
                    color={info?.color}
                    leftSection={info && <info.icon size={16} />}
                    loading={laeuft === `${t.key}.${f}`}
                    onClick={() => download(t.key, f)}
                  >
                    {info?.label ?? f}
                  </Button>
                );
              })}
            </Group>
          </Card>
        ))}
      </SimpleGrid>
      <Title order={3} size="h4" mt="md">
        {t("Export des Informationsverbunds")}
      </Title>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <ExportKarte
          titel={t("Basalt-Archiv")}
          text="Verlustfreie Sicherung des gesamten Verbunds (Zielobjekte, Abhängigkeiten, Schutzbedarf, Modellierung, Check, Risikoanalyse, eigene Kataloge) – zum Umzug in eine andere Instanz oder zum Wiederherstellen über Import."
          format="basalt"
        />
        <ExportKarte
          titel={t("verinice-Archiv (VNA)")}
          text={t(
            "Für verinice (modernisierter IT-Grundschutz): Zielobjekte in ihren Gruppen, Schutzbedarf mit Vererbungsmethode und Begründung, Abhängigkeiten, Modellierung und Umsetzungsstand aller Kataloge. Nicht enthalten: Informationen, Gebäude, Dienstleister, Personen und die Risikoanalyse; die readme.txt im Archiv nennt, was fehlt. Ein erneuter Import in verinice aktualisiert statt zu verdoppeln.",
          )}
          format="vna"
        />
        <ExportKarte
          titel={t("OSCAL System Security Plan")}
          text="Austauschformat OSCAL 1.1.3 (NIST): Zielobjekte als Komponenten, Schutzbedarf als Impact Level, Umsetzungsstand je Anforderung und Komponente."
          format="oscal-ssp"
        />
        <ExportKarte
          titel={t("OSCAL Plan of Action and Milestones")}
          text="Realisierungsplan als OSCAL POA&M: offene Anforderungen mit Verantwortlichen und Terminen sowie die Risiken der Risikoanalyse mit Behandlungsstatus und elementaren Gefährdungen."
          format="oscal-poam"
        />
      </SimpleGrid>
    </Stack>
  );
}

function ExportKarte({
  titel,
  text,
  format,
}: {
  titel: string;
  text: string;
  format: "basalt" | "vna" | "oscal-ssp" | "oscal-poam";
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const [laeuft, setLaeuft] = useState(false);
  return (
    <Card>
      <Text fw={700}>{titel}</Text>
      <Text size="sm" c="dimmed" mb="sm">
        {text}
      </Text>
      <Group>
        <Button
          size="xs"
          variant="light"
          leftSection={<IconFileExport size={16} />}
          loading={laeuft}
          onClick={async () => {
            setLaeuft(true);
            try {
              await api.downloadExport(vid, format);
            } catch (e) {
              notifications.show({
                color: "red",
                message: (e as Error).message,
              });
            } finally {
              setLaeuft(false);
            }
          }}
        >
          {t("JSON herunterladen")}
        </Button>
      </Group>
    </Card>
  );
}
