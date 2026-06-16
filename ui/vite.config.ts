import { defineConfig } from "vite";
import { specifyJsSeoPlugin, specifyJsNoscriptPlugin } from "@asymmetric-effort/specifyjs/build";

// Minimal node `process` typing (avoids pulling in all of @types/node).
declare const process: { env: Record<string, string | undefined> };

// The browser always calls same-origin /api/* so secureFetch sees a relative
// URL (allowed) and there is no CORS. The dev server forwards /api to the
// compose `api` service. In Docker the host is the service name `api`; for a
// host-run `vite` it falls back to localhost:8080.
const API_TARGET = process.env.VITE_API_TARGET ?? "http://api:8080";

export default defineConfig({
  server: {
    host: "0.0.0.0",
    port: 5173,
    proxy: {
      "/api": {
        target: API_TARGET,
        changeOrigin: true,
      },
    },
  },
  esbuild: {
    jsx: "automatic",
    jsxImportSource: "@asymmetric-effort/specifyjs",
  },
  plugins: [
    specifyJsSeoPlugin({
      // App runs in local Docker; no public domain.
      siteUrl: "http://localhost:5173",
      title: "mongo-bib",
      description: "BibTeX bibliography manager.",
      routes: ["#/", "#/entries/new"],
    }),
    specifyJsNoscriptPlugin({
      title: "mongo-bib",
      description: "BibTeX bibliography manager.",
      sections: [
        { id: "home", title: "Home", html: "<h1>mongo-bib</h1><p>A BibTeX bibliography manager. Enable JavaScript to use the app.</p>" },
      ],
    }),
  ],
});
