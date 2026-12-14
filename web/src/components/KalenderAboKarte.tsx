import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Button,
  Card,
  CopyButton,
  Group,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconCalendar } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { locale } from "../i18n";
import { useApi } from "../lib/context";

/** Personal calendar subscription: a secret address for calendar apps
 * (Outlook, Apple, Google) with the person's due dates and audits. */
export function KalenderAboKarte() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ["kalender-abo"],
    queryFn: api.kalenderAbo,
  });
  const [url, setUrl] = useState("");
  const anlegen = useMutation({
    mutationFn: api.kalenderAboAnlegen,
    onSuccess: (a) => {
      setUrl(a.url ?? "");
      void qc.invalidateQueries({ queryKey: ["kalender-abo"] });
    },
  });
  const widerrufen = useMutation({
    mutationFn: api.kalenderAboWiderrufen,
    onSuccess: () => {
      setUrl("");
      void qc.invalidateQueries({ queryKey: ["kalender-abo"] });
    },
  });
  const datum = (s?: string) => (s ? new Date(s).toLocaleString(locale()) : "");
  return (
    <Card>
      <Stack gap="sm">
        <Group gap="xs">
          <IconCalendar size={20} aria-hidden />
          <Title order={2} size="h4">
            {t("Kalender abonnieren")}
          </Title>
        </Group>
        <Text size="sm" c="dimmed">
          {t(
            "Deine Termine (zugewiesene Anforderungen mit Termin, als ISB, Administration oder Auditor auch Audits) als Abo in Outlook, Apple oder Google Kalender. Die Adresse ist geheim: Wer sie kennt, sieht diese Termine. Sie endet, wenn du dich 30 Tage nicht angemeldet hast.",
          )}
        </Text>
        {url && (
          <Alert
            variant="light"
            color="green"
            title={t("Adresse für deinen Kalender")}
          >
            <Stack gap="xs">
              <Text size="sm">
                {t(
                  "Sie wird nur jetzt angezeigt. Kopiere sie in deine Kalender-App (Abonnement über URL).",
                )}
              </Text>
              <Group gap="xs" wrap="nowrap">
                <TextInput
                  value={url}
                  readOnly
                  style={{ flex: 1 }}
                  aria-label={t("Kalender-Adresse")}
                />
                <CopyButton value={url}>
                  {({ copied, copy }) => (
                    <Button size="xs" variant="light" onClick={copy}>
                      {copied ? t("Kopiert") : t("Kopieren")}
                    </Button>
                  )}
                </CopyButton>
              </Group>
            </Stack>
          </Alert>
        )}
        {data?.aktiv && !url && (
          <Text size="sm">
            {t("Abo aktiv seit {{seit}}", { seit: datum(data.seit) })}
            {data.zuletzt
              ? ` – ${t("zuletzt abgerufen {{z}}", { z: datum(data.zuletzt) })}`
              : ""}
          </Text>
        )}
        <Group gap="xs">
          <Button
            size="xs"
            variant={data?.aktiv ? "default" : "filled"}
            loading={anlegen.isPending}
            onClick={() => anlegen.mutate()}
          >
            {data?.aktiv ? t("Neue Adresse erzeugen") : t("Adresse erzeugen")}
          </Button>
          {data?.aktiv && (
            <Button
              size="xs"
              variant="subtle"
              color="red"
              loading={widerrufen.isPending}
              onClick={() => widerrufen.mutate()}
            >
              {t("Abo widerrufen")}
            </Button>
          )}
        </Group>
        {data?.aktiv && (
          <Text size="xs" c="dimmed">
            {t("Eine neue Adresse ersetzt die alte sofort.")}
          </Text>
        )}
      </Stack>
    </Card>
  );
}
