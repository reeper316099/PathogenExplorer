// Captures light and dark screenshots of the main Milestone A views into docs/screenshots.
// Data comes from profiles Go built from recorded API fixtures (see tools/uidata).
import { expect, test, type Page } from "@playwright/test";

/** organize builds a small folder layout through the UI, as a user would. */
async function organize(p: Page): Promise<void> {
  const make = async (name: string): Promise<void> => {
    await p.getByRole("button", { name: "New folder" }).click();
    await p.getByRole("textbox", { name: "New folder name" }).fill(name);
    await p.getByRole("button", { name: "Create" }).click();
    await expect(p.locator(".folder-card", { hasText: name })).toBeVisible();
  };
  await make("Respiratory");
  await make("Parasites");
  const into = async (organism: string, folder: string): Promise<void> => {
    await p
      .locator(".item-card", { hasText: organism })
      .dragTo(p.locator(".folder-card", { hasText: folder }));
    await expect(p.locator(".item-card", { hasText: organism })).toHaveCount(0);
  };
  await into("Mycobacterium tuberculosis", "Respiratory");
  await into("Severe acute respiratory", "Respiratory");
  await into("Plasmodium falciparum", "Parasites");
  await into("Taenia solium", "Parasites");
  await p.locator(".dash-status").evaluate((n) => {
    n.textContent = "";
  });
}

/** Organisms saved before the dashboard screenshots. */
const SAVED = "saved=562,1280,1773,2697049,5833,5811,6204";

const shots: {
  name: string;
  hash: string;
  ready: string;
  query?: string;
  action?: (p: Page) => Promise<void>;
}[] = [
  { name: "01-home", hash: "#/", ready: ".welcome" },
  { name: "23-current-data", hash: "#/taxon/5833/current", query: "builtin=5833", ready: ".source-card" },
  { name: "20-dashboard", hash: "#/", query: SAVED, ready: ".item-card", action: organize },
  {
    name: "21-dashboard-folder",
    hash: "#/",
    query: SAVED,
    ready: ".item-card",
    action: async (p) => {
      await organize(p);
      await p
        .locator(".folder-card", { hasText: "Respiratory" })
        .getByRole("button", { name: "Respiratory" })
        .click();
      await expect(p.locator(".crumb")).toHaveCount(2);
    },
  },
  {
    name: "22-dashboard-delete-folder",
    hash: "#/",
    query: SAVED,
    ready: ".item-card",
    action: async (p) => {
      await organize(p);
      await p
        .locator(".folder-card", { hasText: "Parasites" })
        .locator("summary", { hasText: "Delete…" })
        .click();
    },
  },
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
  { name: "11-ecoli-biology", hash: "#/taxon/562/biology", ready: ".field" },
  { name: "12-tgondii-disease", hash: "#/taxon/5811/disease", ready: ".disease.card" },
  { name: "13-saureus-treatment", hash: "#/taxon/1280/treatment", ready: ".treatment-banner" },
  { name: "13b-mtb-treatment-none", hash: "#/taxon/1773/treatment", ready: ".treatment-banner" },
  { name: "14-compare-ecoli-sarscov2", hash: "#/compare?a=562&b=2697049", ready: ".compare-table" },
  { name: "15-browse-groups", hash: "#/browse/groups", ready: ".browse-list" },
  { name: "16-browse-lists", hash: "#/browse/lists", ready: ".citation" },
  { name: "17-lineage-tree", hash: "#/browse/tree", ready: ".tree-svg" },
  {
    name: "18-export-menu",
    hash: "#/taxon/562/overview",
    ready: ".export-menu",
    action: async (p) => {
      await p.locator(".export-menu summary").click();
    },
  },
];

for (const theme of ["light", "dark"] as const) {
  for (const s of shots) {
    test(`screenshot ${s.name} (${theme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      const q = [theme === "dark" ? "theme=dark" : "", s.query ?? ""].filter(Boolean).join("&");
      await page.goto(`/test.html${q ? `?${q}` : ""}${s.hash}`);
      await expect(page.locator(s.ready).first()).toBeVisible();
      if (s.action) await s.action(page);
      await page.waitForTimeout(150);
      await page.screenshot({ path: `../docs/screenshots/${s.name}-${theme}.png`, fullPage: false });
    });
  }
}
