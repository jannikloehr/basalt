import { useTranslation } from "react-i18next";
import { Alert, Button, Stack, Text, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import { Link } from "@tanstack/react-router";
import { ApiError, PROBLEM_MFA } from "../api";
import { tServer } from "../i18n";

/** Shows a failed request in the user's words: not found and missing
 * permission get their own message instead of the raw server text. */
export function Fehler({
  error,
  kompakt,
}: {
  error: Error | null | undefined;
  kompakt?: boolean;
}) {
  const { t } = useTranslation();
  if (!error) return null;
  const status = error instanceof ApiError ? error.status : 0;
  // kompakt: errors of an action (saving), shown inside a form.
  if (status === 404 && !kompakt) return <NichtGefunden />;
  if (status === 404)
    return (
      <Alert color="red">
        {t("Das Objekt gibt es nicht mehr. Bitte lade die Seite neu.")}
      </Alert>
    );
  if (status === 403 && error instanceof ApiError && error.type === PROBLEM_MFA)
    return (
      <Alert color="orange" title={t("Anmeldung mit zweitem Faktor nötig")}>
        {t(
          "Für Änderungen mit deiner Rolle braucht Basalt eine Anmeldung mit zweitem Faktor. Melde dich neu an; dabei fragt die Anmeldung den Code ab.",
        )}
      </Alert>
    );
  // In a form the server names the reason (e.g. which role may do it).
  if (status === 403 && kompakt)
    return (
      <Alert color="orange" title={t("Nicht erlaubt")}>
        {tServer(error.message)}
      </Alert>
    );
  if (status === 403)
    return (
      <Alert color="orange" title={t("Keine Berechtigung")}>
        {t(
          "Deine Rolle erlaubt diese Ansicht nicht. Wende dich an den ISB oder die Administration.",
        )}
      </Alert>
    );
  if (status === 0 && /fetch|network/i.test(error.message))
    return (
      <Alert color="red" title={t("Keine Verbindung zum Server")}>
        {t("Bitte prüfe die Verbindung und lade die Seite neu.")}
      </Alert>
    );
  return (
    <Alert color="red" title={t("Das hat nicht geklappt")}>
      {tServer(error.message)}
    </Alert>
  );
}

/** Page or object that does not exist (any more). */
export function NichtGefunden() {
  const { t } = useTranslation();
  return (
    <Stack align="flex-start" gap="sm" py="xl" maw={640}>
      <Title order={1} size="h2">
        {t("Nicht gefunden")}
      </Title>
      <Text c="dimmed">
        {t(
          "Diese Seite oder dieses Objekt gibt es nicht, oder es wurde gelöscht. Prüfe den Link oder gehe zurück zum Cockpit.",
        )}
      </Text>
      <Button
        component={Link}
        to="/"
        variant="light"
        leftSection={<IconArrowLeft size={16} />}
      >
        {t("Zum Cockpit")}
      </Button>
    </Stack>
  );
}
