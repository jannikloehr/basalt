import { Badge, Group, Text, Tooltip } from "@mantine/core";
import {
  IconArrowDown,
  IconArrowUp,
  IconArrowsDownUp,
  IconPencil,
} from "@tabler/icons-react";
import type { Grundwert, SbMethode, SchutzbedarfWert } from "../api";

export const GRUNDWERTE: { key: Grundwert; label: string; short: string }[] = [
  { key: "vertraulichkeit", label: "Vertraulichkeit", short: "V" },
  { key: "integritaet", label: "Integrität", short: "I" },
  { key: "verfuegbarkeit", label: "Verfügbarkeit", short: "A" },
];

export const STUFEN: { value: number; label: string; color: string }[] = [
  { value: 1, label: "unkritisch", color: "gray" },
  { value: 2, label: "normal", color: "green" },
  { value: 3, label: "hoch", color: "orange" },
  { value: 4, label: "sehr hoch", color: "red" },
];

export const stufe = (v: number | null | undefined) =>
  STUFEN.find((s) => s.value === v);

export const METHODEN: { value: SbMethode; label: string; hint: string }[] = [
  {
    value: "maximum",
    label: "Vererbt",
    hint: "Maximumprinzip: höchster Schutzbedarf aller abhängigen Objekte",
  },
  {
    value: "manuell",
    label: "Manuell",
    hint: "Direkt festgelegt (typisch für Geschäftsprozesse und Informationen)",
  },
  {
    value: "kumulation",
    label: "Kumulation",
    hint: "Höher als vererbt, weil sich viele Schäden summieren",
  },
  {
    value: "verteilung",
    label: "Verteilung",
    hint: "Niedriger als vererbt, z. B. durch Redundanz",
  },
];

export const HINWEISE: Record<string, string> = {
  nicht_bewertet: "Noch nicht bewertet",
  keine_abhaengigkeiten:
    "Keine abhängigen Objekte – Wert kann nicht vererbt werden; Beziehungen ergänzen oder manuell festlegen",
  kumulation_nicht_hoeher: "Kumulation, aber nicht höher als der vererbte Wert",
  verteilung_nicht_niedriger:
    "Verteilung, aber nicht niedriger als der vererbte Wert",
  manuell_unter_vererbt:
    "Manueller Wert liegt unter dem, was abhängige Objekte benötigen",
  begruendung_fehlt: "Begründung fehlt (Abweichung vom Maximumprinzip)",
  kumulation_pruefen: "Viele abhängige Objekte – Kumulationseffekt prüfen",
};

// Default category definitions (BSI 200-2, Kap. 8.2.1), adaptable per organisation later.
export const DEFINITIONEN = [
  {
    stufe: "normal",
    text: "Die Schadensauswirkungen sind begrenzt und überschaubar.",
  },
  { stufe: "hoch", text: "Die Schadensauswirkungen können beträchtlich sein." },
  {
    stufe: "sehr hoch",
    text: "Die Schadensauswirkungen können ein existenziell bedrohliches, katastrophales Ausmaß erreichen.",
  },
];

const METHOD_ICON: Record<SbMethode, typeof IconPencil> = {
  maximum: IconArrowDown,
  manuell: IconPencil,
  kumulation: IconArrowUp,
  verteilung: IconArrowsDownUp,
};

/** Compact cell: colored level badge with a small method icon. */
export function SbCell({ w }: { w: SchutzbedarfWert | undefined }) {
  if (!w) return null;
  const s = stufe(w.effektiv);
  const Icon = METHOD_ICON[w.methode];
  const relevantHints = w.hinweise.filter((h) => h !== "nicht_bewertet");
  return (
    <Tooltip
      label={
        <div>
          <Text size="xs" fw={600}>
            {METHODEN.find((m) => m.value === w.methode)?.label}
            {w.vererbt !== null && ` · vererbt: ${stufe(w.vererbt)?.label}`}
          </Text>
          {relevantHints.map((h) => (
            <Text size="xs" key={h}>
              ⚠ {HINWEISE[h] ?? h}
            </Text>
          ))}
        </div>
      }
    >
      <Group gap={4} wrap="nowrap">
        <Badge
          color={s?.color ?? "gray"}
          variant={s ? "filled" : "outline"}
          leftSection={<Icon size={11} />}
          w={104}
          styles={{ label: { overflow: "visible" } }}
        >
          {s?.label ?? "offen"}
        </Badge>
        {relevantHints.length > 0 && (
          <Text c="yellow.7" size="sm" fw={700}>
            !
          </Text>
        )}
      </Group>
    </Tooltip>
  );
}
