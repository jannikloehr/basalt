import { useMemo, useState } from "react";
import dagre from "@dagrejs/dagre";
import {
  Background,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import { Badge, Card, Checkbox, Group, Stack, Text, Title, useComputedColorScheme } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import type { Objekttyp, Zielobjekt } from "../../api";
import { useApi } from "../../lib/context";
import { KATEGORIEN, TypIcon, kategorieColor, useRegistry } from "../../lib/registry";
import { useVerbundId } from "./VerbundLayout";

type ObjNode = Node<{ z: Zielobjekt; t?: Objekttyp }, "obj">;

const NODE_W = 210;
const NODE_H = 56;

function ObjektNode({ data }: NodeProps<ObjNode>) {
  const color = data.t ? kategorieColor(data.t.kategorie) : "gray";
  return (
    <div className="graph-node" style={{ borderLeft: `4px solid var(--mantine-color-${color}-6)` }}>
      <Handle type="target" position={Position.Left} />
      <Group gap={8} wrap="nowrap">
        <TypIcon typ={data.t} size={16} />
        <div style={{ minWidth: 0 }}>
          <Text size="xs" c="dimmed" ff="monospace" lh={1.1}>
            {data.z.kuerzel}
            {data.z.anzahl > 1 ? ` · ${data.z.anzahl}×` : ""}
          </Text>
          <Text size="sm" fw={600} truncate maw={150} lh={1.3}>
            {data.z.name}
          </Text>
        </div>
      </Group>
      <Handle type="source" position={Position.Right} />
    </div>
  );
}

const nodeTypes = { obj: ObjektNode };

function layout(nodes: ObjNode[], edges: Edge[]): ObjNode[] {
  const g = new dagre.graphlib.Graph();
  g.setGraph({ rankdir: "LR", nodesep: 24, ranksep: 90 });
  g.setDefaultEdgeLabel(() => ({}));
  nodes.forEach((n) => g.setNode(n.id, { width: NODE_W, height: NODE_H }));
  edges.forEach((e) => g.setEdge(e.source, e.target));
  dagre.layout(g);
  return nodes.map((n) => {
    const p = g.node(n.id);
    return { ...n, position: { x: p.x - NODE_W / 2, y: p.y - NODE_H / 2 } };
  });
}

export function GraphPage() {
  const id = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const navigate = useNavigate();
  const scheme = useComputedColorScheme("light");
  const [showPersonen, setShowPersonen] = useState(false);
  const [showKommunikation, setShowKommunikation] = useState(true);

  const objekte = useQuery({ queryKey: ["verbuende", id, "zielobjekte"], queryFn: () => api.listZielobjekte(id) });
  const beziehungen = useQuery({ queryKey: ["verbuende", id, "beziehungen"], queryFn: () => api.listBeziehungen(id) });

  const { nodes, edges } = useMemo(() => {
    const visible = (objekte.data ?? []).filter((z) => showPersonen || reg.typ(z.typ)?.kategorie !== "organisation");
    const ids = new Set(visible.map((z) => z.id));
    const es: Edge[] = (beziehungen.data ?? [])
      .filter((b) => ids.has(b.quelleId) && ids.has(b.zielId))
      .filter((b) => showKommunikation || !reg.rel(b.typ)?.kommunikation)
      .map((b) => {
        const r = reg.rel(b.typ);
        return {
          id: b.id,
          source: b.quelleId,
          target: b.zielId,
          label: r?.label,
          animated: r?.kommunikation,
          markerEnd: { type: MarkerType.ArrowClosed },
          style: r?.vererbung ? { strokeWidth: 2 } : { strokeDasharray: "5 4" },
          labelStyle: { fontSize: 11 },
          labelBgStyle: { fill: "var(--mantine-color-body)" },
        };
      });
    const ns: ObjNode[] = visible.map((z) => ({
      id: z.id,
      type: "obj",
      position: { x: 0, y: 0 },
      data: { z, t: reg.typ(z.typ) },
    }));
    return { nodes: layout(ns, es), edges: es };
  }, [objekte.data, beziehungen.data, reg, showPersonen, showKommunikation]);

  return (
    <Stack>
      <Group justify="space-between">
        <div>
          <Title order={3}>Abhängigkeiten</Title>
          <Text size="sm" c="dimmed">
            Durchgezogene Kanten sind für die Schutzbedarfsvererbung relevant, gestrichelte informativ.
          </Text>
        </div>
        <Group>
          <Checkbox label="Personen & Dienstleister" checked={showPersonen} onChange={(e) => setShowPersonen(e.currentTarget.checked)} />
          <Checkbox
            label="Kommunikation"
            checked={showKommunikation}
            onChange={(e) => setShowKommunikation(e.currentTarget.checked)}
          />
        </Group>
      </Group>
      <Group gap="xs">
        {KATEGORIEN.map((k) => (
          <Badge key={k.key} color={k.color} variant="dot">
            {k.label}
          </Badge>
        ))}
      </Group>
      <Card p={0} h="calc(100vh - 290px)" mih={420}>
        {nodes.length === 0 ? (
          <Text c="dimmed" p="xl">
            Noch keine Zielobjekte vorhanden.
          </Text>
        ) : (
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            forceColorMode={scheme}
            fitView
            minZoom={0.2}
            nodesConnectable={false}
            onNodeClick={(_, n) =>
              navigate({ to: "/verbuende/$id/struktur", params: { id }, search: { objekt: n.id } })
            }
          >
            <Background gap={20} />
            <Controls showInteractive={false} />
            <MiniMap pannable zoomable nodeStrokeWidth={3} />
          </ReactFlow>
        )}
      </Card>
    </Stack>
  );
}
