import { useTranslation } from "react-i18next";
import { Badge } from "@mantine/core";
import type { CheckStatistik, UmsetzungsStatus } from "../api";

export const STATUS: {
  value: UmsetzungsStatus;
  label: string;
  color: string;
}[] = [
  { value: "offen", label: "offen", color: "gray" },
  { value: "ja", label: "umgesetzt", color: "green" },
  { value: "teilweise", label: "teilweise", color: "yellow" },
  { value: "nein", label: "nicht umgesetzt", color: "red" },
  { value: "entbehrlich", label: "entbehrlich", color: "blue" },
];

export const statusInfo = (s: UmsetzungsStatus) =>
  STATUS.find((x) => x.value === s) ?? STATUS[0];

export function StatusBadge({ status }: { status: UmsetzungsStatus }) {
  const { t } = useTranslation();
  const s = statusInfo(status);
  return (
    <Badge
      color={s.color}
      variant={status === "offen" ? "outline" : "light"}
      w={120}
    >
      {t(s.label)}
    </Badge>
  );
}

/** Share of requirements that are implemented or justified as dispensable. */
export const umsetzungsgrad = (s: CheckStatistik) =>
  s.gesamt
    ? Math.round(((s.ja + s.entbehrlich + s.teilweise * 0.5) / s.gesamt) * 100)
    : 0;

export const GRUND_LABEL: Record<string, string> = {
  kategorie: "Zielobjekt-Kategorie",
  verbund: "übergreifend",
  fallback: "kein passendes Objekt",
  manuell: "manuell",
};

/** Progress sections for Mantine Progress.Root. */
export function statusSections(s: CheckStatistik) {
  return STATUS.filter((x) => x.value !== "offen").map((x) => ({
    value: s.gesamt ? (s[x.value as keyof CheckStatistik] / s.gesamt) * 100 : 0,
    color: x.color,
    label: x.label,
    count: s[x.value as keyof CheckStatistik],
  }));
}
