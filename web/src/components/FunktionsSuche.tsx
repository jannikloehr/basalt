import { useMemo, useRef, useState } from "react";
import { Kbd, Stack, Text, TextInput, UnstyledButton } from "@mantine/core";
import { useHotkeys } from "@mantine/hooks";
import { IconSearch } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate, useRouterState } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { useApi } from "../lib/context";

// Searchable destinations: pages of the portal and of the open Verbund.
const GLOBAL = [
  ["/", "Cockpit"],
  ["/aufgaben", "Meine Aufgaben"],
  ["/verbuende", "Informationsverbünde"],
  ["/kataloge", "Kataloge"],
  ["/gefaehrdungen", "Gefährdungen"],
  ["/nis2", "NIS2-Betroffenheit"],
  ["/import", "Import"],
  ["/einstellungen", "Einstellungen"],
  ["/audit", "Änderungsprotokoll"],
  ["/hilfe", "Hilfe (Benutzerhandbuch)"],
] as const;
const VERBUND = [
  ["", "Übersicht"],
  ["/struktur", "Strukturanalyse"],
  ["/graph", "Abhängigkeiten"],
  ["/netzplan", "Netzplan"],
  ["/schutzbedarf", "Schutzbedarf"],
  ["/check", "Modellierung & Check"],
  ["/risiko", "Risikoanalyse"],
  ["/bcm", "BCM (200-4)"],
  ["/methodik", "Methodik-Check"],
  ["/audits", "Audits"],
  ["/reports", "Reports"],
  ["/stammdaten", "Stammdaten & Historie"],
] as const;

/** Quick search for functions and information domains (Ctrl/Cmd+K). */
export function FunktionsSuche() {
  const { t } = useTranslation();
  const api = useApi();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const verbundId = pathname.match(/^\/verbuende\/([0-9a-f-]{36})/)?.[1];
  const [suche, setSuche] = useState("");
  const [aktiv, setAktiv] = useState(0);
  const ref = useRef<HTMLInputElement>(null);
  useHotkeys([["mod+K", () => ref.current?.focus()]]);
  const verbuende = useQuery({
    queryKey: ["verbuende"],
    queryFn: api.listVerbuende,
    enabled: suche.length > 0,
  });

  const treffer = useMemo(() => {
    const s = suche.trim().toLowerCase();
    if (!s) return [];
    const ziele: { to: string; label: string; hinweis?: string }[] = [
      ...GLOBAL.map(([to, l]) => ({ to, label: t(l) })),
      ...(verbundId
        ? VERBUND.map(([p, l]) => ({
            to: `/verbuende/${verbundId}${p}`,
            label: t(l),
            hinweis: t("im geöffneten Verbund"),
          }))
        : []),
      ...(verbuende.data ?? []).map((v) => ({
        to: `/verbuende/${v.id}`,
        label: v.name,
        hinweis: t("Informationsverbund"),
      })),
    ];
    return ziele.filter((z) => z.label.toLowerCase().includes(s)).slice(0, 8);
  }, [suche, verbundId, verbuende.data, t]);

  const oeffnen = (to: string) => {
    setSuche("");
    void navigate({ to });
  };
  return (
    <div role="search">
      <TextInput
        ref={ref}
        size="sm"
        mb="xs"
        placeholder={t("Funktionen suchen …")}
        aria-label={t("Funktionen und Informationsverbünde suchen")}
        leftSection={<IconSearch size={14} />}
        rightSection={<Kbd size="xs">⌘K</Kbd>}
        rightSectionWidth={44}
        value={suche}
        onChange={(e) => {
          setSuche(e.currentTarget.value);
          setAktiv(0);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown")
            setAktiv((a) => Math.min(a + 1, treffer.length - 1));
          else if (e.key === "ArrowUp") setAktiv((a) => Math.max(a - 1, 0));
          else if (e.key === "Enter" && treffer[aktiv])
            oeffnen(treffer[aktiv].to);
          else if (e.key === "Escape") setSuche("");
          else return;
          e.preventDefault();
        }}
        aria-controls="suche-treffer"
        aria-activedescendant={treffer[aktiv] ? `suche-${aktiv}` : undefined}
      />
      {suche && (
        <Stack gap={2} id="suche-treffer" role="listbox" mb="sm">
          {treffer.length === 0 && (
            <Text size="sm" c="dimmed" px="sm">
              {t("Keine Treffer.")}
            </Text>
          )}
          {treffer.map((z, i) => (
            <UnstyledButton
              key={z.to}
              id={`suche-${i}`}
              role="option"
              aria-selected={i === aktiv}
              className="suche-treffer"
              data-aktiv={i === aktiv || undefined}
              onClick={() => oeffnen(z.to)}
              onMouseEnter={() => setAktiv(i)}
            >
              <Text size="sm">{z.label}</Text>
              {z.hinweis && (
                <Text size="xs" c="dimmed">
                  {z.hinweis}
                </Text>
              )}
            </UnstyledButton>
          ))}
        </Stack>
      )}
    </div>
  );
}
