import { useTranslation } from "react-i18next";
import {
  Alert,
  Button,
  Card,
  Group,
  SegmentedControl,
  Stack,
  Switch,
  Text,
  Title,
} from "@mantine/core";
import { IconMail } from "@tabler/icons-react";
import { notifications } from "@mantine/notifications";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { MailEinstellungen } from "../api";
import { useApi } from "../lib/context";

/** Personal e-mail notifications (stored in the personal settings). */
export function MailKarte() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["mail"], queryFn: api.mailStatus });
  const speichern = useMutation({
    mutationFn: async (m: MailEinstellungen) => {
      // Settings are one JSON object (cockpit layout etc.): merge.
      const alle = await api.einstellungen();
      return api.setEinstellungen({ ...alle, mail: m });
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["mail"] }),
  });
  const test = useMutation({
    mutationFn: api.testmail,
    onSuccess: (r) =>
      notifications.show({
        color: "green",
        message: t("Testnachricht an {{an}} verschickt.", { an: r.an }),
      }),
  });
  if (!data) return null;
  const e = data.einstellungen;
  const setze = (x: Partial<MailEinstellungen>) =>
    speichern.mutate({ ...e, ...x });
  return (
    <Card>
      <Group gap="xs" mb="sm">
        <IconMail size={18} aria-hidden />
        <Title order={2} size="h4">
          {t("E-Mail-Benachrichtigungen")}
        </Title>
      </Group>
      {!data.aktiv ? (
        <Text size="sm" c="dimmed">
          {t(
            "Der E-Mail-Versand ist in dieser Installation nicht eingerichtet (Betrieb: GRC_SMTP_HOST).",
          )}
        </Text>
      ) : (
        <Stack gap="sm">
          {data.adresse ? (
            <Text size="sm">
              {t(
                "Mails gehen an {{a}} (aus deinem Konto im Identity Provider).",
                { a: data.adresse },
              )}
            </Text>
          ) : (
            <Alert color="orange" variant="light">
              {t(
                "Für dein Konto ist keine E-Mail-Adresse hinterlegt. Bitte die Keycloak-Administration, sie einzutragen.",
              )}
            </Alert>
          )}
          <Switch
            label={t("Wenn mir eine Anforderung zugewiesen wird")}
            checked={e.zuweisung}
            onChange={(ev) => setze({ zuweisung: ev.currentTarget.checked })}
          />
          <Switch
            label={t("Wenn mich jemand in einem Kommentar erwähnt (@Name)")}
            checked={e.erwaehnung}
            onChange={(ev) => setze({ erwaehnung: ev.currentTarget.checked })}
          />
          <div>
            <Text size="sm" mb={4}>
              {t(
                "Erinnerung an überfällige und bald fällige Aufgaben und an das Access Review",
              )}
            </Text>
            <SegmentedControl
              size="xs"
              value={e.erinnerung}
              onChange={(v) =>
                setze({ erinnerung: v as MailEinstellungen["erinnerung"] })
              }
              data={[
                { value: "aus", label: t("aus") },
                { value: "woechentlich", label: t("wöchentlich") },
                { value: "taeglich", label: t("täglich") },
              ]}
            />
          </div>
          {speichern.error && (
            <Alert color="red">{speichern.error.message}</Alert>
          )}
          {test.error && <Alert color="red">{test.error.message}</Alert>}
          <Group>
            <Button
              size="xs"
              variant="light"
              disabled={!data.adresse}
              loading={test.isPending}
              onClick={() => test.mutate()}
            >
              {t("Testnachricht senden")}
            </Button>
          </Group>
        </Stack>
      )}
    </Card>
  );
}
