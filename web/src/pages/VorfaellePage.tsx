import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams } from "@tanstack/react-router";
import {
  Alert,
  Anchor,
  Badge,
  Button,
  Checkbox,
  CopyButton,
  Divider,
  Group,
  Loader,
  Menu,
  Modal,
  MultiSelect,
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
import { IconArrowLeft, IconDownload, IconPlus } from "@tabler/icons-react";
import { notifications } from "@mantine/notifications";
import {
  canVorfallVerwalten,
  type MeldungArt,
  type Vorfall,
  type VorfallFrist,
  type VorfallInput,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { Fehler } from "../components/Fehler";
import { KATEGORIEN, MELDUNG_ARTEN, zeit } from "../lib/vorfall";

const STATUS: Record<string, string> = {
  offen: "offen",
  in_bearbeitung: "in Bearbeitung",
  abgeschlossen: "abgeschlossen",
};

const GRUNDWERTE = [
  { value: "vertraulichkeit", label: "Vertraulichkeit" },
  { value: "integritaet", label: "Integrität" },
  { value: "verfuegbarkeit", label: "Verfügbarkeit" },
];

/** ISO time → value of an <input type="datetime-local"> (local time). */
const alsLokal = (s: string | null) => {
  if (!s) return "";
  const d = new Date(s);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
};
const ausLokal = (s: string) => (s ? new Date(s).toISOString() : "");

/** "in 5 h" / "3 h overdue", for the reporting periods. */
function Restzeit({ f }: { f: VorfallFrist }) {
  const { t } = useTranslation();
  if (!f.faellig || f.status === "erledigt") return null;
  const ms = new Date(f.faellig).getTime() - Date.now();
  const h = Math.round(Math.abs(ms) / 3_600_000);
  const text =
    h >= 48
      ? t("{{n}} Tage", { n: Math.round(h / 24) })
      : t("{{n}} Std.", { n: h });
  return (
    <Text
      span
      size="xs"
      c={ms < 0 ? "red" : h < 12 ? "orange" : "dimmed"}
      fw={ms < 0 ? 600 : undefined}
    >
      {ms < 0
        ? t("seit {{text}} überfällig", { text })
        : t("noch {{text}}", { text })}
    </Text>
  );
}

function FristBadge({ f }: { f: VorfallFrist }) {
  const { t } = useTranslation();
  const farbe = {
    erledigt: "green",
    ueberfaellig: "red",
    offen: "orange",
    spaeter: "gray",
  }[f.status];
  const text = {
    erledigt: t("übermittelt"),
    ueberfaellig: t("überfällig"),
    offen: t("offen"),
    spaeter: t("später"),
  }[f.status];
  return (
    <Badge variant="light" color={farbe}>
      {text}
    </Badge>
  );
}

function ErheblichBadge({ v }: { v: Vorfall }) {
  const { t } = useTranslation();
  if (v.erheblich === null)
    return (
      <Badge variant="outline" color="gray">
        {t("Erheblichkeit offen")}
      </Badge>
    );
  return v.erheblich ? (
    <Badge color="red">{t("erheblich")}</Badge>
  ) : (
    <Badge variant="light" color="gray">
      {t("nicht erheblich")}
    </Badge>
  );
}

/** Security incidents of the organisation. */
export function VorfaellePage() {
  const { t } = useTranslation();
  const api = useApi();
  const q = useQuery({ queryKey: ["vorfaelle"], queryFn: api.vorfaelle });
  const [neu, setNeu] = useState(false);
  const liste = q.data ?? [];
  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <div style={{ flex: 1, minWidth: 260 }}>
          <Title order={1} size="h2">
            {t("Sicherheitsvorfälle")}
          </Title>
          <Text size="sm" c="dimmed" maw={760}>
            {t(
              "Vorfälle erfassen, bewerten und nachhalten. Ist die Organisation eine wichtige oder besonders wichtige Einrichtung nach NIS2, laufen für erhebliche Vorfälle Meldefristen: 24 Stunden, 72 Stunden und einen Monat (§ 32 BSIG).",
            )}
          </Text>
        </div>
        <Button
          leftSection={<IconPlus size={16} />}
          onClick={() => setNeu(true)}
        >
          {t("Vorfall erfassen")}
        </Button>
      </Group>
      {q.error && <Fehler error={q.error} />}
      {q.isLoading && <Loader size="sm" />}
      {q.data && liste.length === 0 && (
        <Text c="dimmed">{t("Keine Sicherheitsvorfälle erfasst.")}</Text>
      )}
      {liste.length > 0 && (
        <Table.ScrollContainer minWidth={720}>
          <Table verticalSpacing="sm" highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Vorfall")}</Table.Th>
                <Table.Th>{t("Entdeckt")}</Table.Th>
                <Table.Th>{t("Bewertung")}</Table.Th>
                <Table.Th>{t("Nächste Frist")}</Table.Th>
                <Table.Th>{t("Status")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {liste.map((v) => {
                const naechste = v.fristen
                  .filter((f) => f.faellig && f.status !== "erledigt")
                  .sort((a, b) => a.faellig!.localeCompare(b.faellig!))[0];
                return (
                  <Table.Tr key={v.id}>
                    <Table.Td>
                      <Anchor
                        component={Link}
                        to={`/vorfaelle/${v.id}` as never}
                        fw={600}
                      >
                        {v.titel}
                      </Anchor>
                      <Text size="xs" c="dimmed">
                        {t(KATEGORIEN[v.kategorie] ?? v.kategorie)}
                      </Text>
                    </Table.Td>
                    <Table.Td>{zeit(v.entdecktAm)}</Table.Td>
                    <Table.Td>
                      <ErheblichBadge v={v} />
                    </Table.Td>
                    <Table.Td>
                      {naechste ? (
                        <Stack gap={0}>
                          <Text size="sm">
                            {t(MELDUNG_ARTEN[naechste.art])}
                          </Text>
                          <Restzeit f={naechste} />
                        </Stack>
                      ) : (
                        "–"
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Badge
                        variant="light"
                        color={v.status === "abgeschlossen" ? "gray" : "blue"}
                      >
                        {t(STATUS[v.status])}
                      </Badge>
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
      <NeuerVorfall opened={neu} onClose={() => setNeu(false)} />
    </Stack>
  );
}

function NeuerVorfall({
  opened,
  onClose,
}: {
  opened: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [titel, setTitel] = useState("");
  const [beschreibung, setBeschreibung] = useState("");
  const [kategorie, setKategorie] = useState("sonstiges");
  const [entdeckt, setEntdeckt] = useState(alsLokal(new Date().toISOString()));
  const [personenbezogen, setPersonenbezogen] = useState(false);
  const anlegen = useMutation({
    mutationFn: () =>
      api.createVorfall({
        titel,
        beschreibung,
        kategorie,
        entdecktAm: ausLokal(entdeckt),
        personenbezogen,
      }),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: ["vorfaelle"] });
      qc.invalidateQueries({ queryKey: ["vorfall-fristen"] });
      onClose();
      void navigate({ to: `/vorfaelle/${v.id}` as never });
    },
  });
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={t("Vorfall erfassen")}
      size="lg"
    >
      <Stack>
        <Text size="sm" c="dimmed">
          {t(
            "Erfasse den Vorfall so früh wie möglich. ISB und Administration werden sofort benachrichtigt und bewerten, ob er erheblich ist.",
          )}
        </Text>
        <TextInput
          label={t("Titel")}
          required
          maxLength={200}
          value={titel}
          onChange={(e) => setTitel(e.currentTarget.value)}
          data-autofocus
        />
        <Textarea
          label={t("Was ist passiert?")}
          autosize
          minRows={3}
          maxLength={10000}
          value={beschreibung}
          onChange={(e) => setBeschreibung(e.currentTarget.value)}
        />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select
            label={t("Kategorie")}
            data={Object.entries(KATEGORIEN).map(([value, label]) => ({
              value,
              label: t(label),
            }))}
            value={kategorie}
            onChange={(v) => v && setKategorie(v)}
            allowDeselect={false}
          />
          <TextInput
            type="datetime-local"
            label={t("Entdeckt am")}
            value={entdeckt}
            onChange={(e) => setEntdeckt(e.currentTarget.value)}
          />
        </SimpleGrid>
        <Checkbox
          label={t("Personenbezogene Daten könnten betroffen sein")}
          description={t(
            "Dann prüft der Datenschutz eine Meldung nach Art. 33 DSGVO (72 Stunden).",
          )}
          checked={personenbezogen}
          onChange={(e) => setPersonenbezogen(e.currentTarget.checked)}
        />
        {anlegen.error && <Fehler kompakt error={anlegen.error} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            loading={anlegen.isPending}
            disabled={!titel.trim()}
            onClick={() => anlegen.mutate()}
          >
            {t("Erfassen")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

/** One incident: periods, significance, details, reports, affected areas. */
export function VorfallPage() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const { id } = useParams({ strict: false }) as { id: string };
  const q = useQuery({
    queryKey: ["vorfall", id],
    queryFn: () => api.vorfall(id),
  });
  const [meldung, setMeldung] = useState<MeldungArt | null>(null);
  if (q.error) return <Fehler error={q.error} />;
  const v = q.data;
  if (!v) return <Loader m="xl" />;
  const verwalten = canVorfallVerwalten(me);
  const bearbeiten =
    verwalten || (v.zustaendig !== "" && v.zustaendig === me?.username);
  const laden = (format: string) =>
    api
      .downloadVorfallBericht(v.id, format)
      .catch((e: Error) =>
        notifications.show({ color: "red", message: e.message }),
      );
  return (
    <Stack gap="lg">
      <Anchor component={Link} to="/vorfaelle" size="sm">
        <Group gap={4}>
          <IconArrowLeft size={14} />
          {t("Sicherheitsvorfälle")}
        </Group>
      </Anchor>
      <Group justify="space-between" align="flex-start">
        <div style={{ flex: 1, minWidth: 260 }}>
          <Title order={1} size="h2">
            {v.titel}
          </Title>
          <Group gap="xs" mt={4}>
            <ErheblichBadge v={v} />
            <Badge
              variant="light"
              color={v.status === "abgeschlossen" ? "gray" : "blue"}
            >
              {t(STATUS[v.status])}
            </Badge>
            <Text size="sm" c="dimmed">
              {t("entdeckt {{zeit}}, erfasst von {{wer}}", {
                zeit: zeit(v.entdecktAm),
                wer: v.createdBy,
              })}
            </Text>
          </Group>
        </div>
        <Menu position="bottom-end">
          <Menu.Target>
            <Button variant="default" leftSection={<IconDownload size={16} />}>
              {t("Vorfallbericht")}
            </Button>
          </Menu.Target>
          <Menu.Dropdown>
            {["pdf", "docx", "xlsx", "csv"].map((f) => (
              <Menu.Item key={f} onClick={() => void laden(f)}>
                {f.toUpperCase()}
              </Menu.Item>
            ))}
          </Menu.Dropdown>
        </Menu>
      </Group>

      <Fristen v={v} verwalten={verwalten} onMelden={setMeldung} />
      <Erheblichkeit v={v} verwalten={verwalten} />
      <Divider />
      <Angaben key={v.version} v={v} bearbeiten={bearbeiten} />
      <Divider />
      <Bezuege v={v} bearbeiten={bearbeiten} />
      {meldung && (
        <MeldungModal v={v} art={meldung} onClose={() => setMeldung(null)} />
      )}
    </Stack>
  );
}

function Fristen({
  v,
  verwalten,
  onMelden,
}: {
  v: Vorfall;
  verwalten: boolean;
  onMelden: (a: MeldungArt) => void;
}) {
  const { t } = useTranslation();
  const weitere: MeldungArt[] = ["zwischenmeldung", "fortschrittsmeldung"];
  return (
    <Stack gap="xs" component="section" aria-label={t("Meldefristen")}>
      <Title order={2} size="h4">
        {t("Meldefristen")}
      </Title>
      {!v.nis2 && (
        <Text size="sm" c="dimmed">
          {t(
            "Die Organisation ist nicht als wichtige oder besonders wichtige Einrichtung nach NIS2 erfasst (Seite NIS2-Betroffenheit): keine Meldefristen nach § 32 BSIG.",
          )}
        </Text>
      )}
      {v.nis2 && v.erheblich === null && (
        <Alert color="orange" variant="light">
          {t(
            "Bewerte die Erheblichkeit: Ist der Vorfall erheblich, laufen ab Kenntnisnahme 24 und 72 Stunden.",
          )}
        </Alert>
      )}
      {v.fristen.length > 0 && (
        <Table fz="sm" verticalSpacing={6}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Meldung")}</Table.Th>
              <Table.Th>{t("fällig")}</Table.Th>
              <Table.Th>{t("Status")}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {v.fristen.map((f) => (
              <Table.Tr key={f.art}>
                <Table.Td>
                  <Text size="sm" fw={600}>
                    {t(MELDUNG_ARTEN[f.art])}
                  </Text>
                  {f.hinweis && (
                    <Text size="xs" c="dimmed">
                      {t(f.hinweis)}
                    </Text>
                  )}
                </Table.Td>
                <Table.Td>
                  <Stack gap={0}>
                    <Text size="sm">{f.faellig ? zeit(f.faellig) : "–"}</Text>
                    <Restzeit f={f} />
                  </Stack>
                </Table.Td>
                <Table.Td>
                  <FristBadge f={f} />
                  {f.erfuellt && (
                    <Text size="xs" c="dimmed">
                      {zeit(f.erfuellt)}
                    </Text>
                  )}
                </Table.Td>
                <Table.Td ta="right">
                  {verwalten && f.status !== "erledigt" && (
                    <Button
                      size="compact-sm"
                      variant="light"
                      onClick={() => onMelden(f.art)}
                    >
                      {t("Melden")}
                    </Button>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      {verwalten && v.erheblich && v.nis2 && (
        <Group gap="xs">
          {weitere.map((a) => (
            <Button
              key={a}
              size="compact-sm"
              variant="subtle"
              onClick={() => onMelden(a)}
            >
              {t(MELDUNG_ARTEN[a])}
            </Button>
          ))}
        </Group>
      )}
      {(v.meldungen ?? []).length > 0 && (
        <Stack gap={4}>
          <Text size="sm" fw={600}>
            {t("Übermittelte Meldungen")}
          </Text>
          {(v.meldungen ?? []).map((m) => (
            <Text key={m.id} size="sm">
              {t(MELDUNG_ARTEN[m.art])}: {zeit(m.uebermitteltAm)},{" "}
              {m.uebermitteltVon}
              {m.empfaenger && ` → ${m.empfaenger}`}
              {m.aktenzeichen && ` (${m.aktenzeichen})`}
            </Text>
          ))}
        </Stack>
      )}
    </Stack>
  );
}

function Erheblichkeit({ v, verwalten }: { v: Vorfall; verwalten: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [wahl, setWahl] = useState(
    v.erheblich === null ? "offen" : v.erheblich ? "ja" : "nein",
  );
  const [begruendung, setBegruendung] = useState(v.erheblichBegruendung);
  const [kenntnis, setKenntnis] = useState(
    alsLokal(v.kenntnisAm ?? new Date().toISOString()),
  );
  useEffect(() => {
    setWahl(v.erheblich === null ? "offen" : v.erheblich ? "ja" : "nein");
    setBegruendung(v.erheblichBegruendung);
    if (v.kenntnisAm) setKenntnis(alsLokal(v.kenntnisAm));
  }, [v.version, v.erheblich, v.erheblichBegruendung, v.kenntnisAm]);
  const speichern = useMutation({
    mutationFn: () =>
      api.erheblichkeit(v.id, {
        erheblich: wahl === "offen" ? null : wahl === "ja",
        begruendung,
        kenntnisAm: wahl === "ja" && kenntnis ? ausLokal(kenntnis) : null,
        version: v.version,
      }),
    onSuccess: (x) => {
      qc.setQueryData(["vorfall", v.id], x);
      qc.invalidateQueries({ queryKey: ["vorfaelle"] });
      qc.invalidateQueries({ queryKey: ["vorfall-fristen"] });
      notifications.show({
        color: "green",
        message: t("Bewertung gespeichert"),
      });
    },
  });
  return (
    <Stack gap="xs" component="section" aria-label={t("Erheblichkeit")}>
      <Title order={2} size="h4">
        {t("Erheblichkeit")}
      </Title>
      <Text size="sm" c="dimmed" maw={760}>
        {t(
          "Erheblich ist ein Vorfall, der schwerwiegende Betriebsstörungen oder finanzielle Verluste verursacht hat oder verursachen kann oder andere Personen durch erhebliche materielle oder immaterielle Schäden beeinträchtigt hat oder beeinträchtigen kann (§ 2 Nr. 11 BSIG). Die Entscheidung begründest du; sie steht im Änderungsprotokoll.",
        )}
      </Text>
      {verwalten ? (
        <>
          <SegmentedControl
            value={wahl}
            onChange={(w) => {
              // Undecided before: awareness defaults to now, not to when
              // the page was opened.
              if (w === "ja" && !v.kenntnisAm)
                setKenntnis(alsLokal(new Date().toISOString()));
              setWahl(w);
            }}
            data={[
              { value: "offen", label: t("noch offen") },
              { value: "ja", label: t("erheblich") },
              { value: "nein", label: t("nicht erheblich") },
            ]}
            style={{ alignSelf: "flex-start" }}
          />
          {wahl === "ja" && (
            <TextInput
              type="datetime-local"
              label={t("Kenntnis vom erheblichen Vorfall")}
              description={t("Ab diesem Zeitpunkt laufen 24 und 72 Stunden.")}
              value={kenntnis}
              onChange={(e) => setKenntnis(e.currentTarget.value)}
              maw={280}
            />
          )}
          {wahl !== "offen" && (
            <Textarea
              label={t("Begründung")}
              required
              autosize
              minRows={2}
              maxLength={4000}
              value={begruendung}
              onChange={(e) => setBegruendung(e.currentTarget.value)}
            />
          )}
          {speichern.error && <Fehler kompakt error={speichern.error} />}
          <Group>
            <Button
              size="sm"
              loading={speichern.isPending}
              disabled={wahl !== "offen" && !begruendung.trim()}
              onClick={() => speichern.mutate()}
            >
              {t("Bewertung speichern")}
            </Button>
          </Group>
        </>
      ) : (
        <Text size="sm">
          {v.erheblich === null
            ? t("Noch nicht bewertet; ISB oder Administration entscheiden.")
            : `${v.erheblich ? t("erheblich") : t("nicht erheblich")}: ${v.erheblichBegruendung} (${v.erheblichVon})`}
        </Text>
      )}
    </Stack>
  );
}

function Angaben({ v, bearbeiten }: { v: Vorfall; bearbeiten: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [f, setF] = useState<VorfallInput>({
    titel: v.titel,
    beschreibung: v.beschreibung,
    kategorie: v.kategorie,
    grundwerte: v.grundwerte,
    entdecktAm: v.entdecktAm,
    rechtswidrigVerdacht: v.rechtswidrigVerdacht,
    grenzueberschreitend: v.grenzueberschreitend,
    personenbezogen: v.personenbezogen,
    schweregrad: v.schweregrad,
    auswirkungen: v.auswirkungen,
    indikatoren: v.indikatoren,
    ursache: v.ursache,
    massnahmen: v.massnahmen,
    lessonsLearned: v.lessonsLearned,
    status: v.status,
    zustaendig: v.zustaendig,
    version: v.version,
  });
  const benutzer = useQuery({ queryKey: ["benutzer"], queryFn: api.benutzer });
  const speichern = useMutation({
    mutationFn: () => api.updateVorfall(v.id, f),
    onSuccess: (x) => {
      qc.setQueryData(["vorfall", v.id], x);
      qc.invalidateQueries({ queryKey: ["vorfaelle"] });
      qc.invalidateQueries({ queryKey: ["vorfall-fristen"] });
      notifications.show({ color: "green", message: t("Vorfall gespeichert") });
    },
  });
  const text = (
    key: keyof VorfallInput,
    label: string,
    beschreibung?: string,
  ) => (
    <Textarea
      label={t(label)}
      description={beschreibung ? t(beschreibung) : undefined}
      autosize
      minRows={2}
      maxLength={key === "beschreibung" ? 10000 : 4000}
      value={f[key] as string}
      onChange={(e) => setF({ ...f, [key]: e.currentTarget.value })}
      readOnly={!bearbeiten}
    />
  );
  return (
    <Stack gap="sm" component="section" aria-label={t("Angaben")}>
      <Title order={2} size="h4">
        {t("Angaben")}
      </Title>
      <TextInput
        label={t("Titel")}
        maxLength={200}
        value={f.titel}
        onChange={(e) => setF({ ...f, titel: e.currentTarget.value })}
        readOnly={!bearbeiten}
      />
      {text("beschreibung", "Beschreibung")}
      <SimpleGrid cols={{ base: 1, sm: 3 }}>
        <Select
          label={t("Kategorie")}
          data={Object.entries(KATEGORIEN).map(([value, label]) => ({
            value,
            label: t(label),
          }))}
          value={f.kategorie}
          onChange={(x) => x && setF({ ...f, kategorie: x })}
          allowDeselect={false}
          readOnly={!bearbeiten}
        />
        <Select
          label={t("Schweregrad")}
          data={["gering", "mittel", "hoch", "kritisch"].map((x) => ({
            value: x,
            label: t(x),
          }))}
          value={f.schweregrad || null}
          onChange={(x) =>
            setF({ ...f, schweregrad: (x ?? "") as Vorfall["schweregrad"] })
          }
          clearable
          readOnly={!bearbeiten}
        />
        <Select
          label={t("Status")}
          data={Object.entries(STATUS).map(([value, label]) => ({
            value,
            label: t(label),
          }))}
          value={f.status}
          onChange={(x) => x && setF({ ...f, status: x as Vorfall["status"] })}
          allowDeselect={false}
          readOnly={!bearbeiten}
        />
        <TextInput
          type="datetime-local"
          label={t("Entdeckt am")}
          value={alsLokal(f.entdecktAm)}
          onChange={(e) =>
            setF({ ...f, entdecktAm: ausLokal(e.currentTarget.value) })
          }
          readOnly={!bearbeiten}
        />
        <MultiSelect
          label={t("Betroffene Grundwerte")}
          data={GRUNDWERTE.map((g) => ({ ...g, label: t(g.label) }))}
          value={f.grundwerte}
          onChange={(x) => setF({ ...f, grundwerte: x })}
          readOnly={!bearbeiten}
        />
        <Select
          label={t("Zuständig")}
          data={(benutzer.data ?? []).map((b) => ({
            value: b.username,
            label: b.name || b.username,
          }))}
          value={f.zustaendig || null}
          onChange={(x) => setF({ ...f, zustaendig: x ?? "" })}
          clearable
          searchable
          readOnly={!bearbeiten}
        />
      </SimpleGrid>
      <Group gap="lg">
        <Checkbox
          label={t("Verdacht auf rechtswidrige oder böswillige Handlung")}
          checked={f.rechtswidrigVerdacht}
          onChange={(e) =>
            setF({ ...f, rechtswidrigVerdacht: e.currentTarget.checked })
          }
          disabled={!bearbeiten}
        />
        <Checkbox
          label={t("Mögliche grenzüberschreitende Auswirkungen")}
          checked={f.grenzueberschreitend}
          onChange={(e) =>
            setF({ ...f, grenzueberschreitend: e.currentTarget.checked })
          }
          disabled={!bearbeiten}
        />
        <Checkbox
          label={t("Personenbezogene Daten betroffen")}
          checked={f.personenbezogen}
          onChange={(e) =>
            setF({ ...f, personenbezogen: e.currentTarget.checked })
          }
          disabled={!bearbeiten}
        />
      </Group>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        {text("auswirkungen", "Auswirkungen")}
        {text(
          "indikatoren",
          "Kompromittierungsindikatoren",
          "z. B. IP-Adressen, Hashwerte, Domains",
        )}
        {text(
          "ursache",
          "Ursache",
          "Art der Bedrohung bzw. zugrunde liegende Ursache",
        )}
        {text(
          "massnahmen",
          "Maßnahmen",
          "getroffene und laufende Abhilfemaßnahmen",
        )}
      </SimpleGrid>
      {text(
        "lessonsLearned",
        "Lessons Learned",
        "Was ändert sich dauerhaft? Ggf. als Risiko oder Anforderung im betroffenen Informationsverbund übernehmen.",
      )}
      {speichern.error && <Fehler kompakt error={speichern.error} />}
      {bearbeiten && (
        <Group>
          <Button
            loading={speichern.isPending}
            disabled={!f.titel.trim()}
            onClick={() => speichern.mutate()}
          >
            {t("Speichern")}
          </Button>
        </Group>
      )}
    </Stack>
  );
}

function Bezuege({ v, bearbeiten }: { v: Vorfall; bearbeiten: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [verbund, setVerbund] = useState<string | null>(null);
  const [objekt, setObjekt] = useState<string | null>(null);
  const verbuende = useQuery({
    queryKey: ["verbuende"],
    queryFn: api.listVerbuende,
    enabled: bearbeiten,
  });
  const objekte = useQuery({
    queryKey: ["verbuende", verbund, "zielobjekte"],
    queryFn: () => api.listZielobjekte(verbund!),
    enabled: !!verbund,
  });
  const fertig = (x: Vorfall) => {
    qc.setQueryData(["vorfall", v.id], x);
    setVerbund(null);
    setObjekt(null);
  };
  const hinzu = useMutation({
    mutationFn: () => api.vorfallBezug(v.id, verbund!, objekt),
    onSuccess: fertig,
  });
  const weg = useMutation({
    mutationFn: (bid: string) => api.vorfallBezugEntfernen(v.id, bid),
    onSuccess: fertig,
  });
  const liste = v.bezuege ?? [];
  return (
    <Stack gap="xs" component="section" aria-label={t("Betroffene Bereiche")}>
      <Title order={2} size="h4">
        {t("Betroffene Bereiche")}
      </Title>
      {liste.length === 0 && (
        <Text size="sm" c="dimmed">
          {t("Noch kein Informationsverbund oder Zielobjekt zugeordnet.")}
        </Text>
      )}
      {liste.map((b) => (
        <Group key={b.id} gap="xs">
          <Anchor
            component={Link}
            to={`/verbuende/${b.verbundId}` as never}
            size="sm"
          >
            {b.verbund}
          </Anchor>
          {b.zielobjekt && <Text size="sm">· {b.zielobjekt}</Text>}
          {bearbeiten && (
            <Anchor
              component="button"
              size="xs"
              c="dimmed"
              onClick={() => weg.mutate(b.id)}
            >
              {t("entfernen")}
            </Anchor>
          )}
        </Group>
      ))}
      {bearbeiten && (
        <Group align="flex-end">
          <Select
            label={t("Informationsverbund")}
            data={(verbuende.data ?? []).map((x) => ({
              value: x.id,
              label: x.name,
            }))}
            value={verbund}
            onChange={(x) => {
              setVerbund(x);
              setObjekt(null);
            }}
            searchable
            w={260}
          />
          <Select
            label={t("Zielobjekt (optional)")}
            data={(objekte.data ?? []).map((o) => ({
              value: o.id,
              label: `${o.kuerzel} ${o.name}`.trim(),
            }))}
            value={objekt}
            onChange={setObjekt}
            disabled={!verbund}
            clearable
            searchable
            w={260}
          />
          <Button
            variant="light"
            disabled={!verbund}
            loading={hinzu.isPending}
            onClick={() => hinzu.mutate()}
          >
            {t("Zuordnen")}
          </Button>
        </Group>
      )}
      {(hinzu.error || weg.error) && (
        <Fehler kompakt error={hinzu.error ?? weg.error} />
      )}
    </Stack>
  );
}

function MeldungModal({
  v,
  art,
  onClose,
}: {
  v: Vorfall;
  art: MeldungArt;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const entwurf = useQuery({
    queryKey: ["meldetext", v.id, art, v.version],
    queryFn: () => api.meldetext(v.id, art),
  });
  const [inhalt, setInhalt] = useState("");
  const [am, setAm] = useState(alsLokal(new Date().toISOString()));
  const [empfaenger, setEmpfaenger] = useState(
    art === "dsgvo" ? t("Datenschutz-Aufsichtsbehörde") : t("BSI-Meldeportal"),
  );
  const [aktenzeichen, setAktenzeichen] = useState("");
  useEffect(() => {
    if (entwurf.data) setInhalt(entwurf.data.text);
  }, [entwurf.data]);
  const speichern = useMutation({
    mutationFn: () =>
      api.vorfallMeldung(v.id, {
        art,
        uebermitteltAm: am ? ausLokal(am) : undefined,
        empfaenger,
        aktenzeichen,
        inhalt,
      }),
    onSuccess: (x) => {
      qc.setQueryData(["vorfall", v.id], x);
      qc.invalidateQueries({ queryKey: ["vorfaelle"] });
      qc.invalidateQueries({ queryKey: ["vorfall-fristen"] });
      notifications.show({
        color: "green",
        message: t("Meldung festgehalten"),
      });
      onClose();
    },
  });
  return (
    <Modal opened onClose={onClose} title={t(MELDUNG_ARTEN[art])} size="xl">
      <Stack>
        <Text size="sm" c="dimmed">
          {t(
            "Basalt übermittelt nichts. Prüfe den Entwurf, übertrage ihn in das Meldeportal und halte hier fest, wann und unter welchem Aktenzeichen gemeldet wurde.",
          )}
        </Text>
        {entwurf.error && <Fehler kompakt error={entwurf.error} />}
        <Textarea
          label={t("Inhalt der Meldung")}
          autosize
          minRows={10}
          maxRows={22}
          maxLength={20000}
          value={inhalt}
          onChange={(e) => setInhalt(e.currentTarget.value)}
          styles={{
            input: {
              fontFamily: "var(--basalt-mono, monospace)",
              fontSize: 13,
            },
          }}
        />
        <Group>
          <CopyButton value={inhalt}>
            {({ copied, copy }) => (
              <Button variant="default" size="xs" onClick={copy}>
                {copied ? t("Kopiert") : t("Text kopieren")}
              </Button>
            )}
          </CopyButton>
        </Group>
        <SimpleGrid cols={{ base: 1, sm: 3 }}>
          <TextInput
            type="datetime-local"
            label={t("Übermittelt am")}
            value={am}
            onChange={(e) => setAm(e.currentTarget.value)}
          />
          <TextInput
            label={t("An")}
            maxLength={200}
            value={empfaenger}
            onChange={(e) => setEmpfaenger(e.currentTarget.value)}
          />
          <TextInput
            label={t("Aktenzeichen")}
            maxLength={200}
            value={aktenzeichen}
            onChange={(e) => setAktenzeichen(e.currentTarget.value)}
          />
        </SimpleGrid>
        {speichern.error && <Fehler kompakt error={speichern.error} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            loading={speichern.isPending}
            onClick={() => speichern.mutate()}
          >
            {t("Als übermittelt festhalten")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
