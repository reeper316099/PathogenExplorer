// UI flows for Milestone A, run headless against test.html (fixture-backed test double).
import { expect, test } from "@playwright/test";

test("search shows grouped results and never opens a match by itself", async ({ page }) => {
  await page.goto("/test.html");
  await page.getByRole("searchbox", { name: "Search organisms" }).fill("yeast");
  await expect(page.locator(".disambiguation")).toContainText("pick the one you mean");
  await expect(page.locator("button.result").first()).toBeVisible();
  await expect(page).toHaveURL(/#\/search\?q=yeast/);
  await page.locator("details.why summary").first().click();
  await expect(page.locator("details.why p").first()).not.toBeEmpty();
});

test("a renamed organism resolves uniquely and Enter opens it", async ({ page }) => {
  await page.goto("/test.html#/search?q=Candida%20auris");
  await expect(page.locator(".disambiguation")).toContainText("One organism matches exactly");
  await expect(page.locator(".note").first()).toContainText("Candidozyma auris");
  await page.getByRole("searchbox", { name: "Search organisms" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".profile-header h1")).toContainText("Candidozyma auris");
});

test("profile tabs, keyboard navigation and back/forward", async ({ page }) => {
  await page.goto("/test.html#/taxon/562/overview");
  await expect(page.locator(".profile-header h1")).toContainText("Escherichia coli");
  await expect(page.getByText("Appears on:", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "Overview" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab", { name: "Genome" })).toHaveAttribute("aria-selected", "true");
  await expect(page.locator(".data-table").first()).toContainText("GCF_000005845.2");
  await page.goBack();
  await expect(page.getByRole("tab", { name: "Overview" })).toHaveAttribute("aria-selected", "true");
  await page.goForward();
  await expect(page.getByRole("tab", { name: "Genome" })).toHaveAttribute("aria-selected", "true");
});

test("organism with no genome assembly says not available", async ({ page }) => {
  await page.goto("/test.html#/taxon/43352/genome");
  await expect(page.locator(".not-available").first()).toContainText("Not available");
});

test("a failed section shows its own retry while the rest of the page works", async ({ page }) => {
  await page.goto("/test.html?scenario=genome-error#/taxon/1280/genome");
  await expect(page.locator(".profile-header h1")).toContainText("Staphylococcus aureus");
  const panel = page.locator(".error-panel");
  await expect(panel).toContainText("took too long");
  await page.getByRole("tab", { name: "Overview" }).click();
  await expect(page.getByRole("heading", { name: "Lineage" })).toBeVisible();
  await page.getByRole("tab", { name: "Genome" }).click();
  await panel.getByRole("button", { name: "Retry" }).click();
  await expect(page.locator(".data-table").first()).toBeVisible();
});

test("offline: unseen organism explains itself; status bar says offline", async ({ page }) => {
  await page.goto("/test.html?scenario=offline#/taxon/5833/overview");
  await expect(page.locator(".error-panel")).toContainText("Offline");
  await expect(page.locator(".status-network")).toContainText("Offline");
});

test("rate limited: message with wait time, then retry succeeds", async ({ page }) => {
  await page.goto("/test.html?scenario=ratelimited#/taxon/5811/overview");
  await expect(page.locator(".error-panel")).toContainText("Try again in 4 s");
  await expect(page.locator(".status-message")).toContainText("retrying in 4 s");
  await page.getByRole("button", { name: "Retry" }).click();
  await expect(page.locator(".profile-header h1")).toContainText("Toxoplasma gondii");
});

test("deleted ID and merged ID are explained", async ({ page }) => {
  await page.goto("/test.html#/taxon/3/overview");
  await expect(page.locator(".error-panel")).toContainText("no current record");
  await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
  await page.goto("/test.html#/taxon/469598/overview");
  await expect(page.locator(".callout.note-merged")).toContainText("469598 was merged into 562");
  await expect(page).toHaveURL(/#\/taxon\/562\//);
});

test("sources drawer lists every source with licence and closes with Escape", async ({ page }) => {
  await page.goto("/test.html#/taxon/562/overview");
  const open = page.getByRole("button", { name: /^Sources \(/ });
  await open.click();
  const drawer = page.getByRole("dialog", { name: "Sources for this profile" });
  await expect(drawer).toBeVisible();
  await expect(drawer).toContainText("Licence");
  await page.keyboard.press("Escape");
  await expect(drawer).toBeHidden();
  await expect(open).toBeFocused();
});

test("link-outs go through the opener, never navigate the app", async ({ page }) => {
  await page.goto("/test.html#/taxon/562/overview");
  await page
    .getByRole("button", { name: /NCBI Taxonomy \(opens in your browser\)/ })
    .first()
    .click();
  const opened = await page.evaluate(
    () => (window as unknown as { __backend: { opened: string[] } }).__backend.opened,
  );
  expect(opened[0]).toContain("ncbi.nlm.nih.gov");
  await expect(page).toHaveURL(/test\.html#\/taxon\/562/);
});

test("treatment tab: standing banner first, attributed quote or honest fallback", async ({ page }) => {
  await page.goto("/test.html#/taxon/1280/treatment");
  const banner = page.getByTestId("treatment-banner");
  await expect(banner).toContainText("Educational reference only. Not medical advice.");
  await expect(page.locator(".treatment-summary").first()).toContainText("MedlinePlus");
  await page.goto("/test.html#/taxon/43352/treatment");
  await expect(page.getByTestId("treatment-banner")).toBeVisible();
  await expect(page.getByText("No verified summary in our sources.")).toBeVisible();
});

test("biology and disease tabs show group-specific fields and sources", async ({ page }) => {
  await page.goto("/test.html#/taxon/562/biology");
  await expect(page.getByRole("heading", { name: "Gram stain" })).toBeVisible();
  await page.goto("/test.html#/taxon/2697049/biology");
  await expect(page.getByRole("heading", { name: "Virion size" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Gram stain" })).toHaveCount(0);
  await page.goto("/test.html#/taxon/5811/disease");
  await expect(page.locator(".disease.card").first()).toBeVisible();
  await expect(page.getByText("no verified geographic distribution")).toBeVisible();
});

test("compare: pick from recents, cross-group table with status words, export CSV", async ({ page }) => {
  await page.goto("/test.html#/taxon/562/overview");
  await expect(page.locator(".profile-header h1")).toContainText("Escherichia coli");
  await page.goto("/test.html#/taxon/2697049/overview");
  await expect(page.locator(".profile-header h1")).toContainText("coronavirus 2");
  await page.goto("/test.html#/compare?a=562");
  await page
    .locator(".picker")
    .nth(1)
    .getByRole("button", { name: /coronavirus 2/ })
    .click();
  await expect(page).toHaveURL(/compare\?a=562&b=2697049/);
  await expect(page.locator(".compare-warnings")).toContainText("Differences may reflect real biology");
  await expect(page.locator(".compare-table")).toContainText("Not comparable");
  await page.getByRole("button", { name: "Export CSV…" }).click();
  await expect(page.locator(".status-message")).toContainText("Saved /tmp/comparison-562-2697049.csv");
  await page.getByRole("button", { name: "Swap A and B" }).click();
  await expect(page).toHaveURL(/compare\?a=2697049&b=562/);
});

test("browse by group and by list, with basis and citations", async ({ page }) => {
  await page.goto("/test.html#/browse/groups");
  await expect(page.locator(".basis")).toContainText("not every species");
  await page.getByRole("button", { name: "Escherichia coli", exact: true }).first().click();
  await expect(page.locator(".profile-header h1")).toContainText("Escherichia coli");
  await page.goto("/test.html#/browse/lists");
  const who = page.locator("section", {
    has: page.getByRole("heading", { name: /WHO Bacterial Priority Pathogens List, 2024/ }),
  });
  await expect(who.locator(".citation")).toContainText("World Health Organization");
  await expect(who).toContainText("Acinetobacter baumannii");
});

test("lineage tree is keyboard navigable and has a list fallback", async ({ page }) => {
  await page.goto("/test.html#/browse/tree");
  const first = page.locator('[role="treeitem"][tabindex="0"]');
  await first.focus();
  await page.keyboard.press("ArrowDown");
  await expect(page.locator('[role="treeitem"][tabindex="0"]')).not.toHaveAttribute("data-id", "root");
  await page.keyboard.press("Home");
  await expect(page.locator('[role="treeitem"][tabindex="0"]')).toHaveAttribute("data-id", "root");
  await page.getByRole("button", { name: "Switch between the tree drawing and a text list" }).click();
  await expect(page.locator(".tree-list").first()).toBeVisible();
});

test("export menu: JSON, print and citation", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/test.html#/taxon/562/overview");
  await page.locator(".export-menu summary").click();
  await page.getByRole("menuitem", { name: "Save as JSON…" }).click();
  await expect(page.locator(".status-message")).toContainText("Saved /tmp/profile-562.json");
  await page.locator(".export-menu summary").click();
  await page.getByRole("menuitem", { name: "Print / Save as PDF…" }).click();
  await expect(page.locator("#print-root")).toHaveCount(1);
  const printed = await page.evaluate(
    () => (window as unknown as { __backend: { printed: number } }).__backend.printed,
  );
  expect(printed).toBe(1);
  await page.locator(".export-menu summary").click();
  await page.getByRole("menuitem", { name: "Copy citation" }).click();
  await expect(page.locator(".status-message")).toContainText(/Citation copied|NCBI Taxonomy ID 562/);
});
