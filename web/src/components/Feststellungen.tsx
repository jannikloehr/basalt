import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import {
  Anchor,
  Badge,
  Button,
  Group,
  SegmentedControl,
  Select,
  Stack,
  Table,
  Text,
  Textarea,
  Title,
} from "@mantine/core";
import {
  canAuditErgebnis,
  canWrite,
  type AuditErgebnis,
  type Pruefpunkt,
  type VerfolgungsStatus,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { locale } from "../i18n";
import { Fehler } from "./Fehler";

export const VERFOLGUNG: Record<
  VerfolgungsStatus,
  { label: string; color: string }
> = {
  offen: { label: "offen", color: "red" },
  in_umsetzung: { label: "in Umsetzung", color: "orange" },
  umgesetzt: { label: "umgesetzt, Wirksamkeit offen", color: "blue" },
  geschlossen: { label: "geschlossen (wirksam)", color: "green" },
};

const ERGEBNIS_KURZ: Partial<
  Record<AuditErgebnis, { label: string; color: string }>
> = {
  hauptabweichung: { label: "Hauptabweichung", color: "red" },
  nebenabweichung: { label: "Nebenabweichung", color: "orange" },
  hinweis: { label: "Hinweis", color: "blue" },
};

export function VerfolgungBadge({ status }: { status: VerfolgungsStatus }) {
  const { t } = useTranslation();
  const v = VERFOLGUNG[status];
  return (
    <Badge variant="light" color={v.color}>
      {t(v.label)}
    </Badge>
  );
}

export function ErgebnisBadge({ ergebnis }: { ergebnis: AuditErgebnis }) {
  const { t } = useTranslation();
  const e = ERGEBNIS_KURZ[ergebnis];
  if (!e) return null;
  return (
    <Badge size="xs" variant="light" color={e.color}>
      {t(e.label)}
    </Badge>
  );
}

/** Date for display; a plain YYYY-MM-DD is a local calendar day. */
const datum = (s: string | null) => {
  if (!s) return "";
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  const d = m ? new Date(+m[1], +m[2] - 1, +m[3]) : new Date(s);
  return d.toLocaleDateString(locale());
};

/**
 * Follow-up of a finding: person in charge, cause, implementation and the
 * effectiveness check, which only the audit side records, and not the
 * person who implemented the measure.
 */
export function VerfolgungForm({
  punkt,
  auditId,
}: {
  punkt: Pruefpunkt;
  auditId: string;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const [f, setF] = useState(punkt.verfolgung);
  const benutzer = useQuery({ queryKey: ["benutzer"], queryFn: api.benutzer });
  const darf = canWrite(me) || canAuditErgebnis(me);
  const auditseite = canAuditErgebnis(me);
  const geschlossen = punkt.verfolgung.verfolgung === "geschlossen";
  const eigeneUmsetzung =
    punkt.verfolgung.umgesetztVon !== "" &&
    punkt.verfolgung.umgesetztVon === me?.username;
  const speichern = useMutation({
    mutationFn: (verfolgung: VerfolgungsStatus) =>
      api.updateVerfolgung(punkt.id, {
        ...f,
        verfolgung,
        version: punkt.version,
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["audit", auditId] });
      qc.invalidateQueries({ queryKey: ["feststellungen"] });
      qc.invalidateQueries({ queryKey: ["aufgaben"] });
    },
  });
  const abweichung = punkt.ergebnis !== "hinweis";
  const umgesetztBereit =
    f.umsetzungVermerk.trim() !== "" &&
    (!abweichung || f.ursache.trim() !== "");
  // Status choices for the person; closing has its own button.
  const stufen: VerfolgungsStatus[] = ["offen", "in_umsetzung", "umgesetzt"];
  const optionen = benutzer.data
    ?.filter((b) => b.bearbeiten)
    .map((b) => ({ value: b.username, label: b.name || b.username }));

  return (
    <Stack gap="sm">
      <Group justify="space-between">
        <Title order={3} size="h5">
          {t("Nachverfolgung")}
        </Title>
        <VerfolgungBadge status={punkt.verfolgung.verfolgung} />
      </Group>
      <Select
        label={t("Zuständig in Basalt")}
        description={t("erscheint in „Meine Aufgaben“ und in den Erinnerungen")}
        placeholder={t("niemand")}
        data={optionen ?? []}
        value={f.zugewiesenAn || null}
        onChange={(v) => setF({ ...f, zugewiesenAn: v ?? "" })}
        clearable
        searchable
        disabled={!darf || geschlossen}
      />
      <Textarea
        label={abweichung ? t("Ursache") : t("Ursache (optional)")}
        description={t("Warum ist die Abweichung entstanden?")}
        autosize
        minRows={2}
        maxLength={4000}
        value={f.ursache}
        onChange={(e) => setF({ ...f, ursache: e.currentTarget.value })}
        readOnly={!darf || geschlossen}
      />
      <Textarea
        label={t("Umsetzung")}
        description={t("Was wurde getan, mit Nachweis")}
        autosize
        minRows={2}
        maxLength={4000}
        value={f.umsetzungVermerk}
        onChange={(e) =>
          setF({ ...f, umsetzungVermerk: e.currentTarget.value })
        }
        readOnly={!darf || geschlossen}
      />
      {punkt.verfolgung.umgesetztAm && (
        <Text size="xs" c="dimmed">
          {t("Umgesetzt gemeldet von {{wer}} am {{am}}", {
            wer: punkt.verfolgung.umgesetztVon,
            am: datum(punkt.verfolgung.umgesetztAm),
          })}
        </Text>
      )}
      {(auditseite || punkt.verfolgung.wirksamkeit) && (
        <Textarea
          label={t("Wirksamkeitsprüfung")}
          description={t(
            "Auditoren, ISB oder Administration; nicht die Person, die umgesetzt hat",
          )}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.wirksamkeit}
          onChange={(e) => setF({ ...f, wirksamkeit: e.currentTarget.value })}
          readOnly={!auditseite || geschlossen}
        />
      )}
      {punkt.verfolgung.geprueftAm && (
        <Text size="xs" c="dimmed">
          {t("Wirksamkeit bestätigt von {{wer}} am {{am}}", {
            wer: punkt.verfolgung.geprueftVon,
            am: datum(punkt.verfolgung.geprueftAm),
          })}
        </Text>
      )}
      {speichern.error && <Fehler kompakt error={speichern.error} />}
      {darf && !geschlossen && (
        <Group justify="space-between">
          <SegmentedControl
            size="xs"
            value={punkt.verfolgung.verfolgung}
            onChange={(v) => speichern.mutate(v as VerfolgungsStatus)}
            data={stufen.map((s) => ({
              value: s,
              label: t(VERFOLGUNG[s].label),
              disabled: s === "umgesetzt" && !umgesetztBereit,
            }))}
            aria-label={t("Status der Maßnahme")}
          />
          <Group gap="xs">
            <Button
              variant="default"
              size="xs"
              loading={speichern.isPending}
              onClick={() => speichern.mutate(punkt.verfolgung.verfolgung)}
            >
              {t("Speichern")}
            </Button>
            {auditseite && punkt.verfolgung.verfolgung === "umgesetzt" && (
              <Button
                size="xs"
                color="green"
                loading={speichern.isPending}
                disabled={!f.wirksamkeit.trim() || eigeneUmsetzung}
                title={
                  eigeneUmsetzung
                    ? t(
                        "Die Wirksamkeit prüft jemand anderes als die Person, die umgesetzt hat",
                      )
                    : undefined
                }
                onClick={() => speichern.mutate("geschlossen")}
              >
                {t("Wirksam, schließen")}
              </Button>
            )}
          </Group>
        </Group>
      )}
      {auditseite && geschlossen && (
        <Group justify="flex-end">
          <Button
            variant="subtle"
            size="xs"
            loading={speichern.isPending}
            onClick={() => speichern.mutate("in_umsetzung")}
          >
            {t("Wieder öffnen")}
          </Button>
        </Group>
      )}
    </Stack>
  );
}

/** Findings of all audits of a Verbund, for the follow-up. */
export function FeststellungenListe({ vid }: { vid: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const [filter, setFilter] = useState<"offen" | "alle">("offen");
  const q = useQuery({
    queryKey: ["feststellungen", vid],
    queryFn: () => api.feststellungen(vid),
  });
  if (q.error) return <Fehler error={q.error} />;
  const alle = q.data ?? [];
  if (alle.length === 0) return null;
  const offen = alle.filter((x) => x.verfolgung.verfolgung !== "geschlossen");
  const zeilen = filter === "offen" ? offen : alle;
  return (
    <Stack gap="xs" component="section" aria-label={t("Feststellungen")}>
      <Group justify="space-between">
        <div>
          <Title order={3} size="h4">
            {t("Feststellungen")}
          </Title>
          <Text size="sm" c="dimmed">
            {t(
              "{{offen}} von {{alle}} noch nicht geschlossen, über alle Audits",
              {
                offen: offen.length,
                alle: alle.length,
              },
            )}
          </Text>
        </div>
        <SegmentedControl
          size="xs"
          value={filter}
          onChange={(v) => setFilter(v as "offen" | "alle")}
          data={[
            { value: "offen", label: t("Offen") },
            { value: "alle", label: t("Alle") },
          ]}
        />
      </Group>
      {zeilen.length === 0 ? (
        <Text size="sm" c="dimmed">
          {t("Alle Feststellungen sind geschlossen.")}
        </Text>
      ) : (
        <Table.ScrollContainer minWidth={760}>
          <Table fz="sm" verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Feststellung")}</Table.Th>
                <Table.Th>{t("Audit")}</Table.Th>
                <Table.Th>{t("Zuständig")}</Table.Th>
                <Table.Th>{t("Termin")}</Table.Th>
                <Table.Th>{t("Status")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {zeilen.map((x) => (
                <Table.Tr key={x.id}>
                  <Table.Td>
                    <Anchor
                      component={Link}
                      to="/verbuende/$id/audits/$auditId"
                      params={{ id: vid, auditId: x.auditId } as never}
                      search={{ punkt: x.id } as never}
                      fw={600}
                      size="sm"
                    >
                      <span className="kennung">{x.kennung}</span>{" "}
                      {x.anforderungTitel}
                    </Anchor>{" "}
                    <ErgebnisBadge ergebnis={x.ergebnis} />
                    <Text size="xs" c="dimmed" lineClamp={2}>
                      {[x.zielobjekt, x.feststellung]
                        .filter(Boolean)
                        .join(": ")}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    {x.auditTitel}
                    {x.auditBeginn && (
                      <Text size="xs" c="dimmed">
                        {datum(x.auditBeginn)}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    {x.verfolgung.zugewiesenAn || x.verantwortlich || "–"}
                  </Table.Td>
                  <Table.Td>
                    {x.termin ? (
                      <Text
                        size="sm"
                        c={x.ueberfaellig ? "red" : undefined}
                        fw={x.ueberfaellig ? 600 : undefined}
                      >
                        {datum(x.termin)}
                      </Text>
                    ) : (
                      "–"
                    )}
                  </Table.Td>
                  <Table.Td>
                    <VerfolgungBadge status={x.verfolgung.verfolgung} />
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  );
}
