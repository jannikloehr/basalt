import { useEffect, useMemo } from "react";
import { Button, Center, Loader, Stack, Text } from "@mantine/core";
import { useIdle } from "@mantine/hooks";
import { RouterProvider } from "@tanstack/react-router";
import { useAuth } from "react-oidc-context";
import { createApi } from "./api";
import { ApiContext } from "./lib/context";
import { router } from "./router";

export function App() {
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
    </ApiContext.Provider>
  );
}
