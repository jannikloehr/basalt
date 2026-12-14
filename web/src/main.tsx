import { ApiError } from "./api";
import { spracheBereit } from "./i18n";
import { nachladenZuruecksetzen } from "./lib/nachladen";
import { anwenden } from "./lib/darstellung";
anwenden();
// @font-face only: a font file is fetched when the font is actually used.
import "@fontsource-variable/ibm-plex-sans";
import "@fontsource/ibm-plex-mono/400.css";
import "@fontsource/ibm-plex-mono/500.css";
import "@fontsource-variable/atkinson-hyperlegible-next";
import "@mantine/core/styles.css";
import "@mantine/notifications/styles.css";
import "./styles.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { MantineProvider } from "@mantine/core";
import { Notifications } from "@mantine/notifications";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider } from "react-oidc-context";
import { WebStorageStateStore } from "oidc-client-ts";
import { App } from "./App";
import { theme } from "./theme";

declare global {
  interface Window {
    __GRC_CONFIG__: {
      oidcAuthority: string;
      oidcClientId: string;
      idleTimeoutMinutes?: number;
      privacyUrl?: string;
      imprintUrl?: string;
    };
  }
}

const cfg = window.__GRC_CONFIG__;

const oidcConfig = {
  authority: cfg.oidcAuthority,
  client_id: cfg.oidcClientId,
  redirect_uri: window.location.origin + "/",
  post_logout_redirect_uri: window.location.origin + "/",
  scope: "openid profile email",
  // sessionStorage: tokens do not survive closing the tab.
  userStore: new WebStorageStateStore({ store: window.sessionStorage }),
  automaticSilentRenew: true,
  // Remove ?code=&state= from the URL after login.
  onSigninCallback: () =>
    window.history.replaceState({}, document.title, window.location.pathname),
};

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // Client errors (not found, no permission, invalid input) will not
      // succeed on retry; only network and server errors are retried once.
      retry: (n, e) =>
        !(e instanceof ApiError && e.status >= 400 && e.status < 500) && n < 1,
    },
  },
});

// Render even if the English dictionary could not be loaded (German then).
void spracheBereit
  .catch(() => undefined)
  .then(() =>
    createRoot(document.getElementById("root")!).render(
      <StrictMode>
        <MantineProvider theme={theme} defaultColorScheme="auto">
          <Notifications position="bottom-right" />
          <AuthProvider {...oidcConfig}>
            <QueryClientProvider client={queryClient}>
              <App />
            </QueryClientProvider>
          </AuthProvider>
        </MantineProvider>
      </StrictMode>,
    ),
  );

// The app is running: a later stale chunk may trigger one reload again.
window.setTimeout(nachladenZuruecksetzen, 10_000);
