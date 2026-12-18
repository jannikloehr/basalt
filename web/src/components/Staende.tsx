import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Anchor,
  Button,
  Card,
  Drawer,
  Group,
  Menu,
  Modal,
  Pagination,
  SegmentedControl,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
  Textarea,
  Title,
} from "@mantine/core";
import { IconDownload } from "@tabler/icons-react";
import { notifications } from "@mantine/notifications";
import {
  ApiError,
  canWrite,
  canAuditErgebnis,
  type Stand,
  type StandAenderung,
  type StandKennzahlen,
  type StandVergleich,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { locale } from "../i18n";
import { Fehler } from "./Fehler";

const FORMATE = ["pdf", "docx", "xlsx", "csv"];
const SEITE = 25;

const datum = (s: string) =>
  new Date(s).toLocaleDateString(locale(), { dateStyle: "medium" });

/**
 * Stände of a Verbund: freeze the current state (e.g. before an audit),
 * compare it with another Stand or with today, download it as an archive.
 * Only shown to people with full access to the Verbund.
 */
export function StaendeKarte({ vid }: { vid: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const q = useQuery({
    queryKey: ["staende", vid],
    queryFn: () => api.staende(vid),
    retry: false,
  });
  const [neu, setNeu] = useState(false);
  const [vergleich, setVergleich] = useState<{
    von: string;
    bis: string;
  } | null>(null);
  // Scoped to some frameworks: Stände hold the whole Verbund.
  if (q.error instanceof ApiError && q.error.status === 403) return null;
  const staende = q.data ?? [];
  const darfAnlegen = canWrite(me) || canAuditErgebnis(me);
  return (
    <Card mt="lg">
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start">
          <div style={{ flex: 1, minWidth: 220 }}>
            <Title order={2} size="h4">
              {t("Stände")}
            </Title>
            <Text size="sm" c="dimmed">
              {t(
                "Den Verbund zu einem Zeitpunkt festhalten, z. B. vor dem Zertifizierungsaudit, und später vergleichen: was sich an Struktur, Schutzbedarf, Umsetzung und Risiken geändert hat.",
              )}
            </Text>
          </div>
          {darfAnlegen && (
            <Button variant="light" onClick={() => setNeu(true)}>
              {t("Stand festhalten")}
            </Button>
          )}
        </Group>
        {q.error && <Fehler kompakt error={q.error} />}
        {staende.length === 0 && !q.isLoading && (
          <Text size="sm" c="dimmed">
            {t("Noch kein Stand festgehalten.")}
          </Text>
        )}
        {staende.length > 0 && (
          <Table fz="sm" verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Stand")}</Table.Th>
                <Table.Th ta="right">{t("Umsetzungsgrad")}</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {staende.slice(0, 10).map((s) => (
                <Table.Tr key={s.id}>
                  <Table.Td>
                    <Text size="sm" fw={600}>
                      {s.titel}
                    </Text>
                    <Text size="xs" c="dimmed">
                      {datum(s.erstelltAm)}, {s.erstelltVon}
                      {s.anlass ? ` – ${s.anlass}` : ""}
                    </Text>
                  </Table.Td>
                  <Table.Td ta="right">
                    {s.kennzahlen.umsetzungsgrad} %
                  </Table.Td>
                  <Table.Td>
                    <Group gap="xs" justify="flex-end" wrap="nowrap">
                      <Anchor
                        component="button"
                        size="sm"
                        onClick={() =>
                          setVergleich({ von: s.id, bis: "aktuell" })
                        }
                      >
                        {t("Mit heute vergleichen")}
                      </Anchor>
                      <Anchor
                        component="button"
                        size="sm"
                        c="dimmed"
                        onClick={() =>
                          api
                            .downloadStandArchiv(vid, s.id)
                            .catch((e: Error) =>
                              notifications.show({
                                color: "red",
                                message: e.message,
                              }),
                            )
                        }
                        title={t(
                          "Grisma-Archiv, als eigener Verbund importierbar",
                        )}
                      >
                        {t("Archiv")}
                      </Anchor>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        )}
        {staende.length > 10 && (
          <Text size="xs" c="dimmed">
            {t("Die {{n}} neuesten; ältere im Vergleich auswählbar.", {
              n: 10,
            })}
          </Text>
        )}
      </Stack>
      <NeuerStand vid={vid} opened={neu} onClose={() => setNeu(false)} />
      <Drawer
        opened={!!vergleich}
        onClose={() => setVergleich(null)}
        position="right"
        size="xl"
        title={t("Stände vergleichen")}
      >
        {vergleich && (
          <Vergleich
            vid={vid}
            staende={staende}
            auswahl={vergleich}
            onAuswahl={setVergleich}
          />
        )}
      </Drawer>
    </Card>
  );
}

/** Freezes the current state; auditId links it to an audit. */
export function NeuerStand({
  vid,
  opened,
  onClose,
  vorschlag,
  auditId,
}: {
  vid: string;
  opened: boolean;
  onClose: () => void;
  vorschlag?: string;
  auditId?: string;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [titel, setTitel] = useState(vorschlag ?? "");
  const [anlass, setAnlass] = useState("");
  const anlegen = useMutation({
    mutationFn: () => api.createStand(vid, { titel, anlass, auditId }),
    onSuccess: (s) => {
      qc.invalidateQueries({ queryKey: ["staende", vid] });
      notifications.show({
        color: "green",
        message: t("Stand „{{titel}}“ festgehalten", { titel: s.titel }),
      });
      setTitel(vorschlag ?? "");
      setAnlass("");
      onClose();
    },
  });
  return (
    <Modal opened={opened} onClose={onClose} title={t("Stand festhalten")}>
      <Stack>
        <Text size="sm" c="dimmed">
          {t(
            "Speichert den ganzen Informationsverbund, wie er jetzt ist, mit Prüfsumme in der Hash-Kette des Änderungsprotokolls. Ein Stand lässt sich nicht mehr ändern.",
          )}
        </Text>
        <TextInput
          label={t("Titel")}
          placeholder={t("z. B. Stand Zertifizierungsaudit 2027")}
          required
          maxLength={200}
          value={titel}
          onChange={(e) => setTitel(e.currentTarget.value)}
          data-autofocus
        />
        <Textarea
          label={t("Anlass")}
          autosize
          minRows={2}
          maxLength={2000}
          value={anlass}
          onChange={(e) => setAnlass(e.currentTarget.value)}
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
            {t("Stand festhalten")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function Vergleich({
  vid,
  staende,
  auswahl,
  onAuswahl,
}: {
  vid: string;
  staende: Stand[];
  auswahl: { von: string; bis: string };
  onAuswahl: (a: { von: string; bis: string }) => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const q = useQuery({
    queryKey: ["stand-vergleich", vid, auswahl.von, auswahl.bis],
    queryFn: () => api.standVergleich(vid, auswahl.von, auswahl.bis),
  });
  const optionen = staende.map((s) => ({
    value: s.id,
    label: `${s.titel} (${datum(s.erstelltAm)})`,
  }));
  const laden = (format: string) =>
    api
      .downloadStandVergleich(vid, auswahl.von, auswahl.bis, format)
      .catch((e: Error) =>
        notifications.show({ color: "red", message: e.message }),
      );
  return (
    <Stack>
      <Group grow align="flex-end">
        <Select
          label={t("Ausgangsstand")}
          data={optionen}
          value={auswahl.von}
          onChange={(v) => v && onAuswahl({ ...auswahl, von: v })}
          allowDeselect={false}
        />
        <Select
          label={t("Verglichen mit")}
          data={[{ value: "aktuell", label: t("heute") }, ...optionen]}
          value={auswahl.bis}
          onChange={(v) => v && onAuswahl({ ...auswahl, bis: v })}
          allowDeselect={false}
        />
        <Menu position="bottom-end">
          <Menu.Target>
            <Button
              variant="default"
              leftSection={<IconDownload size={16} />}
              style={{ flexGrow: 0 }}
            >
              {t("Export")}
            </Button>
          </Menu.Target>
          <Menu.Dropdown>
            {FORMATE.map((f) => (
              <Menu.Item key={f} onClick={() => void laden(f)}>
                {f.toUpperCase()}
              </Menu.Item>
            ))}
          </Menu.Dropdown>
        </Menu>
      </Group>
      {q.error && <Fehler error={q.error} />}
      {q.data && <VergleichInhalt v={q.data} />}
    </Stack>
  );
}

function Kennzahlen({ a, b }: { a: StandKennzahlen; b: StandKennzahlen }) {
  const { t } = useTranslation();
  const zeilen: [string, number, number][] = [
    [t("Umsetzungsgrad (%)"), a.umsetzungsgrad, b.umsetzungsgrad],
    [t("umgesetzt"), a.check.ja, b.check.ja],
    [t("teilweise"), a.check.teilweise, b.check.teilweise],
    [t("nicht umgesetzt"), a.check.nein, b.check.nein],
    [t("noch nicht bewertet"), a.check.offen, b.check.offen],
    [t("MUSS nicht umgesetzt"), a.mussNichtUmgesetzt, b.mussNichtUmgesetzt],
    [t("Zielobjekte"), a.zielobjekte, b.zielobjekte],
    [t("Risiken"), a.risiken, b.risiken],
    [
      t("Offene Audit-Feststellungen"),
      a.offeneFeststellungen,
      b.offeneFeststellungen,
    ],
  ];
  return (
    <Table fz="sm" verticalSpacing={4}>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>{t("Kennzahl")}</Table.Th>
          <Table.Th ta="right">{t("vorher")}</Table.Th>
          <Table.Th ta="right">{t("nachher")}</Table.Th>
          <Table.Th ta="right">{t("Veränderung")}</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {zeilen.map(([titel, x, y]) => (
          <Table.Tr key={titel}>
            <Table.Td>{titel}</Table.Td>
            <Table.Td ta="right">{x}</Table.Td>
            <Table.Td ta="right">{y}</Table.Td>
            <Table.Td ta="right" c={y === x ? "dimmed" : undefined}>
              {y > x ? `+${y - x}` : y < x ? `${y - x}` : "±0"}
            </Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}

type Bereich = "umsetzung" | "objekte" | "schutzbedarf" | "risiken";

function VergleichInhalt({ v }: { v: StandVergleich }) {
  const { t } = useTranslation();
  const [bereich, setBereich] = useState<Bereich>("umsetzung");
  const [seite, setSeite] = useState(1);
  const objekte: StandAenderung[] = [
    ...v.objekteNeu.map((o) => ({
      objekt: o,
      was: t("neu"),
      vorher: "",
      nachher: "",
    })),
    ...v.objekteEntfernt.map((o) => ({
      objekt: o,
      was: t("entfernt"),
      vorher: "",
      nachher: "",
    })),
    ...v.objekteGeaendert,
  ];
  const risiken: StandAenderung[] = [
    ...v.risikenNeu.map((r) => ({
      objekt: r,
      was: t("neu"),
      vorher: "",
      nachher: "",
    })),
    ...v.risikenEntfernt.map((r) => ({
      objekt: r,
      was: t("entfallen"),
      vorher: "",
      nachher: "",
    })),
    ...v.risikenGeaendert,
  ];
  const listen: Record<Bereich, StandAenderung[]> = {
    umsetzung: v.umsetzung,
    objekte,
    schutzbedarf: v.schutzbedarf,
    risiken,
  };
  const gesamt: Record<Bereich, number> = {
    umsetzung: v.anzahl.umsetzung ?? 0,
    objekte:
      (v.anzahl.objekteNeu ?? 0) +
      (v.anzahl.objekteEntfernt ?? 0) +
      (v.anzahl.objekteGeaendert ?? 0),
    schutzbedarf: v.anzahl.schutzbedarf ?? 0,
    risiken:
      (v.anzahl.risikenNeu ?? 0) +
      (v.anzahl.risikenEntfernt ?? 0) +
      (v.anzahl.risikenGeaendert ?? 0),
  };
  const liste = listen[bereich];
  const seiten = Math.max(1, Math.ceil(liste.length / SEITE));
  return (
    <Stack>
      <Kennzahlen a={v.von.kennzahlen} b={v.bis.kennzahlen} />
      <SegmentedControl
        value={bereich}
        onChange={(b) => {
          setBereich(b as Bereich);
          setSeite(1);
        }}
        data={[
          {
            value: "umsetzung",
            label: `${t("Umsetzung")} (${gesamt.umsetzung})`,
          },
          {
            value: "objekte",
            label: `${t("Zielobjekte")} (${gesamt.objekte})`,
          },
          {
            value: "schutzbedarf",
            label: `${t("Schutzbedarf")} (${gesamt.schutzbedarf})`,
          },
          { value: "risiken", label: `${t("Risiken")} (${gesamt.risiken})` },
        ]}
      />
      {liste.length === 0 ? (
        <Text size="sm" c="dimmed">
          {t("Keine Änderungen.")}
        </Text>
      ) : (
        <>
          <Table fz="sm" verticalSpacing={4}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Zielobjekt")}</Table.Th>
                <Table.Th>{t("Was")}</Table.Th>
                <Table.Th>{t("vorher")}</Table.Th>
                <Table.Th>{t("nachher")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {liste.slice((seite - 1) * SEITE, seite * SEITE).map((a, i) => (
                <Table.Tr key={`${a.objekt}|${a.was}|${i}`}>
                  <Table.Td>{a.objekt}</Table.Td>
                  <Table.Td>
                    <span className="kennung">{a.was}</span>
                  </Table.Td>
                  <Table.Td c="dimmed">{t(a.vorher)}</Table.Td>
                  <Table.Td>{t(a.nachher)}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
          {seiten > 1 && (
            <Pagination
              total={seiten}
              value={seite}
              onChange={setSeite}
              size="sm"
            />
          )}
          {gesamt[bereich] > liste.length && (
            <Text size="xs" c="dimmed">
              {t(
                "Angezeigt die ersten {{n}} von {{gesamt}}; der Export enthält dieselbe Auswahl.",
                {
                  n: liste.length,
                  gesamt: gesamt[bereich],
                },
              )}
            </Text>
          )}
        </>
      )}
    </Stack>
  );
}
