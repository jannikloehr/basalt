import { Kommentare } from "../../components/Kommentare";
import { useTranslation } from "react-i18next";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  Anchor,
  Badge,
  Button,
  Card,
  Checkbox,
  Divider,
  Drawer,
  Group,
  Menu,
  Modal,
  NumberInput,
  Progress,
  SegmentedControl,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Textarea,
  Title,
} from "@mantine/core";
import {
  IconArrowLeft,
  IconDownload,
  IconPlus,
  IconTrash,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams, useSearch } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import {
  canDelete,
  canAuditErgebnis,
  canAuditPlanen,
  canWrite,
  type AuditAuswahl,
  type AuditDetail,
  type AuditErgebnis,
  type AuditVorhaben,
  type AuditVorhabenInput,
  type Pruefpunkt,
  istFeststellung,
} from "../../api";
import {
  FeststellungenListe,
  VerfolgungForm,
} from "../../components/Feststellungen";
import { NeuerStand } from "../../components/Staende";
import { useApi, useMe } from "../../lib/context";
import { StatusBadge } from "../../lib/check";
import { locale } from "../../i18n";
import { Fehler } from "../../components/Fehler";
import { useVerbundId } from "./VerbundLayout";

export const AUDIT_ARTEN: { value: AuditVorhaben["art"]; label: string }[] = [
  { value: "intern", label: "Internes Audit" },
  { value: "zertifizierung", label: "Zertifizierungsaudit" },
  { value: "ueberwachung", label: "Überwachungsaudit" },
  { value: "rezertifizierung", label: "Re-Zertifizierungsaudit" },
  { value: "extern", label: "Externes Audit" },
  { value: "lieferant", label: "Lieferantenaudit" },
  { value: "tisax", label: "TISAX-Assessment" },
];
const AUDIT_STATUS: { value: AuditVorhaben["status"]; label: string }[] = [
  { value: "planung", label: "Planung" },
  { value: "vorbereitung", label: "Vorbereitung" },
  { value: "durchfuehrung", label: "Durchführung" },
  { value: "abgeschlossen", label: "Abgeschlossen" },
];
const ERGEBNISSE: { value: AuditErgebnis; label: string; color: string }[] = [
  { value: "offen", label: "nicht geprüft", color: "gray" },
  { value: "konform", label: "konform", color: "green" },
  { value: "hinweis", label: "Hinweis/Empfehlung", color: "blue" },
  { value: "nebenabweichung", label: "Nebenabweichung", color: "orange" },
  { value: "hauptabweichung", label: "Hauptabweichung", color: "red" },
  { value: "nicht_anwendbar", label: "nicht anwendbar", color: "gray" },
];
const VORBEREITUNG: Record<
  Pruefpunkt["vorbereitung"],
  { label: string; color: string }
> = {
  bereit: { label: "bereit", color: "green" },
  nachweis_fehlt: { label: "Nachweis fehlt", color: "orange" },
  luecke: { label: "nicht umgesetzt", color: "red" },
};
const FORMATE = ["pdf", "docx", "xlsx", "csv"];

/** What the current user may do with a checkpoint (role concept). */
type Rechte = { ergebnis: boolean; massnahme: boolean; planen: boolean };

const datum = (d: string | null) =>
  d ? new Date(d).toLocaleDateString(locale()) : "";

function zeitraum(a: AuditVorhaben) {
  if (!a.beginn && !a.ende) return "";
  if (a.beginn && a.ende && a.beginn !== a.ende)
    return `${datum(a.beginn)} – ${datum(a.ende)}`;
  return datum(a.beginn ?? a.ende);
}

/** Audits of a Verbund: list and creation. */
export function AuditsPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const q = useQuery({
    queryKey: ["verbuende", vid, "audits"],
    queryFn: () => api.auditVorhaben(vid),
  });
  const [neu, setNeu] = useState(false);
  if (q.error) return <Fehler error={q.error} />;
  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div style={{ flex: 1, minWidth: 260 }}>
          <Title order={2} size="h3">
            {t("Audits")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Audits vorbereiten: Prüfpunkte aus der Modellierung übernehmen (alle oder als Zufallsstichprobe), offene Nachweise und Lücken vorher sehen, im Audit Ergebnis, Feststellung und Korrekturmaßnahme festhalten.",
            )}
          </Text>
        </div>
        {canAuditPlanen(me) && (
          <Button
            leftSection={<IconPlus size={16} />}
            onClick={() => setNeu(true)}
          >
            {t("Audit planen")}
          </Button>
        )}
      </Group>
      {q.data && q.data.length === 0 && (
        <Card>
          <Text>{t("Noch kein Audit geplant.")}</Text>
          <Text size="sm" c="dimmed">
            {t(
              "Lege ein Audit an, z. B. das nächste interne Audit oder das Zertifizierungsaudit. Die Prüfpunkte kommen aus dem IT-Grundschutz-Check.",
            )}
          </Text>
        </Card>
      )}
      {q.data && q.data.length > 0 && (
        <Card p={0}>
          <Table.ScrollContainer minWidth={720}>
            <Table verticalSpacing="sm" highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t("Audit")}</Table.Th>
                  <Table.Th>{t("Art")}</Table.Th>
                  <Table.Th>{t("Zeitraum")}</Table.Th>
                  <Table.Th>{t("Status")}</Table.Th>
                  <Table.Th ta="right">{t("Prüfpunkte")}</Table.Th>
                  <Table.Th ta="right">{t("Abweichungen")}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {q.data.map((a) => (
                  <Table.Tr key={a.id}>
                    <Table.Td>
                      <Anchor
                        component={Link}
                        to="/verbuende/$id/audits/$auditId"
                        params={{ id: vid, auditId: a.id } as never}
                        fw={600}
                      >
                        {a.titel}
                      </Anchor>
                      {a.auditor && (
                        <Text size="xs" c="dimmed">
                          {a.auditor}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>
                      {t(
                        AUDIT_ARTEN.find((x) => x.value === a.art)?.label ??
                          a.art,
                      )}
                    </Table.Td>
                    <Table.Td>{zeitraum(a) || "–"}</Table.Td>
                    <Table.Td>
                      <Badge
                        variant="light"
                        color={a.status === "abgeschlossen" ? "gray" : "blue"}
                      >
                        {t(
                          AUDIT_STATUS.find((x) => x.value === a.status)
                            ?.label ?? a.status,
                        )}
                      </Badge>
                    </Table.Td>
                    <Table.Td ta="right">{a.pruefpunkte}</Table.Td>
                    <Table.Td ta="right">
                      {a.abweichungen > 0 ? (
                        <Badge color="red" variant="light">
                          {a.abweichungen}
                        </Badge>
                      ) : (
                        a.abweichungen
                      )}
                      {a.offeneFeststellungen > 0 && (
                        <Text size="xs" c="dimmed">
                          {t("{{n}} offen", { n: a.offeneFeststellungen })}
                        </Text>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      <FeststellungenListe vid={vid} />
      <AuditForm vid={vid} opened={neu} onClose={() => setNeu(false)} />
    </Stack>
  );
}

const leer: AuditVorhabenInput = {
  titel: "",
  art: "intern",
  katalogId: null,
  beginn: null,
  ende: null,
  auditor: "",
  umfang: "",
  status: "planung",
  version: 0,
};

/** Creates (audit undefined) or edits an audit. */
function AuditForm({
  vid,
  audit,
  opened,
  onClose,
}: {
  vid: string;
  audit?: AuditVorhaben;
  opened: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const m = useQuery({
    queryKey: ["verbuende", vid, "modellierung", "keins"],
    queryFn: () => api.modellierung(vid, "keins"),
    enabled: opened,
  });
  // Only the editable fields: the server rejects unknown fields.
  const [f, setF] = useState<AuditVorhabenInput>(
    audit
      ? {
          titel: audit.titel,
          art: audit.art,
          katalogId: audit.katalogId,
          beginn: audit.beginn,
          ende: audit.ende,
          auditor: audit.auditor,
          umfang: audit.umfang,
          status: audit.status,
          version: audit.version,
        }
      : leer,
  );
  const [auswahl, setAuswahl] = useState<AuditAuswahl>({
    modus: "stichprobe",
    anzahl: 20,
    nurUmgesetzt: true,
  });
  const speichern = useMutation({
    mutationFn: () =>
      audit
        ? api.updateAuditVorhaben(audit.id, f)
        : api.createAuditVorhaben(vid, { ...f, auswahl }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "audits"] });
      if (audit) qc.invalidateQueries({ queryKey: ["audit", audit.id] });
      notifications.show({ color: "green", message: t("Audit gespeichert") });
      if (!audit) setF(leer);
      onClose();
    },
  });
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={audit ? t("Audit bearbeiten") : t("Audit planen")}
      size="lg"
    >
      <Stack>
        <TextInput
          label={t("Titel")}
          required
          maxLength={200}
          placeholder={t("z. B. Internes Audit 2027")}
          value={f.titel}
          onChange={(e) => setF({ ...f, titel: e.currentTarget.value })}
          data-autofocus
        />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select
            label={t("Art")}
            data={AUDIT_ARTEN.map((a) => ({
              value: a.value,
              label: t(a.label),
            }))}
            value={f.art}
            onChange={(v) =>
              v && setF({ ...f, art: v as AuditVorhaben["art"] })
            }
            allowDeselect={false}
          />
          <Select
            label={t("Status")}
            data={AUDIT_STATUS.map((a) => ({
              value: a.value,
              label: t(a.label),
            }))}
            value={f.status}
            onChange={(v) =>
              v && setF({ ...f, status: v as AuditVorhaben["status"] })
            }
            allowDeselect={false}
          />
          <TextInput
            type="date"
            label={t("Beginn")}
            value={f.beginn ?? ""}
            onChange={(e) =>
              setF({ ...f, beginn: e.currentTarget.value || null })
            }
          />
          <TextInput
            type="date"
            label={t("Ende")}
            value={f.ende ?? ""}
            onChange={(e) =>
              setF({ ...f, ende: e.currentTarget.value || null })
            }
          />
        </SimpleGrid>
        <TextInput
          label={t("Auditierende Stelle")}
          description={t(
            "z. B. interne Revision oder Zertifizierungsstelle mit Auditteam",
          )}
          maxLength={200}
          value={f.auditor}
          onChange={(e) => setF({ ...f, auditor: e.currentTarget.value })}
        />
        <Select
          label={t("Katalog")}
          description={t(
            "Prüfpunkte nur aus diesem Katalog; leer = alle Kataloge des Verbunds",
          )}
          data={(m.data?.kataloge ?? []).map((k) => ({
            value: k.id,
            label: k.titel,
          }))}
          value={f.katalogId}
          onChange={(v) => setF({ ...f, katalogId: v })}
          clearable
          placeholder={t("alle Kataloge")}
        />
        <Textarea
          label={t("Umfang und Ziele")}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.umfang}
          onChange={(e) => setF({ ...f, umfang: e.currentTarget.value })}
        />
        {!audit && <AuswahlFelder auswahl={auswahl} setAuswahl={setAuswahl} />}
        {speichern.error && <Fehler kompakt error={speichern.error} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            loading={speichern.isPending}
            disabled={!f.titel.trim()}
            onClick={() => speichern.mutate()}
          >
            {audit ? t("Speichern") : t("Audit anlegen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function AuswahlFelder({
  auswahl,
  setAuswahl,
}: {
  auswahl: AuditAuswahl;
  setAuswahl: (a: AuditAuswahl) => void;
}) {
  const { t } = useTranslation();
  return (
    <Stack gap="xs">
      <Text size="sm" fw={500}>
        {t("Prüfpunkte aus dem IT-Grundschutz-Check")}
      </Text>
      <SegmentedControl
        data={[
          { value: "stichprobe", label: t("Stichprobe") },
          { value: "alle", label: t("Alle") },
          { value: "keine", label: t("Keine") },
        ]}
        value={auswahl.modus}
        onChange={(v) =>
          setAuswahl({ ...auswahl, modus: v as AuditAuswahl["modus"] })
        }
      />
      {auswahl.modus === "stichprobe" && (
        <NumberInput
          label={t("Umfang der Stichprobe")}
          description={t(
            "Zufällig gezogen; die auditierte Stelle kann sie nicht vorhersehen.",
          )}
          min={1}
          max={500}
          value={auswahl.anzahl}
          onChange={(v) => setAuswahl({ ...auswahl, anzahl: Number(v) || 1 })}
        />
      )}
      {auswahl.modus !== "keine" && (
        <Checkbox
          label={t("Nur umgesetzte und teilweise umgesetzte Anforderungen")}
          checked={!!auswahl.nurUmgesetzt}
          onChange={(e) =>
            setAuswahl({ ...auswahl, nurUmgesetzt: e.currentTarget.checked })
          }
        />
      )}
    </Stack>
  );
}

/** One audit: readiness, checklist, results. */
export function AuditDetailPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const { auditId } = useParams({ strict: false }) as { auditId: string };
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const q = useQuery({
    queryKey: ["audit", auditId],
    queryFn: () => api.auditVorhabenDetail(auditId),
  });
  const [bearbeiten, setBearbeiten] = useState(false);
  const [mehr, setMehr] = useState(false);
  const [stand, setStand] = useState(false);
  const [loeschen, setLoeschen] = useState(false);
  const [offenId, setOffenId] = useState<string | null>(null);
  const { punkt: punktAusLink } = useSearch({ strict: false }) as {
    punkt?: string;
  };
  const linkGeoeffnet = useRef(false);
  useEffect(() => {
    if (punktAusLink && !linkGeoeffnet.current && q.data) {
      linkGeoeffnet.current = true;
      setOffenId(punktAusLink);
    }
  }, [punktAusLink, q.data]);
  // Always the current state of the checkpoint (after a save in the drawer).
  const offen = q.data?.pruefpunkte.find((p) => p.id === offenId) ?? null;
  const setOffen = (p: Pruefpunkt | null) => setOffenId(p?.id ?? null);
  const [vbFilter, setVbFilter] = useState<string | null>(null);
  const [ebFilter, setEbFilter] = useState<string | null>(null);
  const [suche, setSuche] = useState("");

  const d = q.data;
  const zeilen = useMemo(() => {
    if (!d) return [];
    const s = suche.trim().toLowerCase();
    return d.pruefpunkte.filter((p) => {
      if (vbFilter && p.vorbereitung !== vbFilter) return false;
      if (ebFilter && p.ergebnis !== ebFilter) return false;
      if (!s) return true;
      const a = d.anforderungen[p.anforderungId];
      const o = p.zielobjektId ? d.objekte[p.zielobjektId] : null;
      return `${a?.kennung} ${a?.titel} ${o?.kuerzel ?? ""} ${o?.name ?? ""} ${p.feststellung}`
        .toLowerCase()
        .includes(s);
    });
  }, [d, suche, vbFilter, ebFilter]);

  const export_ = useMutation({
    mutationFn: (format: string) => api.downloadCheckliste(auditId, format),
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const entfernen = useMutation({
    mutationFn: () => api.deleteAuditVorhaben(auditId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "audits"] });
      history.back();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });

  if (q.error) return <Fehler error={q.error} />;
  if (!d) return null;
  const a = d.audit;
  const b = d.bereitschaft;
  const abw =
    (b.ergebnisse.nebenabweichung ?? 0) + (b.ergebnisse.hauptabweichung ?? 0);
  const geprueft = b.gesamt - (b.ergebnisse.offen ?? 0);
  const pct = (n: number) => (b.gesamt ? (n / b.gesamt) * 100 : 0);
  const objektName = (id: string | null) => {
    if (!id) return t("Informationsverbund");
    const o = d.objekte[id];
    return o ? [o.kuerzel, o.name].filter(Boolean).join(" ") : "–";
  };

  return (
    <Stack>
      <Anchor
        component={Link}
        to="/verbuende/$id/audits"
        params={{ id: vid } as never}
        size="sm"
      >
        <Group gap={4}>
          <IconArrowLeft size={14} />
          {t("Alle Audits")}
        </Group>
      </Anchor>
      <Group justify="space-between" align="flex-start">
        <div style={{ flex: 1, minWidth: 260 }}>
          <Title order={2} size="h3">
            {a.titel}
          </Title>
          <Text size="sm" c="dimmed">
            {[
              t(AUDIT_ARTEN.find((x) => x.value === a.art)?.label ?? a.art),
              zeitraum(a),
              a.auditor,
              t(
                AUDIT_STATUS.find((x) => x.value === a.status)?.label ??
                  a.status,
              ),
            ]
              .filter(Boolean)
              .join(" · ")}
          </Text>
          {a.umfang && (
            <Text size="sm" mt={4} maw={760} style={{ whiteSpace: "pre-wrap" }}>
              {a.umfang}
            </Text>
          )}
        </div>
        <Group gap="xs">
          <Menu position="bottom-end">
            <Menu.Target>
              <Button
                variant="light"
                leftSection={<IconDownload size={16} />}
                loading={export_.isPending}
              >
                {t("Checkliste")}
              </Button>
            </Menu.Target>
            <Menu.Dropdown>
              {FORMATE.map((f) => (
                <Menu.Item key={f} onClick={() => export_.mutate(f)}>
                  {f.toUpperCase()}
                </Menu.Item>
              ))}
            </Menu.Dropdown>
          </Menu>
          {canAuditPlanen(me) && (
            <>
              <Button
                variant="default"
                onClick={() => setStand(true)}
                title={t(
                  "Den Verbund zum Audit festhalten, um ihn später vergleichen zu können",
                )}
              >
                {t("Stand festhalten")}
              </Button>
              <Button variant="default" onClick={() => setMehr(true)}>
                {t("Prüfpunkte hinzufügen")}
              </Button>
              <Button variant="default" onClick={() => setBearbeiten(true)}>
                {t("Bearbeiten")}
              </Button>
            </>
          )}
          {canDelete(me) && (
            <Button
              variant="subtle"
              color="red"
              aria-label={t("Audit löschen")}
              onClick={() => setLoeschen(true)}
            >
              <IconTrash size={16} />
            </Button>
          )}
        </Group>
      </Group>

      <SimpleGrid cols={{ base: 2, sm: 3, lg: 5 }}>
        <Kennzahl titel={t("Prüfpunkte")} wert={b.gesamt} />
        <Kennzahl
          titel={t("bereit")}
          wert={b.bereit}
          farbe="green"
          onClick={() => setVbFilter("bereit")}
        />
        <Kennzahl
          titel={t("Nachweis fehlt")}
          wert={b.nachweisFehlt}
          farbe="orange"
          onClick={() => setVbFilter("nachweis_fehlt")}
        />
        <Kennzahl
          titel={t("nicht umgesetzt")}
          wert={b.luecke}
          farbe="red"
          onClick={() => setVbFilter("luecke")}
        />
        <Kennzahl
          titel={t("Abweichungen")}
          wert={abw}
          farbe={abw ? "red" : undefined}
          hinweis={t("{{n}} von {{g}} geprüft", { n: geprueft, g: b.gesamt })}
        />
      </SimpleGrid>
      {b.gesamt > 0 && (
        <div>
          <Text size="sm" fw={500} mb={4}>
            {t("Vorbereitungsstand")}
          </Text>
          <Progress.Root size="lg" aria-label={t("Vorbereitungsstand")}>
            <Progress.Section value={pct(b.bereit)} color="green" />
            <Progress.Section value={pct(b.nachweisFehlt)} color="orange" />
            <Progress.Section value={pct(b.luecke)} color="red" />
          </Progress.Root>
          <Text size="xs" c="dimmed" mt={4}>
            {t(
              "„bereit“: umgesetzt mit mindestens einem Nachweis oder begründet entbehrlich. Nachweise und Umsetzung pflegst du im Check; ein Klick auf eine Anforderung führt dorthin.",
            )}
          </Text>
        </div>
      )}

      <Group gap="sm" align="flex-end">
        <TextInput
          label={t("Suche")}
          placeholder={t("Kennung, Titel, Zielobjekt, Feststellung")}
          value={suche}
          onChange={(e) => setSuche(e.currentTarget.value)}
          w={300}
        />
        <Select
          label={t("Vorbereitung")}
          data={Object.entries(VORBEREITUNG).map(([value, v]) => ({
            value,
            label: t(v.label),
          }))}
          value={vbFilter}
          onChange={setVbFilter}
          clearable
          placeholder={t("alle")}
          w={200}
        />
        <Select
          label={t("Ergebnis")}
          data={ERGEBNISSE.map((e) => ({ value: e.value, label: t(e.label) }))}
          value={ebFilter}
          onChange={setEbFilter}
          clearable
          placeholder={t("alle")}
          w={220}
        />
        <Text size="sm" c="dimmed" pb={8}>
          {t("{{n}} Prüfpunkte", { n: zeilen.length })}
        </Text>
      </Group>

      <Card p={0}>
        <Table.ScrollContainer minWidth={900}>
          <Table verticalSpacing="xs" highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Anforderung")}</Table.Th>
                <Table.Th>{t("Zielobjekt")}</Table.Th>
                <Table.Th>{t("Umsetzung")}</Table.Th>
                <Table.Th ta="right">{t("Nachweise")}</Table.Th>
                <Table.Th>{t("Vorbereitung")}</Table.Th>
                <Table.Th>{t("Ergebnis")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {zeilen.map((p) => {
                const an = d.anforderungen[p.anforderungId];
                const vb = VORBEREITUNG[p.vorbereitung];
                const eb = ERGEBNISSE.find((x) => x.value === p.ergebnis)!;
                return (
                  <Table.Tr key={p.id}>
                    <Table.Td maw={420}>
                      <Anchor
                        component={Link}
                        to="/verbuende/$id/check"
                        params={{ id: vid } as never}
                        search={
                          {
                            ziel: p.zielobjektId ?? "verbund",
                            anforderung: p.anforderungId,
                          } as never
                        }
                        size="sm"
                        fw={600}
                      >
                        {an?.kennung}
                      </Anchor>{" "}
                      {p.stichprobe && (
                        <Badge
                          size="xs"
                          variant="outline"
                          title={t("Teil der Stichprobe")}
                        >
                          {t("Stichprobe")}
                        </Badge>
                      )}
                      <Text size="sm" lineClamp={2}>
                        {an?.titel}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{objektName(p.zielobjektId)}</Text>
                    </Table.Td>
                    <Table.Td>
                      <StatusBadge status={p.umsetzung} />
                    </Table.Td>
                    <Table.Td ta="right">{p.nachweise}</Table.Td>
                    <Table.Td>
                      <Badge color={vb.color} variant="light">
                        {t(vb.label)}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Button
                        size="compact-sm"
                        variant={p.ergebnis === "offen" ? "default" : "light"}
                        color={eb.color}
                        onClick={() => setOffen(p)}
                        aria-label={t("Ergebnis für {{k}} erfassen", {
                          k: an?.kennung ?? "",
                        })}
                      >
                        {t(eb.label)}
                      </Button>
                      {p.feststellung && (
                        <Text size="xs" c="dimmed" lineClamp={1} maw={260}>
                          {p.feststellung}
                        </Text>
                      )}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
              {zeilen.length === 0 && (
                <Table.Tr>
                  <Table.Td colSpan={6}>
                    <Text size="sm" c="dimmed" py="md" ta="center">
                      {b.gesamt === 0
                        ? t(
                            "Noch keine Prüfpunkte. Füge sie aus dem Check hinzu.",
                          )
                        : t("Kein Prüfpunkt passt zu den Filtern.")}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>

      <NeuerStand
        vid={vid}
        opened={stand}
        onClose={() => setStand(false)}
        vorschlag={t("Stand {{audit}}", { audit: a.titel })}
        auditId={a.id}
      />
      <ErgebnisDrawer
        punkt={offen}
        detail={d}
        objektName={objektName}
        rechte={{
          ergebnis: canAuditErgebnis(me),
          massnahme: canWrite(me) || canAuditErgebnis(me),
          planen: canAuditPlanen(me),
        }}
        onClose={() => setOffen(null)}
      />
      {bearbeiten && (
        <AuditForm
          vid={vid}
          audit={a}
          opened
          onClose={() => setBearbeiten(false)}
        />
      )}
      <MehrPruefpunkte
        auditId={auditId}
        opened={mehr}
        onClose={() => setMehr(false)}
      />
      <Modal
        opened={loeschen}
        onClose={() => setLoeschen(false)}
        title={t("Audit löschen?")}
      >
        <Stack>
          <Text size="sm">
            {t(
              "Das Audit mit allen Prüfpunkten, Ergebnissen und Feststellungen wird gelöscht. Umsetzung und Nachweise im Check bleiben erhalten. Die Löschung steht im Änderungsprotokoll.",
            )}
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setLoeschen(false)}>
              {t("Abbrechen")}
            </Button>
            <Button
              color="red"
              loading={entfernen.isPending}
              onClick={() => entfernen.mutate()}
            >
              {t("Löschen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  );
}

function Kennzahl({
  titel,
  wert,
  farbe,
  hinweis,
  onClick,
}: {
  titel: string;
  wert: number;
  farbe?: string;
  hinweis?: string;
  onClick?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Card
      component={onClick ? "button" : "div"}
      onClick={onClick}
      style={{ textAlign: "left", cursor: onClick ? "pointer" : undefined }}
      aria-label={onClick ? t("Nach „{{t}}“ filtern", { t: titel }) : undefined}
    >
      <Text size="sm" c="dimmed">
        {titel}
      </Text>
      <Text fz={28} fw={700} c={farbe ? `${farbe}.8` : undefined}>
        {wert.toLocaleString(locale())}
      </Text>
      {hinweis && (
        <Text size="xs" c="dimmed">
          {hinweis}
        </Text>
      )}
    </Card>
  );
}

function ErgebnisDrawer({
  punkt,
  detail,
  objektName,
  rechte,
  onClose,
}: {
  punkt: Pruefpunkt | null;
  detail: AuditDetail;
  objektName: (id: string | null) => string;
  rechte: Rechte;
  onClose: () => void;
}) {
  return (
    <Drawer
      opened={!!punkt}
      onClose={onClose}
      position="right"
      size="lg"
      title={
        punkt
          ? `${detail.anforderungen[punkt.anforderungId]?.kennung ?? ""} · ${objektName(punkt.zielobjektId)}`
          : ""
      }
    >
      {punkt && (
        <ErgebnisForm
          key={punkt.id}
          punkt={punkt}
          auditId={detail.audit.id}
          titel={detail.anforderungen[punkt.anforderungId]?.titel ?? ""}
          rechte={rechte}
          onDone={onClose}
        />
      )}
    </Drawer>
  );
}

function ErgebnisForm({
  punkt,
  auditId,
  titel,
  rechte,
  onDone,
}: {
  punkt: Pruefpunkt;
  auditId: string;
  titel: string;
  rechte: Rechte;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const qc = useQueryClient();
  const [f, setF] = useState(punkt);
  // A saved follow-up raises the version; keep the unsaved edits here.
  useEffect(() => {
    setF((alt) => ({
      ...alt,
      version: punkt.version,
      verfolgung: punkt.verfolgung,
    }));
  }, [punkt.version, punkt.verfolgung]);
  const abweichung =
    f.ergebnis === "nebenabweichung" || f.ergebnis === "hauptabweichung";
  const speichern = useMutation({
    mutationFn: () => api.updatePruefpunkt(f),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["audit", auditId] });
      onDone();
    },
  });
  const entfernen = useMutation({
    mutationFn: () => api.deletePruefpunkt(punkt.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["audit", auditId] });
      onDone();
    },
  });
  return (
    <Stack>
      <Text fw={600}>{titel}</Text>
      <Group gap="xs">
        <StatusBadge status={punkt.umsetzung} />
        <Badge variant="light" color={VORBEREITUNG[punkt.vorbereitung].color}>
          {t(VORBEREITUNG[punkt.vorbereitung].label)}
        </Badge>
        <Text size="sm" c="dimmed">
          {t("{{n}} Nachweise", { n: punkt.nachweise })}
        </Text>
      </Group>
      <Select
        label={t("Ergebnis")}
        data={ERGEBNISSE.map((e) => ({ value: e.value, label: t(e.label) }))}
        value={f.ergebnis}
        onChange={(v) => v && setF({ ...f, ergebnis: v as AuditErgebnis })}
        allowDeselect={false}
        disabled={!rechte.ergebnis}
      />
      <Textarea
        label={t("Feststellung")}
        description={abweichung ? t("Pflicht bei einer Abweichung") : undefined}
        required={abweichung}
        autosize
        minRows={3}
        maxLength={10000}
        value={f.feststellung}
        onChange={(e) => setF({ ...f, feststellung: e.currentTarget.value })}
        readOnly={!rechte.ergebnis}
      />
      <Textarea
        label={t("Korrekturmaßnahme")}
        autosize
        minRows={2}
        maxLength={4000}
        value={f.massnahme}
        onChange={(e) => setF({ ...f, massnahme: e.currentTarget.value })}
        readOnly={!rechte.massnahme}
      />
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput
          label={t("Verantwortlich")}
          maxLength={200}
          value={f.verantwortlich}
          onChange={(e) =>
            setF({ ...f, verantwortlich: e.currentTarget.value })
          }
          readOnly={!rechte.massnahme}
        />
        <TextInput
          type="date"
          label={t("Termin")}
          value={f.termin ?? ""}
          onChange={(e) =>
            setF({ ...f, termin: e.currentTarget.value || null })
          }
          readOnly={!rechte.massnahme}
        />
      </SimpleGrid>
      {(speichern.error || entfernen.error) && (
        <Fehler kompakt error={speichern.error ?? entfernen.error} />
      )}
      {!rechte.ergebnis && rechte.massnahme && (
        <Text size="xs" c="dimmed">
          {t(
            "Ergebnis und Feststellung erfassen Auditoren und der ISB. Du pflegst die Korrekturmaßnahme.",
          )}
        </Text>
      )}
      {rechte.massnahme && (
        <Group justify="space-between">
          {rechte.planen ? (
            <Button
              variant="subtle"
              color="red"
              loading={entfernen.isPending}
              onClick={() => entfernen.mutate()}
            >
              {t("Aus dem Audit entfernen")}
            </Button>
          ) : (
            <span />
          )}
          <Button
            loading={speichern.isPending}
            disabled={abweichung && !f.feststellung.trim()}
            onClick={() => speichern.mutate()}
          >
            {t("Speichern")}
          </Button>
        </Group>
      )}
      {istFeststellung(punkt) && (
        <>
          <Divider />
          <VerfolgungForm
            key={punkt.id + punkt.version}
            punkt={punkt}
            auditId={auditId}
          />
          <Divider />
        </>
      )}
      {punkt.ergebnis !== "offen" && (
        <Text size="xs" c="dimmed">
          {t("Zuletzt erfasst von {{wer}} am {{am}}", {
            wer: punkt.updatedBy,
            am: new Date(punkt.updatedAt).toLocaleString(locale()),
          })}
        </Text>
      )}
      <Kommentare
        vid={vid}
        ziel={{ objekt: "pruefpunkt", pruefpunktId: punkt.id }}
      />
    </Stack>
  );
}

function MehrPruefpunkte({
  auditId,
  opened,
  onClose,
}: {
  auditId: string;
  opened: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [auswahl, setAuswahl] = useState<AuditAuswahl>({
    modus: "stichprobe",
    anzahl: 10,
    nurUmgesetzt: true,
  });
  const add = useMutation({
    mutationFn: () => api.addPruefpunkte(auditId, auswahl),
    onSuccess: (d) => {
      qc.setQueryData(["audit", auditId], d);
      onClose();
    },
  });
  return (
    <Modal opened={opened} onClose={onClose} title={t("Prüfpunkte hinzufügen")}>
      <Stack>
        <AuswahlFelder auswahl={auswahl} setAuswahl={setAuswahl} />
        <Text size="xs" c="dimmed">
          {t("Bereits enthaltene Prüfpunkte werden nicht doppelt angelegt.")}
        </Text>
        {add.error && <Fehler kompakt error={add.error} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            loading={add.isPending}
            disabled={auswahl.modus === "keine"}
            onClick={() => add.mutate()}
          >
            {t("Hinzufügen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
