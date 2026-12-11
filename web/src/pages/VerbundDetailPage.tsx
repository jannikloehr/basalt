import { useState } from "react";
import { Alert, Anchor, Breadcrumbs, Button, Group, Loader, Paper, Stack, Tabs, Text, Title } from "@mantine/core";
import { IconForms, IconHistory, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { ApiError, canDelete, canWrite, type ChangeEvent, type VerbundInput } from "../api";
import { HistoryTimeline, RestoreDialog } from "../components/History";
import { detailRoute, useApi, useMe } from "../App";
import { VerbundForm } from "./VerbundForm";

export function VerbundDetailPage() {
  const { id } = detailRoute.useParams();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();

  const { data: v, isLoading, error } = useQuery({ queryKey: ["verbuende", id], queryFn: () => api.getVerbund(id) });
  const [tab, setTab] = useState<string | null>("stammdaten");
  const [restoring, setRestoring] = useState<ChangeEvent | null>(null);
  const history = useQuery({
    queryKey: ["verbuende", id, "history"],
    queryFn: () => api.verbundHistory(id),
    enabled: tab === "historie",
  });

  const restore = useMutation({
    mutationFn: ({ eventId, reason }: { eventId: number; reason: string }) => api.restoreVerbund(id, eventId, reason),
    onSuccess: (saved) => {
      setRestoring(null);
      qc.setQueryData(["verbuende", id], saved);
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      qc.invalidateQueries({ queryKey: ["audit"] });
      notifications.show({ color: "green", message: `Stand wiederhergestellt (Version ${saved.version})` });
    },
    onError: (err) => notifications.show({ color: "red", message: err.message }),
  });

  const update = useMutation({
    mutationFn: (input: VerbundInput) => api.updateVerbund(id, { ...input, version: v!.version }),
    onSuccess: (saved) => {
      qc.setQueryData(["verbuende", id], saved);
      qc.invalidateQueries({ queryKey: ["verbuende"], exact: true });
      qc.invalidateQueries({ queryKey: ["verbuende", id, "history"] });
      notifications.show({ color: "green", message: "Gespeichert" });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) {
        qc.invalidateQueries({ queryKey: ["verbuende", id] });
      }
    },
  });

  const remove = useMutation({
    mutationFn: () => api.deleteVerbund(id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ["verbuende", id] });
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      notifications.show({ message: "Informationsverbund gelöscht" });
      void navigate({ to: "/" });
    },
  });

  if (isLoading) return <Loader />;
  if (error) return <Alert color="red">{error.message}</Alert>;
  if (!v) return null;

  return (
    <Stack maw={800}>
      <Breadcrumbs>
        <Anchor component={Link} to="/">
          Informationsverbünde
        </Anchor>
        <Text>{v.name}</Text>
      </Breadcrumbs>
      <Group justify="space-between">
        <Title order={2}>{v.name}</Title>
        {canDelete(me) && (
          <Button
            color="red"
            variant="light"
            leftSection={<IconTrash size={16} />}
            loading={remove.isPending}
            onClick={() => {
              if (window.confirm(`„${v.name}“ wirklich löschen?`)) remove.mutate();
            }}
          >
            Löschen
          </Button>
        )}
      </Group>
      <Text size="sm" c="dimmed">
        Angelegt von {v.createdBy} · Version {v.version} · zuletzt geändert{" "}
        {new Date(v.updatedAt).toLocaleString("de-DE")}
      </Text>
      <Tabs value={tab} onChange={setTab}>
        <Tabs.List>
          <Tabs.Tab value="stammdaten" leftSection={<IconForms size={16} />}>
            Stammdaten
          </Tabs.Tab>
          <Tabs.Tab value="historie" leftSection={<IconHistory size={16} />}>
            Historie
          </Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="stammdaten" pt="md">
          <Paper withBorder p="lg">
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
          </Paper>
        </Tabs.Panel>
        <Tabs.Panel value="historie" pt="md">
          {history.isLoading && <Loader />}
          {history.error && <Alert color="red">{history.error.message}</Alert>}
          {history.data && (
            <HistoryTimeline events={history.data} canRestore={canWrite(me)} onRestore={setRestoring} />
          )}
        </Tabs.Panel>
      </Tabs>
      <RestoreDialog
        event={restoring}
        pending={restore.isPending}
        onClose={() => setRestoring(null)}
        onConfirm={(reason) => restoring && restore.mutate({ eventId: restoring.id, reason })}
      />
    </Stack>
  );
}
