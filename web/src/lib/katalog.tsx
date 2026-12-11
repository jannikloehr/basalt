import { useTranslation } from "react-i18next";
import { Badge, Group, Tooltip } from "@mantine/core";
import type { AnforderungKurz } from "../api";

export const MODALVERB_COLOR: Record<string, string> = {
  MUSS: "red",
  SOLLTE: "orange",
  KANN: "gray",
};

export const BEZIEHUNG_LABEL: Record<string, string> = {
  "equal-to": "identisch mit",
  "equivalent-to": "gleichwertig zu",
  "subset-of": "Teilmenge von",
  "superset-of": "Obermenge von",
  "intersects-with": "überschneidet sich mit",
};

export const KATALOG_NAMEN: Record<string, string> = {
  GSPP: "Grundschutz++",
  ITGS2023: "IT-Grundschutz-Kompendium 2023",
  ISO27001: "ISO/IEC 27001:2022 Anhang A",
  NIS2: "NIS2 (Richtlinie (EU) 2022/2555)",
  DORA: "DORA (Verordnung (EU) 2022/2554)",
  AISVS: "OWASP AISVS (KI-Sicherheit)",
};

const REL = [
  { key: "vertraulichkeit", short: "V" },
  { key: "integritaet", short: "I" },
  { key: "verfuegbarkeit", short: "A" },
  { key: "authentizitaet", short: "Au" },
] as const;

/** Compact badges: modal verb, level, effort and C/I/A relevance. */
export function AnforderungBadges({
  a,
  withRelevanz = true,
}: {
  a: AnforderungKurz;
  withRelevanz?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Group gap={4} wrap="nowrap">
      {a.modalverb && (
        <Badge
          size="xs"
          color={MODALVERB_COLOR[a.modalverb] ?? "gray"}
          variant="light"
          w={58}
        >
          {a.modalverb}
        </Badge>
      )}
      {a.sicherheitsniveau === "erhöht" && (
        <Tooltip label={t("Erhöhter Schutzbedarf")}>
          <Badge size="xs" color="violet" variant="light">
            {t("erhöht")}
          </Badge>
        </Tooltip>
      )}
      {a.aufwand !== null && (
        <Tooltip label={`Aufwandsstufe ${a.aufwand} von 5`}>
          <Badge size="xs" variant="outline" color="gray">
            A{a.aufwand}
          </Badge>
        </Tooltip>
      )}
      {withRelevanz &&
        REL.map((r) => {
          const v = a.relevanz?.[r.key] ?? 0;
          return v > 0 ? (
            <Tooltip
              key={r.key}
              label={`${r.key}: ${v === 2 ? "besonders relevant" : "relevant"}`}
            >
              <Badge
                size="xs"
                variant={v === 2 ? "filled" : "light"}
                color="brand"
              >
                {r.short}
              </Badge>
            </Tooltip>
          ) : null;
        })}
    </Group>
  );
}
