import { Kommentare } from "../../components/Kommentare";
import { useSearch } from "@tanstack/react-router";
import i18n, { tServer } from "../../i18n";
import { useTranslation } from "react-i18next";
import { RisikoFreigabe } from "../../components/RisikoFreigabe";
import { useEffect, useMemo, useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Chip,
  Divider,
  Drawer,
  Grid,
  Group,
  Loader,
  Modal,
  NavLink,
  ScrollArea,
  SegmentedControl,
  Select,
  Stack,
  Switch,
  Table,
  Text,
  TextInput,
  Textarea,
  Title,
  Tooltip,
} from "@mantine/core";
import {
  IconAlertTriangle,
  IconPlus,
  IconSearch,
  IconShieldCheck,
} from "@tabler/icons-react";
import { Blaettern, useSeiten } from "../../components/Blaettern";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import {
  canWrite,
  type Behandlung,
  type RisikoGefaehrdung,
  type RisikoInput,
  type RisikoMatrix,
  type RisikoObjekt,
} from "../../api";
import { useApi, useMe } from "../../lib/context";
import { TypIcon, useRegistry } from "../../lib/registry";
import { StatusBadge } from "../../lib/check";
import { useVerbundId } from "./VerbundLayout";
import { Kreuzreferenz } from "../../components/Kreuzreferenz";
import { Fehler } from "../../components/Fehler";
import { gefTitel } from "../../lib/gefaehrdungenEN";

export const KATEGORIE_FARBE = ["gray", "green", "yellow", "orange", "red"];

export const BEHANDLUNG: {
  value: Behandlung;
  label: string;
  hinweis: string;
}[] = [
  { value: "offen", label: "offen", hinweis: "noch nicht entschieden" },
  {
    value: "reduktion",
    label: "Reduktion",
    hinweis: "zusätzliche Sicherheitsmaßnahmen umsetzen",
  },
  {
    value: "vermeidung",
    label: "Vermeidung",
    hinweis: "Umstrukturierung, Risiko entfällt",
  },
  {
    value: "transfer",
    label: "Transfer",
    hinweis: "Verlagerung, z. B. Versicherung oder Dienstleister",
  },
  {
    value: "akzeptanz",
    label: "Übernahme",
    hinweis: "Risiko bewusst akzeptieren (begründen)",
  },
];

const GRUNDWERTE = [
  { value: "vertraulichkeit", label: "Vertraulichkeit" },
  { value: "integritaet", label: "Integrität" },
  { value: "verfuegbarkeit", label: "Verfügbarkeit" },
];

const key = (id: string | null) => id ?? "verbund";

export function KategorieBadge({
  m,
  k,
  leer = "nicht bewertet",
}: {
  m: RisikoMatrix;
  k: number;
  leer?: string;
}) {
  if (!k)
    return leer === "–" ? (
      <Text size="sm" c="dimmed">
        –
      </Text>
    ) : (
      <Badge variant="outline" color="gray">
        {leer}
      </Badge>
    );
  return (
    <Badge
      color={KATEGORIE_FARBE[k]}
      variant={k > m.akzeptanzBis ? "filled" : "light"}
    >
      {m.kategorien[k - 1]}
    </Badge>
  );
}

export function RisikoPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const writable = canWrite(me);
  const [alle, setAlle] = useState(false);
  const [ziel, setZiel] = useState<string | null>(null);
  const [offen, setOffen] = useState<RisikoGefaehrdung | null>(null);
  const [neu, setNeu] = useState(false);
  const [manuell, setManuell] = useState(false);
  const [ansicht, setAnsicht] = useState("gefaehrdungen");
  const [zielSuche, setZielSuche] = useState("");

  // Deep link to a risk (comments): the server names its object.
  const such = useSearch({ strict: false }) as { risiko?: string };
  const [verlinkt, setVerlinkt] = useState<string | null>(null);
  const linkOffen = !!such.risiko && verlinkt !== such.risiko;
  // Only the selected object carries its threats (large Verbünde); the
  // list keeps showing while the next object loads.
  const anfrage = linkOffen
    ? { risiko: such.risiko }
    : { ziel: ziel ?? "keins" };
  const q = useQuery({
    queryKey: [
      "verbuende",
      vid,
      "risikoanalyse",
      anfrage.risiko ? `risiko:${anfrage.risiko}` : anfrage.ziel,
    ],
    queryFn: () => api.risikoanalyse(vid, anfrage),
    placeholderData: keepPreviousData,
    // Each response repeats the list: don't keep one per visited object.
    gcTime: 0,
  });
  const objekte = useQuery({
    queryKey: ["verbuende", vid, "zielobjekte"],
    queryFn: () => api.listZielobjekte(vid),
  });
  const byId = useMemo(
    () => new Map((objekte.data ?? []).map((z) => [z.id, z])),
    [objekte.data],
  );
  const d = q.data;

  const liste = useMemo(() => {
    if (!d) return [];
    const typOrder = (id: string | null) =>
      id ? reg.objekttypen.findIndex((t) => t.key === byId.get(id)?.typ) : -1;
    return d.objekte
      .filter((o) => alle || o.erforderlich || o.bewertet > 0)
      .sort(
        (a, b) =>
          typOrder(a.zielobjektId) - typOrder(b.zielobjektId) ||
          (byId.get(a.zielobjektId ?? "")?.kuerzel ?? "").localeCompare(
            byId.get(b.zielobjektId ?? "")?.kuerzel ?? "",
            "de",
            { numeric: true },
          ),
      );
  }, [d, alle, byId, reg.objekttypen]);

  useEffect(() => {
    if (liste.length && !liste.some((o) => key(o.zielobjektId) === ziel))
      setZiel(key(liste[0].zielobjektId));
  }, [liste, ziel]);

  // Deep link: open the risk a comment belongs to (once per link).
  useEffect(() => {
    if (!d || !linkOffen || q.isPlaceholderData) return;
    if (d.ziel) {
      const o = d.objekte.find((x) => key(x.zielobjektId) === d.ziel);
      const g = o?.gefaehrdungen.find((x) => x.risiko?.id === such.risiko);
      setAlle(true);
      setZiel(d.ziel);
      if (g) setOffen(g);
    }
    setVerlinkt(such.risiko!);
  }, [d, linkOffen, q.isPlaceholderData, such.risiko]);

  const gefiltert = useMemo(() => {
    const s = zielSuche.trim().toLowerCase();
    if (!s) return liste;
    return liste.filter((o) => {
      const z = o.zielobjektId ? byId.get(o.zielobjektId) : undefined;
      return !z || `${z.kuerzel} ${z.name}`.toLowerCase().includes(s);
    });
  }, [liste, zielSuche, byId]);
  const { eintraege: seite, leiste } = useSeiten(gefiltert, [zielSuche, alle]);
  // Show the page with the selected object (deep links).
  const zielIndex = gefiltert.findIndex((o) => key(o.zielobjektId) === ziel);
  useEffect(() => {
    if (zielIndex >= 0)
      leiste.setSeite(Math.floor(zielIndex / leiste.groesse) + 1);
  }, [ziel, zielIndex >= 0]); // eslint-disable-line react-hooks/exhaustive-deps

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["verbuende", vid, "risikoanalyse"] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };

  if (q.isLoading || objekte.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  if (!d) return null;
  const m = d.matrix;
  // The threats are those of d.ziel only; until the selected object is
  // loaded, its entry has none.
  const laedt = q.isPlaceholderData || d.ziel !== ziel;
  const aktuell = laedt
    ? undefined
    : d.objekte.find((o) => key(o.zielobjektId) === ziel);
  const name = (o: RisikoObjekt) => {
    if (!o.zielobjektId) return t("Informationsverbund (übergreifend)");
    const z = byId.get(o.zielobjektId);
    return z ? `${z.kuerzel} ${z.name}` : "?";
  };
  const st = d.statistik;

  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2} size="h3">
            {t("Risikoanalyse (BSI-Standard 200-3)")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Für Zielobjekte mit hohem oder sehr hohem Schutzbedarf, ohne passenden Baustein oder mit besonderen Einsatzbedingungen: Gefährdungsübersicht aus den modellierten Anforderungen, Einstufung nach Häufigkeit und Auswirkung, Behandlung des Risikos und Restrisiko.",
            )}
          </Text>
        </div>
        <Group>
          <Kennzahl
            titel={t("Zielobjekte mit Bedarf")}
            wert={st.objekte_erforderlich ?? 0}
          />
          <Kennzahl titel={t("bewertete Risiken")} wert={st.risiken ?? 0} />
          <Kennzahl
            titel={t("offen über Akzeptanz")}
            wert={st.offen ?? 0}
            warn
          />
          <MatrixKarte m={m} />
        </Group>
      </Group>

      <Grid gap="md">
        <Grid.Col span={{ base: 12, md: 4, lg: 3 }}>
          <Card p="xs">
            <Switch
              size="xs"
              mb="xs"
              label={t("Alle Zielobjekte anzeigen")}
              checked={alle}
              onChange={(e) => setAlle(e.currentTarget.checked)}
            />
            {liste.length > 25 && (
              <TextInput
                size="xs"
                mb="xs"
                leftSection={<IconSearch size={14} />}
                placeholder={t("Zielobjekt suchen")}
                aria-label={t("Zielobjekt suchen")}
                value={zielSuche}
                onChange={(e) => setZielSuche(e.currentTarget.value)}
              />
            )}
            <ScrollArea.Autosize mah="70vh">
              {liste.length === 0 && (
                <Text size="sm" c="dimmed" p="xs">
                  {t(
                    "Kein Zielobjekt benötigt nach den Kriterien eine Risikoanalyse.",
                  )}
                </Text>
              )}
              {seite.map((o) => {
                const z = o.zielobjektId ? byId.get(o.zielobjektId) : undefined;
                return (
                  <NavLink
                    key={key(o.zielobjektId)}
                    active={key(o.zielobjektId) === ziel}
                    onClick={() => setZiel(key(o.zielobjektId))}
                    leftSection={
                      z ? (
                        <TypIcon typ={reg.typ(z.typ)} size={16} />
                      ) : (
                        <IconShieldCheck size={16} />
                      )
                    }
                    label={name(o)}
                    description={`${o.bewertet}/${o.anzahlGefaehrdungen} bewertet${o.erforderlich ? "" : " · kein Bedarf"}`}
                    rightSection={
                      o.hoechsteKategorie > 0 ? (
                        <KategorieBadge m={m} k={o.hoechsteKategorie} />
                      ) : undefined
                    }
                  />
                );
              })}
            </ScrollArea.Autosize>
            <Blaettern {...leiste} />
          </Card>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 8, lg: 9 }}>
          {laedt && liste.length > 0 && <Loader />}
          {aktuell && (
            <Stack>
              <Card>
                <Group justify="space-between" align="flex-start">
                  <div>
                    <Title order={3} size="h4">
                      {name(aktuell)}
                    </Title>
                    {aktuell.erforderlich ? (
                      <Group gap={4} mt={4}>
                        {aktuell.gruende.map((g) => (
                          <Badge key={g} color="orange" variant="light">
                            {tServer(g)}
                          </Badge>
                        ))}
                      </Group>
                    ) : (
                      <Text size="sm" c="dimmed">
                        {aktuell.manuell === false
                          ? `Keine Risikoanalyse erforderlich: ${aktuell.manuellGrund}`
                          : "Nach den Kriterien von 200-3 keine Risikoanalyse erforderlich."}
                      </Text>
                    )}
                  </div>
                  {writable && aktuell.zielobjektId && (
                    <Group gap="xs">
                      <Button
                        size="xs"
                        variant="light"
                        onClick={() => setManuell(true)}
                      >
                        {t("Bedarf festlegen")}
                      </Button>
                      <Button
                        size="xs"
                        leftSection={<IconPlus size={14} />}
                        onClick={() => setNeu(true)}
                      >
                        {t("Gefährdung hinzufügen")}
                      </Button>
                    </Group>
                  )}
                  {writable && !aktuell.zielobjektId && (
                    <Button
                      size="xs"
                      leftSection={<IconPlus size={14} />}
                      onClick={() => setNeu(true)}
                    >
                      {t("Gefährdung hinzufügen")}
                    </Button>
                  )}
                </Group>
              </Card>
              <SegmentedControl
                value={ansicht}
                onChange={setAnsicht}
                data={[
                  {
                    value: "gefaehrdungen",
                    label: t("Gefährdungsübersicht & Bewertung"),
                  },
                  { value: "krt", label: t("Kreuzreferenztabelle") },
                ]}
              />
              {ansicht === "krt" && (
                <Card p={0}>
                  <Kreuzreferenz
                    o={aktuell}
                    anforderungen={d.anforderungen}
                    titel={d.gefaehrdungen}
                    dateiname={name(aktuell)}
                  />
                </Card>
              )}
              {ansicht === "gefaehrdungen" && (
                <Card p={0}>
                  <Table highlightOnHover verticalSpacing="xs" fz="sm">
                    <Table.Thead>
                      <Table.Tr>
                        <Table.Th w={90}>{t("Kennung")}</Table.Th>
                        <Table.Th>{t("Gefährdung")}</Table.Th>
                        <Table.Th w={150}>{t("Maßnahmen")}</Table.Th>
                        <Table.Th w={110}>{t("Risiko")}</Table.Th>
                        <Table.Th w={110}>{t("Behandlung")}</Table.Th>
                        <Table.Th w={110}>{t("Restrisiko")}</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {aktuell.gefaehrdungen.map((g) => {
                        const umgesetzt = g.massnahmen.filter(
                          (x) => x.status === "ja",
                        ).length;
                        const r = g.risiko;
                        return (
                          <Table.Tr
                            key={g.kennung}
                            style={{ cursor: "pointer" }}
                            onClick={() => setOffen(g)}
                          >
                            <Table.Td ff="monospace" fz="xs">
                              {g.kennung}
                            </Table.Td>
                            <Table.Td>
                              {gefTitel(
                                g.kennung,
                                g.titel || r?.titel || g.kennung,
                                i18n.language,
                              )}
                            </Table.Td>
                            <Table.Td>
                              {g.massnahmen.length > 0 ? (
                                <Text size="xs">
                                  {umgesetzt}/{g.massnahmen.length} umgesetzt
                                </Text>
                              ) : (
                                <Text size="xs" c="dimmed">
                                  {t("keine Anforderung")}
                                </Text>
                              )}
                            </Table.Td>
                            <Table.Td>
                              <KategorieBadge
                                m={m}
                                k={r?.kategorie ?? 0}
                                leer="–"
                              />
                            </Table.Td>
                            <Table.Td>
                              {r
                                ? BEHANDLUNG.find(
                                    (b) => b.value === r.behandlung,
                                  )?.label
                                : "–"}
                            </Table.Td>
                            <Table.Td>
                              {r && r.behandlung !== "offen" ? (
                                <KategorieBadge
                                  m={m}
                                  k={r.kategorieRest}
                                  leer="–"
                                />
                              ) : (
                                "–"
                              )}
                            </Table.Td>
                          </Table.Tr>
                        );
                      })}
                    </Table.Tbody>
                  </Table>
                  {aktuell.gefaehrdungen.length === 0 && (
                    <Text p="md" size="sm" c="dimmed">
                      {t(
                        "Für dieses Zielobjekt sind keine Anforderungen mit Gefährdungsbezug modelliert. Ergänze Gefährdungen manuell (elementare Gefährdungen oder eigene Szenarien).",
                      )}
                    </Text>
                  )}
                </Card>
              )}
            </Stack>
          )}
        </Grid.Col>
      </Grid>

      {offen && aktuell && (
        <RisikoDrawer
          key={offen.kennung}
          g={offen}
          zielobjektId={aktuell.zielobjektId}
          titel={name(aktuell)}
          m={m}
          anforderungen={d.anforderungen}
          writable={writable}
          onClose={() => setOffen(null)}
          onSaved={() => {
            refresh();
            setOffen(null);
          }}
        />
      )}
      {neu && aktuell && (
        <NeueGefaehrdung
          vorhanden={aktuell.gefaehrdungen.map((g) => g.kennung)}
          gefaehrdungen={d.gefaehrdungen}
          onClose={() => setNeu(false)}
          onWeiter={(kennung, titel) => {
            setNeu(false);
            setOffen({ kennung, titel, massnahmen: [], risiko: null });
          }}
        />
      )}
      {manuell && aktuell?.zielobjektId && (
        <BedarfModal
          o={aktuell}
          onClose={() => setManuell(false)}
          onSave={async (wert, begruendung) => {
            try {
              if (wert === null)
                await api.deleteRisikoObjekt(vid, aktuell.zielobjektId!);
              else
                await api.putRisikoObjekt(
                  vid,
                  aktuell.zielobjektId!,
                  wert,
                  begruendung,
                );
              refresh();
              setManuell(false);
            } catch (e) {
              notifications.show({
                color: "red",
                message: (e as Error).message,
              });
            }
          }}
        />
      )}
    </Stack>
  );
}

function Kennzahl({
  titel,
  wert,
  warn,
}: {
  titel: string;
  wert: number;
  warn?: boolean;
}) {
  return (
    <Card p="sm" miw={120}>
      <Text size="sm" c="dimmed">
        {titel}
      </Text>
      <Text fz={26} fw={700} c={warn && wert > 0 ? "red" : undefined}>
        {wert}
      </Text>
    </Card>
  );
}

export function MatrixKarte({
  m,
  h,
  a,
}: {
  m: RisikoMatrix;
  h?: number | null;
  a?: number | null;
}) {
  const { t } = useTranslation();
  return (
    <Card p="xs">
      <Text size="xs" c="dimmed" mb={4}>
        {t("Risikomatrix")} {m.standard ? "(BSI 200-3)" : "(angepasst)"}
      </Text>
      <table style={{ borderCollapse: "collapse", fontSize: 10 }}>
        <tbody>
          {[3, 2, 1, 0].map((hi) => (
            <tr key={hi}>
              <td
                style={{
                  paddingRight: 4,
                  textAlign: "right",
                  whiteSpace: "nowrap",
                }}
              >
                {m.haeufigkeiten[hi]}
              </td>
              {[0, 1, 2, 3].map((ai) => {
                const k = m.zellen[hi][ai];
                const aktiv = h === hi + 1 && a === ai + 1;
                return (
                  <td
                    key={ai}
                    title={`${tServer(m.haeufigkeiten[hi])} × ${tServer(m.auswirkungen[ai])}: ${tServer(m.kategorien[k - 1])}`}
                    style={{
                      width: 22,
                      height: 16,
                      background: `var(--mantine-color-${KATEGORIE_FARBE[k]}-${aktiv ? 8 : 5})`,
                      outline: aktiv
                        ? "2px solid var(--mantine-color-text)"
                        : undefined,
                      border: "1px solid var(--mantine-color-body)",
                    }}
                  />
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
      <Text size="xs" c="dimmed" ta="right">
        {t("Auswirkung →")}
      </Text>
    </Card>
  );
}

function RisikoDrawer(props: {
  g: RisikoGefaehrdung;
  zielobjektId: string | null;
  titel: string;
  m: RisikoMatrix;
  anforderungen: Record<string, { kennung: string; titel: string }>;
  writable: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const { g, m } = props;
  const api = useApi();
  const vid = useVerbundId();
  const r = g.risiko;
  const [f, setF] = useState<RisikoInput>({
    zielobjektId: props.zielobjektId,
    gefaehrdung: g.kennung,
    titel: r?.titel ?? (g.titel || ""),
    beschreibung: r?.beschreibung ?? "",
    grundwerte: r?.grundwerte ?? [],
    haeufigkeit: r?.haeufigkeit ?? null,
    auswirkung: r?.auswirkung ?? null,
    behandlung: r?.behandlung ?? "offen",
    massnahmen: r?.massnahmen ?? "",
    anforderungIds: r?.anforderungIds ?? [],
    haeufigkeitRest: r?.haeufigkeitRest ?? null,
    auswirkungRest: r?.auswirkungRest ?? null,
    begruendung: r?.begruendung ?? "",
    verantwortlich: r?.verantwortlich ?? "",
    termin: r?.termin ?? null,
    version: r?.version ?? 0,
  });
  const set = <K extends keyof RisikoInput>(k: K, v: RisikoInput[K]) =>
    setF({ ...f, [k]: v });
  const kat =
    f.haeufigkeit && f.auswirkung
      ? m.zellen[f.haeufigkeit - 1][f.auswirkung - 1]
      : 0;
  const katRest =
    f.haeufigkeitRest && f.auswirkungRest
      ? m.zellen[f.haeufigkeitRest - 1][f.auswirkungRest - 1]
      : 0;
  const stufen = (labels: string[]) =>
    labels.map((l, i) => ({ value: String(i + 1), label: l }));
  const brauchtBegruendung =
    f.behandlung === "akzeptanz" || f.behandlung === "transfer";
  const save = useMutation({
    mutationFn: () => api.putRisiko(vid, f),
    onSuccess: () => {
      notifications.show({ color: "green", message: t("Risiko gespeichert") });
      props.onSaved();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const ro = !props.writable;

  return (
    <Drawer
      opened
      onClose={props.onClose}
      position="right"
      size="xl"
      title={
        <Text fw={700}>
          {g.kennung} {gefTitel(g.kennung, g.titel, i18n.language)}
        </Text>
      }
    >
      <Stack>
        <Text size="sm" c="dimmed">
          {props.titel}
        </Text>
        {!g.kennung.startsWith("G 0.") && (
          <TextInput
            label={t("Bezeichnung des Szenarios")}
            value={f.titel}
            onChange={(e) => set("titel", e.currentTarget.value)}
            readOnly={ro}
            maxLength={300}
          />
        )}
        <Textarea
          label={t("Gefährdungsszenario")}
          description={t(
            "Wie wirkt die Gefährdung auf dieses Zielobjekt? (200-3, Kap. 4)",
          )}
          autosize
          minRows={2}
          value={f.beschreibung}
          onChange={(e) => set("beschreibung", e.currentTarget.value)}
          readOnly={ro}
        />
        <Chip.Group
          multiple
          value={f.grundwerte}
          onChange={(v) => set("grundwerte", v)}
        >
          <Group gap="xs">
            <Text size="sm" fw={500}>
              {t("Betroffene Grundwerte")}
            </Text>
            {GRUNDWERTE.map((x) => (
              <Chip key={x.value} value={x.value} size="xs" disabled={ro}>
                {t(x.label)}
              </Chip>
            ))}
          </Group>
        </Chip.Group>
        {g.massnahmen.length > 0 && (
          <Card withBorder p="xs">
            <Text size="sm" fw={500} mb={4}>
              {t("Vorhandene Sicherheitsanforderungen gegen diese Gefährdung")}
            </Text>
            <Stack gap={2}>
              {g.massnahmen.map((x) => {
                const a = props.anforderungen[x.anforderungId];
                return (
                  <Group key={x.anforderungId} gap="xs" wrap="nowrap">
                    <StatusBadge status={x.status} />
                    <Text size="xs" ff="monospace">
                      {a?.kennung}
                    </Text>
                    <Text size="xs" lineClamp={1} style={{ flex: 1 }}>
                      {a?.titel}
                    </Text>
                    {x.abgeleitet && (
                      <Tooltip
                        label={t(
                          "Gefährdungsbezug über die Zuordnung Kompendium → Grundschutz++ abgeleitet",
                        )}
                      >
                        <Badge size="xs" variant="outline">
                          abgeleitet
                        </Badge>
                      </Tooltip>
                    )}
                  </Group>
                );
              })}
            </Stack>
          </Card>
        )}
        <Title order={4} size="h5">
          {t("Einstufung")}
        </Title>
        <Group grow align="flex-end">
          <Select
            label={t("Eintrittshäufigkeit")}
            data={stufen(m.haeufigkeiten)}
            value={f.haeufigkeit ? String(f.haeufigkeit) : null}
            onChange={(v) => set("haeufigkeit", v ? Number(v) : null)}
            readOnly={ro}
            clearable
          />
          <Select
            label={t("Auswirkung")}
            data={stufen(m.auswirkungen)}
            value={f.auswirkung ? String(f.auswirkung) : null}
            onChange={(v) => set("auswirkung", v ? Number(v) : null)}
            readOnly={ro}
            clearable
          />
          <Stack gap={4}>
            <Text size="sm" fw={500}>
              {t("Risikokategorie")}
            </Text>
            <KategorieBadge m={m} k={kat} />
          </Stack>
        </Group>
        <Title order={4} size="h5">
          {t("Behandlung")}
        </Title>
        <SegmentedControl
          value={f.behandlung}
          onChange={(v) => set("behandlung", v as Behandlung)}
          data={BEHANDLUNG.map((b) => ({ value: b.value, label: b.label }))}
          readOnly={ro}
        />
        <Text size="xs" c="dimmed">
          {BEHANDLUNG.find((b) => b.value === f.behandlung)?.hinweis}
          {kat > 0 &&
            kat <= m.akzeptanzBis &&
            " · Die Kategorie liegt innerhalb der Akzeptanzgrenze."}
        </Text>
        <Textarea
          label={t("Zusätzliche Maßnahmen")}
          autosize
          minRows={2}
          value={f.massnahmen}
          onChange={(e) => set("massnahmen", e.currentTarget.value)}
          readOnly={ro}
        />
        <Textarea
          label={t("Begründung")}
          description={
            brauchtBegruendung
              ? "Pflicht bei Risikoübernahme und -transfer"
              : undefined
          }
          withAsterisk={brauchtBegruendung}
          autosize
          minRows={2}
          value={f.begruendung}
          onChange={(e) => set("begruendung", e.currentTarget.value)}
          readOnly={ro}
        />
        {f.behandlung !== "offen" && (
          <Group grow align="flex-end">
            <Select
              label={t("Häufigkeit danach")}
              data={stufen(m.haeufigkeiten)}
              value={f.haeufigkeitRest ? String(f.haeufigkeitRest) : null}
              onChange={(v) => set("haeufigkeitRest", v ? Number(v) : null)}
              readOnly={ro}
              clearable
            />
            <Select
              label={t("Auswirkung danach")}
              data={stufen(m.auswirkungen)}
              value={f.auswirkungRest ? String(f.auswirkungRest) : null}
              onChange={(v) => set("auswirkungRest", v ? Number(v) : null)}
              readOnly={ro}
              clearable
            />
            <Stack gap={4}>
              <Text size="sm" fw={500}>
                {t("Restrisiko")}
              </Text>
              <KategorieBadge m={m} k={katRest} leer="–" />
            </Stack>
          </Group>
        )}
        <Group grow>
          <TextInput
            label={t("Verantwortlich")}
            value={f.verantwortlich}
            onChange={(e) => set("verantwortlich", e.currentTarget.value)}
            readOnly={ro}
            maxLength={200}
          />
          <TextInput
            label={t("Termin")}
            type="date"
            value={f.termin ?? ""}
            onChange={(e) => set("termin", e.currentTarget.value || null)}
            readOnly={ro}
          />
        </Group>
        {r && r.behandlung === "akzeptanz" && (
          <RisikoFreigabe r={r} onChanged={props.onSaved} />
        )}
        <Group justify="space-between">
          <MatrixKarte m={m} h={f.haeufigkeit} a={f.auswirkung} />
          {props.writable && (
            <Button
              onClick={() => save.mutate()}
              loading={save.isPending}
              disabled={brauchtBegruendung && !f.begruendung.trim()}
            >
              {t("Speichern")}
            </Button>
          )}
        </Group>
        {r && (
          <>
            <Divider />
            <Kommentare vid={vid} ziel={{ objekt: "risiko", risikoId: r.id }} />
          </>
        )}
      </Stack>
    </Drawer>
  );
}

function NeueGefaehrdung(props: {
  vorhanden: string[];
  gefaehrdungen: Record<string, string>;
  onClose: () => void;
  onWeiter: (kennung: string, titel: string) => void;
}) {
  const { t } = useTranslation();
  const [art, setArt] = useState("elementar");
  const [g0, setG0] = useState<string | null>(null);
  const [eigen, setEigen] = useState({ kennung: "", titel: "" });
  const eintraege = Object.entries(props.gefaehrdungen)
    .filter(([k]) => !props.vorhanden.includes(k))
    .sort(([a], [b]) => a.localeCompare(b, "de", { numeric: true }))
    .map(([k, titel]) => ({
      value: k,
      label: `${k} ${gefTitel(k, titel, i18n.language)}`,
    }));
  // Elementary and AI threats side by side, then further ones.
  const gruppe = (k: string) =>
    /^G 0\.\d+$/.test(k)
      ? t("Elementare Gefährdungen")
      : /^KI-G[ .]?\d/.test(k)
        ? t("KI-Gefährdungen")
        : t("Weitere Gefährdungen");
  const data = [
    t("Elementare Gefährdungen"),
    t("KI-Gefährdungen"),
    t("Weitere Gefährdungen"),
  ]
    .map((g) => ({
      group: g,
      items: eintraege.filter((e) => gruppe(e.value) === g),
    }))
    .filter((g) => g.items.length > 0);
  return (
    <Modal opened onClose={props.onClose} title={t("Gefährdung hinzufügen")}>
      <Stack>
        <SegmentedControl
          value={art}
          onChange={setArt}
          data={[
            { value: "elementar", label: t("Aus Gefährdungsliste") },
            { value: "eigen", label: t("Eigenes Szenario") },
          ]}
        />
        {art === "elementar" ? (
          <Select
            label={t("Gefährdung")}
            data={data}
            value={g0}
            onChange={setG0}
            searchable
          />
        ) : (
          <>
            <TextInput
              label={t("Kennung")}
              placeholder="z. B. KI-R1"
              value={eigen.kennung}
              maxLength={60}
              onChange={(e) =>
                setEigen({ ...eigen, kennung: e.currentTarget.value })
              }
            />
            <TextInput
              label={t("Bezeichnung")}
              placeholder={t("z. B. Prompt-Injection")}
              value={eigen.titel}
              maxLength={300}
              onChange={(e) =>
                setEigen({ ...eigen, titel: e.currentTarget.value })
              }
            />
            <Text size="xs" c="dimmed">
              {t(
                "Zusätzliche Gefährdungen nach 200-3, Kap. 4.2 – etwa aus Bausteinen außerhalb des Kompendiums.",
              )}
            </Text>
          </>
        )}
        <Group justify="flex-end">
          <Button
            disabled={
              art === "elementar"
                ? !g0
                : !eigen.kennung.trim() ||
                  props.vorhanden.includes(eigen.kennung.trim())
            }
            onClick={() =>
              art === "elementar"
                ? props.onWeiter(g0!, props.gefaehrdungen[g0!] ?? "")
                : props.onWeiter(`${eigen.kennung.trim()}`, eigen.titel.trim())
            }
          >
            {t("Weiter zur Bewertung")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function BedarfModal({
  o,
  onClose,
  onSave,
}: {
  o: RisikoObjekt;
  onClose: () => void;
  onSave: (wert: boolean | null, begruendung: string) => void;
}) {
  const { t } = useTranslation();
  const [wert, setWert] = useState(
    o.manuell === null ? "auto" : o.manuell ? "ja" : "nein",
  );
  const [begruendung, setBegruendung] = useState(o.manuellGrund);
  return (
    <Modal opened onClose={onClose} title={t("Bedarf an Risikoanalyse")}>
      <Stack>
        <SegmentedControl
          value={wert}
          onChange={setWert}
          data={[
            { value: "auto", label: t("nach Kriterien") },
            { value: "ja", label: "erforderlich" },
            { value: "nein", label: t("nicht erforderlich") },
          ]}
        />
        <Text size="xs" c="dimmed">
          {t(
            "„Erforderlich“ z. B. bei besonderen Einsatzbedingungen (200-3, Kap. 3). „Nicht erforderlich“ übersteuert die Kriterien und muss begründet werden.",
          )}
        </Text>
        {wert !== "auto" && (
          <Textarea
            label={t("Begründung")}
            withAsterisk
            autosize
            minRows={2}
            value={begruendung}
            onChange={(e) => setBegruendung(e.currentTarget.value)}
          />
        )}
        {wert === "nein" && o.gruende.length > 0 && (
          <Alert color="yellow" icon={<IconAlertTriangle />}>
            {t("Nach den Kriterien ist eine Risikoanalyse erforderlich:")}{" "}
            {o.gruende.map(tServer).join(", ")}.
          </Alert>
        )}
        <Group justify="flex-end">
          <Button
            disabled={wert !== "auto" && !begruendung.trim()}
            onClick={() =>
              onSave(wert === "auto" ? null : wert === "ja", begruendung.trim())
            }
          >
            {t("Übernehmen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
