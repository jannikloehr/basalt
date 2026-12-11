import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Grid,
  Group,
  List,
  Loader,
  Modal,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import {
  ApiError,
  canDelete,
  canWrite,
  type ChangeEvent,
  type VerbundInput,
} from "../../api";
import { HistoryTimeline, RestoreDialog } from "../../components/History";
import { useApi, useMe } from "../../lib/context";
import { VerbundForm } from "../VerbundForm";
import { useVerbundId } from "./VerbundLayout";

export function StammdatenPage() {
  const { t } = useTranslation();
  const id = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [restoring, setRestoring] = useState<ChangeEvent | null>(null);
  const [loeschen, setLoeschen] = useState(false);
  const [bestaetigung, setBestaetigung] = useState("");
  const [grund, setGrund] = useState("");
  const inhalt = useQuery({
    queryKey: ["verbuende", id, "inhalt"],
    queryFn: () => api.verbundInhalt(id),
    enabled: loeschen,
  });

  const { data: v } = useQuery({
    queryKey: ["verbuende", id],
    queryFn: () => api.getVerbund(id),
  });
  const history = useQuery({
    queryKey: ["verbuende", id, "history"],
    queryFn: () => api.verbundHistory(id),
  });

  const afterChange = () => {
    qc.invalidateQueries({ queryKey: ["verbuende"] });
    qc.invalidateQueries({ queryKey: ["audit"] });
  };

  const update = useMutation({
    mutationFn: (input: VerbundInput) =>
      api.updateVerbund(id, { ...input, version: v!.version }),
    onSuccess: (saved) => {
      qc.setQueryData(["verbuende", id], saved);
      afterChange();
      notifications.show({ color: "green", message: t("Gespeichert") });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409)
        qc.invalidateQueries({ queryKey: ["verbuende", id] });
    },
  });

  const restore = useMutation({
    mutationFn: ({ eventId, reason }: { eventId: number; reason: string }) =>
      api.restoreVerbund(id, eventId, reason),
    onSuccess: (saved) => {
      setRestoring(null);
      qc.setQueryData(["verbuende", id], saved);
      afterChange();
      notifications.show({
        color: "green",
        message: `Stand wiederhergestellt (Version ${saved.version})`,
      });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  const remove = useMutation({
    mutationFn: () => api.deleteVerbund(id, grund.trim()),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ["verbuende", id] });
      afterChange();
      notifications.show({ message: t("Informationsverbund gelöscht") });
      void navigate({ to: "/verbuende" });
    },
    onError: (err) =>
      notifications.show({ color: "red", message: err.message }),
  });

  if (!v) return <Loader />;
  return (
    <Grid gap="lg">
      <Grid.Col span={{ base: 12, lg: 7 }}>
        <Card>
          <Group justify="space-between" mb="md">
            <Title order={2} size="h4">
              {t("Stammdaten")}
            </Title>
            <Text size="xs" c="dimmed">
              {t("Version")} {v.version} {t("· angelegt von")} {v.createdBy}
            </Text>
          </Group>
          {/* key forces a fresh form after save, reload or restore so it shows server state */}
          <VerbundForm
            key={v.version}
            initial={{
              name: v.name,
              beschreibung: v.beschreibung,
              vorgehensweise: v.vorgehensweise,
            }}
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
              <Title order={3} size="h5">
                {t("Löschen")}
              </Title>
              <Text size="sm" c="dimmed">
                {t(
                  "Löscht den Informationsverbund mit allen Zielobjekten, Abhängigkeiten, Schutzbedarfen, Umsetzungsständen, Risiken und Bewertungen. Jede Löschung wird im Änderungsprotokoll festgehalten; eigene Kataloge bleiben erhalten.",
                )}
              </Text>
              <Group>
                <Button
                  color="red"
                  variant="light"
                  leftSection={<IconTrash size={16} />}
                  loading={remove.isPending}
                  onClick={() => {
                    setBestaetigung("");
                    setLoeschen(true);
                  }}
                >
                  {t("Informationsverbund löschen")}
                </Button>
              </Group>
            </Stack>
          </Card>
        )}
      </Grid.Col>
      <Grid.Col span={{ base: 12, lg: 5 }}>
        <Card>
          <Title order={2} size="h4" mb="md">
            {t("Historie")}
          </Title>
          {history.isLoading && <Loader size="sm" />}
          {history.error && (
            <Alert color="yellow">{t("Keine Historie vorhanden.")}</Alert>
          )}
          {history.data && (
            <HistoryTimeline
              events={history.data}
              canRestore={canWrite(me)}
              onRestore={setRestoring}
            />
          )}
        </Card>
      </Grid.Col>
      <Modal
        opened={loeschen}
        onClose={() => setLoeschen(false)}
        title={`„${v.name}“ löschen`}
      >
        <Stack>
          {inhalt.data && (
            <Alert color="red" variant="light">
              {t("Dabei werden gelöscht:")}
              <List size="sm" mt={4}>
                <List.Item>
                  {inhalt.data.zielobjekte} {t("Zielobjekte")}
                </List.Item>
                <List.Item>
                  {inhalt.data.beziehungen} {t("Beziehungen")}
                </List.Item>
                <List.Item>
                  {inhalt.data.umsetzungen} {t("erfasste Umsetzungsstände")}
                </List.Item>
                <List.Item>
                  {inhalt.data.risiken} {t("Risiken")}
                </List.Item>
              </List>
            </Alert>
          )}
          <TextInput
            label={t("Grund (wird protokolliert)")}
            value={grund}
            onChange={(e) => setGrund(e.currentTarget.value)}
            maxLength={500}
          />
          <TextInput
            label={`Zur Bestätigung den Namen eingeben: ${v.name}`}
            value={bestaetigung}
            onChange={(e) => setBestaetigung(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button
              color="red"
              disabled={bestaetigung !== v.name}
              loading={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {t("Endgültig löschen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
      <RestoreDialog
        event={restoring}
        pending={restore.isPending}
        onClose={() => setRestoring(null)}
        onConfirm={(reason) =>
          restoring && restore.mutate({ eventId: restoring.id, reason })
        }
      />
    </Grid>
  );
}
