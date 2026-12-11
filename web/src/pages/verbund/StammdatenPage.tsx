import { useState } from "react";
import { Alert, Button, Card, Grid, Group, Loader, Stack, Text, Title } from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { ApiError, canDelete, canWrite, type ChangeEvent, type VerbundInput } from "../../api";
import { HistoryTimeline, RestoreDialog } from "../../components/History";
import { useApi, useMe } from "../../lib/context";
import { VerbundForm } from "../VerbundForm";
import { useVerbundId } from "./VerbundLayout";

export function StammdatenPage() {
  const id = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [restoring, setRestoring] = useState<ChangeEvent | null>(null);

  const { data: v } = useQuery({ queryKey: ["verbuende", id], queryFn: () => api.getVerbund(id) });
  const history = useQuery({ queryKey: ["verbuende", id, "history"], queryFn: () => api.verbundHistory(id) });

  const afterChange = () => {
    qc.invalidateQueries({ queryKey: ["verbuende"] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };

  const update = useMutation({
    mutationFn: (input: VerbundInput) => api.updateVerbund(id, { ...input, version: v!.version }),
    onSuccess: (saved) => {
      qc.setQueryData(["verbuende", id], saved);
      afterChange();
      notifications.show({ color: "green", message: "Gespeichert" });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) qc.invalidateQueries({ queryKey: ["verbuende", id] });
    },
  });

  const restore = useMutation({
    mutationFn: ({ eventId, reason }: { eventId: number; reason: string }) => api.restoreVerbund(id, eventId, reason),
    onSuccess: (saved) => {
      setRestoring(null);
      qc.setQueryData(["verbuende", id], saved);
      afterChange();
      notifications.show({ color: "green", message: `Stand wiederhergestellt (Version ${saved.version})` });
    },
    onError: (err) => notifications.show({ color: "red", message: err.message }),
  });

  const remove = useMutation({
    mutationFn: () => api.deleteVerbund(id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ["verbuende", id] });
      afterChange();
      notifications.show({ message: "Informationsverbund gelöscht" });
      void navigate({ to: "/" });
    },
    onError: (err) => notifications.show({ color: "red", message: err.message }),
  });

  if (!v) return <Loader />;
  return (
    <Grid gap="lg">
      <Grid.Col span={{ base: 12, lg: 7 }}>
        <Card>
          <Group justify="space-between" mb="md">
            <Title order={4}>Stammdaten</Title>
            <Text size="xs" c="dimmed">
              Version {v.version} · angelegt von {v.createdBy}
            </Text>
          </Group>
          {/* key forces a fresh form after save, reload or restore so it shows server state */}
          <VerbundForm
            key={v.version}
            initial={{ name: v.name, beschreibung: v.beschreibung, vorgehensweise: v.vorgehensweise }}
            submitLabel="Speichern"
            readOnly={!canWrite(me)}
            pending={update.isPending}
            error={update.error?.message}
            onSubmit={(input) => update.mutate(input)}
          />
        </Card>
        {canDelete(me) && (
          <Card mt="lg" style={{ borderColor: "var(--mantine-color-red-4)" }}>
            <Stack gap="xs">
              <Title order={5}>Löschen</Title>
              <Text size="sm" c="dimmed">
                Nur möglich, wenn der Verbund keine Zielobjekte mehr enthält. Das Löschen wird protokolliert und kann
                im Änderungsprotokoll rückgängig gemacht werden.
              </Text>
              <Group>
                <Button
                  color="red"
                  variant="light"
                  leftSection={<IconTrash size={16} />}
                  loading={remove.isPending}
                  onClick={() => {
                    if (window.confirm(`„${v.name}“ wirklich löschen?`)) remove.mutate();
                  }}
                >
                  Informationsverbund löschen
                </Button>
              </Group>
            </Stack>
          </Card>
        )}
      </Grid.Col>
      <Grid.Col span={{ base: 12, lg: 5 }}>
        <Card>
          <Title order={4} mb="md">
            Historie
          </Title>
          {history.isLoading && <Loader size="sm" />}
          {history.error && <Alert color="yellow">Keine Historie vorhanden.</Alert>}
          {history.data && <HistoryTimeline events={history.data} canRestore={canWrite(me)} onRestore={setRestoring} />}
        </Card>
      </Grid.Col>
      <RestoreDialog
        event={restoring}
        pending={restore.isPending}
        onClose={() => setRestoring(null)}
        onConfirm={(reason) => restoring && restore.mutate({ eventId: restoring.id, reason })}
      />
    </Grid>
  );
}
