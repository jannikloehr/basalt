import { Kommentare, KommentarBadge, useOffeneKommentare } from "./Kommentare";
import { locale } from "../i18n";
import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Divider,
  Drawer,
  Group,
  Loader,
  Select,
  Stack,
  Tabs,
  Text,
  ThemeIcon,
  Tooltip,
} from "@mantine/core";
import {
  IconArrowLeft,
  IconArrowRight,
  IconHistory,
  IconInfoCircle,
  IconLink,
  IconTrash,
  IconX,
  IconMessageCircle,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import {
  ApiError,
  canWrite,
  type Beziehung,
  type ChangeEvent,
  type Zielobjekt,
  type ZielobjektInput,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { TypIcon, kategorieColor, useRegistry } from "../lib/registry";
import { HistoryTimeline, RestoreDialog } from "./History";
import { ZielobjektForm } from "./ZielobjektForm";

interface Props {
  verbundId: string;
  objekt: Zielobjekt | undefined;
  alle: Zielobjekt[];
  beziehungen: Beziehung[];
  onClose: () => void;
  onOpen: (id: string) => void;
}

export function ZielobjektDrawer({
  verbundId,
  objekt,
  alle,
  beziehungen,
  onClose,
  onOpen,
}: Props) {
  const reg = useRegistry();
  const typ = objekt ? reg.typ(objekt.typ) : undefined;
  return (
    <Drawer
      opened={!!objekt}
      onClose={onClose}
      position="right"
      size="xl"
      title={
        objekt && (
          <Group gap="sm">
            <ThemeIcon
              variant="light"
              color={typ ? kategorieColor(typ.kategorie) : "gray"}
              size="lg"
              radius="md"
            >
              <TypIcon typ={typ} />
            </ThemeIcon>
            <div>
              <Text fw={700} lh={1.2}>
                {objekt.name}
              </Text>
              <Text size="xs" c="dimmed">
                {objekt.kuerzel} · {typ?.label}
              </Text>
            </div>
          </Group>
        )
      }
    >
      {objekt && (
        <DrawerBody
          key={objekt.id}
          verbundId={verbundId}
          objekt={objekt}
          alle={alle}
          beziehungen={beziehungen}
          onClose={onClose}
          onOpen={onOpen}
        />
      )}
    </Drawer>
  );
}

function DrawerBody({
  verbundId,
  objekt,
  alle,
  beziehungen,
  onClose,
  onOpen,
}: Props & { objekt: Zielobjekt }) {
  const offen = useOffeneKommentare(verbundId);
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const [tab, setTab] = useState<string | null>("details");
  const [restoring, setRestoring] = useState<ChangeEvent | null>(null);
  const writable = canWrite(me);

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["verbuende", verbundId] });
    qc.invalidateQueries({ queryKey: ["zielobjekte", objekt.id] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };

  const update = useMutation({
    mutationFn: (v: ZielobjektInput) =>
      api.updateZielobjekt(objekt.id, { ...v, version: objekt.version }),
    onSuccess: () => {
      invalidate();
      notifications.show({ color: "green", message: t("Gespeichert") });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) invalidate();
    },
  });

  const remove = useMutation({
    mutationFn: () => api.deleteZielobjekt(objekt.id),
    onSuccess: () => {
      invalidate();
      onClose();
      notifications.show({
        message: `„${objekt.name}“ gelöscht. Rückgängig über die Historie bzw. das Änderungsprotokoll.`,
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  const history = useQuery({
    queryKey: ["zielobjekte", objekt.id, "history"],
    queryFn: () => api.zielobjektHistory(objekt.id),
    enabled: tab === "historie",
  });

  const restore = useMutation({
    mutationFn: ({ eventId, reason }: { eventId: number; reason: string }) =>
      api.restoreZielobjekt(objekt.id, eventId, reason),
    onSuccess: (z) => {
      setRestoring(null);
      invalidate();
      notifications.show({
        color: "green",
        message: `Stand wiederhergestellt (Version ${z.version})`,
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  return (
    <>
      <Tabs value={tab} onChange={setTab}>
        <Tabs.List mb="md">
          <Tabs.Tab value="details" leftSection={<IconInfoCircle size={16} />}>
            {t("Details")}
          </Tabs.Tab>
          <Tabs.Tab
            value="beziehungen"
            leftSection={<IconLink size={16} />}
            rightSection={
              <Badge size="xs" variant="light" circle>
                {
                  beziehungen.filter(
                    (b) => b.quelleId === objekt.id || b.zielId === objekt.id,
                  ).length
                }
              </Badge>
            }
          >
            {t("Beziehungen")}
          </Tabs.Tab>
          <Tabs.Tab value="historie" leftSection={<IconHistory size={16} />}>
            {t("Historie")}
          </Tabs.Tab>
          <Tabs.Tab
            value="kommentare"
            leftSection={<IconMessageCircle size={16} />}
          >
            {t("Kommentare")}
            {offen({ objekt: "zielobjekt", zielobjektId: objekt.id }) > 0 && (
              <KommentarBadge
                anzahl={offen({
                  objekt: "zielobjekt",
                  zielobjektId: objekt.id,
                })}
              />
            )}
          </Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="details">
          <ZielobjektForm
            key={objekt.version}
            fixedTyp
            initial={{
              typ: objekt.typ,
              kuerzel: objekt.kuerzel,
              name: objekt.name,
              beschreibung: objekt.beschreibung,
              anzahl: objekt.anzahl,
              verantwortlich: objekt.verantwortlich,
              attribute: objekt.attribute,
            }}
            submitLabel="Speichern"
            readOnly={!writable}
            pending={update.isPending}
            error={update.error?.message}
            onSubmit={(v) => update.mutate(v)}
          />
          <Text size="xs" c="dimmed" mt="md">
            {t("Version")} {objekt.version} {t("· angelegt von")}{" "}
            {objekt.createdBy} am{" "}
            {new Date(objekt.createdAt).toLocaleString(locale())}
          </Text>
          {writable && (
            <>
              <Divider my="lg" />
              <Button
                color="red"
                variant="subtle"
                leftSection={<IconTrash size={16} />}
                loading={remove.isPending}
                onClick={() => {
                  if (
                    window.confirm(
                      `„${objekt.name}“ und seine Beziehungen löschen?`,
                    )
                  )
                    remove.mutate();
                }}
              >
                {t("Zielobjekt löschen")}
              </Button>
            </>
          )}
        </Tabs.Panel>

        <Tabs.Panel value="beziehungen">
          <BeziehungenPanel
            verbundId={verbundId}
            objekt={objekt}
            alle={alle}
            beziehungen={beziehungen}
            writable={writable}
            onOpen={onOpen}
          />
        </Tabs.Panel>

        <Tabs.Panel value="historie">
          {history.isLoading && <Loader size="sm" />}
          {history.data && (
            <HistoryTimeline
              events={history.data}
              canRestore={writable}
              onRestore={setRestoring}
            />
          )}
        </Tabs.Panel>
        <Tabs.Panel value="kommentare">
          <Kommentare
            vid={verbundId}
            ziel={{ objekt: "zielobjekt", zielobjektId: objekt.id }}
          />
        </Tabs.Panel>
      </Tabs>
      <RestoreDialog
        event={restoring}
        pending={restore.isPending}
        onClose={() => setRestoring(null)}
        onConfirm={(reason) =>
          restoring && restore.mutate({ eventId: restoring.id, reason })
        }
      />
    </>
  );
}

function BeziehungenPanel({
  verbundId,
  objekt,
  alle,
  beziehungen,
  writable,
  onOpen,
}: {
  verbundId: string;
  objekt: Zielobjekt;
  alle: Zielobjekt[];
  beziehungen: Beziehung[];
  writable: boolean;
  onOpen: (id: string) => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const reg = useRegistry();
  const qc = useQueryClient();
  const byId = useMemo(() => new Map(alle.map((z) => [z.id, z])), [alle]);
  const [relKey, setRelKey] = useState<string | null>(null);
  const [target, setTarget] = useState<string | null>(null);

  const ausgehend = beziehungen.filter((b) => b.quelleId === objekt.id);
  const eingehend = beziehungen.filter((b) => b.zielId === objekt.id);

  // Options: "<label>" (this object is source) and "<invers>" (this object is target).
  const relOptions = reg.beziehungstypen.flatMap((b) => {
    const out = [];
    if (b.quelle.includes(objekt.typ))
      out.push({ value: `out:${b.key}`, label: b.label });
    if (b.ziel.includes(objekt.typ) && b.invers !== b.label)
      out.push({ value: `in:${b.key}`, label: b.invers });
    return out;
  });
  const [dir, key] = relKey
    ? (relKey.split(":") as ["in" | "out", string])
    : ["out", ""];
  const rel = key ? reg.rel(key) : undefined;
  const candidates = rel
    ? alle
        .filter(
          (z) =>
            z.id !== objekt.id &&
            (dir === "out" ? rel.ziel : rel.quelle).includes(z.typ),
        )
        .map((z) => ({ value: z.id, label: `${z.kuerzel} ${z.name}` }))
    : [];

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["verbuende", verbundId] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };
  const create = useMutation({
    mutationFn: () =>
      api.createBeziehung(verbundId, {
        quelleId: dir === "out" ? objekt.id : target!,
        zielId: dir === "out" ? target! : objekt.id,
        typ: key,
      }),
    onSuccess: () => {
      setTarget(null);
      refresh();
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });
  const del = useMutation({
    mutationFn: (id: string) => api.deleteBeziehung(id),
    onSuccess: refresh,
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  const row = (b: Beziehung, out: boolean) => {
    const other = byId.get(out ? b.zielId : b.quelleId);
    const r = reg.rel(b.typ);
    const ot = other ? reg.typ(other.typ) : undefined;
    return (
      <Group key={b.id} justify="space-between" wrap="nowrap" py={6}>
        <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
          {out ? <IconArrowRight size={16} /> : <IconArrowLeft size={16} />}
          <Text size="sm" c="dimmed" style={{ whiteSpace: "nowrap" }}>
            {out ? r?.label : r?.invers}
          </Text>
          <Button
            variant="subtle"
            size="compact-sm"
            leftSection={<TypIcon typ={ot} size={14} />}
            onClick={() => other && onOpen(other.id)}
          >
            <Text size="sm" truncate>
              {other ? `${other.kuerzel} ${other.name}` : "?"}
            </Text>
          </Button>
          {r?.vererbung && (
            <Tooltip label={t("Relevant für die Schutzbedarfsvererbung")}>
              <Badge size="xs" variant="dot">
                {t("Vererbung")}
              </Badge>
            </Tooltip>
          )}
        </Group>
        {writable && (
          <Tooltip label={t("Beziehung entfernen")}>
            <ActionIcon
              variant="subtle"
              color="red"
              onClick={() => del.mutate(b.id)}
              aria-label={t("Beziehung entfernen")}
            >
              <IconX size={16} />
            </ActionIcon>
          </Tooltip>
        )}
      </Group>
    );
  };

  return (
    <Stack gap="md">
      {ausgehend.length + eingehend.length === 0 && (
        <Alert variant="light" icon={<IconInfoCircle />}>
          {t(
            "Noch keine Beziehungen. Abhängigkeiten bestimmen später, wie sich der Schutzbedarf vererbt.",
          )}
        </Alert>
      )}
      {ausgehend.length > 0 && (
        <div>
          <Text size="sm" fw={700}>
            {t("Ausgehend")}
          </Text>
          {ausgehend.map((b) => row(b, true))}
        </div>
      )}
      {eingehend.length > 0 && (
        <div>
          <Text size="sm" fw={700}>
            {t("Eingehend")}
          </Text>
          {eingehend.map((b) => row(b, false))}
        </div>
      )}
      {writable && relOptions.length > 0 && (
        <>
          <Divider label={t("Beziehung hinzufügen")} labelPosition="left" />
          <Group align="flex-end" grow>
            <Select
              label={t("Art")}
              data={relOptions}
              value={relKey}
              onChange={(v) => {
                setRelKey(v);
                setTarget(null);
              }}
            />
            <Select
              label={t("Objekt")}
              searchable
              data={candidates}
              value={target}
              onChange={setTarget}
              disabled={!relKey}
              nothingFoundMessage={t("Keine passenden Zielobjekte")}
            />
          </Group>
          <Group justify="flex-end">
            <Button
              onClick={() => create.mutate()}
              disabled={!relKey || !target}
              loading={create.isPending}
            >
              {t("Hinzufügen")}
            </Button>
          </Group>
        </>
      )}
    </Stack>
  );
}
