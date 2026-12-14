import { Kommentare } from "../../components/Kommentare";
import { useTranslation } from "react-i18next";
import { useEffect } from "react";
import {
  Button,
  Card,
  Group,
  SimpleGrid,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { IconArrowRight } from "@tabler/icons-react";
import { tServer } from "../../i18n";
import type { Methodik } from "../../api";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useApi } from "../../lib/context";
import { KATEGORIEN, useRegistry } from "../../lib/registry";
import { useVerbundId } from "./VerbundLayout";

// BSI 200-2 Vorgehensweise; steps become available milestone by milestone.
const SCHRITTE = [
  { label: "Strukturanalyse", description: "Zielobjekte und Abhängigkeiten" },
  {
    label: "Schutzbedarf",
    description: "Vertraulichkeit, Integrität, Verfügbarkeit",
  },
  { label: "Modellierung", description: "Bausteine zuordnen" },
  { label: "IT-Grundschutz-Check", description: "Umsetzungsstand erheben" },
  { label: "Risikoanalyse", description: "nach BSI 200-3" },
  { label: "Realisierungsplan", description: "Maßnahmen planen" },
];

export function VerbundOverview() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const { data: ov } = useQuery({
    queryKey: ["verbuende", id, "uebersicht"],
    queryFn: () => api.uebersicht(id),
  });
  // Link "#kommentare" (e.g. from "Rückfragen an mich"): scroll there once
  // the page has its content (the section is below the fold).
  useEffect(() => {
    if (!ov || window.location.hash !== "#kommentare") return;
    const t = setTimeout(
      () =>
        document
          .getElementById("kommentare")
          ?.scrollIntoView({ behavior: "smooth", block: "start" }),
      150,
    );
    return () => clearTimeout(t);
  }, [ov]);
  const { data: sb } = useQuery({
    queryKey: ["verbuende", id, "schutzbedarf"],
    queryFn: () => api.schutzbedarf(id),
  });
  const { data: mod } = useQuery({
    queryKey: ["verbuende", id, "modellierung"],
    queryFn: () => api.modellierung(id),
  });
  const { data: regel } = useQuery({
    queryKey: ["verbuende", id, "module"],
    queryFn: () => api.module(id),
  });
  const { data: methodik } = useQuery({
    queryKey: ["verbuende", id, "methodik"],
    queryFn: () => api.methodik(id),
    staleTime: 60_000,
    enabled: !!regel && (regel.grundschutz || regel.typen.length === 0),
  });
  const checkBegonnen = !!mod && mod.statistik.gesamt > mod.statistik.offen;
  const sbBegonnen = (sb ?? []).some((s) => s.gesamt !== null);
  const sbFertig =
    (sb ?? []).length > 0 &&
    (sb ?? []).every((s) =>
      Object.values(s.werte).every((w) => w.effektiv !== null),
    );

  const byKat = KATEGORIEN.map((k) => {
    const typen = reg.objekttypen
      .filter((t) => t.kategorie === k.key)
      .map((t) => t.key);
    const rows = ov?.typen.filter((t) => typen.includes(t.typ)) ?? [];
    return {
      ...k,
      objekte: rows.reduce((a, r) => a + r.objekte, 0),
      gesamt: rows.reduce((a, r) => a + r.gesamt, 0),
    };
  });
  const total = byKat.reduce((a, k) => a + k.objekte, 0);

  // Step status from the Methodik-Check (same order as SCHRITTE); the rough
  // estimate below only while it loads.
  const erledigt = (a?: string) => a === "gruen" || a === "info";
  const ampeln = methodik?.schritte.map((x) => x.ampel);
  const geschaetzt = checkBegonnen
    ? 3
    : sbFertig
      ? 2
      : sbBegonnen
        ? 1
        : total > 0
          ? 0
          : -1;
  const ersterOffener = ampeln ? ampeln.findIndex((a) => !erledigt(a)) : -1;
  const aktiv = ampeln
    ? ersterOffener === -1
      ? SCHRITTE.length
      : ersterOffener
    : geschaetzt;
  const ziele = [
    "struktur",
    "schutzbedarf",
    "check",
    "check",
    "risiko",
    "reports",
  ] as const;

  return (
    <Stack gap="lg">
      {regel && !regel.grundschutz && (
        <Card component="section" aria-labelledby="regelwerke">
          <Title order={2} size="h4" id="regelwerke" mb={4}>
            {t("Regelwerke")}
          </Title>
          <Text size="sm" c="dimmed">
            {regel.typen.length > 0
              ? `Dieser Verbund folgt ${[regel.nis2 && "NIS2", regel.dora && "DORA", regel.iso27001 && "ISO/IEC 27001", regel.tisax && "TISAX"].filter(Boolean).join(", ") || "eigenen Katalogen"} – ohne IT-Grundschutz-Vorgehen. Den Umsetzungsstand erfasst du unter „Modellierung & Check“.`
              : "Noch kein Katalog zugeordnet. Wähle unter „Modellierung & Check“ → „Kataloge wählen“ die Regelwerke dieses Verbunds."}
          </Text>
        </Card>
      )}
      {(!regel || regel.grundschutz) && methodik && (
        <NaechsterSchritt id={id} methodik={methodik} leer={total === 0} />
      )}
      {(!regel || regel.grundschutz) && (
        <section aria-labelledby="vorgehen">
          <Title order={2} size="h4" id="vorgehen" mb="sm">
            {t("Vorgehen nach BSI-Standard 200-2")}
          </Title>
          <ol className="saeulen">
            {SCHRITTE.map((s, i) => {
              // The steps build on each other (BSI 200-2): a later step
              // counts as done only once all earlier ones are, otherwise an
              // empty realisation plan would show "erledigt" on day one.
              const stand =
                i < aktiv ? "fertig" : i === aktiv ? "aktiv" : "offen";
              return (
                <li key={t(s.label)} className="saeule" data-stand={stand}>
                  <Link
                    to={`/verbuende/$id/${ziele[i]}`}
                    params={{ id }}
                    className="saeule-link"
                  >
                    <span className="saeule-koerper" aria-hidden="true" />
                    <span className="saeule-text">
                      <Text span fw={700} size="sm" display="block">
                        {i + 1}. {t(s.label)}
                      </Text>
                      <Text span size="xs" c="dimmed" display="block">
                        {t(s.description)}
                      </Text>
                      <span className="sr-only">
                        {" – "}
                        {stand === "fertig"
                          ? t("erledigt")
                          : stand === "aktiv"
                            ? t("in Arbeit")
                            : t("offen")}
                      </span>
                    </span>
                  </Link>
                </li>
              );
            })}
          </ol>
        </section>
      )}

      <Card
        padding={0}
        component="section"
        aria-labelledby="bestand"
        style={{ overflow: "hidden" }}
      >
        <Group justify="space-between" px="lg" pt="md" pb="xs">
          <Title order={2} size="h4" id="bestand">
            {t("Bestand")}
          </Title>
          <Text size="sm" c="dimmed">
            {total} {t("Zielobjekte,")} {ov?.beziehungen ?? 0}{" "}
            {t("Beziehungen")}
          </Text>
        </Group>
        <SimpleGrid
          cols={{ base: 1, sm: 2, lg: 4 }}
          spacing={0}
          className="bestand"
        >
          {byKat.map((k) => (
            <Link
              key={k.key}
              to="/verbuende/$id/struktur"
              params={{ id }}
              search={{ kategorie: k.key } as never}
              className="bestand-zelle"
            >
              <Text fz={28} fw={700} lh={1.1}>
                {k.objekte}
              </Text>
              <Text size="sm">{t(k.label)}</Text>
              {k.gesamt > k.objekte && (
                <Text size="xs" c="dimmed">
                  {k.gesamt} {t("Einheiten in Gruppen")}
                </Text>
              )}
            </Link>
          ))}
          <Link
            to="/verbuende/$id/graph"
            params={{ id }}
            className="bestand-zelle"
          >
            <Text fz={28} fw={700} lh={1.1}>
              {ov?.beziehungen ?? 0}
            </Text>
            <Text size="sm">{t("Beziehungen")}</Text>
            <Text size="xs" c="dimmed">
              {t("Grundlage der Schutzbedarfsvererbung")}
            </Text>
          </Link>
        </SimpleGrid>
      </Card>
      <Card
        component="section"
        id="kommentare"
        aria-labelledby="kommentare-titel"
      >
        <Title order={2} size="h4" id="kommentare-titel" mb="sm">
          {t("Kommentare zum Informationsverbund")}
        </Title>
        <Kommentare vid={id} ziel={{ objekt: "verbund" }} />
      </Card>
    </Stack>
  );
}

const ZIELE: Record<string, string> = {
  struktur: "struktur",
  schutzbedarf: "schutzbedarf",
  modellierung: "check",
  check: "check",
  risikoanalyse: "risiko",
  realisierung: "check",
};
const RANG: Record<string, number> = { rot: 0, gelb: 1, info: 2, gruen: 3 };

/** What to do next: the first step of the Vorgehensweise with a deficiency
 * and its most important check, straight from the Methodik-Check. */
function NaechsterSchritt({
  id,
  methodik,
  leer,
}: {
  id: string;
  methodik: Methodik;
  leer: boolean;
}) {
  const { t } = useTranslation();
  const schritt = methodik.schritte.find(
    (x) => x.ampel === "rot" || x.ampel === "gelb",
  );
  if (leer)
    return (
      <Hinweis
        farbe="blue"
        titel={t("Nächster Schritt: Strukturanalyse")}
        text={t(
          "Lege die Zielobjekte des Verbunds an – Geschäftsprozesse, Anwendungen, IT-Systeme, Netze und Räume – oder übernimm sie per Import (z. B. aus verinice).",
        )}
        ziel="struktur"
        id={id}
        knopf={t("Zielobjekte anlegen")}
      />
    );
  if (!schritt)
    return (
      <Hinweis
        farbe="green"
        titel={t("Alle Schritte ohne Mangel")}
        text={t(
          "Der Methodik-Check findet keine Lücken. Erzeuge die Referenzdokumente A.1–A.6 oder bereite ein Audit vor.",
        )}
        ziel="reports"
        id={id}
        knopf={t("Zu den Reports")}
      />
    );
  const p = [...schritt.pruefungen]
    .filter((x) => x.anzahl > 0 || x.ampel === "rot" || x.ampel === "gelb")
    .sort((a, b) => RANG[a.ampel] - RANG[b.ampel] || b.anzahl - a.anzahl)[0];
  return (
    <Hinweis
      farbe={schritt.ampel === "rot" ? "red" : "yellow"}
      titel={t("Nächster Schritt: {{s}}", { s: tServer(schritt.titel) })}
      text={
        p
          ? `${tServer(p.titel)}${p.anzahl ? ` (${p.anzahl})` : ""}: ${tServer(p.beschreibung)}`
          : ""
      }
      ziel={ZIELE[schritt.key] ?? "methodik"}
      id={id}
      knopf={t("Jetzt bearbeiten")}
      methodik
    />
  );
}

function Hinweis({
  farbe,
  titel,
  text,
  ziel,
  id,
  knopf,
  methodik,
}: {
  farbe: string;
  titel: string;
  text: string;
  ziel: string;
  id: string;
  knopf: string;
  methodik?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Card
      component="section"
      aria-label={titel}
      withBorder
      style={{ borderLeft: `4px solid var(--mantine-color-${farbe}-6)` }}
    >
      <Group justify="space-between" wrap="wrap" gap="sm">
        <div style={{ flex: 1, minWidth: 260 }}>
          <Text fw={700}>{titel}</Text>
          {text && (
            <Text size="sm" c="dimmed">
              {text}
            </Text>
          )}
        </div>
        <Group gap="xs">
          {methodik && (
            <Button
              component={Link}
              to="/verbuende/$id/methodik"
              params={{ id } as never}
              variant="subtle"
              size="xs"
            >
              {t("Alle Befunde")}
            </Button>
          )}
          <Button
            component={Link}
            to={`/verbuende/$id/${ziel}`}
            params={{ id } as never}
            size="xs"
            rightSection={<IconArrowRight size={14} />}
          >
            {knopf}
          </Button>
        </Group>
      </Group>
    </Card>
  );
}
