import { useEffect, useMemo, useState } from "react";
import {
  Button,
  Center,
  Group,
  Loader,
  Modal,
  Stack,
  Text,
} from "@mantine/core";
import { useIdle } from "@mantine/hooks";
import { RouterProvider } from "@tanstack/react-router";
import { useAuth } from "react-oidc-context";
import { useTranslation } from "react-i18next";
import { createApi, EREIGNIS_MFA } from "./api";
import { ApiContext } from "./lib/context";
import { router } from "./router";

export function App() {
  const { t } = useTranslation();
  const auth = useAuth();
  const token = auth.user?.access_token;
  // Read the latest token at request time so silent renew is picked up.
  const api = useMemo(() => createApi(() => auth.user?.access_token), [token]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (
      !auth.isLoading &&
      !auth.isAuthenticated &&
      !auth.activeNavigator &&
      !auth.error
    ) {
      void auth.signinRedirect();
    }
  }, [auth]);

  // Inactivity logout: silent token renewal would otherwise
  // keep an unattended session alive indefinitely.
  const idleMinutes = window.__GRC_CONFIG__.idleTimeoutMinutes ?? 30;
  const idle = useIdle(idleMinutes * 60_000, { initialState: false });
  useEffect(() => {
    if (idle && auth.isAuthenticated) {
      void auth.signoutRedirect();
    }
  }, [idle, auth]);

  // A change was refused for want of a second factor: offer a fresh sign-in
  // (prompt=login, so Keycloak asks for the code again).
  const [mfaFehlt, setMfaFehlt] = useState(false);
  useEffect(() => {
    const zeigen = () => setMfaFehlt(true);
    window.addEventListener(EREIGNIS_MFA, zeigen);
    return () => window.removeEventListener(EREIGNIS_MFA, zeigen);
  }, []);

  if (auth.error) {
    return (
      <Center h="100vh">
        <Stack align="center">
          <Text c="red">Anmeldung fehlgeschlagen: {auth.error.message}</Text>
          <Button onClick={() => auth.signinRedirect()}>Erneut anmelden</Button>
        </Stack>
      </Center>
    );
  }
  if (!auth.isAuthenticated) {
    return (
      <Center h="100vh">
        <Loader />
      </Center>
    );
  }
  return (
    <ApiContext.Provider value={api}>
      <RouterProvider router={router} />
      <Modal
        // Above every other dialog: the refusal often comes from a form
        // in a dialog, which would otherwise cover this one.
        zIndex={1000}
        opened={mfaFehlt}
        onClose={() => setMfaFehlt(false)}
        title={t("Anmeldung mit zweitem Faktor nötig")}
      >
        <Stack>
          <Text size="sm">
            {t(
              "Für Änderungen mit deiner Rolle braucht Grisma eine Anmeldung mit zweitem Faktor. Deine aktuelle Sitzung enthält keinen – etwa weil du den zweiten Faktor gerade erst eingerichtet hast. Melde dich neu an; dabei fragt die Anmeldung den Code ab.",
            )}
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setMfaFehlt(false)}>
              {t("Abbrechen")}
            </Button>
            <Button
              onClick={() => void auth.signinRedirect({ prompt: "login" })}
            >
              {t("Neu anmelden")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </ApiContext.Provider>
  );
}
