import { useMemo, useState } from "react";
import {
  Anchor,
  Badge,
  Breadcrumbs,
  Button,
  Card,
  Group,
  Loader,
  Popover,
  ScrollArea,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
  UnstyledButton,
} from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { IconChevronRight, IconFilter, IconSearch } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { Fehler } from "../../components/Fehler";
import { Link, useParams } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import {
  canDelete,
  type AnforderungKurz,
  type KatalogDetail,
  type KatalogGruppe,
} from "../../api";
import { KatalogLoeschen } from "../../components/KatalogLoeschen";
import { locale } from "../../i18n";
import { useApi, useMe } from "../../lib/context";
import {
  AnforderungBadges,
  BEZIEHUNG_LABEL,
  KATALOG_NAMEN,
  MODALVERB_COLOR,
} from "../../lib/katalog";

// Short descriptions of the bundled frameworks (own wording).
const BESCHREIBUNG: Record<string, string> = {
  "grundschutz++":
    "Anwenderkatalog des BSI: Anforderungen an das Informationssicherheitsmanagement und an die technisch-organisatorische Absicherung, gegliedert nach Praktiken. Zielobjekt-Kategorien bestimmen, welche Anforderungen für ein Zielobjekt gelten.",
  kompendium:
    "IT-Grundschutz-Kompendium des BSI: Bausteine mit Basis-, Standard- und Anforderungen bei erhöhtem Schutzbedarf, gegliedert nach Schichten.",
  aisvs:
    "OWASP AI Security Verification Standard: überprüfbare Sicherheitsanforderungen an KI-Systeme – Trainingsdaten, Eingabevalidierung, Modelllebenszyklus, Agenten, MCP, Robustheit und Überwachung. Gilt für Zielobjekte mit der Kategorie „KI-System (AISVS)“; Level 3 nur bei hohem Schutzbedarf.",
  nis2: "Pflichten aus Richtlinie (EU) 2022/2555 zu Governance, Risikomanagementmaßnahmen und Meldewesen – eigenständig zusammengefasst.",
  dora: "Anforderungen aus Verordnung (EU) 2022/2554 an IKT-Risikomanagement, Vorfälle, Tests und IKT-Drittparteien – eigenständig zusammengefasst.",
};

type Knoten = {
  gruppe: KatalogGruppe;
  kinder: Knoten[];
  anforderungen: AnforderungKurz[];
  anzahl: number;
};

/** Groups with their requirements (top-level requirements carry their sub-requirements). */
function baum(
  gruppen: KatalogGruppe[],
  anf: AnforderungKurz[],
  gefiltert: boolean,
): Knoten[] {
  const jeGruppe = new Map<string, AnforderungKurz[]>();
  for (const a of anf)
    if (a.gruppeId && !a.parentId)
      jeGruppe.set(a.gruppeId, [...(jeGruppe.get(a.gruppeId) ?? []), a]);
  const bau = (parent: string | null): Knoten[] =>
    gruppen
      .filter((g) => g.parentId === parent)
      .map((g) => {
        const kinder = bau(g.id);
        const eigene = jeGruppe.get(g.id) ?? [];
        const anzahl = eigene.length + kinder.reduce((n, k) => n + k.anzahl, 0);
        return { gruppe: g, kinder, anforderungen: eigene, anzahl };
      })
      .filter((k) => !gefiltert || k.anzahl > 0);
  return bau(null);
}

function Punkt({ modalverb }: { modalverb: string }) {
  return (
    <span
      className="modal-punkt"
      style={{
        background: `var(--mantine-color-${MODALVERB_COLOR[modalverb] ?? "gray"}-7)`,
      }}
      aria-hidden="true"
    />
  );
}

function Zeile(props: {
  tiefe: number;
  offen?: boolean;
  aufklappbar: boolean;
  aktiv?: boolean;
  onClick: () => void;
  kennung: string;
  titel: string;
  anzahl?: number;
  modalverb?: string;
  fett?: boolean;
}) {
  return (
    <UnstyledButton
      className="baum-zeile"
      data-aktiv={props.aktiv || undefined}
      style={{ paddingLeft: 8 + props.tiefe * 16 }}
      onClick={props.onClick}
      role="treeitem"
      aria-expanded={props.aufklappbar ? !!props.offen : undefined}
      aria-selected={props.aktiv || undefined}
      aria-level={props.tiefe + 1}
    >
      <span
        className="baum-pfeil"
        data-offen={props.offen || undefined}
        aria-hidden="true"
      >
        {props.aufklappbar && <IconChevronRight size={14} />}
      </span>
      {props.modalverb && <Punkt modalverb={props.modalverb} />}
      <Text size="sm" lineClamp={1} style={{ flex: 1 }}>
        <span className="kennung" style={{ fontWeight: 700 }}>
          {props.kennung}
        </span>{" "}
        <span style={{ fontWeight: props.fett ? 600 : 400 }}>
          {props.titel}
        </span>
        {props.modalverb && (
          <span className="sr-only"> ({props.modalverb})</span>
        )}
      </Text>
      {props.anzahl !== undefined && (
        <Text size="xs" c="dimmed" ml="xs">
          {props.anzahl}
        </Text>
      )}
    </UnstyledButton>
  );
}

export function KatalogBrowserPage() {
  const { t } = useTranslation();
  const { id } = useParams({ from: "/kataloge/$id" });
  const api = useApi();
  const { data: me } = useMe();
  const [suche, setSuche] = useState("");
  const [q] = useDebouncedValue(suche, 300);
  const [modalverb, setModalverb] = useState<string | null>(null);
  const [niveau, setNiveau] = useState<string | null>(null);
  const [zielobjekt, setZielobjekt] = useState<string | null>(null);
  const [auf, setAuf] = useState<Set<string>>(new Set());
  const [gewaehlt, setGewaehlt] = useState<string | null>(null);

  const k = useQuery({
    queryKey: ["kataloge", id],
    queryFn: () => api.katalog(id),
    staleTime: 5 * 60_000,
  });
  const filter = {
    q,
    modalverb: modalverb ?? undefined,
    niveau: niveau ?? undefined,
    zielobjekt: zielobjekt ?? undefined,
  };
  const gefiltert = !!(q || modalverb || niveau || zielobjekt);
  const list = useQuery({
    queryKey: ["kataloge", id, "anforderungen", filter],
    queryFn: () => api.anforderungen(id, filter),
    placeholderData: (prev) => prev,
  });
  const alle = useQuery({
    queryKey: ["kataloge", id, "anforderungen", {}],
    queryFn: () => api.anforderungen(id, {}),
    staleTime: 5 * 60_000,
  });
  const kinder = useMemo(() => {
    const m = new Map<string, AnforderungKurz[]>();
    for (const a of list.data ?? [])
      if (a.parentId) m.set(a.parentId, [...(m.get(a.parentId) ?? []), a]);
    return m;
  }, [list.data]);
  const knoten = useMemo(
    () => baum(k.data?.gruppen ?? [], list.data ?? [], gefiltert),
    [k.data, list.data, gefiltert],
  );

  if (k.isLoading) return <Loader />;
  if (k.error) return <Fehler error={k.error} />;
  if (!k.data) return null;
  const istAuf = (key: string) => gefiltert || auf.has(key);
  const umschalten = (key: string) =>
    setAuf((s) => {
      const n = new Set(s);
      if (n.has(key)) n.delete(key);
      else n.add(key);
      return n;
    });
  const filterAnzahl = [modalverb, niveau, zielobjekt].filter(Boolean).length;

  const zeichneAnforderung = (
    a: AnforderungKurz,
    tiefe: number,
  ): React.ReactNode => {
    const sub = kinder.get(a.id) ?? [];
    return (
      <div key={a.id} role="group">
        <Zeile
          tiefe={tiefe}
          aufklappbar={sub.length > 0}
          offen={istAuf(a.id)}
          aktiv={gewaehlt === a.id}
          onClick={() => {
            setGewaehlt(a.id);
            if (sub.length) umschalten(a.id);
          }}
          kennung={a.kennung}
          titel={a.titel}
          modalverb={a.modalverb}
        />
        {sub.length > 0 &&
          istAuf(a.id) &&
          sub.map((x) => zeichneAnforderung(x, tiefe + 1))}
      </div>
    );
  };
  const zeichneGruppe = (n: Knoten, tiefe: number): React.ReactNode => (
    <div key={n.gruppe.id} role="group">
      <Zeile
        tiefe={tiefe}
        aufklappbar
        offen={istAuf(n.gruppe.id)}
        onClick={() => umschalten(n.gruppe.id)}
        kennung={n.gruppe.kennung}
        titel={n.gruppe.titel}
        anzahl={n.anzahl}
        fett
      />
      {istAuf(n.gruppe.id) && (
        <>
          {n.kinder.map((c) => zeichneGruppe(c, tiefe + 1))}
          {n.anforderungen.map((a) => zeichneAnforderung(a, tiefe + 1))}
        </>
      )}
    </div>
  );

  return (
    <Stack maw={1600}>
      <Stack gap={4}>
        <Breadcrumbs>
          <Anchor component={Link} to="/kataloge" size="sm">
            {t("Kataloge")}
          </Anchor>
          <Text size="sm">{k.data.titel}</Text>
        </Breadcrumbs>
        <Group justify="space-between">
          <Title order={1} size="h2">
            {k.data.titel}
          </Title>
          {!k.data.system && (
            <Group gap="xs">
              {/* Own catalogue as XLSX in the import layout: edit and import
                  again with a new version. */}
              <Button
                variant="default"
                size="xs"
                onClick={() => void api.katalogExport(id, k.data.kuerzel)}
              >
                {t("Als Excel exportieren")}
              </Button>
              {/* OSCAL 1.1.3 catalog: exchange with other GRC tools. */}
              <Button
                variant="default"
                size="xs"
                onClick={() => void api.katalogExportOscal(id, k.data.kuerzel)}
              >
                {t("Als OSCAL exportieren")}
              </Button>
              {canDelete(me) && <KatalogLoeschen id={id} titel={k.data.titel} />}
            </Group>
          )}
        </Group>
      </Stack>

      <div className="katalog-layout">
        <Card p={0} className="katalog-baum">
          <Group gap="xs" p="sm" wrap="nowrap">
            <TextInput
              style={{ flex: 1 }}
              placeholder={t("Katalog durchsuchen …")}
              aria-label={t("Katalog durchsuchen")}
              leftSection={<IconSearch size={16} />}
              value={suche}
              onChange={(e) => setSuche(e.currentTarget.value)}
            />
            <Popover position="bottom-end" width={280} shadow="md">
              <Popover.Target>
                <Button
                  variant={filterAnzahl ? "light" : "default"}
                  px="xs"
                  aria-label={t("Filter")}
                >
                  <IconFilter size={16} />
                  {filterAnzahl > 0 && (
                    <Text span size="xs" ml={4}>
                      {filterAnzahl}
                    </Text>
                  )}
                </Button>
              </Popover.Target>
              <Popover.Dropdown>
                <Stack gap="xs">
                  <Select
                    label={t("Modalverb")}
                    clearable
                    data={["MUSS", "SOLLTE", "KANN"]}
                    value={modalverb}
                    onChange={setModalverb}
                    comboboxProps={{ withinPortal: false }}
                  />
                  <Select
                    label={t("Niveau")}
                    clearable
                    data={[
                      {
                        value: "normal-SdT",
                        label: t("normal (Stand der Technik)"),
                      },
                      { value: "erhöht", label: t("erhöht") },
                    ]}
                    value={niveau}
                    onChange={setNiveau}
                    comboboxProps={{ withinPortal: false }}
                  />
                  <Select
                    label={t("Zielobjekt-Kategorie")}
                    clearable
                    searchable
                    data={k.data.zielobjektKategorien}
                    value={zielobjekt}
                    onChange={setZielobjekt}
                    comboboxProps={{ withinPortal: false }}
                  />
                </Stack>
              </Popover.Dropdown>
            </Popover>
          </Group>
          <Text size="xs" c="dimmed" px="sm" pb={4} aria-live="polite">
            {gefiltert
              ? t("{{count}} Treffer", { count: list.data?.length ?? 0 })
              : t("{{count}} Anforderungen", { count: list.data?.length ?? 0 })}
            {list.isFetching && " …"}
          </Text>
          <ScrollArea className="katalog-baum-scroll" type="auto">
            <div
              role="tree"
              aria-label={t("Gliederung des Katalogs")}
              style={{ padding: "0 6px 8px" }}
            >
              {knoten.length === 0 ? (
                <Text size="sm" c="dimmed" p="sm">
                  {t("Keine Treffer.")}
                </Text>
              ) : (
                knoten.map((n) => zeichneGruppe(n, 0))
              )}
            </div>
          </ScrollArea>
          <Text size="xs" c="dimmed" p="sm" className="katalog-fuss">
            {t("Katalogversion")}:{" "}
            {/^\d{4}-\d{2}-\d{2}T/.test(k.data.version)
              ? k.data.version.slice(0, 10)
              : k.data.version}
          </Text>
        </Card>

        <Card className="katalog-detail">
          {gewaehlt ? (
            <AnforderungDetail
              id={gewaehlt}
              onClose={() => setGewaehlt(null)}
            />
          ) : (
            <Steckbrief k={k.data} alle={alle.data ?? []} />
          )}
        </Card>
      </div>
    </Stack>
  );
}

function Steckbrief({
  k,
  alle,
}: {
  k: KatalogDetail;
  alle: AnforderungKurz[];
}) {
  const { t } = useTranslation();
  const api = useApi();
  const kat = useQuery({ queryKey: ["kataloge"], queryFn: api.kataloge });
  const zaehle = (f: (a: AnforderungKurz) => string) =>
    alle.reduce<Record<string, number>>(
      (m, a) => ((m[f(a)] = (m[f(a)] ?? 0) + 1), m),
      {},
    );
  const modal = zaehle((a) => a.modalverb);
  const niveau = zaehle((a) => a.sicherheitsniveau || "–");
  const mappings = (kat.data?.mappings ?? []).filter(
    (m) => m.quelleKatalog === k.kuerzel || m.zielKatalog === k.kuerzel,
  );
  const zahlen: [string, string][] = [
    [t("Anforderungen"), k.anzahlAnforderungen.toLocaleString(locale())],
    [t("Gruppen"), k.gruppen.length.toLocaleString(locale())],
    [
      t("Katalogversion"),
      /^\d{4}-\d{2}-\d{2}T/.test(k.version)
        ? k.version.slice(0, 10)
        : k.version,
    ],
    [t("Importiert am"), new Date(k.importiertAm).toLocaleDateString(locale())],
  ];
  const beschreibung = BESCHREIBUNG[k.typ];
  return (
    <Stack gap="lg" maw={900}>
      <div>
        <Text size="sm" c="dimmed">
          {k.system ? t("Mitgelieferter Katalog") : t("Eigener Katalog")} ·{" "}
          {k.kuerzel}
        </Text>
        <Title order={2} size="h3">
          {t(KATALOG_NAMEN[k.kuerzel] ?? k.titel)}
        </Title>
      </div>
      {beschreibung && <Text size="sm">{t(beschreibung)}</Text>}
      <SimpleGrid cols={{ base: 2, md: 4 }}>
        {zahlen.map(([l, w]) => (
          <div key={l}>
            <Text size="xs" c="dimmed">
              {l}
            </Text>
            <Text fw={700}>{w}</Text>
          </div>
        ))}
      </SimpleGrid>
      <div>
        <Text size="sm" fw={600} mb={6}>
          {t("Verteilung")}
        </Text>
        <Group gap="xs">
          {["MUSS", "SOLLTE", "KANN"]
            .filter((m) => modal[m])
            .map((m) => (
              <Badge
                key={m}
                variant="light"
                color={MODALVERB_COLOR[m]}
                leftSection={<Punkt modalverb={m} />}
              >
                {m} {modal[m].toLocaleString(locale())}
              </Badge>
            ))}
          {Object.entries(niveau)
            .filter(([n]) => n !== "–")
            .map(([n, z]) => (
              <Badge key={n} variant="outline" color="gray">
                {n === "normal-SdT" ? t("normal (Stand der Technik)") : t(n)}{" "}
                {z.toLocaleString(locale())}
              </Badge>
            ))}
        </Group>
      </div>
      {mappings.length > 0 && (
        <div>
          <Text size="sm" fw={600} mb={6}>
            {t("Zuordnungen zu anderen Frameworks")}
          </Text>
          <Table fz="sm" verticalSpacing={4} withRowBorders={false}>
            <Table.Tbody>
              {mappings.map((m) => (
                <Table.Tr key={m.quelleKatalog + m.zielKatalog + m.beziehung}>
                  <Table.Td>
                    {t(KATALOG_NAMEN[m.quelleKatalog] ?? m.quelleKatalog)}
                  </Table.Td>
                  <Table.Td c="dimmed">
                    {t(BEZIEHUNG_LABEL[m.beziehung] ?? m.beziehung)}
                  </Table.Td>
                  <Table.Td>
                    {t(KATALOG_NAMEN[m.zielKatalog] ?? m.zielKatalog)}
                  </Table.Td>
                  <Table.Td ta="right">
                    {m.anzahl.toLocaleString(locale())}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </div>
      )}
      <Table fz="sm" verticalSpacing={4} withRowBorders={false}>
        <Table.Tbody>
          <Table.Tr>
            <Table.Td c="dimmed" w={160}>
              {t("Quelle")}
            </Table.Td>
            <Table.Td>{k.quelle || "–"}</Table.Td>
          </Table.Tr>
          <Table.Tr>
            <Table.Td c="dimmed">{t("Lizenz")}</Table.Td>
            <Table.Td>{k.lizenz || "–"}</Table.Td>
          </Table.Tr>
        </Table.Tbody>
      </Table>
      <Text size="sm" c="dimmed">
        {t("Wähle links eine Gruppe oder Anforderung aus.")}
      </Text>
    </Stack>
  );
}

function AnforderungDetail({
  id,
  onClose,
}: {
  id: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: a, isLoading } = useQuery({
    queryKey: ["anforderungen", id],
    queryFn: () => api.anforderung(id),
    staleTime: 5 * 60_000,
  });
  return (
    <Stack gap="md">
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        {a ? (
          <div>
            <Text ff="monospace" size="sm" c="dimmed">
              {a.kennung}
            </Text>
            <Title order={2} size="h3">
              {a.titel}
            </Title>
          </div>
        ) : (
          <span />
        )}
        <Button variant="subtle" size="compact-sm" onClick={onClose}>
          {t("Zum Katalog")}
        </Button>
      </Group>
      {isLoading && <Loader />}
      {a && (
        <Stack>
          <AnforderungBadges a={a} />
          <Card
            withBorder
            p="md"
            radius="md"
            style={{
              borderLeft: `4px solid var(--mantine-color-${MODALVERB_COLOR[a.modalverb] ?? "gray"}-6)`,
            }}
          >
            <Text style={{ whiteSpace: "pre-wrap" }}>{a.text}</Text>
          </Card>
          {a.erlaeuterung && (
            <div>
              <Text fw={600} size="sm" mb={4}>
                {t("Erläuterung")}
              </Text>
              <Text size="sm" style={{ whiteSpace: "pre-wrap" }}>
                {a.erlaeuterung}
              </Text>
            </div>
          )}
          <Table withRowBorders={false} verticalSpacing={4} fz="sm">
            <Table.Tbody>
              {a.zielobjektKategorien.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed" w={190}>
                    {t("Zielobjekt-Kategorien")}
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      {a.zielobjektKategorien.map((z) => (
                        <Badge key={z} variant="light" size="sm">
                          {z}
                        </Badge>
                      ))}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              )}
              {a.gefaehrdungen.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Elementare Gefährdungen")}</Table.Td>
                  <Table.Td>{a.gefaehrdungen.join(", ")}</Table.Td>
                </Table.Tr>
              )}
              {a.dokumentation && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Dokumentation")}</Table.Td>
                  <Table.Td>{a.dokumentation}</Table.Td>
                </Table.Tr>
              )}
              {a.props["statement.result"] && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Ergebnis")}</Table.Td>
                  <Table.Td>{a.props["statement.result"]}</Table.Td>
                </Table.Tr>
              )}
              {a.tags.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Schlagworte")}</Table.Td>
                  <Table.Td>{a.tags.join(", ")}</Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
          <div>
            <Text fw={600} size="sm" mb={4}>
              {t("Zuordnungen zu anderen Frameworks")}
            </Text>
            {a.mappings.length === 0 && (
              <Text size="sm" c="dimmed">
                {t("Keine Zuordnungen hinterlegt.")}
              </Text>
            )}
            <Stack gap={4}>
              {a.mappings.map((m, i) => {
                const fremd =
                  m.zielKatalog === a.katalogKuerzel &&
                  m.zielKennung === a.kennung;
                return (
                  <Group key={i} gap="xs" wrap="nowrap">
                    <Badge variant="light" color="gray" w={190}>
                      {t(
                        KATALOG_NAMEN[
                          fremd ? m.quelleKatalog : m.zielKatalog
                        ] ?? (fremd ? m.quelleKatalog : m.zielKatalog),
                      )}
                    </Badge>
                    <Text ff="monospace" size="sm">
                      {fremd ? m.quelleKennung : m.zielKennung}
                    </Text>
                    <Text size="xs" c="dimmed">
                      {fremd
                        ? `ist ${t(BEZIEHUNG_LABEL[m.beziehung] ?? m.beziehung)} dieser Anforderung`
                        : t(BEZIEHUNG_LABEL[m.beziehung])}
                    </Text>
                  </Group>
                );
              })}
            </Stack>
          </div>
          <Text size="xs" c="dimmed">
            {t("Quelle: BSI Stand-der-Technik-Bibliothek, CC BY-SA 4.0")}
          </Text>
        </Stack>
      )}
    </Stack>
  );
}
