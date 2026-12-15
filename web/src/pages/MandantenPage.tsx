import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Anchor,
  Badge,
  Button,
  Card,
  Group,
  Menu,
  Progress,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { notifications } from "@mantine/notifications";
import {
  IconCalendarDown,
  IconCheck,
  IconFileDownload,
  IconSearch,
} from "@tabler/icons-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  wechsleMandant,
  type PortfolioMandant,
  type PortfolioTermin,
} from "../api";
import { useApi } from "../lib/context";
import { umsetzungsgrad } from "../lib/check";
import { Blaettern, useSeiten } from "../components/Blaettern";
import { Fehler } from "../components/Fehler";
import { ROLLEN_NAMEN } from "../components/rollen";
import { AUDIT_ARTEN } from "./verbund/AuditsPage";

/** Days ahead that the appointment list shows by default. */
const VORSCHAU_TAGE = 90;

function zielVon(t: PortfolioTermin) {
  if (t.typ === "access_review") return "/personen";
  if (t.typ === "tisax") return `/verbuende/${t.verbundId}/tisax`;
  if (t.typ === "meldung")
    return `/vorfaelle/${t.id.split("-").slice(1, 6).join("-")}`;
  return t.typ === "audit"
    ? `/verbuende/${t.verbundId}/audits/${t.id.replace(/^a-/, "")}`
    : `/verbuende/${t.verbundId}/check`;
}

function plusTage(n: number) {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
}

/** Portfolio of a consultant: key figures and dates of every tenant
 * (client). Also the start page while no tenant is selected. */
export function MandantenPage() {
  const { t, i18n } = useTranslation();
  const api = useApi();
  const q = useQuery({ queryKey: ["portfolio"], queryFn: api.portfolio });
  const [suche, setSuche] = useState("");
  const [typ, setTyp] = useState<"alle" | "audit" | "massnahme">("alle");
  const [alleTermine, setAlleTermine] = useState(false);
  const kalender = useMutation({
    mutationFn: api.portfolioKalender,
    onError: (e) =>
      notifications.show({ color: "red", message: (e as Error).message }),
  });
  const bericht = useMutation({
    mutationFn: api.portfolioReport,
    onError: (e) =>
      notifications.show({ color: "red", message: (e as Error).message }),
  });

  const ms = q.data?.mandanten ?? [];
  const gefiltert = useMemo(() => {
    const s = suche.trim().toLowerCase();
    return s
      ? ms.filter(
          (m) =>
            m.name.toLowerCase().includes(s) || m.id.toLowerCase().includes(s),
        )
      : ms;
  }, [ms, suche]);
  const grenze = plusTage(VORSCHAU_TAGE);
  const termine = (q.data?.termine ?? []).filter(
    (x) =>
      (typ === "alle" || x.typ === typ) &&
      (alleTermine || x.ueberfaellig || (x.datum !== "" && x.datum <= grenze)),
  );

  const seiten = useSeiten(termine, [typ, alleTermine]);
  if (q.error) return <Fehler error={q.error} />;
  const lesbar = ms.filter((m) => m.lesbar && !m.fehler);
  const summe = (f: (m: PortfolioMandant) => number) =>
    lesbar.reduce((a, m) => a + f(m), 0);
  const mittel = lesbar.filter((m) => m.umsetzung.gesamt > 0);
  const kennzahlen: [string, string, boolean][] = [
    [t("Mandanten"), String(ms.length), false],
    [
      t("Ø Umsetzungsgrad"),
      mittel.length
        ? `${Math.round(mittel.reduce((a, m) => a + umsetzungsgrad(m.umsetzung), 0) / mittel.length)} %`
        : "–",
      false,
    ],
    [t("Risiken über Akzeptanz"), String(summe((m) => m.risikenOffen)), true],
    [t("Überfällige Maßnahmen"), String(summe((m) => m.ueberfaellig)), true],
    [t("Offene Freigaben"), String(summe((m) => m.freigaben)), false],
  ];
  const keinerAktiv = ms.length > 0 && !ms.some((m) => m.aktiv);
  const datumFmt = (d: string) =>
    d ? new Date(d + "T00:00:00").toLocaleDateString(i18n.language) : "–";
  const artLabel = (a: string) =>
    t(AUDIT_ARTEN.find((x) => x.value === a)?.label ?? a);

  return (
    <Stack>
      <Group justify="space-between" align="flex-end">
        <div>
          <Title order={1}>{t("Mandanten-Portfolio")}</Title>
          <Text c="dimmed" size="sm">
            {keinerAktiv
              ? t("Wähle den Mandanten, in dem du arbeiten möchtest.")
              : t(
                  "Alle Mandanten, für die du freigeschaltet bist: Stand der Umsetzung, Risiken, Fristen und Audits.",
                )}
          </Text>
        </div>
        <Group gap="xs">
          <Menu position="bottom-end">
            <Menu.Target>
              <Button
                variant="default"
                leftSection={<IconFileDownload size={16} aria-hidden />}
                loading={bericht.isPending}
              >
                {t("Management-Report")}
              </Button>
            </Menu.Target>
            <Menu.Dropdown>
              <Menu.Item onClick={() => bericht.mutate("pdf")}>PDF</Menu.Item>
              <Menu.Item onClick={() => bericht.mutate("docx")}>
                Word (.docx)
              </Menu.Item>
              <Menu.Item onClick={() => bericht.mutate("xlsx")}>
                Excel (.xlsx)
              </Menu.Item>
            </Menu.Dropdown>
          </Menu>
          <Button
            variant="default"
            leftSection={<IconCalendarDown size={16} aria-hidden />}
            loading={kalender.isPending}
            onClick={() => kalender.mutate()}
          >
            {t("Termine als Kalender (.ics)")}
          </Button>
        </Group>
      </Group>

      <Card
        padding={0}
        component="section"
        aria-label={t("Kennzahlen")}
        style={{ overflow: "hidden" }}
      >
        <SimpleGrid
          cols={{ base: 1, xs: 2, lg: 5 }}
          spacing={0}
          className="bestand"
        >
          {kennzahlen.map(([label, wert, warn]) => (
            <div key={label} className="bestand-zelle">
              <Text
                fz={28}
                fw={700}
                lh={1.1}
                c={warn && wert !== "0" ? "red" : undefined}
              >
                {q.isLoading ? "…" : wert}
              </Text>
              <Text size="sm">{label}</Text>
            </div>
          ))}
        </SimpleGrid>
      </Card>

      <Card
        withBorder
        component="section"
        aria-labelledby="portfolio-mandanten"
      >
        <Group justify="space-between" mb="sm">
          <Title order={2} size="h4" id="portfolio-mandanten">
            {t("Mandanten")}
          </Title>
          {ms.length > 5 && (
            <TextInput
              size="xs"
              placeholder={t("Mandant suchen")}
              aria-label={t("Mandant suchen")}
              leftSection={<IconSearch size={14} aria-hidden />}
              value={suche}
              onChange={(e) => setSuche(e.currentTarget.value)}
            />
          )}
        </Group>
        <Table.ScrollContainer minWidth={900}>
          <Table verticalSpacing="xs" highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Mandant")}</Table.Th>
                <Table.Th>{t("Deine Rollen")}</Table.Th>
                <Table.Th ta="right">{t("Verbünde")}</Table.Th>
                <Table.Th w={160}>{t("Umsetzungsgrad")}</Table.Th>
                <Table.Th ta="right">{t("Risiken")}</Table.Th>
                <Table.Th ta="right">{t("Überfällig")}</Table.Th>
                <Table.Th ta="right">{t("Freigaben")}</Table.Th>
                <Table.Th>{t("Nächstes Audit")}</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {gefiltert.map((m) => {
                const grad = umsetzungsgrad(m.umsetzung);
                return (
                  <Table.Tr key={m.id}>
                    <Table.Td>
                      <Group gap={6} wrap="nowrap">
                        <Text fw={600} size="sm">
                          {m.name}
                        </Text>
                        {m.aktiv && (
                          <Badge
                            size="xs"
                            color="green"
                            leftSection={<IconCheck size={10} />}
                          >
                            {t("aktiv")}
                          </Badge>
                        )}
                      </Group>
                      {m.name !== m.id && (
                        <Text size="xs" c="dimmed">
                          {m.id}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Group gap={4}>
                        {m.rollen.map((r) => (
                          <Badge key={r} variant="light" size="sm">
                            {t(ROLLEN_NAMEN[r] ?? r)}
                          </Badge>
                        ))}
                      </Group>
                    </Table.Td>
                    {m.fehler ? (
                      <Table.Td colSpan={6}>
                        <Text size="sm" c="red">
                          {t("Kennzahlen konnten nicht geladen werden.")}
                        </Text>
                      </Table.Td>
                    ) : !m.lesbar ? (
                      <Table.Td colSpan={6}>
                        <Text size="sm" c="dimmed">
                          {t("Keine Leserechte für Kennzahlen")}
                        </Text>
                      </Table.Td>
                    ) : (
                      <>
                        <Table.Td ta="right">{m.verbuende}</Table.Td>
                        <Table.Td>
                          {m.umsetzung.gesamt > 0 ? (
                            <Group gap={6} wrap="nowrap">
                              <Progress
                                value={grad}
                                flex={1}
                                aria-label={t("Umsetzungsgrad")}
                                color={
                                  grad >= 80
                                    ? "green"
                                    : grad >= 50
                                      ? "yellow"
                                      : "red"
                                }
                              />
                              <Text size="sm" w={40} ta="right">
                                {grad} %
                              </Text>
                            </Group>
                          ) : (
                            <Text size="sm" c="dimmed">
                              {t("noch nicht modelliert")}
                            </Text>
                          )}
                        </Table.Td>
                        <Table.Td
                          ta="right"
                          c={m.risikenOffen ? "red" : undefined}
                        >
                          {m.risikenOffen}
                        </Table.Td>
                        <Table.Td
                          ta="right"
                          c={m.ueberfaellig ? "red" : undefined}
                        >
                          {m.ueberfaellig}
                        </Table.Td>
                        <Table.Td ta="right">{m.freigaben}</Table.Td>
                        <Table.Td>
                          {m.naechstesAudit ? (
                            <Text size="sm">
                              {datumFmt(m.naechstesAudit.datum)}{" "}
                              <Text span c="dimmed" size="xs">
                                {artLabel(m.naechstesAudit.detail)}
                              </Text>
                            </Text>
                          ) : (
                            <Text size="sm" c="dimmed">
                              –
                            </Text>
                          )}
                          {m.accessReview && (
                            <Text
                              size="xs"
                              c={
                                m.accessReview.ueberfaellig ||
                                !m.accessReview.datum
                                  ? "red"
                                  : "dimmed"
                              }
                            >
                              {t("Access Review")}:{" "}
                              {m.accessReview.datum
                                ? datumFmt(m.accessReview.datum)
                                : t("noch nie")}
                            </Text>
                          )}
                        </Table.Td>
                      </>
                    )}
                    <Table.Td ta="right">
                      <Button
                        size="xs"
                        variant={m.aktiv ? "default" : "light"}
                        disabled={m.aktiv}
                        onClick={() => wechsleMandant(m.id)}
                        aria-label={t("In Mandant {{m}} wechseln", {
                          m: m.name,
                        })}
                      >
                        {m.aktiv ? t("Aktueller Mandant") : t("Wechseln")}
                      </Button>
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>

      <Card withBorder component="section" aria-labelledby="portfolio-termine">
        <Group justify="space-between" mb="sm" wrap="wrap">
          <Title order={2} size="h4" id="portfolio-termine">
            {t("Termine und Fristen")}
          </Title>
          <Group gap="sm">
            <SegmentedControl
              size="xs"
              value={typ}
              onChange={(v) => setTyp(v as typeof typ)}
              aria-label={t("Art der Termine")}
              data={[
                { value: "alle", label: t("Alle") },
                { value: "audit", label: t("Audits") },
                { value: "massnahme", label: t("Maßnahmen") },
              ]}
            />
            <SegmentedControl
              size="xs"
              value={alleTermine ? "alle" : "bald"}
              onChange={(v) => setAlleTermine(v === "alle")}
              aria-label={t("Zeitraum")}
              data={[
                { value: "bald", label: t("{{n}} Tage", { n: VORSCHAU_TAGE }) },
                { value: "alle", label: t("Alle") },
              ]}
            />
          </Group>
        </Group>
        {q.data?.abgeschnitten && (
          <Text size="xs" c="dimmed" mb="xs">
            {t(
              "Es gibt mehr Maßnahmentermine, als hier gezeigt werden. Audits sind vollständig; alle Maßnahmen siehst du im Cockpit des jeweiligen Mandanten.",
            )}
          </Text>
        )}
        {termine.length === 0 ? (
          <Text size="sm" c="dimmed">
            {t("Keine Termine in diesem Zeitraum.")}
          </Text>
        ) : (
          <>
            <Table.ScrollContainer minWidth={760}>
              <Table verticalSpacing={4}>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t("Datum")}</Table.Th>
                    <Table.Th>{t("Mandant")}</Table.Th>
                    <Table.Th>{t("Art")}</Table.Th>
                    <Table.Th>{t("Titel")}</Table.Th>
                    <Table.Th>{t("Verbund")}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {seiten.eintraege.map((x) => (
                    <Table.Tr key={x.mandant + x.id}>
                      <Table.Td
                        c={x.ueberfaellig ? "red" : undefined}
                        style={{ whiteSpace: "nowrap" }}
                      >
                        {datumFmt(x.datum)}
                        {x.ende &&
                          x.ende !== x.datum &&
                          ` – ${datumFmt(x.ende)}`}
                        {x.ueberfaellig && (
                          <Text span size="xs" ml={4}>
                            ({t("überfällig")})
                          </Text>
                        )}
                      </Table.Td>
                      <Table.Td>{x.mandantName}</Table.Td>
                      <Table.Td>
                        <Badge
                          size="sm"
                          variant="light"
                          color={
                            x.typ === "audit"
                              ? "grape"
                              : x.typ === "access_review"
                                ? "teal"
                                : x.typ === "meldung"
                                  ? "red"
                                  : x.typ === "tisax"
                                    ? "orange"
                                    : "blue"
                          }
                        >
                          {x.typ === "audit"
                            ? artLabel(x.detail)
                            : x.typ === "access_review"
                              ? t("Access Review")
                              : x.typ === "meldung"
                                ? t("Meldefrist")
                                : x.typ === "tisax"
                                  ? t("TISAX-Label")
                                  : t("Maßnahme")}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <Anchor
                          component="button"
                          size="sm"
                          ta="left"
                          onClick={() => wechsleMandant(x.mandant, zielVon(x))}
                        >
                          {x.titel}
                        </Anchor>
                        {x.typ === "massnahme" &&
                          x.detail &&
                          x.detail !== x.verbund && (
                            <Text size="xs" c="dimmed">
                              {x.detail}
                            </Text>
                          )}
                      </Table.Td>
                      <Table.Td>{x.verbund}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            <Blaettern {...seiten.leiste} />
          </>
        )}
      </Card>
    </Stack>
  );
}
