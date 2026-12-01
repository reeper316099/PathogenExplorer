// Captures light and dark screenshots of the main Milestone A views into docs/screenshots.
// Data comes from profiles Go built from recorded API fixtures (see tools/uidata).
import { expect, test, type Page } from "@playwright/test";

const shots: { name: string; hash: string; ready: string; action?: (p: Page) => Promise<void> }[] = [
  { name: "01-home", hash: "#/", ready: ".welcome" },
  { name: "02-search-yeast", hash: "#/search?q=yeast", ready: "button.result" },
  { name: "03-ecoli-overview", hash: "#/taxon/562/overview", ready: ".profile-header" },
  { name: "04-ecoli-genome", hash: "#/taxon/562/genome", ready: ".data-table" },
  { name: "05-sarscov2-genome", hash: "#/taxon/2697049/genome", ready: ".profile-header" },
  { name: "06-cauris-overview", hash: "#/taxon/498019/overview", ready: ".profile-header" },
  { name: "07-dfragilis-genome", hash: "#/taxon/43352/genome", ready: ".not-available" },
  {
    name: "08-coverage-open",
    hash: "#/taxon/5833/overview",
    ready: ".coverage",
    action: async (p) => {
      await p.locator(".coverage summary").click();
    },
  },
  {
    name: "09-sources-drawer",
    hash: "#/taxon/562/overview",
    ready: ".profile-header",
    action: async (p) => {
      await p.getByRole("button", { name: /^Sources \(/ }).click();
    },
  },
  { name: "10-about", hash: "#/about", ready: ".about" },
];

for (const theme of ["light", "dark"] as const) {
  for (const s of shots) {
    test(`screenshot ${s.name} (${theme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await page.goto(`/test.html${theme === "dark" ? "?theme=dark" : ""}${s.hash}`);
      await expect(page.locator(s.ready).first()).toBeVisible();
      if (s.action) await s.action(page);
      await page.waitForTimeout(150);
      await page.screenshot({ path: `../docs/screenshots/${s.name}-${theme}.png`, fullPage: false });
    });
  }
}
