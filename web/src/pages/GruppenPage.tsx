import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  ActionIcon,
  Badge,
  Button,
  Card,
  Drawer,
  Group,
  MultiSelect,
  Stack,
  Table,
  Text,
  TextInput,
  Textarea,
  Title,
} from "@mantine/core";
import { IconPencil, IconPlus, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canDelete, type Gruppe } from "../api";
import { useApi, useMe } from "../lib/context";
import { useBenutzer } from "../components/Zuweisung";
import { Fehler } from "../components/Fehler";

/** Groups of people: access to restricted Verbünde is granted to a group
 * instead of each person. Members are maintained here or follow a group of
 * the identity provider (Keycloak, AD). */
export function GruppenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const darf = canDelete(me);
  const q = useQuery({ queryKey: ["gruppen"], queryFn: api.gruppen });
  const [offen, setOffen] = useState<Gruppe | "neu" | null>(null);
  const qc = useQueryClient();
  const loeschen = useMutation({
    mutationFn: (id: string) => api.deleteGruppe(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["gruppen"] });
      notifications.show({ color: "green", message: t("Gruppe gelöscht") });
    },
  });
  if (q.error) return <Fehler error={q.error} />;
  return (
    <Stack>
      <Group justify="space-between" align="flex-end">
        <div>
          <Title order={1}>{t("Gruppen")}</Title>
          <Text c="dimmed" size="sm" maw={720}>
            {t(
              "Gib einer Gruppe Zugriff auf einen Informationsverbund, statt jede Person einzeln einzutragen. Mitglieder pflegst du hier oder übernimmst sie aus einer Gruppe des Identity Providers (z. B. Active Directory über Keycloak).",
            )}
          </Text>
        </div>
        {darf && (
          <Button
            leftSection={<IconPlus size={16} />}
            onClick={() => setOffen("neu")}
          >
            {t("Gruppe anlegen")}
          </Button>
        )}
      </Group>
      <Card>
        <Table.ScrollContainer minWidth={560}>
          <Table verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Name")}</Table.Th>
                <Table.Th>{t("IdP-Gruppe")}</Table.Th>
                <Table.Th>{t("Mitglieder")}</Table.Th>
                <Table.Th w={90} />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(q.data ?? []).map((g) => (
                <Table.Tr key={g.id}>
                  <Table.Td>
                    <Text size="sm" fw={600}>
                      {g.name}
                    </Text>
                    {g.beschreibung && (
                      <Text size="xs" c="dimmed">
                        {g.beschreibung}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    {g.idpGruppe ? (
                      <Badge variant="light" tt="none">
                        {g.idpGruppe}
                      </Badge>
                    ) : (
                      <Text size="xs" c="dimmed">
                        {t("in der App gepflegt")}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>{g.mitglieder}</Table.Td>
                  <Table.Td>
                    <Group gap={4} justify="flex-end" wrap="nowrap">
                      <ActionIcon
                        variant="subtle"
                        aria-label={t("{{g}} bearbeiten", { g: g.name })}
                        onClick={() => setOffen(g)}
                      >
                        <IconPencil size={16} />
                      </ActionIcon>
                      {darf && (
                        <ActionIcon
                          variant="subtle"
                          color="red"
                          aria-label={t("{{g}} löschen", { g: g.name })}
                          loading={
                            loeschen.isPending && loeschen.variables === g.id
                          }
                          onClick={() => loeschen.mutate(g.id)}
                        >
                          <IconTrash size={16} />
                        </ActionIcon>
                      )}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
              {q.data?.length === 0 && (
                <Table.Tr>
                  <Table.Td colSpan={4}>
                    <Text size="sm" c="dimmed">
                      {t("Noch keine Gruppen.")}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
      {loeschen.error && <Fehler kompakt error={loeschen.error} />}
      <Drawer
        opened={offen !== null}
        onClose={() => setOffen(null)}
        position="right"
        size="md"
        title={offen === "neu" ? t("Gruppe anlegen") : t("Gruppe")}
        closeButtonProps={{ "aria-label": t("Schließen") }}
      >
        {offen !== null && (
          <GruppeForm
            gruppe={offen === "neu" ? null : offen}
            editable={darf}
            onDone={() => setOffen(null)}
          />
        )}
      </Drawer>
    </Stack>
  );
}

function GruppeForm({
  gruppe,
  editable,
  onDone,
}: {
  gruppe: Gruppe | null;
  editable: boolean;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { liste } = useBenutzer();
  const [name, setName] = useState(gruppe?.name ?? "");
  const [beschreibung, setBeschreibung] = useState(gruppe?.beschreibung ?? "");
  const [idp, setIdp] = useState(gruppe?.idpGruppe ?? "");
  const [mitglieder, setMitglieder] = useState<string[]>([]);
  const m = useQuery({
    queryKey: ["gruppen", gruppe?.id, "mitglieder"],
    queryFn: () => api.gruppenMitglieder(gruppe!.id),
    enabled: !!gruppe,
  });
  useEffect(() => {
    if (m.data)
      setMitglieder(
        m.data.filter((x) => x.quelle === "manuell").map((x) => x.username),
      );
  }, [m.data]);
  const idpMitglieder = (m.data ?? []).filter((x) => x.quelle === "idp");
  const speichern = useMutation({
    mutationFn: async () => {
      const daten = {
        name,
        beschreibung,
        idpGruppe: idp.trim(),
      };
      const g = gruppe
        ? await api.updateGruppe(gruppe.id, {
            ...daten,
            version: gruppe.version,
          })
        : await api.createGruppe(daten);
      await api.setGruppenMitglieder(g.id, mitglieder);
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["gruppen"] });
      notifications.show({ color: "green", message: t("Gruppe gespeichert") });
      onDone();
    },
  });
  return (
    <Stack>
      <TextInput
        label={t("Name")}
        required
        value={name}
        disabled={!editable}
        maxLength={120}
        onChange={(e) => setName(e.currentTarget.value)}
      />
      <Textarea
        label={t("Beschreibung")}
        value={beschreibung}
        disabled={!editable}
        maxLength={1000}
        autosize
        minRows={2}
        onChange={(e) => setBeschreibung(e.currentTarget.value)}
      />
      <TextInput
        label={t("IdP-Gruppe (optional)")}
        description={t(
          "Vollständiger Gruppenpfad aus dem Token, z. B. /tenants/acme/teams/tisax. Mitglieder dieser Gruppe kommen bei ihrer Anmeldung automatisch hinzu und fallen heraus, sobald sie die Gruppe verlassen.",
        )}
        placeholder="/tenants/acme/teams/tisax"
        value={idp}
        disabled={!editable}
        onChange={(e) => setIdp(e.currentTarget.value)}
      />
      <MultiSelect
        label={t("Mitglieder (in der App gepflegt)")}
        description={t("Personen erscheinen hier nach ihrer ersten Anmeldung.")}
        data={liste.map((b) => ({
          value: b.username,
          label: `${b.name || b.username} (${b.username})`,
        }))}
        value={mitglieder}
        onChange={setMitglieder}
        disabled={!editable}
        searchable
      />
      {idpMitglieder.length > 0 && (
        <div>
          <Text size="sm" fw={500}>
            {t("Mitglieder aus dem Identity Provider")}
          </Text>
          <Group gap={4} mt={4}>
            {idpMitglieder.map((x) => (
              <Badge key={x.username} variant="outline" tt="none">
                {x.name || x.username}
              </Badge>
            ))}
          </Group>
        </div>
      )}
      {(speichern.error || m.error) && (
        <Fehler kompakt error={speichern.error ?? m.error} />
      )}
      {editable && (
        <Group justify="flex-end">
          <Button
            disabled={!name.trim()}
            loading={speichern.isPending}
            onClick={() => speichern.mutate()}
          >
            {t("Speichern")}
          </Button>
        </Group>
      )}
    </Stack>
  );
}
