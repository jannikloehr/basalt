import "@xyflow/react/dist/style.css";
import { useTranslation } from "react-i18next";
import { useEffect, useMemo, useState } from "react";
import {
  Background,
  Controls,
  Handle,
  MiniMap,
  NodeResizer,
  Position,
  ReactFlow,
  useNodesState,
  type Edge,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Group,
  List,
  Loader,
  Modal,
  SegmentedControl,
  Select,
  Stack,
  Text,
  TextInput,
  Textarea,
  Title,
  useComputedColorScheme,
} from "@mantine/core";
import {
  IconDeviceFloppy,
  IconDownload,
  IconLock,
  IconRefresh,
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
  type NetzKnoten,
  type NetzSegment,
  type NetzVerbindung,
  type NetzPosition,
} from "../../api";
import { useApi, useMe } from "../../lib/context";
import { TypIcon, useRegistry } from "../../lib/registry";
import { stufe } from "../../lib/schutzbedarf";
import { useVerbundId } from "./VerbundLayout";
import { Fehler } from "../../components/Fehler";

const ZONE: Record<string, { label: string; color: string }> = {
  extern: { label: "extern / Internet", color: "red" },
  dmz: { label: "DMZ", color: "orange" },
  management: { label: "Management", color: "grape" },
  server: { label: "Server", color: "indigo" },
  intern: { label: "intern", color: "cyan" },
  client: { label: "Clients", color: "teal" },
  ot: { label: "OT / ICS", color: "yellow" },
};

const PRUEFUNG: Record<string, string> = {
  ohneNetz: "Systeme ohne Netzanbindung",
  ohneRaum: "Systeme ohne Raum",
  netzOhneSysteme: "Netze ohne Systeme oder Verbindungen",
  externUnverschluesselt: "Externe Verbindungen ohne Verschlüsselung",
  ohneProtokoll: "Verbindungen ohne Protokollangabe",
};

type NetzNode = Node<
  { n: NetzSegment; sb: boolean; edit: boolean; geaendert: () => void },
  "netz"
>;
type SysNode = Node<{ k: NetzKnoten; sb: boolean }, "sys">;

function NetzBereich({ data, selected }: NodeProps<NetzNode>) {
  const { t } = useTranslation();
  const z = ZONE[data.n.zone] ?? ZONE.intern;
  const color = data.sb
    ? (stufe(data.n.schutzbedarf)?.color ?? "gray")
    : z.color;
  return (
    <>
      <NodeResizer
        isVisible={selected && data.edit}
        minWidth={220}
        minHeight={110}
        onResizeEnd={data.geaendert}
      />
      <div
        style={{
          width: "100%",
          height: "100%",
          borderRadius: 10,
          border: `2px solid var(--mantine-color-${color}-6)`,
          background: `var(--mantine-color-${color}-light)`,
        }}
      >
        <div
          style={{
            // Readable in every zone colour: normal text on the light tint,
            // the zone colour as a strong bottom line.
            background: "var(--mantine-color-body)",
            color: "var(--mantine-color-text)",
            borderBottom: `3px solid var(--mantine-color-${color}-6)`,
            padding: "4px 10px",
            borderRadius: "8px 8px 0 0",
          }}
        >
          <Text size="sm" fw={700} truncate>
            {data.n.kuerzel} {data.n.name}
          </Text>
          <Text size="xs" c="dimmed">
            Zone: {t(z.label)}
          </Text>
        </div>
        <Handle type="target" position={Position.Top} style={{ opacity: 0 }} />
        <Handle
          type="source"
          position={Position.Bottom}
          style={{ opacity: 0 }}
        />
      </div>
    </>
  );
}

function SystemKnoten({ data }: NodeProps<SysNode>) {
  const reg = useRegistry();
  const color = data.sb
    ? (stufe(data.k.schutzbedarf)?.color ?? "gray")
    : "gray";
  return (
    <div
      className="graph-node"
      style={{
        width: 190,
        boxSizing: "border-box",
        borderLeft: `4px solid var(--mantine-color-${color}-6)`,
      }}
    >
      <SeitenAnschluesse />
      <Group gap={8} wrap="nowrap">
        <TypIcon typ={reg.typ(data.k.typ)} size={16} />
        <div style={{ minWidth: 0 }}>
          <Text size="xs" c="dimmed" ff="monospace" lh={1.1}>
            {data.k.kuerzel}
            {data.k.anzahl > 1 ? ` · ${data.k.anzahl}×` : ""}
          </Text>
          <Text
            size="sm"
            fw={600}
            lineClamp={2}
            maw={150}
            lh={1.25}
            title={data.k.name}
          >
            {data.k.name}
          </Text>
        </div>
      </Group>
    </div>
  );
}

const SEITEN = [
  ["l", Position.Left],
  ["r", Position.Right],
  ["t", Position.Top],
  ["b", Position.Bottom],
] as const;

/** Invisible connection points on all four sides; each connection uses the
 * sides facing each other (see seiten()). */
function SeitenAnschluesse() {
  return (
    <>
      {SEITEN.map(([id, pos]) => (
        <Handle
          key={`s${id}`}
          id={`s${id}`}
          type="source"
          position={pos}
          style={{ opacity: 0 }}
        />
      ))}
      {SEITEN.map(([id, pos]) => (
        <Handle
          key={`t${id}`}
          id={`t${id}`}
          type="target"
          position={pos}
          style={{ opacity: 0 }}
        />
      ))}
    </>
  );
}

const SYS_B = 190;
const SYS_H = 64;

/** Sides of source and target that face each other. */
function seiten(a: { x: number; y: number }, b: { x: number; y: number }) {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  if (Math.abs(dx) >= Math.abs(dy))
    return dx >= 0 ? (["r", "l"] as const) : (["l", "r"] as const);
  return dy >= 0 ? (["b", "t"] as const) : (["t", "b"] as const);
}

const nodeTypes = { netz: NetzBereich, sys: SystemKnoten };

export function NetzplanPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const qc = useQueryClient();
  const scheme = useComputedColorScheme("light");
  const { data: me } = useMe();
  const [prozess, setProzess] = useState<string | null>(null);
  // The layout is saved as a whole: in a section it stays read-only.
  const edit = canWrite(me) && !prozess;
  const [overlay, setOverlay] = useState("zone");
  const [nurExtern, setNurExtern] = useState(false);
  const [nodes, setNodes, onNodesChange] = useNodesState<Node>([]);
  const [dirty, setDirty] = useState(false);
  const [kante, setKante] = useState<NetzVerbindung | null>(null);
  const q = useQuery({
    queryKey: ["verbuende", vid, "netzplan", prozess ?? "alle"],
    queryFn: () => api.netzplan(vid, prozess),
    placeholderData: keepPreviousData,
  });
  const objekte = useQuery({
    queryKey: ["verbuende", vid, "zielobjekte"],
    queryFn: () => api.listZielobjekte(vid),
  });
  const prozesse = (objekte.data ?? [])
    .filter((o) => o.typ === "geschaeftsprozess" || o.typ === "anwendung")
    .sort(
      (a, b) =>
        a.typ.localeCompare(b.typ) ||
        `${a.kuerzel} ${a.name}`.localeCompare(`${b.kuerzel} ${b.name}`, "de", {
          numeric: true,
        }),
    )
    .map((o) => ({
      value: o.id,
      label: `${o.kuerzel} ${o.name}`.trim(),
      group:
        o.typ === "geschaeftsprozess"
          ? t("Geschäftsprozesse")
          : t("Anwendungen"),
    }));
  const gruppiert = [t("Geschäftsprozesse"), t("Anwendungen")]
    // Items must not carry a `group` key: Mantine would read them as
    // nested groups without items and crash.
    .map((g) => ({
      group: g,
      items: prozesse
        .filter((x) => x.group === g)
        .map(({ value, label }) => ({ value, label })),
    }))
    .filter((g) => g.items.length > 0);
  const p = q.data;

  useEffect(() => {
    if (!p) return;
    const sb = overlay === "schutzbedarf";
    const pos = (id: string): NetzPosition =>
      p.positionen[id] ?? { x: 0, y: 0 };
    const netze: Node[] = p.netze.map((n) => {
      const ps = pos(n.id);
      return {
        id: n.id,
        type: "netz",
        position: { x: ps.x, y: ps.y },
        data: { n, sb, edit, geaendert: () => setDirty(true) },
        style: { width: ps.w ?? 400, height: ps.h ?? 200 },
        zIndex: 0,
      };
    });
    const sys: Node[] = p.knoten.map((k) => {
      const ps = pos(k.id);
      return {
        id: k.id,
        type: "sys",
        position: { x: ps.x, y: ps.y },
        data: { k, sb },
        ...(k.netze.length > 0 && {
          parentId: k.netze[0],
          extent: "parent" as const,
        }),
        zIndex: 1,
      };
    });
    setNodes([...netze, ...sys]);
    setDirty(false);
  }, [p, overlay, edit, setNodes]);

  // Centre of each node in flow coordinates (systems are placed relative to
  // their network).
  const mitte = useMemo(() => {
    const byId = new Map(nodes.map((n) => [n.id, n]));
    const out = new Map<string, { x: number; y: number }>();
    for (const n of nodes) {
      const parent = n.parentId ? byId.get(n.parentId) : undefined;
      const x = n.position.x + (parent?.position.x ?? 0);
      const y = n.position.y + (parent?.position.y ?? 0);
      const w = n.type === "sys" ? SYS_B : Number(n.style?.width ?? 400);
      const h = n.type === "sys" ? SYS_H : Number(n.style?.height ?? 200);
      out.set(n.id, { x: x + w / 2, y: y + h / 2 });
    }
    return out;
  }, [nodes]);

  const edges: Edge[] = useMemo(
    () =>
      (p?.verbindungen ?? [])
        .filter((v) => !nurExtern || v.extern)
        .map((v) => {
          const offen = v.extern && !v.verschluesselt;
          const a = mitte.get(v.quelle);
          const b = mitte.get(v.ziel);
          const sysKante =
            p?.knoten.some((k) => k.id === v.quelle) &&
            p?.knoten.some((k) => k.id === v.ziel);
          const [sq, zi] = a && b ? seiten(a, b) : (["r", "l"] as const);
          return {
            id: v.id,
            source: v.quelle,
            target: v.ziel,
            ...(sysKante && { sourceHandle: `s${sq}`, targetHandle: `t${zi}` }),
            label:
              v.typ === "kommuniziert_mit"
                ? `${v.protokoll || t("Protokoll fehlt")}${v.verschluesselt ? " 🔒" : ""}`
                : undefined,
            labelStyle: v.protokoll
              ? undefined
              : { fill: "var(--mantine-color-dimmed)", fontStyle: "italic" },
            style: {
              strokeDasharray: v.typ === "angebunden_an" ? "5 4" : undefined,
              stroke: offen ? "var(--mantine-color-red-6)" : undefined,
              strokeWidth: v.extern ? 2.4 : 1.4,
            },
            labelBgStyle: { fill: "var(--mantine-color-body)" },
            data: { v },
            zIndex: 2,
          };
        }),
    [p, nurExtern, mitte, t],
  );

  const save = useMutation({
    mutationFn: () => {
      const positionen: Record<string, NetzPosition> = {};
      for (const n of nodes) {
        const ps: NetzPosition = {
          x: Math.round(n.position.x),
          y: Math.round(n.position.y),
        };
        if (n.type === "netz") {
          ps.w = Math.round(
            (n.measured?.width ?? (n.style?.width as number)) || 400,
          );
          ps.h = Math.round(
            (n.measured?.height ?? (n.style?.height as number)) || 200,
          );
        }
        positionen[n.id] = ps;
      }
      return api.putNetzplanLayout(vid, positionen, p!.layoutVersion);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "netzplan"] });
      notifications.show({ color: "green", message: t("Layout gespeichert") });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const reset = useMutation({
    mutationFn: () => api.deleteNetzplanLayout(vid),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "netzplan"] }),
  });

  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  if (!p) return null;
  const befunde = Object.entries(p.pruefung).filter(([, v]) => v.length > 0);

  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2} size="h3">
            {t("Bereinigter Netzplan")}
          </Title>
          <Text size="sm" c="dimmed" maw={720}>
            {t(
              "Aus der Strukturanalyse erzeugt: Netze sind Bereiche, Systeme liegen im angebundenen Netz (weitere Anbindungen gestrichelt), gleichartige Komponenten erscheinen als Gruppe mit Anzahl. Zone eines Netzes und Merkmale der Verbindungen pflegst du in der Strukturanalyse bzw. per Klick auf eine Verbindung.",
            )}
          </Text>
        </div>
        <Group gap="xs">
          <Button
            size="xs"
            variant="light"
            leftSection={<IconDownload size={14} />}
            onClick={() => api.downloadNetzplan(vid, "drawio", prozess)}
          >
            draw.io
          </Button>
          <Button
            size="xs"
            variant="light"
            leftSection={<IconDownload size={14} />}
            onClick={() => api.downloadNetzplan(vid, "svg", prozess)}
          >
            SVG
          </Button>
        </Group>
      </Group>
      <Group justify="space-between">
        <Group>
          <Select
            size="xs"
            w={260}
            clearable
            searchable
            placeholder={t("Ganzer Informationsverbund")}
            aria-label={t("Ausschnitt")}
            data={gruppiert}
            value={prozess}
            onChange={(v) => {
              setProzess(v);
              setDirty(false);
            }}
          />
          <SegmentedControl
            size="xs"
            value={overlay}
            onChange={setOverlay}
            data={[
              { value: "zone", label: t("Zonen") },
              { value: "schutzbedarf", label: t("Schutzbedarf") },
            ]}
          />
          <Checkbox
            size="xs"
            label={t("nur externe Verbindungen")}
            checked={nurExtern}
            onChange={(e) => setNurExtern(e.currentTarget.checked)}
          />
        </Group>
        {edit && (
          <Group gap="xs">
            {p.gespeichert && (
              <Button
                size="xs"
                variant="subtle"
                leftSection={<IconRefresh size={14} />}
                loading={reset.isPending}
                onClick={() => reset.mutate()}
              >
                {t("Automatisch anordnen")}
              </Button>
            )}
            <Button
              size="xs"
              leftSection={<IconDeviceFloppy size={14} />}
              disabled={!dirty}
              loading={save.isPending}
              onClick={() => save.mutate()}
            >
              {t("Layout speichern")}
            </Button>
          </Group>
        )}
      </Group>
      {p.ausschnitt && (
        <Text size="sm" c="dimmed">
          {t(
            "Ausschnitt für „{{name}}“: nur was davon abhängt (über „nutzt“, „läuft auf“, „ist angebunden an“ …), mit den Netzen und Verbindungen dazwischen. Das Layout bearbeitest du im ganzen Verbund.",
            { name: p.ausschnitt.name },
          )}
        </Text>
      )}
      {p.netze.length + p.knoten.length === 0 ? (
        <Alert color="gray">
          {p.ausschnitt
            ? t(
                "„{{name}}“ hängt noch von keinem IT-System ab. Verbinde in der Strukturanalyse z. B. Prozess → Anwendung („nutzt“) und Anwendung → IT-System („läuft auf“).",
                { name: p.ausschnitt.name },
              )
            : t(
                "Noch keine Netze oder IT-Systeme erfasst. Lege sie in der Strukturanalyse an und verbinde Systeme mit „ist angebunden an“.",
              )}
        </Alert>
      ) : (
        <Card p={0} h="70vh">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            onNodesChange={onNodesChange}
            onNodeDragStop={() => setDirty(true)}
            nodesDraggable={edit}
            nodesConnectable={false}
            forceColorMode={scheme}
            fitView
            fitViewOptions={{ maxZoom: 1, padding: 0.15 }}
            minZoom={0.15}
            onEdgeClick={(_, e) => {
              const v = (e.data as { v: NetzVerbindung }).v;
              if (v.typ === "kommuniziert_mit") setKante(v);
            }}
          >
            <Background gap={20} />
            <Controls showInteractive={false} />
            <MiniMap pannable zoomable />
          </ReactFlow>
        </Card>
      )}
      {befunde.length > 0 && (
        <Card>
          <Title order={3} size="h5" mb="xs">
            {t("Vollständigkeit")}
          </Title>
          <Stack gap="xs">
            {befunde.map(([k, v]) => (
              <div key={k}>
                <Group gap="xs">
                  <Badge
                    color={k === "externUnverschluesselt" ? "red" : "yellow"}
                  >
                    {v.length}
                  </Badge>
                  <Text size="sm" fw={600}>
                    {PRUEFUNG[k] ?? k}
                  </Text>
                </Group>
                <List size="xs" ml="xl" mt={2}>
                  {v.slice(0, 10).map((x) => (
                    <List.Item key={x}>{x}</List.Item>
                  ))}
                  {v.length > 10 && (
                    <List.Item>… {v.length - 10} weitere</List.Item>
                  )}
                </List>
              </div>
            ))}
          </Stack>
        </Card>
      )}
      {kante && (
        <VerbindungModal v={kante} edit={edit} onClose={() => setKante(null)} />
      )}
    </Stack>
  );
}

function VerbindungModal({
  v,
  edit,
  onClose,
}: {
  v: NetzVerbindung;
  edit: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const qc = useQueryClient();
  const [f, setF] = useState({
    protokoll: v.protokoll,
    verschluesselt: v.verschluesselt ?? false,
    extern: v.extern,
    beschreibung: v.beschreibung,
  });
  const save = useMutation({
    mutationFn: async () => {
      const alle = await api.listBeziehungen(vid);
      const b = alle.find((x) => x.id === v.id);
      const attr = {
        ...(b?.attribute as Record<string, unknown>),
        protokoll: f.protokoll.trim(),
        verschluesselt: f.verschluesselt,
        extern: f.extern,
      };
      return api.putBeziehung(
        v.id,
        f.beschreibung,
        attr,
        b?.version ?? v.version,
      );
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid] });
      onClose();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  return (
    <Modal opened onClose={onClose} title={t("Kommunikationsverbindung")}>
      <Stack>
        <TextInput
          label={t("Protokoll / Port")}
          placeholder="z. B. HTTPS/443, TLS/5432, SSH"
          maxLength={100}
          value={f.protokoll}
          onChange={(e) => setF({ ...f, protokoll: e.currentTarget.value })}
          readOnly={!edit}
        />
        <Checkbox
          label={t("verschlüsselt")}
          icon={IconLock as never}
          checked={f.verschluesselt}
          onChange={(e) =>
            setF({ ...f, verschluesselt: e.currentTarget.checked })
          }
          disabled={!edit}
        />
        <Checkbox
          label={t("Außenverbindung (verlässt die Institution)")}
          checked={f.extern}
          onChange={(e) => setF({ ...f, extern: e.currentTarget.checked })}
          disabled={!edit}
        />
        <Textarea
          label={t("Beschreibung")}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.beschreibung}
          onChange={(e) => setF({ ...f, beschreibung: e.currentTarget.value })}
          readOnly={!edit}
        />
        {edit && (
          <Group justify="flex-end">
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              {t("Speichern")}
            </Button>
          </Group>
        )}
      </Stack>
    </Modal>
  );
}
