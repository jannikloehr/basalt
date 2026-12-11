import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  Anchor,
  Badge,
  Breadcrumbs,
  Card,
  Divider,
  Drawer,
  Grid,
  Group,
  Loader,
  NavLink,
  ScrollArea,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { IconSearch } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import type { KatalogGruppe } from "../../api";
import { useApi, useMe } from "../../lib/context";
import { canDelete } from "../../api";
import { KatalogLoeschen } from "../../components/KatalogLoeschen";
import {
  AnforderungBadges,
  BEZIEHUNG_LABEL,
  KATALOG_NAMEN,
  MODALVERB_COLOR,
} from "../../lib/katalog";
import { zeileOeffnet } from "../../lib/a11y";

function GruppenBaum({
  gruppen,
  parent,
  selected,
  onSelect,
}: {
  gruppen: KatalogGruppe[];
  parent: string | null;
  selected: string | null;
  onSelect: (id: string | null) => void;
}) {
  return (
    <>
      {gruppen
        .filter((g) => g.parentId === parent)
        .map((g) => {
          const kinder = gruppen.some((x) => x.parentId === g.id);
          return (
            <NavLink
              key={g.id}
              label={
                <Text size="sm" lineClamp={1}>
                  <Text span ff="monospace" size="xs" c="dimmed">
                    {g.kennung}
                  </Text>{" "}
                  {g.titel}
                </Text>
              }
              active={selected === g.id}
              onClick={() => onSelect(selected === g.id ? null : g.id)}
              defaultOpened={false}
              childrenOffset={12}
              py={4}
            >
              {kinder ? (
                <GruppenBaum
                  gruppen={gruppen}
                  parent={g.id}
                  selected={selected}
                  onSelect={onSelect}
                />
              ) : undefined}
            </NavLink>
          );
        })}
    </>
  );
}

export function KatalogBrowserPage() {
  const { t } = useTranslation();
  const { id } = useParams({ from: "/kataloge/$id" });
  const api = useApi();
  const [gruppe, setGruppe] = useState<string | null>(null);
  const [suche, setSuche] = useState("");
  const [q] = useDebouncedValue(suche, 300);
  const [modalverb, setModalverb] = useState<string | null>(null);
  const [niveau, setNiveau] = useState<string | null>(null);
  const [zielobjekt, setZielobjekt] = useState<string | null>(null);
  const [offen, setOffen] = useState<string | null>(null);

  const k = useQuery({
    queryKey: ["kataloge", id],
    queryFn: () => api.katalog(id),
    staleTime: 5 * 60_000,
  });
  const { data: me } = useMe();
  const filter = {
    gruppe: gruppe ?? undefined,
    q,
    modalverb: modalverb ?? undefined,
    niveau: niveau ?? undefined,
    zielobjekt: zielobjekt ?? undefined,
  };
  const list = useQuery({
    queryKey: ["kataloge", id, "anforderungen", filter],
    queryFn: () => api.anforderungen(id, filter),
    placeholderData: (prev) => prev,
  });
  const gruppenById = useMemo(
    () => new Map((k.data?.gruppen ?? []).map((g) => [g.id, g])),
    [k.data],
  );

  if (k.isLoading) return <Loader />;
  if (!k.data) return null;

  return (
    <Stack maw={1500}>
      <Stack gap={4}>
        <Breadcrumbs>
          <Anchor component={Link} to="/kataloge" size="sm">
            {t("Kataloge")}
          </Anchor>
          <Text size="sm">{k.data.titel}</Text>
        </Breadcrumbs>
        <Group justify="space-between">
          <Group gap="sm">
            <Title order={1} size="h2">
              {k.data.titel}
            </Title>
            <Badge variant="light">
              {k.data.anzahlAnforderungen} {t("Anforderungen")}
            </Badge>
          </Group>
          {!k.data.system && canDelete(me) && (
            <KatalogLoeschen id={id} titel={k.data.titel} />
          )}
        </Group>
      </Stack>

      <Grid gap="lg">
        <Grid.Col span={{ base: 12, md: 4, lg: 3 }}>
          <Card p="xs">
            <NavLink
              label={<Text fw={600}>{t("Alle Gruppen")}</Text>}
              active={gruppe === null}
              onClick={() => setGruppe(null)}
            />
            <Divider my={4} />
            <ScrollArea.Autosize mah="calc(100vh - 300px)">
              <GruppenBaum
                gruppen={k.data.gruppen}
                parent={null}
                selected={gruppe}
                onSelect={setGruppe}
              />
            </ScrollArea.Autosize>
          </Card>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 8, lg: 9 }}>
          <Stack>
            <Group grow align="flex-end">
              <TextInput
                placeholder={t("Suche in Kennung, Titel und Text …")}
                leftSection={<IconSearch size={16} />}
                value={suche}
                onChange={(e) => setSuche(e.currentTarget.value)}
              />
              <Select
                placeholder={t("Modalverb")}
                clearable
                data={["MUSS", "SOLLTE", "KANN"]}
                value={modalverb}
                onChange={setModalverb}
                maw={150}
              />
              <Select
                placeholder={t("Niveau")}
                clearable
                data={[
                  {
                    value: "normal-SdT",
                    label: t("normal (Stand der Technik)"),
                  },
                  { value: "erhöht", label: t("erhöht") },
                ]}
                value={niveau}
                onChange={setNiveau}
                maw={220}
              />
              <Select
                placeholder="Zielobjekt-Kategorie"
                clearable
                searchable
                data={k.data.zielobjektKategorien}
                value={zielobjekt}
                onChange={setZielobjekt}
                maw={240}
              />
            </Group>
            <Text size="sm" c="dimmed">
              {list.data?.length ?? 0} {t("Anforderungen")}
              {list.isFetching && " …"}
            </Text>
            <Card p={0}>
              <Table.ScrollContainer minWidth={700}>
                <Table>
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th w={120}>{t("Kennung")}</Table.Th>
                      <Table.Th>{t("Titel")}</Table.Th>
                      <Table.Th w={260}>{t("Eigenschaften")}</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {(list.data ?? []).map((a) => (
                      <Table.Tr
                        key={a.id}
                        {...zeileOeffnet(() => setOffen(a.id))}
                      >
                        <Table.Td>
                          <Text
                            ff="monospace"
                            size="sm"
                            pl={a.parentId ? 12 : 0}
                          >
                            {a.kennung}
                          </Text>
                        </Table.Td>
                        <Table.Td>
                          <Text size="sm" fw={a.parentId ? 400 : 500}>
                            {a.titel}
                          </Text>
                          {a.gruppeId && !gruppe && (
                            <Text size="xs" c="dimmed">
                              {gruppenById.get(a.gruppeId)?.titel}
                            </Text>
                          )}
                        </Table.Td>
                        <Table.Td>
                          <AnforderungBadges a={a} />
                        </Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            </Card>
          </Stack>
        </Grid.Col>
      </Grid>

      <AnforderungDrawer id={offen} onClose={() => setOffen(null)} />
    </Stack>
  );
}

function AnforderungDrawer({
  id,
  onClose,
}: {
  id: string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: a, isLoading } = useQuery({
    queryKey: ["anforderungen", id],
    queryFn: () => api.anforderung(id!),
    enabled: !!id,
    staleTime: 5 * 60_000,
  });
  return (
    <Drawer
      opened={!!id}
      onClose={onClose}
      position="right"
      size="xl"
      title={
        a && (
          <div>
            <Text ff="monospace" size="sm" c="dimmed">
              {a.kennung}
            </Text>
            <Text fw={700}>{a.titel}</Text>
          </div>
        )
      }
    >
      {isLoading && <Loader />}
      {a && (
        <Stack>
          <AnforderungBadges a={a} />
          <Card
            withBorder
            p="md"
            radius="md"
            style={{
              borderLeft: `4px solid var(--mantine-color-${MODALVERB_COLOR[a.modalverb] ?? "gray"}-6)`,
            }}
          >
            <Text style={{ whiteSpace: "pre-wrap" }}>{a.text}</Text>
          </Card>
          {a.erlaeuterung && (
            <div>
              <Text fw={600} size="sm" mb={4}>
                {t("Erläuterung")}
              </Text>
              <Text size="sm" style={{ whiteSpace: "pre-wrap" }}>
                {a.erlaeuterung}
              </Text>
            </div>
          )}
          <Table withRowBorders={false} verticalSpacing={4} fz="sm">
            <Table.Tbody>
              {a.zielobjektKategorien.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed" w={190}>
                    Zielobjekt-Kategorien
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      {a.zielobjektKategorien.map((z) => (
                        <Badge key={z} variant="light" size="sm">
                          {z}
                        </Badge>
                      ))}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              )}
              {a.gefaehrdungen.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Elementare Gefährdungen")}</Table.Td>
                  <Table.Td>{a.gefaehrdungen.join(", ")}</Table.Td>
                </Table.Tr>
              )}
              {a.dokumentation && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Dokumentation")}</Table.Td>
                  <Table.Td>{a.dokumentation}</Table.Td>
                </Table.Tr>
              )}
              {a.props["statement.result"] && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Ergebnis")}</Table.Td>
                  <Table.Td>{a.props["statement.result"]}</Table.Td>
                </Table.Tr>
              )}
              {a.tags.length > 0 && (
                <Table.Tr>
                  <Table.Td c="dimmed">{t("Schlagworte")}</Table.Td>
                  <Table.Td>{a.tags.join(", ")}</Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
          <div>
            <Text fw={600} size="sm" mb={4}>
              {t("Zuordnungen zu anderen Frameworks")}
            </Text>
            {a.mappings.length === 0 && (
              <Text size="sm" c="dimmed">
                {t("Keine Zuordnungen hinterlegt.")}
              </Text>
            )}
            <Stack gap={4}>
              {a.mappings.map((m, i) => {
                const fremd =
                  m.zielKatalog === a.katalogKuerzel &&
                  m.zielKennung === a.kennung;
                return (
                  <Group key={i} gap="xs" wrap="nowrap">
                    <Badge variant="light" color="gray" w={190}>
                      {t(
                        KATALOG_NAMEN[
                          fremd ? m.quelleKatalog : m.zielKatalog
                        ] ?? (fremd ? m.quelleKatalog : m.zielKatalog),
                      )}
                    </Badge>
                    <Text ff="monospace" size="sm">
                      {fremd ? m.quelleKennung : m.zielKennung}
                    </Text>
                    <Text size="xs" c="dimmed">
                      {fremd
                        ? `ist ${t(BEZIEHUNG_LABEL[m.beziehung] ?? m.beziehung)} dieser Anforderung`
                        : t(BEZIEHUNG_LABEL[m.beziehung])}
                    </Text>
                  </Group>
                );
              })}
            </Stack>
          </div>
          <Text size="xs" c="dimmed">
            {t("Quelle: BSI Stand-der-Technik-Bibliothek, CC BY-SA 4.0")}
          </Text>
        </Stack>
      )}
    </Drawer>
  );
}
