import { useState } from "react";
import {
  Anchor,
  Button,
  Group,
  Modal,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconCopy, IconPlus, IconSearch } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { useTranslation } from "react-i18next";
import { VORGEHENSWEISEN, canWrite, type VerbundInput } from "../api";
import { locale } from "../i18n";
import { useApi, useMe } from "../lib/context";
import { zeileOeffnet } from "../lib/a11y";
import { VerbundForm } from "./VerbundForm";
import { Fehler } from "../components/Fehler";
import { AusVorlage } from "../components/AusVorlage";

export function VerbundListPage() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [filter, setFilter] = useState("");
  const [creating, setCreating] = useState(false);
  const [vorlage, setVorlage] = useState(false);

  const { data, isLoading, error } = useQuery({
    queryKey: ["verbuende"],
    queryFn: api.listVerbuende,
  });

  const create = useMutation({
    mutationFn: (v: VerbundInput) => api.createVerbund(v),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      setCreating(false);
      notifications.show({
        color: "green",
        message: t("„{{name}}“ angelegt", { name: v.name }),
      });
      void navigate({ to: "/verbuende/$id", params: { id: v.id } });
    },
  });

  const rows = (data ?? []).filter((v) =>
    v.name.toLowerCase().includes(filter.toLowerCase()),
  );
  const label = (value: string) =>
    t(VORGEHENSWEISEN.find((x) => x.value === value)?.label ?? value);

  return (
    <Stack>
      <Group justify="space-between">
        <Title order={1} size="h2">
          {t("Informationsverbünde")}
        </Title>
        {canWrite(me) && (
          <Group gap="xs">
            <Button
              variant="default"
              leftSection={<IconCopy size={16} />}
              onClick={() => setVorlage(true)}
            >
              {t("Aus Vorlage")}
            </Button>
            <Button
              leftSection={<IconPlus size={16} />}
              onClick={() => setCreating(true)}
            >
              {t("Neuer Informationsverbund")}
            </Button>
          </Group>
        )}
      </Group>

      <TextInput
        placeholder={t("Suchen…")}
        aria-label={t("Informationsverbünde durchsuchen")}
        leftSection={<IconSearch size={16} />}
        value={filter}
        onChange={(e) => setFilter(e.currentTarget.value)}
        maw={360}
      />

      {error && <Fehler error={error} />}
      {!isLoading && rows.length === 0 && (
        <Text c="dimmed">
          {t(
            "Noch keine Informationsverbünde vorhanden. Lege den ersten an, um mit der Strukturanalyse zu beginnen.",
          )}
        </Text>
      )}

      {rows.length > 0 && (
        <Table highlightOnHover striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Name")}</Table.Th>
              <Table.Th>{t("Vorgehensweise")}</Table.Th>
              <Table.Th>{t("Geändert")}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((v) => (
              <Table.Tr
                key={v.id}
                {...zeileOeffnet(() =>
                  navigate({ to: "/verbuende/$id", params: { id: v.id } }),
                )}
                tabIndex={-1}
              >
                <Table.Td fw={500}>
                  <Anchor
                    component={Link}
                    to="/verbuende/$id"
                    params={{ id: v.id } as never}
                    c="inherit"
                    onClick={(e) => e.stopPropagation()}
                  >
                    {v.name}
                  </Anchor>
                </Table.Td>
                <Table.Td>{label(v.vorgehensweise)}</Table.Td>
                <Table.Td>
                  {new Date(v.updatedAt).toLocaleString(locale())}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}

      <Modal
        opened={creating}
        onClose={() => setCreating(false)}
        title={t("Neuer Informationsverbund")}
        size="xl"
      >
        <VerbundForm
          mitRegelwerken
          submitLabel={t("Anlegen")}
          pending={create.isPending}
          error={create.error?.message}
          onSubmit={(v) => create.mutate(v)}
        />
      </Modal>
      <Modal
        opened={vorlage}
        onClose={() => setVorlage(false)}
        title={t("Informationsverbund aus Vorlage")}
        size="lg"
      >
        {vorlage && (
          <AusVorlage
            onAngelegt={(id, name) => {
              setVorlage(false);
              notifications.show({
                color: "green",
                message: t("„{{name}}“ angelegt", { name }),
              });
              void navigate({ to: "/verbuende/$id", params: { id } });
            }}
          />
        )}
      </Modal>
    </Stack>
  );
}
