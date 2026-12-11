import { createContext, useContext, useEffect, useMemo } from "react";
import { AppShell, Badge, Button, Center, Group, Loader, NavLink, Stack, Text, Title } from "@mantine/core";
import { IconBuildingFactory2, IconLogout, IconShieldCheck } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import {
  Link,
  Outlet,
  RouterProvider,
  createRootRoute,
  createRoute,
  createRouter,
  useRouterState,
} from "@tanstack/react-router";
import { useAuth } from "react-oidc-context";
import { type Api, createApi } from "./api";
import { VerbundListPage } from "./pages/VerbundListPage";
import { VerbundDetailPage } from "./pages/VerbundDetailPage";

const ApiContext = createContext<Api | null>(null);

export function useApi(): Api {
  const api = useContext(ApiContext);
  if (!api) throw new Error("useApi outside ApiContext");
  return api;
}

export function useMe() {
  const api = useApi();
  return useQuery({ queryKey: ["me"], queryFn: api.me, staleTime: Infinity });
}

function Layout() {
  const auth = useAuth();
  const { data: me } = useMe();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  return (
    <AppShell header={{ height: 56 }} navbar={{ width: 240, breakpoint: "sm" }} padding="lg">
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Group gap="xs">
            <IconShieldCheck size={26} />
            <Title order={4}>grc-tool</Title>
          </Group>
          <Group gap="sm">
            {me && (
              <>
                <Badge variant="light">{me.tenantId}</Badge>
                <Text size="sm">{me.name || me.username}</Text>
              </>
            )}
            <Button
              variant="subtle"
              size="xs"
              leftSection={<IconLogout size={16} />}
              onClick={() => auth.signoutRedirect()}
            >
              Abmelden
            </Button>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <NavLink
          component={Link}
          to="/"
          label="Informationsverbünde"
          leftSection={<IconBuildingFactory2 size={18} />}
          active={pathname === "/" || pathname.startsWith("/verbuende")}
        />
      </AppShell.Navbar>
      <AppShell.Main>
        <Outlet />
      </AppShell.Main>
    </AppShell>
  );
}

const rootRoute = createRootRoute({ component: Layout });
const listRoute = createRoute({ getParentRoute: () => rootRoute, path: "/", component: VerbundListPage });
export const detailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/verbuende/$id",
  component: VerbundDetailPage,
});
const router = createRouter({ routeTree: rootRoute.addChildren([listRoute, detailRoute]) });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

export function App() {
  const auth = useAuth();
  const token = auth.user?.access_token;
  // Read the latest token at request time so silent renew is picked up.
  const api = useMemo(() => createApi(() => auth.user?.access_token), [token]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!auth.isLoading && !auth.isAuthenticated && !auth.activeNavigator && !auth.error) {
      void auth.signinRedirect();
    }
  }, [auth]);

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
