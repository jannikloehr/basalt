import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Center,
  Group,
  Loader,
  Modal,
  SegmentedControl,
  Stack,
  Table,
  Text,
  TextInput,
  ThemeIcon,
  Title,
} from "@mantine/core";
import {
  IconFileImport,
  IconListDetails,
  IconPlus,
  IconSearch,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { canWrite, type ZielobjektInput } from "../../api";
import { ZielobjektDrawer } from "../../components/ZielobjektDrawer";
import { ZielobjektForm } from "../../components/ZielobjektForm";
import { useApi, useMe } from "../../lib/context";
import {
  KATEGORIEN,
  TypIcon,
  kategorieColor,
  useRegistry,
} from "../../lib/registry";
import { useVerbundId } from "./VerbundLayout";
import { zeileOeffnet } from "../../lib/a11y";
import { Blaettern, useSeiten } from "../../components/Blaettern";
import { Fehler } from "../../components/Fehler";
import { StrukturImport } from "../../components/StrukturImport";

export function StrukturPage() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const reg = useRegistry();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate({ from: "/verbuende/$id/struktur" });
  const search = useSearch({ from: "/verbuende/$id/struktur" });
  const [filter, setFilter] = useState("");
  const [creating, setCreating] = useState(false);
  const [importOffen, setImportOffen] = useState(false);
  const kategorie = search.kategorie ?? "alle";

  const objekte = useQuery({
    queryKey: ["verbuende", id, "zielobjekte"],
    queryFn: () => api.listZielobjekte(id),
  });
  const beziehungen = useQuery({
    queryKey: ["verbuende", id, "beziehungen"],
    queryFn: () => api.listBeziehungen(id),
  });
  const all = useMemo(() => objekte.data ?? [], [objekte.data]);
  const edges = useMemo(() => beziehungen.data ?? [], [beziehungen.data]);

  const relCount = useMemo(() => {
    const m = new Map<string, number>();
    for (const b of edges) {
      m.set(b.quelleId, (m.get(b.quelleId) ?? 0) + 1);
      m.set(b.zielId, (m.get(b.zielId) ?? 0) + 1);
    }
    return m;
  }, [edges]);

  const katOf = (typ: string) => reg.typ(typ)?.kategorie;
  const counts = Object.fromEntries(
    KATEGORIEN.map((k) => [
      k.key,
      all.filter((z) => katOf(z.typ) === k.key).length,
    ]),
  );
  const q = filter.trim().toLowerCase();
  // BSI order: processes → applications → systems → networks → rooms → people; then by Kürzel.
  const typOrder = (typ: string) =>
    reg.objekttypen.findIndex((t) => t.key === typ);
  const rows = [...all]
    .sort(
      (a, b) =>
        typOrder(a.typ) - typOrder(b.typ) ||
        a.kuerzel.localeCompare(b.kuerzel, "de", { numeric: true }),
    )
    .filter(
      (z) =>
        (kategorie === "alle" || katOf(z.typ) === kategorie) &&
        (!q ||
          `${z.kuerzel} ${z.name} ${z.verantwortlich} ${z.beschreibung}`
            .toLowerCase()
            .includes(q)),
    );
  const seiten = useSeiten(rows, [kategorie, filter]);

  const create = useMutation({
    mutationFn: (v: ZielobjektInput) => api.createZielobjekt(id, v),
    onSuccess: (z) => {
      qc.invalidateQueries({ queryKey: ["verbuende", id] });
      qc.invalidateQueries({ queryKey: ["audit"] });
      setCreating(false);
      notifications.show({
        color: "green",
        message: `${z.kuerzel} „${z.name}“ angelegt`,
      });
    },
  });

  const open = (objekt?: string) =>
    navigate({ search: (s) => ({ ...s, objekt }) });
  const selected = all.find((z) => z.id === search.objekt);

  return (
    <Stack>
      <Group justify="space-between">
        <div>
          <Title order={2} size="h3">
            {t("Strukturanalyse")}
          </Title>
          <Text size="sm" c="dimmed">
            {t(
              "Erfasse Geschäftsprozesse, Anwendungen, Systeme, Netze und Räume und verknüpfe sie über Abhängigkeiten.",
            )}
          </Text>
        </div>
        {canWrite(me) && (
          <Group gap="xs">
            <Button
              variant="default"
              leftSection={<IconFileImport size={16} />}
              onClick={() => setImportOffen(true)}
            >
              {t("Importieren")}
            </Button>
            <Button
              leftSection={<IconPlus size={16} />}
              onClick={() => setCreating(true)}
            >
              {t("Zielobjekt anlegen")}
            </Button>
          </Group>
        )}
        <StrukturImport
          vid={id}
          opened={importOffen}
          onClose={() => setImportOffen(false)}
        />
      </Group>

      <Group justify="space-between" wrap="wrap">
        <SegmentedControl
          value={kategorie}
          onChange={(k) =>
            navigate({
              search: (s) => ({
                ...s,
                kategorie: k === "alle" ? undefined : k,
              }),
            })
          }
          data={[
            { value: "alle", label: `${t("Alle")} (${all.length})` },
            ...KATEGORIEN.map((k) => ({
              value: k.key,
              label: `${t(k.short)} (${counts[k.key] ?? 0})`,
            })),
          ]}
          style={{ overflowX: "auto" }}
        />
        <TextInput
          placeholder={t("Suchen…")}
          leftSection={<IconSearch size={16} />}
          value={filter}
          onChange={(e) => setFilter(e.currentTarget.value)}
          w={280}
        />
      </Group>

      {objekte.error && <Fehler error={objekte.error} />}
      {objekte.isLoading && <Loader />}

      {!objekte.isLoading && all.length === 0 && (
        <Card py={48}>
          <Center>
            <Stack align="center" gap="xs" maw={460}>
              <ThemeIcon size={56} radius="xl" variant="light">
                <IconListDetails size={28} />
              </ThemeIcon>
              <Title order={3} size="h4">
                {t("Noch keine Zielobjekte")}
              </Title>
              <Text c="dimmed" ta="center" size="sm">
                {t(
                  "Beginne mit den Geschäftsprozessen und arbeite dich über Anwendungen und IT-Systeme bis zu Netzen und Räumen vor. Gleichartige Objekte kannst du als Gruppe mit Anzahl erfassen.",
                )}
              </Text>
              {canWrite(me) && (
                <Button
                  mt="sm"
                  leftSection={<IconPlus size={16} />}
                  onClick={() => setCreating(true)}
                >
                  {t("Erstes Zielobjekt anlegen")}
                </Button>
              )}
            </Stack>
          </Center>
        </Card>
      )}

      {rows.length > 0 && (
        <Card p={0}>
          <Table.ScrollContainer minWidth={760}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th w={110}>{t("Kürzel")}</Table.Th>
                  <Table.Th>{t("Name")}</Table.Th>
                  <Table.Th w={210}>{t("Typ")}</Table.Th>
                  <Table.Th w={80} ta="right">
                    {t("Anzahl")}
                  </Table.Th>
                  <Table.Th w={180}>{t("Verantwortlich")}</Table.Th>
                  <Table.Th w={110} ta="right">
                    {t("Beziehungen")}
                  </Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {seiten.eintraege.map((z) => {
                  const t = reg.typ(z.typ);
                  return (
                    <Table.Tr key={z.id} {...zeileOeffnet(() => open(z.id))}>
                      <Table.Td>
                        <Text ff="monospace" size="sm">
                          {z.kuerzel}
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <Text fw={500} size="sm">
                          {z.name}
                        </Text>
                        {z.beschreibung && (
                          <Text size="xs" c="dimmed" lineClamp={1}>
                            {z.beschreibung}
                          </Text>
                        )}
                      </Table.Td>
                      <Table.Td>
                        <Badge
                          variant="light"
                          color={t ? kategorieColor(t.kategorie) : "gray"}
                          leftSection={<TypIcon typ={t} size={13} />}
                        >
                          {t?.label ?? z.typ}
                        </Badge>
                      </Table.Td>
                      <Table.Td ta="right">
                        {z.anzahl > 1 ? z.anzahl : ""}
                      </Table.Td>
                      <Table.Td>
                        <Text
                          size="sm"
                          c={z.verantwortlich ? undefined : "dimmed"}
                        >
                          {z.verantwortlich || "—"}
                        </Text>
                      </Table.Td>
                      <Table.Td ta="right">{relCount.get(z.id) ?? 0}</Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          <Blaettern {...seiten.leiste} />
        </Card>
      )}
      {all.length > 0 && rows.length === 0 && (
        <Text c="dimmed">{t("Keine Treffer.")}</Text>
      )}

      <Modal
        opened={creating}
        onClose={() => setCreating(false)}
        title={t("Zielobjekt anlegen")}
        size="lg"
      >
        <ZielobjektForm
          initial={{
            typ:
              reg.objekttypen.find((t) => t.kategorie === kategorie)?.key ?? "",
            kuerzel: "",
            name: "",
            beschreibung: "",
            anzahl: 1,
            verantwortlich: "",
          }}
          submitLabel={t("Anlegen")}
          pending={create.isPending}
          error={create.error?.message}
          onSubmit={(v) => create.mutate(v)}
        />
      </Modal>

      <ZielobjektDrawer
        verbundId={id}
        objekt={selected}
        alle={all}
        beziehungen={edges}
        onClose={() => open(undefined)}
        onOpen={(oid) => open(oid)}
      />
    </Stack>
  );
}
