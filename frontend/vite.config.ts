import { defineConfig, loadEnv } from "vite";
import { Agent } from "node:http";
import { fileURLToPath } from "node:url";

const agent = new Agent({
  keepAlive: true,
  keepAliveMsecs: 1000,
  maxSockets: 8,
  maxFreeSockets: 4,
  scheduling: "lifo",
});

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const target =
    env.HERMES_BACKEND_URL || "http://127.0.0.1:8099";

  const targetOrigin = new URL(target).origin;
  const localOrigin = "http://127.0.0.1:5173";

  return {
    // Translates texts when elements are created, see src/i18n.
    esbuild: { jsx: "automatic", jsxImportSource: "hermes-i18n" },
    resolve: {
      alias: {
        "hermes-i18n/jsx-runtime": fileURLToPath(new URL("./src/i18n/jsx-runtime.ts", import.meta.url)),
        "hermes-i18n/jsx-dev-runtime": fileURLToPath(new URL("./src/i18n/jsx-dev-runtime.ts", import.meta.url)),
      },
    },
    server: {
      host: "127.0.0.1",
      port: 5173,
      strictPort: true,
      proxy: {
        "/api": {
          target,
          changeOrigin: true,
          agent,
          proxyTimeout: 30000,
          timeout: 30000,

          configure(proxy) {
            proxy.on("proxyReq", (proxyReq, req) => {
              if (
                req.headers.origin === localOrigin &&
                req.headers.host === "127.0.0.1:5173"
              ) {
                proxyReq.setHeader("Origin", targetOrigin);
              }
            });
          },
        },
      },
    },
  };
});