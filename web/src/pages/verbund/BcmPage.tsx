import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Drawer,
  Group,
  Loader,
  NumberInput,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Textarea,
  Title,
} from "@mantine/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canWrite, type Bcm, type Bia, type BcmRessource } from "../../api";
import { useApi, useMe } from "../../lib/context";
import { useVerbundId } from "./VerbundLayout";
import { zeileOeffnet } from "../../lib/a11y";
import { Fehler } from "../../components/Fehler";

const STUFE_FARBE = ["gray", "green", "yellow", "orange", "red"];

export const dauer = (h: number | null | undefined) => {
  if (h === null || h === undefined) return "–";
  if (h >= 720 && h % 720 === 0) return `${h / 720} Monat${h > 720 ? "e" : ""}`;
  if (h >= 168 && h % 168 === 0) return `${h / 168} Woche${h > 168 ? "n" : ""}`;
  if (h >= 24 && h % 24 === 0) return `${h / 24} Tag${h > 24 ? "e" : ""}`;
  return `${h} h`;
};

export function BcmPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const edit = canWrite(me);
  const [bia, setBia] = useState<Bia | null>(null);
  const [res, setRes] = useState<BcmRessource | null>(null);
  const q = useQuery({
    queryKey: ["verbuende", vid, "bcm"],
    queryFn: () => api.bcm(vid),
  });
  const objekte = useQuery({
    queryKey: ["verbuende", vid, "zielobjekte"],
    queryFn: () => api.listZielobjekte(vid),
  });
  const name = useMemo(() => {
    const m = new Map(
      (objekte.data ?? []).map((z) => [z.id, `${z.kuerzel} ${z.name}`]),
    );
    return (id: string) => m.get(id) ?? "?";
  }, [objekte.data]);
  if (q.isLoading || objekte.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const d = q.data!;
  const s = d.statistik;

  return (
    <Stack>
      <div>
        <Title order={2} size="h3">
          {t("Business Continuity Management (BSI-Standard 200-4)")}
        </Title>
        <Text size="sm" c="dimmed" maw={800}>
          {t(
            "Business-Impact-Analyse je Geschäftsprozess: Die Schadensentwicklung über die Zeit ergibt die maximal tolerierbare Ausfallzeit (MTA, erstes Zeitfenster mit „sehr hoch“). Die Wiederanlaufzeit (RTO) wird nach dem Minimumprinzip auf die unterstützenden Ressourcen übertragen und mit deren tatsächlicher Wiederanlaufzeit (WAZ) verglichen.",
          )}
        </Text>
      </div>
      <SimpleGrid cols={{ base: 2, md: 4 }}>
        {[
          ["Prozesse mit BIA", `${s.bia ?? 0} / ${d.prozesse.length}`, "blue"],
          ["zeitkritisch", s.zeitkritisch ?? 0, "orange"],
          ["Ressourcen ohne WAZ", s.ohne_waz ?? 0, "yellow"],
          ["Wiederanlauf-Lücken", s.luecken ?? 0, "red"],
        ].map(([l, n, c]) => (
          <Card key={l as string} p="sm">
            <Text size="sm" c="dimmed">
              {t(l as string)}
            </Text>
            <Text fz={26} fw={700} c={c as string}>
              {n}
            </Text>
          </Card>
        ))}
      </SimpleGrid>
      <Card p={0}>
        <Text fw={700} p="sm">
          {t("Geschäftsprozesse")}
        </Text>
        <Table highlightOnHover fz="sm">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Geschäftsprozess")}</Table.Th>
              <Table.Th>MTA</Table.Th>
              <Table.Th>RTO</Table.Th>
              <Table.Th>RPO</Table.Th>
              <Table.Th>{t("Einstufung")}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {d.prozesse.map((p) => (
              <Table.Tr key={p.zielobjektId} {...zeileOeffnet(() => setBia(p))}>
                <Table.Td fw={600}>{name(p.zielobjektId)}</Table.Td>
                <Table.Td>
                  {dauer(p.mta)}
                  {p.mtaManuell !== null && (
                    <Text span size="xs" c="dimmed">
                      {" "}
                      {t("(manuell)")}
                    </Text>
                  )}
                </Table.Td>
                <Table.Td>{dauer(p.rto)}</Table.Td>
                <Table.Td>{dauer(p.rpo)}</Table.Td>
                <Table.Td>
                  {p.version === 0 ? (
                    <Badge color="gray" variant="outline">
                      {t("keine BIA")}
                    </Badge>
                  ) : p.zeitkritisch ? (
                    <Badge color="orange">zeitkritisch</Badge>
                  ) : (
                    <Badge color="green" variant="light">
                      {t("nicht zeitkritisch")}
                    </Badge>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
        {d.prozesse.length === 0 && (
          <Text p="md" size="sm" c="dimmed">
            {t(
              "Lege in der Strukturanalyse Geschäftsprozesse an, um eine BIA durchzuführen.",
            )}
          </Text>
        )}
      </Card>
      <Card p={0}>
        <Text fw={700} p="sm">
          {t("Ressourcen und Wiederanlauf")}
        </Text>
        <Table highlightOnHover fz="sm">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Ressource")}</Table.Th>
              <Table.Th>{t("benötigte RTO")}</Table.Th>
              <Table.Th>{t("bestimmt durch")}</Table.Th>
              <Table.Th>WAZ</Table.Th>
              <Table.Th>{t("RPO benötigt / ist")}</Table.Th>
              <Table.Th>{t("Bewertung")}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {d.ressourcen.map((r) => (
              <Table.Tr key={r.zielobjektId} {...zeileOeffnet(() => setRes(r))}>
                <Table.Td fw={600}>{name(r.zielobjektId)}</Table.Td>
                <Table.Td>{dauer(r.rtoBenoetigt)}</Table.Td>
                <Table.Td>
                  <Text size="xs">{r.quellen.map(name).join(", ")}</Text>
                </Table.Td>
                <Table.Td>{dauer(r.waz)}</Table.Td>
                <Table.Td>
                  {dauer(r.rpoBenoetigt)} / {dauer(r.rpoIst)}
                </Table.Td>
                <Table.Td>
                  {r.luecke ? (
                    <Badge color="red">{t("Lücke")}</Badge>
                  ) : r.waz === null ? (
                    <Badge color="yellow" variant="light">
                      {t("WAZ fehlt")}
                    </Badge>
                  ) : (
                    <Badge color="green" variant="light">
                      ausreichend
                    </Badge>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
        {d.ressourcen.length === 0 && (
          <Text p="md" size="sm" c="dimmed">
            {t(
              "Sobald Prozesse eine RTO haben, erscheinen hier die Anwendungen, Systeme und Räume, von denen sie abhängen.",
            )}
          </Text>
        )}
      </Card>
      {bia && (
        <BiaDrawer
          b={bia}
          bcm={d}
          titel={name(bia.zielobjektId)}
          edit={edit}
          onClose={() => setBia(null)}
        />
      )}
      {res && (
        <RessourceDrawer
          r={res}
          titel={name(res.zielobjektId)}
          edit={edit}
          onClose={() => setRes(null)}
        />
      )}
    </Stack>
  );
}

function BiaDrawer({
  b,
  bcm,
  titel,
  edit,
  onClose,
}: {
  b: Bia;
  bcm: Bcm;
  titel: string;
  edit: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const qc = useQueryClient();
  const [f, setF] = useState({ ...b, schaden: structuredClone(b.schaden) });
  const mtaAbgeleitet = (() => {
    for (let i = 0; i < bcm.zeitfenster.length; i++)
      for (const k of bcm.kategorien)
        if ((f.schaden[k.key]?.[i] ?? 0) >= 4)
          return bcm.zeitfenster[i].stunden;
    return null;
  })();
  const mta = f.mtaManuell ?? mtaAbgeleitet;
  const setZelle = (k: string, i: number, v: number) => {
    const n = structuredClone(f.schaden);
    const row = [...(n[k] ?? [])];
    while (row.length < bcm.zeitfenster.length)
      row.push(row.length ? row[row.length - 1] : 0);
    row[i] = v;
    for (let j = i + 1; j < row.length; j++) row[j] = Math.max(row[j], v); // damage does not decrease over time
    for (let j = i - 1; j >= 0; j--) row[j] = Math.min(row[j], v);
    n[k] = row;
    setF({ ...f, schaden: n });
  };
  const save = useMutation({
    mutationFn: () =>
      api.putBia(vid, b.zielobjektId, {
        schaden: f.schaden,
        mtaManuell: f.mtaManuell,
        rto: f.rto,
        rpo: f.rpo,
        notbetrieb: f.notbetrieb,
        begruendung: f.begruendung,
        version: b.version,
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "bcm"] });
      onClose();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const rtoZuHoch = f.rto !== null && mta !== null && f.rto > mta;
  return (
    <Drawer
      opened
      onClose={onClose}
      position="right"
      size="xl"
      title={<Text fw={700}>BIA – {titel}</Text>}
    >
      <Stack>
        <Text size="sm" fw={500}>
          {t("Schadensentwicklung bei Ausfall")}
        </Text>
        <Table withColumnBorders fz="xs" verticalSpacing={2}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Schadenskategorie")}</Table.Th>
              {bcm.zeitfenster.map((z) => (
                <Table.Th key={z.stunden}>{t(z.label)}</Table.Th>
              ))}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {bcm.kategorien.map((k) => (
              <Table.Tr key={k.key}>
                <Table.Td>{t(k.label)}</Table.Td>
                {bcm.zeitfenster.map((z, i) => {
                  const v = f.schaden[k.key]?.[i] ?? 0;
                  return (
                    <Table.Td
                      key={z.stunden}
                      p={0}
                      style={{
                        background: v
                          ? `var(--mantine-color-${STUFE_FARBE[v]}-light)`
                          : undefined,
                      }}
                    >
                      <Select
                        size="xs"
                        variant="unstyled"
                        allowDeselect={false}
                        readOnly={!edit}
                        value={String(v)}
                        data={bcm.stufen.map((l, j) => ({
                          value: String(j),
                          label: l,
                        }))}
                        onChange={(x) => setZelle(k.key, i, Number(x))}
                        pl={6}
                      />
                    </Table.Td>
                  );
                })}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
        <Group grow align="flex-start">
          <NumberInput
            label={t("MTA abgeleitet")}
            value={mtaAbgeleitet ?? ""}
            readOnly
            description={dauer(mtaAbgeleitet)}
          />
          <NumberInput
            label={t("MTA manuell (h)")}
            min={1}
            max={100000}
            value={f.mtaManuell ?? ""}
            readOnly={!edit}
            onChange={(v) =>
              setF({ ...f, mtaManuell: typeof v === "number" ? v : null })
            }
            description={t("übersteuert, Begründung nötig")}
          />
          <NumberInput
            label="RTO (h)"
            min={0}
            max={100000}
            value={f.rto ?? ""}
            readOnly={!edit}
            error={rtoZuHoch ? "größer als MTA" : undefined}
            onChange={(v) =>
              setF({ ...f, rto: typeof v === "number" ? v : null })
            }
            description={t("Wiederanlaufzeit")}
          />
          <NumberInput
            label="RPO (h)"
            min={0}
            max={100000}
            value={f.rpo ?? ""}
            readOnly={!edit}
            onChange={(v) =>
              setF({ ...f, rpo: typeof v === "number" ? v : null })
            }
            description={t("max. Datenverlust")}
          />
        </Group>
        <Textarea
          label={t("Notbetrieb")}
          description={t("Mindestniveau und Vorgehen im Notbetrieb")}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.notbetrieb}
          readOnly={!edit}
          onChange={(e) => setF({ ...f, notbetrieb: e.currentTarget.value })}
        />
        <Textarea
          label={t("Begründung")}
          withAsterisk={f.mtaManuell !== null}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.begruendung}
          readOnly={!edit}
          onChange={(e) => setF({ ...f, begruendung: e.currentTarget.value })}
        />
        {edit && (
          <Group justify="flex-end">
            <Button
              loading={save.isPending}
              disabled={
                rtoZuHoch || (f.mtaManuell !== null && !f.begruendung.trim())
              }
              onClick={() => save.mutate()}
            >
              {t("Speichern")}
            </Button>
          </Group>
        )}
      </Stack>
    </Drawer>
  );
}

function RessourceDrawer({
  r,
  titel,
  edit,
  onClose,
}: {
  r: BcmRessource;
  titel: string;
  edit: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const qc = useQueryClient();
  const [f, setF] = useState({
    waz: r.waz,
    rpoIst: r.rpoIst,
    bemerkung: r.bemerkung,
  });
  const save = useMutation({
    mutationFn: () =>
      api.putBcmRessource(vid, r.zielobjektId, { ...f, version: r.version }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "bcm"] });
      onClose();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  return (
    <Drawer
      opened
      onClose={onClose}
      position="right"
      size="md"
      title={<Text fw={700}>{titel}</Text>}
    >
      <Stack>
        <Text size="sm">
          {t("Benötigte Wiederanlaufzeit:")} <b>{dauer(r.rtoBenoetigt)}</b>
          {t(", benötigter Datenstand:")} <b>{dauer(r.rpoBenoetigt)}</b>
        </Text>
        <NumberInput
          label={t("Tatsächliche Wiederanlaufzeit (WAZ, h)")}
          min={0}
          max={100000}
          value={f.waz ?? ""}
          readOnly={!edit}
          onChange={(v) =>
            setF({ ...f, waz: typeof v === "number" ? v : null })
          }
        />
        <NumberInput
          label={t("Tatsächlicher Datenverlust (RPO ist, h)")}
          description={t("z. B. Sicherungsintervall")}
          min={0}
          max={100000}
          value={f.rpoIst ?? ""}
          readOnly={!edit}
          onChange={(v) =>
            setF({ ...f, rpoIst: typeof v === "number" ? v : null })
          }
        />
        <Textarea
          label={t("Bemerkung")}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.bemerkung}
          readOnly={!edit}
          onChange={(e) => setF({ ...f, bemerkung: e.currentTarget.value })}
        />
        {edit && (
          <Group justify="flex-end">
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              {t("Speichern")}
            </Button>
          </Group>
        )}
      </Stack>
    </Drawer>
  );
}
