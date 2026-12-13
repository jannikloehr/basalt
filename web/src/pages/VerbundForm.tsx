import { useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Group,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Text,
  TextInput,
  Textarea,
} from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  BSI_KATALOGTYPEN,
  VORGEHENSWEISEN,
  type Katalog,
  type VerbundInput,
  type Vorgehensweise,
} from "../api";
import { useApi } from "../lib/context";

interface Props {
  initial?: VerbundInput;
  submitLabel: string;
  pending: boolean;
  error?: string;
  readOnly?: boolean;
  /** Creating: choose the frameworks (catalogs) first. */
  mitRegelwerken?: boolean;
  /** Editing: an IT-Grundschutz catalog is assigned (undefined = loading). */
  grundschutz?: boolean;
  onSubmit: (v: VerbundInput) => void;
}

// Framework groups shown when creating a Verbund.
const GRUPPEN: {
  titel: string;
  hinweis: string;
  passt: (k: Katalog) => boolean;
}[] = [
  {
    titel: "IT-Grundschutz (BSI)",
    hinweis:
      "Vorgehen nach BSI-Standard 200-2 mit Modellierung und Grundschutz-Check",
    passt: (k) => BSI_KATALOGTYPEN.includes(k.typ),
  },
  {
    titel: "Gesetze und Aufsicht",
    hinweis: "z. B. NIS2, DORA",
    passt: (k) => ["nis2", "dora"].includes(k.typ),
  },
  {
    titel: "Normen und Branchenstandards",
    hinweis: "z. B. ISO/IEC 27001, TISAX",
    passt: (k) => ["iso27001", "tisax"].includes(k.typ),
  },
];

export function VerbundForm({
  initial,
  submitLabel,
  pending,
  error,
  readOnly,
  mitRegelwerken,
  grundschutz,
  onSubmit,
}: Props) {
  const { t } = useTranslation();
  const api = useApi();
  const [v, setV] = useState<VerbundInput>(
    initial ?? {
      name: "",
      beschreibung: "",
      vorgehensweise: "standard",
      katalogIds: [],
      zugriffBeschraenkt: true,
    },
  );
  const kataloge = useQuery({
    queryKey: ["kataloge"],
    queryFn: api.kataloge,
    enabled: !!mitRegelwerken,
  });
  const auswahl = (kataloge.data?.kataloge ?? []).filter(
    (k) => k.aktuell && k.typ !== "gefaehrdungen",
  );
  const gewaehlt = v.katalogIds ?? [];
  const bsi = auswahl.some(
    (k) => gewaehlt.includes(k.id) && BSI_KATALOGTYPEN.includes(k.typ),
  );
  // The approach only exists with an IT-Grundschutz catalog; it follows the
  // catalogs (server side too), so it is not chosen independently.
  const zeigeVorgehen = mitRegelwerken ? bsi : grundschutz === true;
  const gruppen = [
    ...GRUPPEN,
    {
      titel: t("Eigene Kataloge"),
      hinweis: t("z. B. A5, AIC4 oder importierte Bausteine"),
      passt: (k: Katalog) => !k.system && !GRUPPEN.some((g) => g.passt(k)),
    },
  ];

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!mitRegelwerken)
          return onSubmit({
            ...v,
            vorgehensweise: grundschutz
              ? v.vorgehensweise === "keine"
                ? "standard"
                : v.vorgehensweise
              : "keine",
          });
        onSubmit({
          ...v,
          vorgehensweise: bsi
            ? v.vorgehensweise === "keine" || !v.vorgehensweise
              ? "standard"
              : v.vorgehensweise
            : "keine",
        });
      }}
    >
      <Stack>
        {error && <Alert color="red">{error}</Alert>}
        <TextInput
          label={t("Name")}
          required
          maxLength={200}
          readOnly={readOnly}
          value={v.name}
          onChange={(e) => setV({ ...v, name: e.currentTarget.value })}
          data-autofocus
        />

        {mitRegelwerken && (
          <Checkbox.Group
            label={t("Regelwerke")}
            description={t(
              "Nach welchen Anforderungen richtet sich dieser Informationsverbund? Mehrfachauswahl möglich, später unter „Kataloge wählen“ änderbar.",
            )}
            value={gewaehlt}
            onChange={(ids) => setV({ ...v, katalogIds: ids })}
          >
            <Stack gap="sm" mt="xs">
              {gruppen.map((g) => {
                const ks = auswahl.filter(g.passt);
                if (ks.length === 0) return null;
                return (
                  <div key={g.titel}>
                    <Text size="sm" fw={600}>
                      {t(g.titel)}
                    </Text>
                    <Text size="xs" c="dimmed" mb={6}>
                      {t(g.hinweis)}
                    </Text>
                    <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xs">
                      {ks.map((k) => (
                        <Checkbox
                          key={k.id}
                          value={k.id}
                          label={k.titel}
                          description={`${k.kuerzel} · ${/^\d{4}-\d{2}-\d{2}T/.test(k.version) ? k.version.slice(0, 10) : k.version}`}
                        />
                      ))}
                    </SimpleGrid>
                  </div>
                );
              })}
              {kataloge.isSuccess && gewaehlt.length === 0 && (
                <Text size="sm" c="dimmed">
                  {t(
                    "Ohne Auswahl wird der Verbund nach IT-Grundschutz angelegt; Kataloge lassen sich später zuordnen.",
                  )}
                </Text>
              )}
            </Stack>
          </Checkbox.Group>
        )}

        {zeigeVorgehen && (
          <Stack gap={4}>
            <Text size="sm" fw={500} id="vf-vorgehen">
              {t("Vorgehensweise nach BSI-Standard 200-2")}
            </Text>
            <SegmentedControl
              aria-labelledby="vf-vorgehen"
              disabled={readOnly}
              value={
                v.vorgehensweise === "keine" || !v.vorgehensweise
                  ? "standard"
                  : v.vorgehensweise
              }
              onChange={(val) =>
                setV({ ...v, vorgehensweise: val as Vorgehensweise })
              }
              data={VORGEHENSWEISEN.filter((x) => x.value !== "keine").map(
                (x) => ({ value: x.value, label: t(x.label) }),
              )}
            />
            <Text size="xs" c="dimmed">
              {t(
                "Basis: nur MUSS-Anforderungen. Standard und Kern: alle Basis- und Standard-Anforderungen, Anforderungen für erhöhten Schutzbedarf bei entsprechendem Schutzbedarf. Bei der Kern-Absicherung grenzt du den Verbund bewusst auf die Kronjuwelen und ihre Abhängigkeiten ein.",
              )}
            </Text>
          </Stack>
        )}
        {!mitRegelwerken && grundschutz === false && (
          <Text size="sm" c="dimmed">
            {t(
              "Ohne IT-Grundschutz-Katalog: Dieser Verbund folgt anderen Regelwerken (z. B. ISO 27001, TISAX, NIS2). Vorgehensweise und Methodik-Check nach BSI 200-2 entfallen. Ordne unter „Modellierung & Check“ → „Kataloge wählen“ einen Grundschutz-Katalog zu, um nach IT-Grundschutz vorzugehen.",
            )}
          </Text>
        )}
        {mitRegelwerken && !bsi && gewaehlt.length > 0 && (
          <Text size="sm" c="dimmed">
            {t(
              "Ohne IT-Grundschutz-Katalog entfallen Vorgehensweise, Modellierung nach Bausteinen und das 200-2-Vorgehen.",
            )}
          </Text>
        )}

        <Textarea
          label={t("Beschreibung / Abgrenzung des Geltungsbereichs")}
          autosize
          minRows={4}
          readOnly={readOnly}
          value={v.beschreibung}
          onChange={(e) => setV({ ...v, beschreibung: e.currentTarget.value })}
        />
        {!initial && (
          <Checkbox
            label={t("Zugriff beschränken")}
            description={t(
              "Nur du sowie ISB, Administration und Auditoren sehen den Verbund. Weitere Personen gibst du danach in den Stammdaten frei.",
            )}
            checked={v.zugriffBeschraenkt ?? false}
            onChange={(e) =>
              setV({ ...v, zugriffBeschraenkt: e.currentTarget.checked })
            }
          />
        )}
        {!readOnly && (
          <Group justify="flex-end">
            <Button type="submit" loading={pending}>
              {submitLabel}
            </Button>
          </Group>
        )}
      </Stack>
    </form>
  );
}
