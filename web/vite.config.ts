import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// User handbook (docs/handbuch) is built into the app as page "Hilfe".
// Docker builds pass it in as an extra build context (HANDBUCH_DIR).
const env =
  (globalThis as { process?: { env: Record<string, string | undefined> } })
    .process?.env ?? {};
const handbuch =
  env.HANDBUCH_DIR ??
  // decode: paths with spaces or umlauts are percent-encoded in URLs
  decodeURIComponent(new URL("../docs/handbuch", import.meta.url).pathname);

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@handbuch": handbuch } },
  build: {
    target: "es2022",
    cssCodeSplit: true,
    rollupOptions: {
      output: {
        // Libraries change rarely: separate, long-cached chunks.
        manualChunks(id) {
          if (!id.includes("node_modules")) return undefined;
          if (id.includes("@mantine")) return "mantine";
          if (id.includes("@tabler/icons")) return "icons";
          if (id.includes("@tanstack")) return "tanstack";
          if (id.includes("i18next")) return "i18n";
          if (id.includes("oidc")) return "oidc";
          if (/node_modules\/(react|react-dom|scheduler)\//.test(id))
            return "react";
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5173,
    fs: { allow: [".", handbuch] },
    proxy: { "/api": "http://localhost:8080" },
  },
});
