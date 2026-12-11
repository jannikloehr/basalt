import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Button,
  Group,
  List,
  Modal,
  Stack,
  Text,
  TextInput,
} from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { notifications } from "@mantine/notifications";
import { useApi } from "../lib/context";

/** Delete an own catalog – only when no Informationsverbund uses it. */
export function KatalogLoeschen({ id, titel }: { id: string; titel: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [offen, setOffen] = useState(false);
  const [grund, setGrund] = useState("");
  const v = useQuery({
    queryKey: ["kataloge", id, "verwendung"],
    queryFn: () => api.katalogVerwendung(id),
    enabled: offen,
  });
  const del = useMutation({
    mutationFn: () => api.deleteKatalog(id, grund.trim()),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ["kataloge", id] });
      qc.invalidateQueries({ queryKey: ["kataloge"], exact: true });
      qc.invalidateQueries({ queryKey: ["gefaehrdungen"] });
      notifications.show({ color: "green", message: `„${titel}“ gelöscht` });
      if (!window.location.pathname.startsWith("/gefaehrdungen"))
        navigate({ to: "/kataloge" });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  return (
    <>
      <Button
        color="red"
        variant="light"
        size="xs"
        leftSection={<IconTrash size={14} />}
        onClick={() => setOffen(true)}
      >
        {t("Katalog löschen")}
      </Button>
      <Modal
        opened={offen}
        onClose={() => setOffen(false)}
        title={`„${titel}“ löschen`}
      >
        {v.data && (
          <Stack>
            {!v.data.loeschbar ? (
              <Alert color="yellow">
                {t(
                  "Der Katalog wird noch verwendet. Wähle ihn zuerst in diesen Informationsverbünden ab („Kataloge wählen“ im Check):",
                )}
                <List size="sm" mt={4}>
                  {v.data.verbuende.map((n) => (
                    <List.Item key={n}>{n}</List.Item>
                  ))}
                </List>
              </Alert>
            ) : (
              <>
                <Text size="sm">
                  {t(
                    "Der Katalog mit allen Bausteinen und Anforderungen wird gelöscht.",
                  )}
                  {v.data.umsetzungen > 0 &&
                    ` Dabei entfallen ${v.data.umsetzungen} erfasste Umsetzungsstände aus früheren Zuordnungen; sie bleiben im Änderungsprotokoll nachvollziehbar.`}
                </Text>
                <TextInput
                  label={t("Grund (wird protokolliert)")}
                  value={grund}
                  onChange={(e) => setGrund(e.currentTarget.value)}
                  maxLength={500}
                />
                <Group justify="flex-end">
                  <Button
                    color="red"
                    loading={del.isPending}
                    onClick={() => del.mutate()}
                  >
                    {t("Endgültig löschen")}
                  </Button>
                </Group>
              </>
            )}
          </Stack>
        )}
      </Modal>
    </>
  );
}
