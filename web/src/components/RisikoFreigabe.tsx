import { useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Group,
  Stack,
  Text,
  Textarea,
} from "@mantine/core";
import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { canFreigeben, type Risiko } from "../api";
import { locale } from "../i18n";
import { useApi, useMe } from "../lib/context";

/** Approval of an accepted risk (four-eyes principle, BSI 200-3 Kap. 7). */
export function RisikoFreigabe({
  r,
  onChanged,
}: {
  r: Risiko;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const [kommentar, setKommentar] = useState("");
  const entscheiden = useMutation({
    mutationFn: (e: "erteilt" | "abgelehnt") =>
      api.freigabeRisiko(r.id, e, kommentar, r.version),
    onSuccess: () => {
      setKommentar("");
      onChanged();
    },
  });
  const eigeneAenderung = me?.username === r.updatedBy;
  const darf = canFreigeben(me) && !eigeneAenderung;
  return (
    <Stack gap="xs" className="freigabe-block">
      <Group justify="space-between">
        <Text fw={600} size="sm">
          {t("Freigabe der Risikoübernahme")}
        </Text>
        {r.freigabe === "erteilt" ? (
          <Badge color="green">{t("freigegeben")}</Badge>
        ) : r.freigabe === "abgelehnt" ? (
          <Badge color="red">{t("abgelehnt")}</Badge>
        ) : (
          <Badge color="orange" variant="light">
            {t("Freigabe ausstehend")}
          </Badge>
        )}
      </Group>
      {r.freigabe && (
        <Text size="sm" c="dimmed">
          {t("{{wer}} am {{wann}}", {
            wer: r.freigabeVon,
            wann: r.freigabeAm
              ? new Date(r.freigabeAm).toLocaleString(locale())
              : "",
          })}
          {r.freigabeKommentar ? ` – ${r.freigabeKommentar}` : ""}
        </Text>
      )}
      {!r.freigabe && (
        <Text size="sm" c="dimmed">
          {t(
            "Die Übernahme muss eine zweite berechtigte Person (ISB oder Administration) freigeben. Jede inhaltliche Änderung am Risiko setzt die Freigabe zurück.",
          )}
        </Text>
      )}
      {!r.freigabe && darf && (
        <>
          <Textarea
            label={t("Kommentar")}
            description={t("Bei Ablehnung erforderlich")}
            autosize
            minRows={2}
            maxLength={2000}
            value={kommentar}
            onChange={(e) => setKommentar(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button
              variant="light"
              color="red"
              disabled={!kommentar.trim()}
              loading={entscheiden.isPending}
              onClick={() => entscheiden.mutate("abgelehnt")}
            >
              {t("Ablehnen")}
            </Button>
            <Button
              color="green"
              loading={entscheiden.isPending}
              onClick={() => entscheiden.mutate("erteilt")}
            >
              {t("Übernahme freigeben")}
            </Button>
          </Group>
        </>
      )}
      {!r.freigabe && canFreigeben(me) && eigeneAenderung && (
        <Text size="xs" c="dimmed">
          {t(
            "Du hast das Risiko zuletzt geändert und kannst es deshalb nicht selbst freigeben.",
          )}
        </Text>
      )}
      {entscheiden.error && (
        <Alert color="red">{entscheiden.error.message}</Alert>
      )}
    </Stack>
  );
}
