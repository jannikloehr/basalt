import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Chip,
  Drawer,
  Group,
  Loader,
  SegmentedControl,
  Select,
  SimpleGrid,
  Stack,
  Switch,
  Table,
  Text,
  Textarea,
  Title,
} from "@mantine/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canWrite, type SoaEintrag } from "../../api";
import { useApi, useMe } from "../../lib/context";
import { StatusBadge } from "../../lib/check";
import { useVerbundId } from "./VerbundLayout";
import { zeileOeffnet } from "../../lib/a11y";
import { Fehler } from "../../components/Fehler";

export const SOA_STATUS: Record<string, { label: string; color: string }> = {
  umgesetzt: { label: "umgesetzt", color: "green" },
  teilweise: { label: "teilweise", color: "yellow" },
  geplant: { label: "geplant", color: "blue" },
  nicht_umgesetzt: { label: "nicht umgesetzt", color: "red" },
  offen: { label: "nicht bewertet", color: "gray" },
  "": { label: "kein Bezug", color: "gray" },
  nicht_anwendbar: { label: "nicht anwendbar", color: "dark" },
};

const GRUENDE = [
  { value: "gesetzlich", label: "gesetzlich" },
  { value: "vertraglich", label: "vertraglich" },
  { value: "risiko", label: "Risikobehandlung" },
  { value: "geschaeft", label: "Geschäftsanforderung" },
  { value: "best-practice", label: "Best Practice" },
];

export function SoaPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const [filter, setFilter] = useState("alle");
  const [thema, setThema] = useState<string | null>(null);
  const [offen, setOffen] = useState<SoaEintrag | null>(null);
  const q = useQuery({
    queryKey: ["verbuende", vid, "soa"],
    queryFn: () => api.soa(vid),
  });
  const rows = useMemo(
    () =>
      (q.data?.eintraege ?? []).filter((e) =>
        filter === "alle"
          ? true
          : filter === "luecken"
            ? ["nicht_umgesetzt", "teilweise", "offen", ""].includes(
                e.statusEffektiv,
              )
            : !e.anwendbar,
      ),
    [q.data, filter],
  );
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const s = q.data!.statistik;
  const alleThemen = [...new Set(rows.map((e) => e.thema))];
  // One theme at a time instead of four long tables below each other.
  const gewaehlt =
    thema && alleThemen.includes(thema) ? thema : (alleThemen[0] ?? "");
  const themen = thema === "*" ? alleThemen : gewaehlt ? [gewaehlt] : [];

  return (
    <Stack>
      <div>
        <Title order={2} size="h3">
          {t("ISO/IEC 27001 – Erklärung zur Anwendbarkeit")}
        </Title>
        <Text size="sm" c="dimmed" maw={780}>
          {t(
            "Maßnahmen aus Anhang A mit Anwendbarkeit, Begründung und Umsetzungsstand. Der Umsetzungsstand wird aus dem IT-Grundschutz-Check abgeleitet (BSI-Zuordnung ISO 27001 → Grundschutz++, bei Kompendium-Verbünden über Kompendium → Grundschutz++) und kann manuell festgelegt werden.",
          )}
          {!q.data!.titel &&
            " Control-Titel erscheinen, wenn die Norm als eigener Katalog (Typ iso27001) importiert ist."}
        </Text>
      </div>
      <SimpleGrid cols={{ base: 2, md: 5 }}>
        {[
          ["Anwendbar", 93 - (s.nicht_anwendbar ?? 0), "blue"],
          ["umgesetzt", s.umgesetzt ?? 0, "green"],
          [
            "teilweise / geplant",
            (s.teilweise ?? 0) + (s.geplant ?? 0),
            "yellow",
          ],
          ["nicht umgesetzt", s.nicht_umgesetzt ?? 0, "red"],
          ["ohne Begründung der Aufnahme", s.ohne_grund ?? 0, "orange"],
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
      <SegmentedControl
        w="fit-content"
        value={filter}
        onChange={setFilter}
        data={[
          { value: "alle", label: t("Alle") },
          { value: "luecken", label: t("Lücken") },
          { value: "ausgeschlossen", label: t("Ausgeschlossen") },
        ]}
      />
      {alleThemen.length > 1 && (
        <SegmentedControl
          w="fit-content"
          value={thema === "*" ? "*" : gewaehlt}
          onChange={setThema}
          aria-label={t("Thema")}
          data={[
            ...alleThemen.map((th) => ({
              value: th,
              label: `${th} (${rows.filter((e) => e.thema === th).length})`,
            })),
            { value: "*", label: t("Alle") },
          ]}
        />
      )}
      {themen.map((th) => (
        <Card key={th} p={0}>
          <Text fw={700} p="sm">
            {th}
          </Text>
          <Table highlightOnHover fz="sm" verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th w={80}>{t("Control")}</Table.Th>
                <Table.Th>{t("Titel")}</Table.Th>
                <Table.Th w={90}>anwendbar</Table.Th>
                <Table.Th>{t("Gründe")}</Table.Th>
                <Table.Th w={150}>{t("Umsetzung")}</Table.Th>
                <Table.Th w={170}>{t("Grundlage im Check")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {rows
                .filter((e) => e.thema === th)
                .map((e) => {
                  const st = SOA_STATUS[e.statusEffektiv] ?? SOA_STATUS[""];
                  return (
                    <Table.Tr
                      key={e.control}
                      {...zeileOeffnet(() => setOffen(e))}
                    >
                      <Table.Td ff="monospace">A.{e.control}</Table.Td>
                      <Table.Td>
                        {e.titel || (
                          <Text span c="dimmed">
                            –
                          </Text>
                        )}
                      </Table.Td>
                      <Table.Td>
                        {e.anwendbar ? "ja" : <Badge color="gray">nein</Badge>}
                      </Table.Td>
                      <Table.Td>
                        <Group gap={4}>
                          {e.gruende.map((g) => (
                            <Badge key={g} size="xs" variant="light">
                              {GRUENDE.find((x) => x.value === g)?.label}
                            </Badge>
                          ))}
                          {!e.anwendbar && (
                            <Text size="xs" c="dimmed" lineClamp={1}>
                              {e.begruendung}
                            </Text>
                          )}
                        </Group>
                      </Table.Td>
                      <Table.Td>
                        <Badge
                          color={st.color}
                          variant={e.status ? "outline" : "light"}
                        >
                          {t(st.label)}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <Text size="xs" c="dimmed">
                          {e.anforderungen.length} {t("Anforderungen ·")}{" "}
                          {e.zuordnungen} {t("Zuordnungen")}
                        </Text>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
            </Table.Tbody>
          </Table>
        </Card>
      ))}
      {offen && (
        <SoaDrawer
          e={offen}
          edit={canWrite(me)}
          onClose={() => setOffen(null)}
        />
      )}
    </Stack>
  );
}

function SoaDrawer({
  e,
  edit,
  onClose,
}: {
  e: SoaEintrag;
  edit: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const qc = useQueryClient();
  const [f, setF] = useState({
    anwendbar: e.anwendbar,
    gruende: e.gruende,
    begruendung: e.begruendung,
    status: e.status,
    bemerkung: e.bemerkung,
  });
  const save = useMutation({
    mutationFn: () => api.putSoa(vid, e.control, { ...f, version: e.version }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "soa"] });
      onClose();
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });
  return (
    <Drawer
      opened
      onClose={onClose}
      position="right"
      size="lg"
      title={
        <Text fw={700}>
          A.{e.control} {e.titel}
        </Text>
      }
    >
      <Stack>
        <Text size="sm" c="dimmed">
          {e.thema}
        </Text>
        <Switch
          label="anwendbar"
          checked={f.anwendbar}
          disabled={!edit}
          onChange={(ev) => setF({ ...f, anwendbar: ev.currentTarget.checked })}
        />
        <div>
          <Text size="sm" fw={500} mb={4}>
            {t("Gründe für die Aufnahme")}
          </Text>
          <Chip.Group
            multiple
            value={f.gruende}
            onChange={(v) => setF({ ...f, gruende: v })}
          >
            <Group gap="xs">
              {GRUENDE.map((g) => (
                <Chip key={g.value} value={g.value} size="xs" disabled={!edit}>
                  {t(g.label)}
                </Chip>
              ))}
            </Group>
          </Chip.Group>
        </div>
        <Textarea
          label={t("Begründung")}
          description={
            f.anwendbar
              ? "Warum und wie das Control umgesetzt wird"
              : "Pflicht: Begründung des Ausschlusses"
          }
          withAsterisk={!f.anwendbar}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.begruendung}
          readOnly={!edit}
          onChange={(ev) => setF({ ...f, begruendung: ev.currentTarget.value })}
        />
        <Select
          label={t("Umsetzungsstand")}
          description={`Abgeleitet aus dem Check: ${(SOA_STATUS[e.statusAbgeleitet] ?? SOA_STATUS[""]).label}`}
          clearable
          placeholder={t("aus dem Check übernehmen")}
          readOnly={!edit}
          value={f.status}
          data={["umgesetzt", "teilweise", "geplant", "nicht_umgesetzt"].map(
            (v) => ({ value: v, label: SOA_STATUS[v].label }),
          )}
          onChange={(v) => setF({ ...f, status: v })}
        />
        <Textarea
          label={t("Bemerkung")}
          autosize
          minRows={1}
          maxLength={4000}
          value={f.bemerkung}
          readOnly={!edit}
          onChange={(ev) => setF({ ...f, bemerkung: ev.currentTarget.value })}
        />
        <Card withBorder p="xs">
          <Text size="sm" fw={500} mb={4}>
            {t("Grundlage im IT-Grundschutz-Check:")} {e.anforderungen.length}{" "}
            {t("modellierte Anforderungen zu")} {e.zuordnungen}{" "}
            {t("zugeordneten Grundschutz++-Anforderungen")}
          </Text>
          <Stack gap={2}>
            {e.anforderungen.map((a, i) => (
              <Group key={i} gap="xs" wrap="nowrap">
                <StatusBadge status={a.status} />
                <Text size="xs" ff="monospace">
                  {a.kennung}
                </Text>
                <Text size="xs" lineClamp={1} style={{ flex: 1 }}>
                  {a.titel} · {a.ziel}
                </Text>
              </Group>
            ))}
            {e.anforderungen.length === 0 && (
              <Text size="xs" c="dimmed">
                {t(
                  "Keine der zugeordneten Grundschutz++-Anforderungen ist in diesem Verbund modelliert.",
                )}
              </Text>
            )}
          </Stack>
        </Card>
        {edit && (
          <Group justify="flex-end">
            <Button
              loading={save.isPending}
              disabled={!f.anwendbar && !f.begruendung.trim()}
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
