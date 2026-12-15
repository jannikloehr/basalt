import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Grid,
  Group,
  Loader,
  Menu,
  Modal,
  MultiSelect,
  NavLink,
  Progress,
  ScrollArea,
  Select,
  SegmentedControl,
  Stack,
  Table,
  Text,
  TextInput,
  Textarea,
  Title,
  Tooltip,
} from "@mantine/core";
import {
  IconBooks,
  IconBuildingFactory2,
  IconChevronDown,
  IconPlus,
  IconSearch,
} from "@tabler/icons-react";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import {
  canWrite,
  type CheckEintrag,
  type CheckZiel,
  type Modellierung,
  type UmsetzungsStatus,
  type Zielobjekt,
} from "../../api";
import { useApi, useMe } from "../../lib/context";
import { TypIcon, useRegistry } from "../../lib/registry";
import { AnforderungBadges } from "../../lib/katalog";
import {
  GRUND_LABEL,
  STATUS,
  StatusBadge,
  statusInfo,
  statusSections,
  umsetzungsgrad,
} from "../../lib/check";
import { UmsetzungDrawer } from "../../components/UmsetzungDrawer";
import { useVerbundId } from "./VerbundLayout";
import { zeileOeffnet } from "../../lib/a11y";
import { useBenutzer, ZuweisungsAuswahl } from "../../components/Zuweisung";
import { useSearch } from "@tanstack/react-router";
import { useEffect } from "react";
import { KatalogUpdateHinweis } from "../../components/KatalogUpdates";
import {
  KommentarBadge,
  useOffeneKommentare,
} from "../../components/Kommentare";
import { Blaettern, useSeiten } from "../../components/Blaettern";
import { BausteinModellierung } from "../../components/BausteinModellierung";
import { StandUebernehmenHinweis } from "../../components/StandUebernehmen";
import { Fehler } from "../../components/Fehler";

const zielKey = (id: string | null) => id ?? "verbund";
/** Target from a link: an object id, otherwise the Verbund. */
const linkZiel = (z?: string) =>
  z && /^[0-9a-f-]{36}$/i.test(z) ? z : "verbund";

export function CheckPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const offeneKommentare = useOffeneKommentare(vid);
  const api = useApi();
  const reg = useRegistry();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const writable = canWrite(me);
  // Deep link from "Meine Aufgaben": ?ziel=<id|verbund>&anforderung=<id>
  const such = useSearch({ strict: false }) as {
    ziel?: string;
    anforderung?: string;
  };
  const [ziel, setZiel] = useState<string>(() => linkZiel(such.ziel));
  const [zielSuche, setZielSuche] = useState("");
  const [statusFilter, setStatusFilter] = useState("alle");
  const [bereich, setBereich] = useState<string | null>(null);
  const [modalverb, setModalverb] = useState<string | null>(null);
  const [suche, setSuche] = useState("");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [offen, setOffen] = useState<CheckEintrag | null>(null);
  const [zustaendig, setZustaendig] = useState<string | null>(null);
  const { name: benutzerName } = useBenutzer();
  const [bulkEntbehrlich, setBulkEntbehrlich] = useState(false);
  const [hinzufuegen, setHinzufuegen] = useState(false);
  const [katalogeOffen, setKatalogeOffen] = useState(false);

  // Only the selected target carries its entries (large Verbünde); the
  // list keeps showing while the next target loads.
  const mq = useQuery({
    queryKey: ["verbuende", vid, "modellierung", ziel],
    queryFn: () => api.modellierung(vid, ziel),
    placeholderData: keepPreviousData,
    // Each response repeats the list (2.5 MB at 10,000 objects): don't
    // keep one per visited target.
    gcTime: 0,
  });
  const laedtZiel = mq.isPlaceholderData;
  const objekte = useQuery({
    queryKey: ["verbuende", vid, "zielobjekte"],
    queryFn: () => api.listZielobjekte(vid),
  });
  const byId = useMemo(
    () => new Map((objekte.data ?? []).map((z) => [z.id, z])),
    [objekte.data],
  );
  const m = mq.data;

  const typOrder = (typ: string) =>
    reg.objekttypen.findIndex((t) => t.key === typ);
  const ziele = useMemo(() => {
    if (!m) return [];
    return [...m.ziele].sort((a, b) => {
      if (!a.zielobjektId) return -1;
      if (!b.zielobjektId) return 1;
      const za = byId.get(a.zielobjektId),
        zb = byId.get(b.zielobjektId);
      return (
        typOrder(za?.typ ?? "") - typOrder(zb?.typ ?? "") ||
        (za?.kuerzel ?? "").localeCompare(zb?.kuerzel ?? "", "de", {
          numeric: true,
        })
      );
    });
  }, [m, byId]); // eslint-disable-line react-hooks/exhaustive-deps

  // Target list: searchable and paged (thousands of objects).
  const zielListe = useMemo(() => {
    const q = zielSuche.trim().toLowerCase();
    if (!q) return ziele;
    return ziele.filter((z) => {
      const o = z.zielobjektId ? byId.get(z.zielobjektId) : undefined;
      return !o || `${o.kuerzel} ${o.name}`.toLowerCase().includes(q);
    });
  }, [ziele, zielSuche, byId]);
  const { eintraege: zielSeite, leiste: zielLeiste } = useSeiten(zielListe, [
    zielSuche,
  ]);
  // Show the page with the selected target (deep links).
  const zielIndex = zielListe.findIndex((z) => zielKey(z.zielobjektId) === ziel);
  useEffect(() => {
    if (zielIndex >= 0)
      zielLeiste.setSeite(Math.floor(zielIndex / zielLeiste.groesse) + 1);
  }, [ziel, zielIndex >= 0]); // eslint-disable-line react-hooks/exhaustive-deps

  const aktuell = ziele.find((z) => zielKey(z.zielobjektId) === ziel);
  // A target that no longer exists (old link): back to the Verbund.
  useEffect(() => {
    if (m && !laedtZiel && !aktuell && ziel !== "verbund") setZiel("verbund");
  }, [m, laedtZiel, aktuell, ziel]);
  const objekt = aktuell?.zielobjektId
    ? byId.get(aktuell.zielobjektId)
    : undefined;

  const bereiche = useMemo(() => {
    if (!m || !aktuell) return [];
    const set = new Map<string, string>();
    for (const e of aktuell.eintraege) {
      const a = m.anforderungen[e.anforderungId];
      if (a?.bereich) set.set(a.bereich, `${a.bereich} ${a.bereichTitel}`);
    }
    return [...set]
      .map(([value, label]) => ({ value, label }))
      .sort((a, b) => a.label.localeCompare(b.label));
  }, [m, aktuell]);

  const rows = useMemo(() => {
    if (!m || !aktuell) return [];
    const q = suche.trim().toLowerCase();
    return aktuell.eintraege
      .filter((e) => statusFilter === "alle" || e.status === statusFilter)
      .filter((e) => {
        if (!zustaendig) return true;
        const z =
          m.umsetzung[`${aktuell.zielobjektId ?? "verbund"}:${e.anforderungId}`]
            ?.zugewiesenAn ?? "";
        return zustaendig === "ich"
          ? z === me?.username
          : zustaendig === "niemand"
            ? z === ""
            : true;
      })
      .filter((e) => {
        const a = m.anforderungen[e.anforderungId];
        if (!a) return false;
        if (bereich && a.bereich !== bereich) return false;
        if (modalverb && a.modalverb !== modalverb) return false;
        return !q || `${a.kennung} ${a.titel}`.toLowerCase().includes(q);
      })
      .sort((a, b) =>
        (m.anforderungen[a.anforderungId]?.kennung ?? "").localeCompare(
          m.anforderungen[b.anforderungId]?.kennung ?? "",
          "de",
          { numeric: true },
        ),
      );
  }, [
    m,
    aktuell,
    statusFilter,
    bereich,
    modalverb,
    suche,
    zustaendig,
    me?.username,
  ]);
  const { eintraege: seitenRows, leiste } = useSeiten(rows, [
    ziel,
    statusFilter,
    bereich,
    modalverb,
    suche,
    zustaendig,
  ]);

  // Open the requirement from a deep link once its target is loaded (once
  // per link).
  const link = such.anforderung
    ? `${linkZiel(such.ziel)}:${such.anforderung}`
    : null;
  const [verlinkt, setVerlinkt] = useState<string | null>(null);
  useEffect(() => {
    if (!link || verlinkt === link) return;
    const zk = linkZiel(such.ziel);
    if (ziel !== zk) {
      setZiel(zk);
      return;
    }
    if (!m || laedtZiel) return;
    const z = m.ziele.find((x) => (x.zielobjektId ?? "verbund") === zk);
    const e = z?.eintraege.find((x) => x.anforderungId === such.anforderung);
    if (e) setOffen(e);
    setVerlinkt(link);
  }, [m, laedtZiel, link, verlinkt, ziel, such.anforderung, such.ziel]);

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["verbuende", vid, "modellierung"] });
    qc.invalidateQueries({ queryKey: ["verbuende", vid, "module"] });
    qc.invalidateQueries({ queryKey: ["verbuende", vid, "reports"] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };

  const setStatus = useMutation({
    mutationFn: ({
      e,
      status,
    }: {
      e: CheckEintrag;
      status: UmsetzungsStatus;
    }) => {
      const u = m!.umsetzung[`${ziel}:${e.anforderungId}`];
      return api.putUmsetzung(vid, {
        zielobjektId: aktuell!.zielobjektId,
        anforderungId: e.anforderungId,
        status,
        beschreibung: u?.beschreibung ?? "",
        verantwortlich: u?.verantwortlich ?? "",
        termin: u?.termin ?? null,
        begruendung: u?.begruendung ?? "",
        geprueftAm: u?.geprueftAm ?? null,
        version: u?.version ?? 0,
      });
    },
    onSuccess: refresh,
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  const zuweisen = useMutation({
    mutationFn: (benutzer: string) =>
      api.zuweisen(
        vid,
        benutzer,
        [...selected].map((anforderungId) => ({
          zielobjektId: aktuell!.zielobjektId,
          anforderungId,
        })),
      ),
    onSuccess: (_, benutzer) => {
      setSelected(new Set());
      refresh();
      notifications.show({
        color: "green",
        message: benutzer
          ? t("Zugewiesen an {{name}}", { name: benutzerName(benutzer) })
          : t("Zuweisung aufgehoben"),
      });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });

  const bulk = useMutation({
    mutationFn: ({
      status,
      begruendung,
    }: {
      status: UmsetzungsStatus;
      begruendung?: string;
    }) =>
      api.bulkUmsetzung(
        vid,
        status,
        [...selected].map((anforderungId) => ({
          zielobjektId: aktuell!.zielobjektId,
          anforderungId,
        })),
        begruendung,
      ),
    onSuccess: (r) => {
      setSelected(new Set());
      setBulkEntbehrlich(false);
      refresh();
      notifications.show({
        color: "green",
        message: `${r.aktualisiert} Anforderungen aktualisiert`,
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  if (mq.isLoading || objekte.isLoading) return <Loader />;
  if (mq.error) return <Fehler error={mq.error} />;
  if (!m) return null;

  const grad = umsetzungsgrad(m.statistik);
  const zielName = (z: CheckZiel) => {
    if (!z.zielobjektId) return t("Informationsverbund (übergreifend)");
    const o = byId.get(z.zielobjektId);
    return o ? `${o.kuerzel} ${o.name}` : "?";
  };
  const allSelected =
    rows.length > 0 && rows.every((r) => selected.has(r.anforderungId));

  return (
    <Stack>
      <KatalogUpdateHinweis vid={vid} />
      <StandUebernehmenHinweis vid={vid} writable={writable} />
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2} size="h3">
            {t("Modellierung & IT-Grundschutz-Check")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Anforderungen werden über Zielobjekt-Kategorien und Schutzbedarf automatisch zugeordnet. Erfasse den Umsetzungsstand je Zielobjekt; Ausnahmen werden begründet.",
            )}
          </Text>
          <Group gap={6} mt={6}>
            {m.kataloge.map((k) => (
              <Badge
                key={k.id}
                variant="light"
                leftSection={<IconBooks size={12} />}
              >
                {k.titel}
              </Badge>
            ))}
            {writable && (
              <Button
                size="compact-xs"
                variant="subtle"
                onClick={() => setKatalogeOffen(true)}
              >
                {t("Kataloge wählen")}
              </Button>
            )}
          </Group>
        </div>
        {/* Degree of implementation: one figure, a status bar, the counts. */}
        <Stack gap={6} miw={320} maw={420} style={{ flex: 1 }}>
          <Group gap="xs" align="baseline">
            <Text fz={24} fw={600} lh={1}>
              {grad} %
            </Text>
            <Text size="sm" c="dimmed">
              {t("Umsetzungsgrad (")}
              {m.statistik.gesamt} {t("Zuordnungen)")}
            </Text>
          </Group>
          <Progress.Root size="sm" radius={0}>
            {statusSections(m.statistik).map((x) => (
              <Progress.Section key={x.label} value={x.value} color={x.color} />
            ))}
          </Progress.Root>
          <Group gap="md">
            {STATUS.map((x) => (
              <Text key={x.value} size="xs" c="dimmed">
                {t(x.label)}{" "}
                <Text span size="xs" fw={600} c="var(--mantine-color-text)">
                  {m.statistik[x.value]}
                </Text>
              </Text>
            ))}
          </Group>
        </Stack>
      </Group>

      {m.ohneObjekt.length > 0 && (
        <Alert
          variant="light"
          color="blue"
          title={t("Kategorien ohne passendes Zielobjekt")}
        >
          <Text size="sm">
            {t("Für")} {m.ohneObjekt.join(", ")}{" "}
            {t(
              "gibt es noch kein Zielobjekt. Die zugehörigen Anforderungen sind dem Informationsverbund zugeordnet, damit nichts verloren geht. Ergänze passende Objekte oder Kategorien.",
            )}
          </Text>
        </Alert>
      )}

      {m.nichtModelliert.length > 0 && (
        <details className="hinweis-klappe">
          <summary>
            <Text span size="sm" fw={600}>
              {t("{{count}} Bausteine nicht modelliert", {
                count: m.nichtModelliert.length,
              })}
            </Text>
          </summary>
          <Text size="sm" mt={6}>
            {t("Diese Bausteine sind keinem Zielobjekt zugeordnet:")}{" "}
            {m.nichtModelliert.join(", ")}
            {t(
              ". Wähle sie beim passenden Zielobjekt unter „Kategorien“ aus, falls sie zutreffen.",
            )}
          </Text>
        </details>
      )}

      <Grid gap="lg">
        <Grid.Col span={{ base: 12, md: 4, xl: 3 }}>
          <Card p="xs">
            {ziele.length > 25 && (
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
            <ScrollArea.Autosize mah="calc(100vh - 280px)">
              {zielSeite.map((z) => {
                const o = z.zielobjektId ? byId.get(z.zielobjektId) : undefined;
                const g = umsetzungsgrad(z.statistik);
                return (
                  <NavLink
                    key={zielKey(z.zielobjektId)}
                    active={ziel === zielKey(z.zielobjektId)}
                    onClick={() => {
                      setZiel(zielKey(z.zielobjektId));
                      setSelected(new Set());
                      setBereich(null);
                    }}
                    leftSection={
                      o ? (
                        <TypIcon typ={reg.typ(o.typ)} size={16} />
                      ) : (
                        <IconBuildingFactory2 size={16} />
                      )
                    }
                    label={
                      <Text
                        size="sm"
                        lineClamp={2}
                        fw={z.zielobjektId ? 400 : 600}
                      >
                        {zielName(z)}
                      </Text>
                    }
                    description={
                      <Group gap={6} wrap="nowrap" mt={2}>
                        <Progress.Root size="sm" w={110}>
                          {statusSections(z.statistik).map((s) => (
                            <Progress.Section
                              key={t(s.label)}
                              value={s.value}
                              color={s.color}
                            />
                          ))}
                        </Progress.Root>
                        <Text size="xs" c="dimmed">
                          {z.statistik.gesamt} · {g}%
                        </Text>
                      </Group>
                    }
                  />
                );
              })}
            </ScrollArea.Autosize>
            <Blaettern {...zielLeiste} />
          </Card>
        </Grid.Col>

        <Grid.Col span={{ base: 12, md: 8, xl: 9 }}>
          {laedtZiel && <Loader />}
          {aktuell && !laedtZiel && (
            <Stack>
              <Group justify="space-between">
                <Title order={3} size="h4">
                  {zielName(aktuell)}
                </Title>
                {writable && (
                  <Button
                    size="xs"
                    variant="light"
                    leftSection={<IconPlus size={14} />}
                    onClick={() => setHinzufuegen(true)}
                  >
                    {t("Anforderung hinzufügen")}
                  </Button>
                )}
              </Group>
              {objekt && (
                <KategorienEditor
                  key={objekt.id + objekt.version}
                  objekt={objekt}
                  kategorien={aktuell.kategorien}
                  zusatz={m.zusatzKategorien[objekt.typ] ?? []}
                  standard={m.defaultKategorien[objekt.typ] ?? []}
                  writable={writable}
                  onSaved={() => {
                    qc.invalidateQueries({ queryKey: ["verbuende", vid] });
                  }}
                />
              )}
              <BausteinModellierung
                vid={vid}
                ziel={aktuell}
                m={m}
                writable={writable}
                onChanged={() =>
                  qc.invalidateQueries({ queryKey: ["verbuende", vid] })
                }
              />
              <Group gap="sm" wrap="wrap">
                <SegmentedControl
                  size="xs"
                  value={statusFilter}
                  onChange={setStatusFilter}
                  data={[
                    {
                      value: "alle",
                      label: `${t("Alle")} (${aktuell.statistik.gesamt})`,
                    },
                    ...STATUS.map((s) => ({
                      value: s.value,
                      label: `${t(s.label)} (${aktuell.statistik[s.value]})`,
                    })),
                  ]}
                />
              </Group>
              <Group gap="sm" grow>
                <TextInput
                  size="xs"
                  placeholder={t("Suchen…")}
                  leftSection={<IconSearch size={14} />}
                  value={suche}
                  onChange={(e) => setSuche(e.currentTarget.value)}
                />
                <Select
                  size="xs"
                  placeholder={t("Bereich")}
                  clearable
                  searchable
                  data={bereiche}
                  value={bereich}
                  onChange={setBereich}
                />
                <Select
                  size="xs"
                  placeholder={t("Modalverb")}
                  clearable
                  data={["MUSS", "SOLLTE", "KANN"]}
                  value={modalverb}
                  onChange={setModalverb}
                  maw={140}
                />
                <Select
                  placeholder={t("Zuständig")}
                  aria-label={t("Nach Zuständigkeit filtern")}
                  clearable
                  data={[
                    { value: "ich", label: t("Mir zugewiesen") },
                    { value: "niemand", label: t("Niemand zugewiesen") },
                  ]}
                  value={zustaendig}
                  onChange={setZustaendig}
                  maw={190}
                />
              </Group>

              {writable && selected.size > 0 && (
                <Card p="xs" bg="var(--mantine-primary-color-light)">
                  <Group justify="space-between">
                    <Text size="sm" fw={600}>
                      {selected.size} {t("ausgewählt")}
                    </Text>
                    <Group gap={6}>
                      {STATUS.filter((s) => s.value !== "entbehrlich").map(
                        (s) => (
                          <Button
                            key={s.value}
                            size="compact-xs"
                            color={s.color}
                            variant="light"
                            loading={bulk.isPending}
                            onClick={() => bulk.mutate({ status: s.value })}
                          >
                            {t(s.label)}
                          </Button>
                        ),
                      )}
                      <Button
                        size="compact-xs"
                        color="blue"
                        variant="light"
                        onClick={() => setBulkEntbehrlich(true)}
                      >
                        {t("entbehrlich…")}
                      </Button>
                      <ZuweisungsAuswahl
                        size="xs"
                        value=""
                        placeholder={t("Zuweisen an …")}
                        onChange={(u) => zuweisen.mutate(u)}
                      />
                      <Button
                        size="compact-xs"
                        variant="subtle"
                        onClick={() => setSelected(new Set())}
                      >
                        {t("Auswahl aufheben")}
                      </Button>
                    </Group>
                  </Group>
                </Card>
              )}

              <Card p={0}>
                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead>
                      <Table.Tr>
                        {writable && (
                          <Table.Th w={36}>
                            <Checkbox
                              aria-label={t("Alle auswählen")}
                              checked={allSelected}
                              indeterminate={
                                !allSelected &&
                                rows.some((r) => selected.has(r.anforderungId))
                              }
                              onChange={() =>
                                setSelected(
                                  allSelected
                                    ? new Set()
                                    : new Set(rows.map((r) => r.anforderungId)),
                                )
                              }
                            />
                          </Table.Th>
                        )}
                        <Table.Th w={100}>{t("Kennung")}</Table.Th>
                        <Table.Th>{t("Anforderung")}</Table.Th>
                        <Table.Th w={130}>{t("Eigenschaften")}</Table.Th>
                        <Table.Th w={140}>{t("Status")}</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {seitenRows.map((e) => {
                        const a = m.anforderungen[e.anforderungId];
                        return (
                          <Table.Tr
                            key={e.anforderungId}
                            {...zeileOeffnet(() => setOffen(e))}
                          >
                            {writable && (
                              <Table.Td onClick={(ev) => ev.stopPropagation()}>
                                <Checkbox
                                  aria-label={t("{{kennung}} auswählen", {
                                    kennung: a.kennung,
                                  })}
                                  checked={selected.has(e.anforderungId)}
                                  onChange={() => {
                                    const n = new Set(selected);
                                    if (n.has(e.anforderungId))
                                      n.delete(e.anforderungId);
                                    else n.add(e.anforderungId);
                                    setSelected(n);
                                  }}
                                />
                              </Table.Td>
                            )}
                            <Table.Td>
                              <Text ff="monospace" size="sm">
                                {a.kennung}
                              </Text>
                            </Table.Td>
                            <Table.Td>
                              <Text size="sm">{a.titel}</Text>
                              <Text size="xs" c="dimmed">
                                {a.bereichTitel}
                                {e.grund !== "kategorie" &&
                                  ` · ${t(GRUND_LABEL[e.grund])}`}
                                {e.kategorie &&
                                  e.grund === "kategorie" &&
                                  ` · ${e.kategorie}`}
                                <KommentarBadge
                                  anzahl={offeneKommentare({
                                    objekt: "umsetzung",
                                    zielobjektId: aktuell.zielobjektId ?? null,
                                    anforderungId: e.anforderungId,
                                  })}
                                />
                                {m.umsetzung[
                                  `${aktuell.zielobjektId ?? "verbund"}:${e.anforderungId}`
                                ]?.updateHinweis && (
                                  <Badge
                                    ml={6}
                                    size="xs"
                                    color="orange"
                                    variant="light"
                                    title={
                                      m.umsetzung[
                                        `${aktuell.zielobjektId ?? "verbund"}:${e.anforderungId}`
                                      ]?.updateHinweis
                                    }
                                  >
                                    {t("bitte prüfen")}
                                  </Badge>
                                )}
                                {m.umsetzung[
                                  `${aktuell.zielobjektId ?? "verbund"}:${e.anforderungId}`
                                ]?.zugewiesenAn &&
                                  ` · ${t("zuständig")}: ${benutzerName(m.umsetzung[`${aktuell.zielobjektId ?? "verbund"}:${e.anforderungId}`]?.zugewiesenAn)}`}
                              </Text>
                            </Table.Td>
                            <Table.Td>
                              <AnforderungBadges
                                a={{
                                  ...a,
                                  id: e.anforderungId,
                                  gruppeId: null,
                                  parentId: null,
                                  aufwand: null,
                                  relevanz: {},
                                  zielobjektKategorien: [],
                                  tags: [],
                                }}
                                withRelevanz={false}
                              />
                            </Table.Td>
                            <Table.Td onClick={(ev) => ev.stopPropagation()}>
                              {writable ? (
                                <Menu position="bottom-end">
                                  <Menu.Target>
                                    <Badge
                                      component="button"
                                      color={statusInfo(e.status).color}
                                      variant={
                                        e.status === "offen"
                                          ? "outline"
                                          : "light"
                                      }
                                      w={130}
                                      rightSection={
                                        <IconChevronDown size={10} />
                                      }
                                      style={{ cursor: "pointer" }}
                                    >
                                      {t(statusInfo(e.status).label)}
                                    </Badge>
                                  </Menu.Target>
                                  <Menu.Dropdown>
                                    {STATUS.map((s) => (
                                      <Menu.Item
                                        key={s.value}
                                        onClick={() =>
                                          s.value === "entbehrlich"
                                            ? setOffen(e)
                                            : setStatus.mutate({
                                                e,
                                                status: s.value,
                                              })
                                        }
                                      >
                                        <Badge color={s.color} variant="dot">
                                          {t(s.label)}
                                        </Badge>
                                      </Menu.Item>
                                    ))}
                                  </Menu.Dropdown>
                                </Menu>
                              ) : (
                                <StatusBadge status={e.status} />
                              )}
                            </Table.Td>
                          </Table.Tr>
                        );
                      })}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                <Blaettern {...leiste} />
                {rows.length === 0 && (
                  <Text c="dimmed" p="lg" size="sm">
                    {t("Keine Anforderungen für diese Auswahl.")}
                  </Text>
                )}
              </Card>

              {aktuell.ausgeschlossen.length > 0 && (
                <Card>
                  <Text fw={600} size="sm" mb="xs">
                    {t("Nicht anwendbar (")}
                    {aktuell.ausgeschlossen.length})
                  </Text>
                  <Stack gap={6}>
                    {aktuell.ausgeschlossen.map((x) => (
                      <AusschlussZeile
                        key={x.ausnahmeId}
                        vid={vid}
                        x={x}
                        m={m}
                        writable={writable}
                      />
                    ))}
                  </Stack>
                </Card>
              )}
            </Stack>
          )}
        </Grid.Col>
      </Grid>

      <UmsetzungDrawer
        vid={vid}
        ziel={aktuell}
        eintrag={offen}
        modellierung={m}
        writable={writable}
        onClose={() => setOffen(null)}
        onChanged={refresh}
      />
      <BulkEntbehrlich
        opened={bulkEntbehrlich}
        anzahl={selected.size}
        pending={bulk.isPending}
        onClose={() => setBulkEntbehrlich(false)}
        onConfirm={(begruendung) =>
          bulk.mutate({ status: "entbehrlich", begruendung })
        }
      />
      {aktuell && (
        <HinzufuegenDialog
          opened={hinzufuegen}
          onClose={() => setHinzufuegen(false)}
          vid={vid}
          ziel={aktuell}
          m={m}
          onDone={refresh}
        />
      )}
      <KatalogeDialog
        opened={katalogeOffen}
        onClose={() => setKatalogeOffen(false)}
        vid={vid}
        aktuell={m.kataloge.map((k) => k.id)}
        onDone={refresh}
      />
    </Stack>
  );
}

function KategorienEditor({
  objekt,
  kategorien,
  zusatz,
  standard,
  writable,
  onSaved,
}: {
  objekt: Zielobjekt;
  kategorien: string[];
  zusatz: string[];
  standard: string[];
  writable: boolean;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [extra, setExtra] = useState<string[]>(
    kategorien.filter((k) => !standard.includes(k)),
  );
  const save = useMutation({
    mutationFn: () =>
      api.updateZielobjekt(objekt.id, {
        kuerzel: objekt.kuerzel,
        name: objekt.name,
        beschreibung: objekt.beschreibung,
        anzahl: objekt.anzahl,
        verantwortlich: objekt.verantwortlich,
        attribute: { ...objekt.attribute, kategorien: extra },
        version: objekt.version,
      }),
    onSuccess: () => {
      onSaved();
      notifications.show({
        color: "green",
        message: t("Kategorien gespeichert – Modellierung aktualisiert"),
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });
  const changed =
    JSON.stringify([...extra].sort()) !==
    JSON.stringify(kategorien.filter((k) => !standard.includes(k)).sort());
  return (
    <Group align="flex-end" gap="xs">
      <Text size="xs" c="dimmed">
        Kategorien:
      </Text>
      {standard.map((k) => (
        <Tooltip key={k} label={t("Standard für diesen Objekttyp")}>
          <Badge variant="light" color="gray">
            {k}
          </Badge>
        </Tooltip>
      ))}
      {zusatz.length > 0 && (
        <MultiSelect
          size="xs"
          placeholder={extra.length ? "" : "spezifische Kategorien ergänzen …"}
          data={zusatz}
          value={extra}
          onChange={setExtra}
          disabled={!writable}
          clearable
          miw={260}
        />
      )}
      {changed && (
        <Button
          size="compact-xs"
          loading={save.isPending}
          onClick={() => save.mutate()}
        >
          {t("Übernehmen")}
        </Button>
      )}
    </Group>
  );
}

function AusschlussZeile({
  vid,
  x,
  m,
  writable,
}: {
  vid: string;
  x: {
    ausnahmeId: string;
    anforderungId: string;
    begruendung: string;
    baustein?: string;
  };
  m: Modellierung;
  writable: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const del = useMutation({
    mutationFn: () => api.deleteAusnahme(x.ausnahmeId),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "modellierung"] }),
  });
  const a = m.anforderungen[x.anforderungId];
  return (
    <Group justify="space-between" wrap="nowrap">
      <div>
        <Text size="sm">
          <Text span ff="monospace">
            {a?.kennung}
          </Text>{" "}
          {a?.titel}
        </Text>
        <Text size="xs" c="dimmed">
          {t("Begründung:")} {x.begruendung}
        </Text>
      </div>
      {writable && !x.baustein && (
        <Button
          size="compact-xs"
          variant="subtle"
          loading={del.isPending}
          onClick={() => del.mutate()}
        >
          {t("wieder aufnehmen")}
        </Button>
      )}
      {x.baustein && (
        <Text size="xs" c="dimmed" ta="right" maw={180}>
          {t("über die Baustein-Entscheidung oben")}
        </Text>
      )}
    </Group>
  );
}

function BulkEntbehrlich({
  opened,
  anzahl,
  pending,
  onClose,
  onConfirm,
}: {
  opened: boolean;
  anzahl: number;
  pending: boolean;
  onClose: () => void;
  onConfirm: (b: string) => void;
}) {
  const { t } = useTranslation();
  const [b, setB] = useState("");
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={`${anzahl} Anforderungen als entbehrlich markieren`}
    >
      <Stack>
        <Textarea
          label={t("Begründung")}
          required
          autosize
          minRows={3}
          value={b}
          onChange={(e) => setB(e.currentTarget.value)}
          data-autofocus
        />
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            disabled={!b.trim()}
            loading={pending}
            onClick={() => onConfirm(b)}
          >
            {t("Übernehmen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function HinzufuegenDialog({
  opened,
  onClose,
  vid,
  ziel,
  m,
  onDone,
}: {
  opened: boolean;
  onClose: () => void;
  vid: string;
  ziel: CheckZiel;
  m: Modellierung;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [anf, setAnf] = useState<string | null>(null);
  const [b, setB] = useState("");
  const vorhanden = new Set(ziel.eintraege.map((e) => e.anforderungId));
  const data = Object.entries(m.anforderungen)
    .filter(([id]) => !vorhanden.has(id))
    .map(([id, a]) => ({ value: id, label: `${a.kennung} ${a.titel}` }))
    .sort((x, y) => x.label.localeCompare(y.label, "de", { numeric: true }));
  const add = useMutation({
    mutationFn: () =>
      api.createAusnahme(vid, {
        zielobjektId: ziel.zielobjektId,
        anforderungId: anf!,
        art: "hinzugefuegt",
        begruendung: b,
      }),
    onSuccess: () => {
      onDone();
      setAnf(null);
      setB("");
      onClose();
    },
  });
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={t("Anforderung manuell zuordnen")}
      size="lg"
    >
      <Stack>
        <Select
          label={t("Anforderung")}
          searchable
          data={data}
          value={anf}
          onChange={setAnf}
          limit={50}
          nothingFoundMessage={t("Nichts gefunden")}
        />
        <Textarea
          label={t("Begründung")}
          required
          autosize
          minRows={2}
          value={b}
          onChange={(e) => setB(e.currentTarget.value)}
        />
        {add.error && <Fehler kompakt error={add.error} />}
        <Group justify="flex-end">
          <Button
            disabled={!anf || !b.trim()}
            loading={add.isPending}
            onClick={() => add.mutate()}
          >
            {t("Zuordnen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function KatalogeDialog({
  opened,
  onClose,
  vid,
  aktuell,
  onDone,
}: {
  opened: boolean;
  onClose: () => void;
  vid: string;
  aktuell: string[];
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { data } = useQuery({
    queryKey: ["kataloge"],
    queryFn: api.kataloge,
    enabled: opened,
  });
  const [sel, setSel] = useState<string[]>(aktuell);
  const save = useMutation({
    mutationFn: () => api.putVerbundKataloge(vid, sel),
    onSuccess: () => {
      onDone();
      onClose();
    },
  });
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={t("Kataloge des Informationsverbunds")}
    >
      <Stack>
        <Text size="sm" c="dimmed">
          {t(
            "Mehrere Kataloge können kombiniert werden (z. B. Grundschutz++ mit C5 oder AIC4). Eigene Kataloge werden über den Katalog-Import ergänzt.",
          )}
        </Text>
        <MultiSelect
          data={(data?.kataloge ?? [])
            .filter((k) => k.aktuell && k.typ !== "gefaehrdungen")
            .map((k) => ({ value: k.id, label: `${k.titel} (${k.kuerzel})` }))}
          value={sel}
          onChange={setSel}
        />
        {save.error && <Fehler kompakt error={save.error} />}
        <Group justify="flex-end">
          <Button
            disabled={sel.length === 0}
            loading={save.isPending}
            onClick={() => save.mutate()}
          >
            {t("Speichern")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
