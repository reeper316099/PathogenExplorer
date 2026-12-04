// Playwright runs the real UI in headless Chromium against the Vite dev server's test.html, where
// the Wails bindings are replaced by the fixture-backed test double (tests/fixtureBackend.ts).
// There is no WebDriver-style driver for Wails webviews, so the native shell itself is not driven
// here; its Go side is covered by `go test` and it is launch-checked separately.
import { defineConfig, devices } from "@playwright/test";

const PORT = 5199;

export default defineConfig({
  testDir: "e2e",
  fullyParallel: false,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL: `http://localhost:${String(PORT)}`,
    headless: true,
    viewport: { width: 1280, height: 820 },
    colorScheme: "light",
  },
  projects: [
    {
      name: "chromium",
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 1280, height: 820 },
        // PW_CHANNEL=chrome uses an installed Google Chrome instead of Playwright's own browser.
        ...(process.env.PW_CHANNEL ? { channel: process.env.PW_CHANNEL } : {}),
      },
    },
  ],
  webServer: {
    command: `npx vite --port ${String(PORT)} --strictPort`,
    url: `http://localhost:${String(PORT)}/test.html`,
    reuseExistingServer: false,
    timeout: 60_000,
  },
});
