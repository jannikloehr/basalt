import { useState } from "react";
import { Alert, Button, Group, Modal, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import { IconPlus, IconSearch } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { VORGEHENSWEISEN, canWrite, type VerbundInput } from "../api";
import { useApi, useMe } from "../lib/context";
import { VerbundForm } from "./VerbundForm";

export function VerbundListPage() {
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [filter, setFilter] = useState("");
  const [creating, setCreating] = useState(false);

  const { data, isLoading, error } = useQuery({ queryKey: ["verbuende"], queryFn: api.listVerbuende });

  const create = useMutation({
    mutationFn: (v: VerbundInput) => api.createVerbund(v),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      setCreating(false);
      notifications.show({ color: "green", message: `„${v.name}“ angelegt` });
      void navigate({ to: "/verbuende/$id", params: { id: v.id } });
    },
  });

  const rows = (data ?? []).filter((v) => v.name.toLowerCase().includes(filter.toLowerCase()));
  const label = (value: string) => VORGEHENSWEISEN.find((x) => x.value === value)?.label ?? value;

  return (
    <Stack>
      <Group justify="space-between">
        <Title order={2}>Informationsverbünde</Title>
        {canWrite(me) && (
          <Button leftSection={<IconPlus size={16} />} onClick={() => setCreating(true)}>
            Neuer Informationsverbund
          </Button>
        )}
      </Group>

      <TextInput
        placeholder="Suchen…"
        leftSection={<IconSearch size={16} />}
        value={filter}
        onChange={(e) => setFilter(e.currentTarget.value)}
        maw={360}
      />

      {error && <Alert color="red">{error.message}</Alert>}
      {!isLoading && rows.length === 0 && (
        <Text c="dimmed">Noch keine Informationsverbünde vorhanden. Lege den ersten an, um mit der Strukturanalyse zu beginnen.</Text>
      )}

      {rows.length > 0 && (
        <Table highlightOnHover striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Name</Table.Th>
              <Table.Th>Vorgehensweise</Table.Th>
              <Table.Th>Geändert</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((v) => (
              <Table.Tr
                key={v.id}
                style={{ cursor: "pointer" }}
                onClick={() => navigate({ to: "/verbuende/$id", params: { id: v.id } })}
              >
                <Table.Td fw={500}>{v.name}</Table.Td>
                <Table.Td>{label(v.vorgehensweise)}</Table.Td>
                <Table.Td>{new Date(v.updatedAt).toLocaleString("de-DE")}</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}

      <Modal opened={creating} onClose={() => setCreating(false)} title="Neuer Informationsverbund" size="lg">
        <VerbundForm
          submitLabel="Anlegen"
          pending={create.isPending}
          error={create.error?.message}
          onSubmit={(v) => create.mutate(v)}
        />
      </Modal>
    </Stack>
  );
}
