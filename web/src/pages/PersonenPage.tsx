import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Badge,
  Button,
  Card,
  Code,
  Group,
  Modal,
  NumberInput,
  Progress,
  SegmentedControl,
  Stack,
  Table,
  Tabs,
  Text,
  TextInput,
  Textarea,
  Title,
  Tooltip,
} from "@mantine/core";
import { IconDownload, IconSearch, IconShieldCheck } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  canDelete,
  type AccessReviewEintrag,
  type Person,
  type PersonRecht,
} from "../api";
import { locale } from "../i18n";
import { useApi, useMe } from "../lib/context";
import { Benutzerverwaltung } from "../components/Benutzerverwaltung";
import { Fehler } from "../components/Fehler";
import { Blaettern, useSeiten } from "../components/Blaettern";

const ART: Record<string, string> = {
  rolle: "Rolle",
  gruppe: "Gruppe",
  verbund: "Verbund",
};

function Verwaltung({ v }: { v: "keycloak" | "basalt" }) {
  const { t } = useTranslation();
  return (
    <Badge
      size="xs"
      variant="light"
      color={v === "keycloak" ? "grape" : "blue"}
    >
      {v === "keycloak" ? t("in Keycloak") : t("in Basalt")}
    </Badge>
  );
}

function RechtZeile({ r }: { r: PersonRecht }) {
  return (
    <Group gap={6} wrap="nowrap" align="baseline">
      <Text size="sm" fw={500}>
        {r.gegenstand}
      </Text>
      {r.detail && (
        <Text size="xs" c="dimmed">
          {r.detail}
        </Text>
      )}
      <Tooltip label={r.herkunft} multiline maw={360}>
        <span>
          <Verwaltung v={r.verwaltung} />
        </span>
      </Tooltip>
    </Group>
  );
}

function PersonenUebersicht() {
  const { t } = useTranslation();
  const api = useApi();
  const { data, error } = useQuery({
    queryKey: ["personen"],
    queryFn: api.personen,
  });
  const [suche, setSuche] = useState("");
  const liste = useMemo(() => {
    const s = suche.trim().toLowerCase();
    return (data?.personen ?? []).filter(
      (p) =>
        !s ||
        p.username.toLowerCase().includes(s) ||
        p.name.toLowerCase().includes(s) ||
        p.rechte.some((r) => r.gegenstand.toLowerCase().includes(s)),
    );
  }, [data, suche]);
  const seiten = useSeiten(liste, [suche]);
  if (error) return <Fehler error={error} />;
  if (!data) return null;
  const datum = (d?: string) =>
    d ? new Date(d).toLocaleDateString(locale()) : "–";
  return (
    <Stack>
      <Text size="sm" c="dimmed" maw={820}>
        {t(
          "Rollen vergibst du unter „Benutzer verwalten“ (oder direkt in Keycloak), Gruppen und den Zugriff auf Informationsverbünde in Basalt. Hier siehst du je Person alles zusammen und woher jedes Recht kommt – fahre mit der Maus über die Markierung.",
        )}
      </Text>
      <Group gap="xs">
        <Badge
          variant="light"
          color={data.quelle === "keycloak" ? "teal" : "orange"}
        >
          {data.quelle === "keycloak"
            ? t("live aus Keycloak")
            : t("Stand letzte Anmeldung")}
        </Badge>
        <Text size="xs" c="dimmed">
          {t("{{n}} Personen", { n: data.personen.length })}
        </Text>
      </Group>
      {data.hinweise.map((h) => (
        <Alert key={h} color="orange" variant="light">
          {t(h)}
        </Alert>
      ))}
      {data.offeneVerbuende.length > 0 && (
        <Text size="sm" c="dimmed">
          {t("Ohne Beschränkung (alle nach ihrer Rolle)")}:{" "}
          {data.offeneVerbuende.join(", ")}
        </Text>
      )}
      <TextInput
        leftSection={<IconSearch size={16} />}
        placeholder={t("Person oder Recht suchen")}
        aria-label={t("Person oder Recht suchen")}
        value={suche}
        onChange={(e) => setSuche(e.currentTarget.value)}
        maw={360}
      />
      <Table striped>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>{t("Person")}</Table.Th>
            <Table.Th>{t("Rechte")}</Table.Th>
            <Table.Th>{t("Zuletzt angemeldet")}</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {seiten.eintraege.map((p: Person) => (
            <Table.Tr key={p.username}>
              <Table.Td valign="top">
                <Text size="sm" fw={500}>
                  {p.name || p.username}
                </Text>
                <Text size="xs" c="dimmed">
                  {p.username}
                </Text>
                <Group gap={4} mt={4}>
                  {p.hinweise.map((h) => (
                    <Badge key={h} size="xs" color="orange" variant="light">
                      {t(h)}
                    </Badge>
                  ))}
                </Group>
              </Table.Td>
              <Table.Td>
                <Stack gap={4}>
                  {p.rechte.length === 0 && (
                    <Text size="sm" c="dimmed">
                      {t("keine Rechte in diesem Mandanten")}
                    </Text>
                  )}
                  {p.rechte.map((r) => (
                    <Group key={r.schluessel} gap={6} wrap="nowrap">
                      <Text size="xs" c="dimmed" w={60}>
                        {t(ART[r.art])}
                      </Text>
                      <RechtZeile r={r} />
                    </Group>
                  ))}
                </Stack>
              </Table.Td>
              <Table.Td valign="top">
                <Text size="sm">
                  {p.nieAngemeldet ? t("nie") : datum(p.zuletztAktiv)}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Blaettern {...seiten.leiste} />
    </Stack>
  );
}

function ReviewDetail({ id, darf }: { id: string; darf: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const { data, error } = useQuery({
    queryKey: ["access-reviews", id],
    queryFn: () => api.accessReview(id),
  });
  const [filter, setFilter] = useState("offen");
  const [entzug, setEntzug] = useState<AccessReviewEintrag | null>(null);
  const [kommentar, setKommentar] = useState("");
  const neu = () => {
    qc.invalidateQueries({ queryKey: ["access-reviews"] });
    qc.invalidateQueries({ queryKey: ["personen"] });
  };
  const entscheiden = useMutation({
    mutationFn: (x: {
      e: AccessReviewEintrag;
      ent: "bestaetigt" | "entziehen";
      k: string;
    }) => api.entscheideAccessReview(id, x.e.id, x.ent, x.k),
    onSuccess: () => (setEntzug(null), setKommentar(""), neu()),
  });
  const abschliessen = useMutation({
    mutationFn: () => api.abschliessenAccessReview(id),
    onSuccess: neu,
  });
  const liste = useMemo(
    () =>
      (data?.eintraege ?? []).filter((e) =>
        filter === "offen"
          ? !e.entscheidung
          : filter === "entzogen"
            ? e.entscheidung === "entziehen"
            : true,
      ),
    [data, filter],
  );
  const seiten = useSeiten(liste, [filter]);
  if (error) return <Fehler error={error} />;
  if (!data) return null;
  const offen = data.status === "offen" && darf;
  return (
    <Stack>
      <Group justify="space-between">
        <div>
          <Title order={3} size="h4">
            {data.titel}
          </Title>
          <Text size="xs" c="dimmed">
            {t("angelegt am {{d}} von {{v}}", {
              d: new Date(data.erstelltAm).toLocaleDateString(locale()),
              v: data.erstelltVon,
            })}
            {data.faelligAm &&
              ` · ${t("fällig")} ${new Date(data.faelligAm).toLocaleDateString(locale())}`}
            {data.abgeschlossenAm &&
              ` · ${t("abgeschlossen am {{d}} von {{v}}", { d: new Date(data.abgeschlossenAm).toLocaleDateString(locale()), v: data.abgeschlossenVon })}`}
          </Text>
        </div>
        <Group gap="xs">
          <Button
            size="xs"
            variant="default"
            leftSection={<IconDownload size={14} />}
            onClick={() => api.exportAccessReview(id)}
          >
            {t("Export (CSV)")}
          </Button>
          {offen && (
            <Button
              size="xs"
              disabled={data.entschieden < data.anzahl}
              loading={abschliessen.isPending}
              onClick={() => abschliessen.mutate()}
            >
              {t("Abschließen")}
            </Button>
          )}
        </Group>
      </Group>
      <Progress
        value={data.anzahl ? (100 * data.entschieden) / data.anzahl : 0}
        aria-label={t("Fortschritt")}
      />
      <Text size="xs" c="dimmed">
        {t("{{e}} von {{n}} entschieden, {{x}} entzogen", {
          e: data.entschieden,
          n: data.anzahl,
          x: data.entzogen,
        })}
      </Text>
      {abschliessen.error && (
        <Alert color="red">{abschliessen.error.message}</Alert>
      )}
      {entscheiden.error && (
        <Alert color="red">{entscheiden.error.message}</Alert>
      )}
      <SegmentedControl
        size="xs"
        value={filter}
        onChange={setFilter}
        data={[
          { value: "offen", label: t("Offen") },
          { value: "entzogen", label: t("Entzogen") },
          { value: "alle", label: t("Alle") },
        ]}
        w="fit-content"
      />
      <Table striped>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>{t("Person")}</Table.Th>
            <Table.Th>{t("Recht")}</Table.Th>
            <Table.Th>{t("Entscheidung")}</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {seiten.eintraege.map((e) => {
            const selbst =
              me?.username?.toLowerCase() === e.username.toLowerCase();
            return (
              <Table.Tr key={e.id}>
                <Table.Td valign="top">
                  <Text size="sm">{e.name || e.username}</Text>
                  <Text size="xs" c="dimmed">
                    {e.username}
                  </Text>
                </Table.Td>
                <Table.Td valign="top">
                  <RechtZeile
                    r={{
                      ...e,
                      art: e.art as PersonRecht["art"],
                      schluessel: e.id,
                    }}
                  />
                  <Text size="xs" c="dimmed">
                    {e.herkunft}
                  </Text>
                </Table.Td>
                <Table.Td valign="top">
                  {e.entscheidung ? (
                    <Stack gap={2}>
                      <Badge
                        color={e.entscheidung === "entziehen" ? "red" : "green"}
                        variant="light"
                      >
                        {e.entscheidung === "entziehen"
                          ? e.entzug === "angefordert"
                            ? t("Entzug angefordert")
                            : t("entzogen")
                          : t("bestätigt")}
                      </Badge>
                      {e.kommentar && <Text size="xs">{e.kommentar}</Text>}
                      <Text size="xs" c="dimmed">
                        {e.entschiedenVon}
                      </Text>
                      {e.befehl && (
                        <Code block fz="xs">
                          {e.befehl}
                        </Code>
                      )}
                    </Stack>
                  ) : null}
                  {offen &&
                    e.entzug !== "erledigt" &&
                    (selbst ? (
                      <Text size="xs" c="dimmed">
                        {t("Eigene Rechte prüft eine andere Person.")}
                      </Text>
                    ) : (
                      <Group gap={4} mt={4}>
                        <Button
                          size="compact-xs"
                          variant="light"
                          color="green"
                          onClick={() =>
                            entscheiden.mutate({ e, ent: "bestaetigt", k: "" })
                          }
                        >
                          {t("Bestätigen")}
                        </Button>
                        <Button
                          size="compact-xs"
                          variant="light"
                          color="red"
                          onClick={() => setEntzug(e)}
                        >
                          {t("Entziehen")}
                        </Button>
                      </Group>
                    ))}
                </Table.Td>
              </Table.Tr>
            );
          })}
        </Table.Tbody>
      </Table>
      <Blaettern {...seiten.leiste} />
      <Modal
        opened={!!entzug}
        onClose={() => setEntzug(null)}
        title={t("Recht entziehen")}
      >
        {entzug && (
          <Stack>
            <Text size="sm">
              {entzug.name || entzug.username}: {entzug.gegenstand}
            </Text>
            <Text size="sm" c="dimmed">
              {entzug.verwaltung === "basalt"
                ? t("Basalt entzieht das Recht sofort.")
                : t(
                    "Das Recht ist in Keycloak vergeben. Basalt vermerkt den Entzug als angefordert und zeigt den Befehl für die Keycloak-Administration.",
                  )}
            </Text>
            <Textarea
              label={t("Begründung")}
              required
              value={kommentar}
              onChange={(ev) => setKommentar(ev.currentTarget.value)}
              maxLength={2000}
            />
            <Group justify="flex-end">
              <Button
                color="red"
                disabled={!kommentar.trim()}
                loading={entscheiden.isPending}
                onClick={() =>
                  entscheiden.mutate({
                    e: entzug,
                    ent: "entziehen",
                    k: kommentar,
                  })
                }
              >
                {t("Entziehen")}
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}

function Reviews() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const darf = canDelete(me); // ISB and administration conduct reviews
  const { data, error } = useQuery({
    queryKey: ["access-reviews"],
    queryFn: api.accessReviews,
  });
  const [gewaehlt, setGewaehlt] = useState<string | null>(null);
  const [neu, setNeu] = useState(false);
  const [titel, setTitel] = useState("");
  const [faellig, setFaellig] = useState("");
  const [intervall, setIntervall] = useState<number>(6);
  const anlegen = useMutation({
    mutationFn: () =>
      api.createAccessReview({
        titel,
        faelligAm: faellig || undefined,
        intervallMonate: intervall,
      }),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["access-reviews"] });
      setNeu(false);
      setGewaehlt(r.id);
    },
  });
  if (error) return <Fehler error={error} />;
  if (!data) return null;
  const aktuell = gewaehlt ?? data.reviews[0]?.id ?? null;
  return (
    <Stack>
      <Text size="sm" c="dimmed" maw={820}>
        {t(
          "Ein Access Review hält fest, wer zum Stichtag was darf. ISB oder Administration bestätigen oder entziehen jedes Recht – eigene Rechte prüft eine andere Person. Das Ergebnis dient als Nachweis der regelmäßigen Überprüfung von Zugangsrechten (ISO/IEC 27001, BSI-Baustein ORP.4).",
        )}
      </Text>
      <Group justify="space-between">
        <Text size="sm">
          {data.naechsteFaelligkeit
            ? t("Nächstes Review fällig: {{d}}", {
                d: new Date(data.naechsteFaelligkeit).toLocaleDateString(
                  locale(),
                ),
              })
            : t("Noch kein Review durchgeführt.")}{" "}
          {data.ueberfaellig && (
            <Badge color="red" variant="light">
              {t("überfällig")}
            </Badge>
          )}
        </Text>
        {darf && (
          <Button
            size="xs"
            leftSection={<IconShieldCheck size={14} />}
            onClick={() => setNeu(true)}
          >
            {t("Neues Access Review")}
          </Button>
        )}
      </Group>
      {data.reviews.length > 0 && (
        <SegmentedControl
          size="xs"
          value={aktuell ?? undefined}
          onChange={setGewaehlt}
          data={data.reviews.slice(0, 6).map((r) => ({
            value: r.id,
            label: `${r.titel} (${r.status === "offen" ? `${r.entschieden}/${r.anzahl}` : t("abgeschlossen")})`,
          }))}
          w="fit-content"
        />
      )}
      {aktuell && (
        <Card>
          <ReviewDetail id={aktuell} darf={darf} />
        </Card>
      )}
      <Modal
        opened={neu}
        onClose={() => setNeu(false)}
        title={t("Neues Access Review")}
      >
        <Stack>
          <Text size="sm" c="dimmed">
            {t(
              "Basalt friert die aktuellen Rechte aller Personen des Mandanten ein. Spätere Änderungen erscheinen erst im nächsten Review.",
            )}
          </Text>
          <TextInput
            label={t("Titel")}
            placeholder={t("z. B. Access Review 1. Quartal")}
            value={titel}
            onChange={(e) => setTitel(e.currentTarget.value)}
          />
          <TextInput
            label={t("Fällig bis")}
            type="date"
            value={faellig}
            onChange={(e) => setFaellig(e.currentTarget.value)}
          />
          <NumberInput
            label={t("Intervall bis zum nächsten Review (Monate)")}
            min={1}
            max={24}
            value={intervall}
            onChange={(v) => setIntervall(Number(v) || 6)}
          />
          {anlegen.error && <Alert color="red">{anlegen.error.message}</Alert>}
          <Group justify="flex-end">
            <Button
              loading={anlegen.isPending}
              onClick={() => anlegen.mutate()}
            >
              {t("Anlegen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  );
}

export function PersonenPage() {
  const { t } = useTranslation();
  const { data: me } = useMe();
  return (
    <Stack>
      <Title order={1} size="h2">
        {t("Personen & Rechte")}
      </Title>
      <Tabs defaultValue="personen" keepMounted={false}>
        <Tabs.List>
          <Tabs.Tab value="personen">{t("Wer darf was")}</Tabs.Tab>
          <Tabs.Tab value="reviews">{t("Access Reviews")}</Tabs.Tab>
          {canDelete(me) && (
            <Tabs.Tab value="verwalten">{t("Benutzer verwalten")}</Tabs.Tab>
          )}
        </Tabs.List>
        <Tabs.Panel value="personen" pt="md">
          <PersonenUebersicht />
        </Tabs.Panel>
        <Tabs.Panel value="reviews" pt="md">
          <Reviews />
        </Tabs.Panel>
        {canDelete(me) && (
          <Tabs.Panel value="verwalten" pt="md">
            <Benutzerverwaltung />
          </Tabs.Panel>
        )}
      </Tabs>
    </Stack>
  );
}
