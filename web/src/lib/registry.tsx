import {
  IconApps,
  IconBuilding,
  IconBuildingFactory,
  IconBuildingStore,
  IconCircle,
  IconDeviceMobile,
  IconDoor,
  IconFileDescription,
  IconNetwork,
  IconRoute,
  IconServer,
  IconUser,
  type Icon,
} from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { useApi } from "./context";
import type { Kategorie, Objekttyp, Registry } from "../api";

const ICONS: Record<string, Icon> = {
  route: IconRoute,
  "file-description": IconFileDescription,
  apps: IconApps,
  server: IconServer,
  "building-factory": IconBuildingFactory,
  "device-mobile": IconDeviceMobile,
  network: IconNetwork,
  door: IconDoor,
  building: IconBuilding,
  user: IconUser,
  "building-store": IconBuildingStore,
};

export const KATEGORIEN: {
  key: Kategorie;
  label: string;
  short: string;
  color: string;
}[] = [
  {
    key: "prozesse",
    label: "Prozesse & Informationen",
    short: "Prozesse",
    color: "violet",
  },
  {
    key: "anwendungen",
    label: "Anwendungen",
    short: "Anwendungen",
    color: "blue",
  },
  {
    key: "systeme",
    label: "IT-, ICS- & IoT-Systeme",
    short: "Systeme",
    color: "cyan",
  },
  { key: "netze", label: "Netze", short: "Netze", color: "teal" },
  {
    key: "infrastruktur",
    label: "Infrastruktur",
    short: "Infrastruktur",
    color: "orange",
  },
  {
    key: "organisation",
    label: "Personen & Dienstleister",
    short: "Organisation",
    color: "pink",
  },
];

export function kategorieColor(k: Kategorie): string {
  return KATEGORIEN.find((x) => x.key === k)?.color ?? "gray";
}

export function TypIcon({
  typ,
  size = 18,
}: {
  typ?: Objekttyp;
  size?: number;
}) {
  const I = (typ && ICONS[typ.icon]) || IconCircle;
  return <I size={size} stroke={1.6} />;
}

export function useRegistry() {
  const api = useApi();
  const q = useQuery({
    queryKey: ["registry"],
    queryFn: api.registry,
    staleTime: Infinity,
  });
  const reg: Registry = q.data ?? { objekttypen: [], beziehungstypen: [] };
  const typ = (key: string) => reg.objekttypen.find((t) => t.key === key);
  const rel = (key: string) => reg.beziehungstypen.find((b) => b.key === key);
  return { ...reg, typ, rel, isLoading: q.isLoading };
}
