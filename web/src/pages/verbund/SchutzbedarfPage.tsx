import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Accordion,
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Group,
  Loader,
  Modal,
  Progress,
  SegmentedControl,
  Stack,
  Table,
  Text,
  Textarea,
  Title,
  UnstyledButton,
} from "@mantine/core";
import { IconAlertTriangle, IconInfoCircle } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import {
  canWrite,
  type Grundwert,
  type SbMethode,
  type SchutzbedarfObjekt,
  type Zielobjekt,
} from "../../api";
import { useApi, useMe } from "../../lib/context";
import { TypIcon, useRegistry } from "../../lib/registry";
import {
  DEFINITIONEN,
  GRUNDWERTE,
  HINWEISE,
  METHODEN,
  STUFEN,
  SbCell,
  stufe,
} from "../../lib/schutzbedarf";
import { useVerbundId } from "./VerbundLayout";
import { Blaettern, useSeiten } from "../../components/Blaettern";
import { Fehler } from "../../components/Fehler";

interface Editing {
  objekt: Zielobjekt;
  grundwert: Grundwert;
}

export function SchutzbedarfPage() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const { data: me } = useMe();
  const [nurHinweise, setNurHinweise] = useState(false);
  const [editing, setEditing] = useState<Editing | null>(null);

  const objekte = useQuery({
    queryKey: ["verbuende", id, "zielobjekte"],
    queryFn: () => api.listZielobjekte(id),
  });
  const sb = useQuery({
    queryKey: ["verbuende", id, "schutzbedarf"],
    queryFn: () => api.schutzbedarf(id),
  });

  const byId = useMemo(
    () => new Map((objekte.data ?? []).map((z) => [z.id, z])),
    [objekte.data],
  );
  const typOrder = (typ: string) =>
    reg.objekttypen.findIndex((t) => t.key === typ);
  const rows = useMemo(() => {
    const list = (sb.data ?? [])
      .map((s) => ({ s, z: byId.get(s.zielobjektId) }))
      .filter((r): r is { s: SchutzbedarfObjekt; z: Zielobjekt } => !!r.z)
      .sort(
        (a, b) =>
          typOrder(a.z.typ) - typOrder(b.z.typ) ||
          a.z.kuerzel.localeCompare(b.z.kuerzel, "de", { numeric: true }),
      );
    return nurHinweise
      ? list.filter((r) =>
          GRUNDWERTE.some((g) => r.s.werte[g.key].hinweise.length > 0),
        )
      : list;
  }, [sb.data, byId, nurHinweise]); // eslint-disable-line react-hooks/exhaustive-deps
  const seiten = useSeiten(rows, [nurHinweise]);

  const total = (sb.data?.length ?? 0) * 3;
  const bewertet = (sb.data ?? []).reduce(
    (n, s) =>
      n + GRUNDWERTE.filter((g) => s.werte[g.key].effektiv !== null).length,
    0,
  );
  const mitHinweis = (sb.data ?? []).filter((s) =>
    GRUNDWERTE.some((g) =>
      s.werte[g.key].hinweise.some((h) => h !== "nicht_bewertet"),
    ),
  ).length;

  if (sb.error) return <Fehler error={sb.error} />;
  if (sb.isLoading || objekte.isLoading) return <Loader />;

  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2} size="h3">
            {t("Schutzbedarfsfeststellung")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Lege den Schutzbedarf der Geschäftsprozesse und Informationen fest. Anwendungen, Systeme, Netze und Räume erben ihn über die Abhängigkeiten nach dem Maximumprinzip. Abweichungen (Kumulations- oder Verteilungseffekt) werden begründet.",
            )}
          </Text>
        </div>
        <Card p="sm" miw={260}>
          <Text size="xs" c="dimmed">
            {t("Fortschritt")}
          </Text>
          <Text fw={700}>
            {bewertet} / {total} {t("Werte bestimmt")}
          </Text>
          <Progress value={total ? (bewertet / total) * 100 : 0} mt={6} />
          {mitHinweis > 0 && (
            <Text size="xs" c="yellow.9" mt={6}>
              <IconAlertTriangle size={12} /> {mitHinweis}{" "}
              {t("Objekte mit Prüfhinweisen")}
            </Text>
          )}
        </Card>
      </Group>

      <Accordion variant="contained" radius="lg">
        <Accordion.Item value="def">
          <Accordion.Control icon={<IconInfoCircle size={18} />}>
            {t("Schutzbedarfskategorien")}
          </Accordion.Control>
          <Accordion.Panel>
            <Stack gap={6}>
              {DEFINITIONEN.map((d) => (
                <Group key={d.stufe} gap="sm" wrap="nowrap">
                  <Badge
                    color={STUFEN.find((s) => s.label === d.stufe)?.color}
                    w={90}
                  >
                    {d.stufe}
                  </Badge>
                  <Text size="sm">{t(d.text)}</Text>
                </Group>
              ))}
              <Text size="xs" c="dimmed">
                {t(
                  "Bewertet werden mögliche Schäden u. a. bei Verstößen gegen Gesetze und Verträge, Beeinträchtigung des informationellen Selbstbestimmungsrechts, der persönlichen Unversehrtheit oder der Aufgabenerfüllung sowie negativen Innen- und Außenwirkungen und finanziellen Auswirkungen.",
                )}
              </Text>
            </Stack>
          </Accordion.Panel>
        </Accordion.Item>
      </Accordion>

      <Group>
        <Checkbox
          label={t("Nur Objekte mit Hinweisen")}
          checked={nurHinweise}
          onChange={(e) => setNurHinweise(e.currentTarget.checked)}
        />
      </Group>

      <Card p={0}>
        <Table.ScrollContainer minWidth={820}>
          <Table>
            <Table.Thead>
              <Table.Tr>
                <Table.Th w={100}>{t("Kürzel")}</Table.Th>
                <Table.Th>{t("Zielobjekt")}</Table.Th>
                {GRUNDWERTE.map((g) => (
                  <Table.Th key={g.key} w={140}>
                    {t(g.label)}
                  </Table.Th>
                ))}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {seiten.eintraege.map(({ s, z }) => (
                <Table.Tr key={z.id}>
                  <Table.Td>
                    <Text ff="monospace" size="sm">
                      {z.kuerzel}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Group gap={6} wrap="nowrap">
                      <TypIcon typ={reg.typ(z.typ)} size={16} />
                      <Text size="sm" fw={500}>
                        {z.name}
                      </Text>
                    </Group>
                  </Table.Td>
                  {GRUNDWERTE.map((g) => (
                    <Table.Td key={g.key}>
                      <UnstyledButton
                        onClick={() =>
                          setEditing({ objekt: z, grundwert: g.key })
                        }
                        aria-label={t("{{grundwert}} von {{name}} bearbeiten", {
                          grundwert: t(g.label),
                          name: z.name,
                        })}
                      >
                        <SbCell w={s.werte[g.key]} />
                      </UnstyledButton>
                    </Table.Td>
                  ))}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        <Blaettern {...seiten.leiste} />
        {rows.length === 0 && (
          <Text c="dimmed" p="lg">
            {nurHinweise
              ? "Keine Hinweise – sehr gut."
              : "Noch keine Zielobjekte mit Schutzbedarf vorhanden."}
          </Text>
        )}
      </Card>

      <SchutzbedarfDialog
        verbundId={id}
        editing={editing}
        daten={sb.data ?? []}
        byId={byId}
        writable={canWrite(me)}
        onClose={() => setEditing(null)}
      />
    </Stack>
  );
}

function SchutzbedarfDialog({
  verbundId,
  editing,
  daten,
  byId,
  writable,
  onClose,
}: {
  verbundId: string;
  editing: Editing | null;
  daten: SchutzbedarfObjekt[];
  byId: Map<string, Zielobjekt>;
  writable: boolean;
  onClose: () => void;
}) {
  const w = editing
    ? daten.find((d) => d.zielobjektId === editing.objekt.id)?.werte[
        editing.grundwert
      ]
    : undefined;
  return (
    <Modal
      opened={!!editing && !!w}
      onClose={onClose}
      size="lg"
      title={
        editing && (
          <Text fw={700}>
            {GRUNDWERTE.find((g) => g.key === editing.grundwert)?.label} ·{" "}
            {editing.objekt.kuerzel} {editing.objekt.name}
          </Text>
        )
      }
    >
      {editing && w && (
        <DialogBody
          key={`${editing.objekt.id}-${editing.grundwert}-${w.version}`}
          verbundId={verbundId}
          editing={editing}
          w={w}
          byId={byId}
          writable={writable}
          onClose={onClose}
        />
      )}
    </Modal>
  );
}

function DialogBody({
  verbundId,
  editing,
  w,
  byId,
  writable,
  onClose,
}: {
  verbundId: string;
  editing: Editing;
  w: SchutzbedarfObjekt["werte"][Grundwert];
  byId: Map<string, Zielobjekt>;
  writable: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [methode, setMethode] = useState<SbMethode>(w.methode);
  const [wert, setWert] = useState<number | null>(w.wert);
  const [begruendung, setBegruendung] = useState(w.begruendung);

  const save = useMutation({
    mutationFn: () =>
      api.putSchutzbedarf(editing.objekt.id, {
        grundwert: editing.grundwert,
        methode,
        wert: methode === "maximum" ? null : wert,
        begruendung,
        version: w.version,
      }),
    onSuccess: () => {
      qc.invalidateQueries({
        queryKey: ["verbuende", verbundId, "schutzbedarf"],
      });
      qc.invalidateQueries({ queryKey: ["audit"] });
      notifications.show({
        color: "green",
        message: t("Schutzbedarf gespeichert"),
      });
      onClose();
    },
  });

  const needsReason = methode === "kumulation" || methode === "verteilung";
  const invalid =
    (methode !== "maximum" && methode !== "manuell" && wert === null) ||
    (needsReason && !begruendung.trim());
  const vererbt = stufe(w.vererbt);

  return (
    <Stack>
      <Card withBorder p="sm" radius="md">
        <Group justify="space-between">
          <Text size="sm">{t("Vererbter Wert (Maximumprinzip)")}</Text>
          <Badge
            color={vererbt?.color ?? "gray"}
            variant={vererbt ? "filled" : "outline"}
          >
            {vererbt?.label ?? "keiner"}
          </Badge>
        </Group>
        {w.quellen.length > 0 && (
          <Text size="xs" c="dimmed" mt={4}>
            {t("bestimmt durch:")}{" "}
            {w.quellen.map((q, i) => {
              const z = byId.get(q);
              return (
                <span key={q}>
                  {i > 0 && ", "}
                  <Text
                    span
                    size="xs"
                    c="brand"
                    style={{ cursor: "pointer" }}
                    onClick={() =>
                      navigate({
                        to: "/verbuende/$id/struktur",
                        params: { id: verbundId },
                        search: { objekt: q },
                      })
                    }
                  >
                    {z ? `${z.kuerzel} ${z.name}` : q}
                  </Text>
                </span>
              );
            })}
          </Text>
        )}
        <Text size="xs" c="dimmed">
          {w.abhaengige} {t("abhängige Objekte")}
        </Text>
      </Card>

      <div>
        <Text size="sm" fw={500} mb={4}>
          {t("Methode")}
        </Text>
        <SegmentedControl
          fullWidth
          value={methode}
          onChange={(m) => setMethode(m as SbMethode)}
          data={METHODEN.map((m) => ({ value: m.value, label: m.label }))}
          disabled={!writable}
        />
        <Text size="xs" c="dimmed" mt={4}>
          {METHODEN.find((m) => m.value === methode)?.hint}
        </Text>
      </div>

      {methode !== "maximum" && (
        <div>
          <Text size="sm" fw={500} mb={4}>
            {t("Schutzbedarf")}
          </Text>
          <SegmentedControl
            fullWidth
            value={wert ? String(wert) : ""}
            onChange={(v) => setWert(Number(v))}
            data={STUFEN.map((s) => ({
              value: String(s.value),
              label: s.label,
            }))}
            disabled={!writable}
          />
        </div>
      )}

      <Textarea
        label={t("Begründung")}
        description={
          needsReason
            ? "Pflicht bei Kumulations- und Verteilungseffekt"
            : "Warum ist dieser Schutzbedarf angemessen?"
        }
        required={needsReason}
        autosize
        minRows={3}
        maxLength={4000}
        value={begruendung}
        onChange={(e) => setBegruendung(e.currentTarget.value)}
        readOnly={!writable}
      />

      {w.hinweise
        .filter((h) => h !== "nicht_bewertet")
        .map((h) => (
          <Alert
            key={h}
            color="yellow"
            variant="light"
            icon={<IconAlertTriangle size={16} />}
            p="xs"
          >
            {HINWEISE[h] ?? h}
          </Alert>
        ))}
      {save.error && <Fehler kompakt error={save.error} />}

      {writable && (
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            onClick={() => save.mutate()}
            loading={save.isPending}
            disabled={invalid}
          >
            {t("Speichern")}
          </Button>
        </Group>
      )}
    </Stack>
  );
}
