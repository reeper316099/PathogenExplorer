// Vite config. Injects a strict Content-Security-Policy into index.html so the webview can only
// run the app's own bundled code: no remote scripts, styles, fonts, images or connections.
import { defineConfig, type Plugin } from "vite";

/** cspPlugin adds the CSP meta tag; dev mode only adds what Vite's hot reload needs. */
function cspPlugin(isDev: boolean): Plugin {
  const prod = [
    "default-src 'none'",
    "script-src 'self'",
    "style-src 'self'",
    "img-src 'self' data:",
    "font-src 'self'",
    "connect-src 'self'",
    "base-uri 'none'",
    "form-action 'none'",
    "object-src 'none'",
    "frame-src 'none'",
  ];
  const dev = prod.map((d) => {
    if (d.startsWith("connect-src")) return "connect-src 'self' ws://localhost:* http://localhost:*";
    if (d.startsWith("style-src")) return "style-src 'self' 'unsafe-inline'"; // Vite injects CSS as <style> in dev
    return d;
  });
  const policy = (isDev ? dev : prod).join("; ");
  return {
    name: "pathogenexplorer-csp",
    transformIndexHtml: () => [
      {
        tag: "meta",
        attrs: { "http-equiv": "Content-Security-Policy", content: policy },
        injectTo: "head-prepend",
      },
    ],
  };
}

export default defineConfig(({ mode }) => ({
  plugins: [cspPlugin(mode !== "production")],
  build: {
    outDir: "../ui/dist",
    emptyOutDir: true,
    sourcemap: false,
    target: "es2023",
    // Only the app page; test.html (test double) must never ship.
    rolldownOptions: { input: "index.html" },
  },
  server: { strictPort: true, port: Number(process.env["WAILS_VITE_PORT"] ?? 9245) },
  test: {
    environment: "jsdom",
    include: ["tests/**/*.test.ts"],
    // Keep CSS content (Vitest blanks CSS by default) so the palette test reads real tokens.
    css: { include: [/tokens\.css/] },
  },
}));
