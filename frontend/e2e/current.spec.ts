// The Current data tab for built-in organisms: nothing is asked until a button is pressed, and
// results are shown beside the built-in data without changing the other tabs.
import { expect, test } from "@playwright/test";

/** asked returns the sources the test double was asked for. */
const asked = (page: import("@playwright/test").Page): Promise<string[]> =>
  page.evaluate(() => (window as unknown as { __backend: { checked: string[] } }).__backend.checked);

test("built-in organisms say so, and nothing is checked until asked", async ({ page }) => {
  await page.goto("/test.html?builtin=562#/taxon/562/overview");
  await expect(page.locator(".builtin-note")).toContainText("Built-in data, gathered 2026-12-03");
  await page.getByRole("tab", { name: "Current data" }).click();
  await expect(page.locator(".source-card")).toHaveCount(6);
  await expect(page.locator(".source-card").first()).toContainText("Not checked yet");
  expect(await asked(page)).toEqual([]);

  const wd = page.locator('.source-card[data-source="wikidata"]');
  await wd.getByRole("button", { name: /^Check Wikidata/ }).click();
  await expect(wd).toContainText("Different from the built-in data");
  await expect(wd.locator("tr.differs")).toContainText("Bos taurus");
  expect(await asked(page)).toEqual(["wikidata"]);

  await page.getByRole("tab", { name: "Disease & Spread" }).click();
  await expect(page.locator("#tab-panel")).not.toContainText("Bos taurus");
  await page.getByRole("tab", { name: "Current data" }).click();
  await expect(page.locator('.source-card[data-source="wikidata"]')).toContainText("Different");
});

test("check all asks every applicable source once; MedlinePlus keeps the safety banner", async ({ page }) => {
  await page.goto("/test.html?builtin=5833#/taxon/5833/current");
  await expect(page.locator('.source-card[data-source="bacdive"]')).toContainText("only covers bacterial");
  await expect(page.locator('.source-card[data-source="medlineplus"] .treatment-banner')).toBeVisible();
  await page.getByRole("button", { name: "Check all sources" }).click();
  await expect(page.locator(".check-status")).toHaveCount(5);
  expect(await asked(page)).toEqual(["ncbiTaxonomy", "ncbiGenome", "wikidata", "wikipedia", "medlineplus"]);
});

test("offline check says it could not check; non-built-in organisms have nothing to compare", async ({
  page,
}) => {
  await page.goto("/test.html?builtin=562#/taxon/562/current");
  await expect(page.locator(".source-card")).toHaveCount(6); // loaded while still online
  await page.evaluate(() => {
    const b = (window as unknown as { __backend: { setOfflineMode: (on: boolean) => unknown } }).__backend;
    b.setOfflineMode(true);
  });
  await page.getByRole("button", { name: /^Check Wikipedia/ }).click();
  await expect(page.locator(".check-status.failed")).toContainText("Nothing was changed");
  await page.goto("/test.html#/taxon/1280/current");
  await expect(page.locator(".current-data")).toContainText("not in the built-in set");
});

test("dashboard cards for built-in organisms open Current data instead of refreshing", async ({ page }) => {
  await page.goto("/test.html?builtin=562&saved=562");
  const card = page.locator(".item-card").first();
  await expect(card).toContainText("Built into the app");
  await expect(card.getByRole("button", { name: "Refresh" })).toHaveCount(0);
  await card.getByRole("button", { name: "Current data" }).click();
  await expect(page).toHaveURL(/#\/taxon\/562\/current/);
});
