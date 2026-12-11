import { Select } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useApi } from "../lib/context";

/** Names of the people of the tenant (username → display name). */
export function useBenutzer() {
  const api = useApi();
  const q = useQuery({
    queryKey: ["benutzer"],
    queryFn: api.benutzer,
    staleTime: 60_000,
  });
  const namen = new Map(
    (q.data ?? []).map((b) => [b.username, b.name || b.username]),
  );
  return {
    liste: q.data ?? [],
    name: (u?: string) => (u ? (namen.get(u) ?? u) : ""),
  };
}

/** Chooses the person who documents the implementation (write role). */
export function ZuweisungsAuswahl(props: {
  value: string;
  onChange: (username: string) => void;
  label?: string;
  size?: "xs" | "sm";
  disabled?: boolean;
  placeholder?: string;
}) {
  const { t } = useTranslation();
  const { liste } = useBenutzer();
  return (
    <Select
      size={props.size ?? "sm"}
      label={props.label}
      aria-label={props.label ? undefined : t("Zuständige Person")}
      placeholder={props.placeholder ?? t("Niemand zugewiesen")}
      searchable
      clearable
      disabled={props.disabled}
      data={liste
        .filter((b) => b.bearbeiten)
        .map((b) => ({
          value: b.username,
          label: b.name ? `${b.name} (${b.username})` : b.username,
        }))}
      value={props.value || null}
      onChange={(v) => props.onChange(v ?? "")}
      nothingFoundMessage={t(
        "Nur Personen mit Bearbeitungsrecht, die sich schon einmal angemeldet haben",
      )}
    />
  );
}
